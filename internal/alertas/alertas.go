// Package alertas lee las notificaciones por correo de Bancolombia y Bold y
// las convierte en movimientos bancarios observados. Solo usa reglas exactas
// sobre el texto: no adivina ni sigue enlaces.
package alertas

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Remitentes de confianza. Un correo de otro dominio nunca se procesa.
var dominiosConfiables = []string{"ayn.notificacionesbancolombia.com", "an.notificacionesbancolombia.com", "bold.co", "boldcf.co"}

// Direcciones que mandan alertas de movimientos. Los mismos bancos escriben
// desde otras (facturas, publicidad, soporte) que no se leen.
var direccionesAlerta = map[string]bool{
	"alertasynotificaciones@ayn.notificacionesbancolombia.com": true,
	"alertasynotificaciones@an.notificacionesbancolombia.com":  true,
	"no-responder@bold.co":     true,
	"notificaciones@boldcf.co": true,
}

// EsDireccionAlerta recibe la dirección sola, sin nombre.
func EsDireccionAlerta(dir string) bool {
	return direccionesAlerta[strings.ToLower(strings.TrimSpace(dir))]
}

var ErrRemitente = errors.New("el correo no viene de un remitente verificado de Bancolombia o Bold")

// Trozos comunes de las alertas: el valor y "30/12/26 a las 12:46".
const (
	valor  = `\$\s?([\d.,]+)`
	cuando = `(\d{2}/\d{2}/\d{2,4}),? (?:a las )?(\d{1,2}:\d{2}(?::\d{2})?)`
)

var ErrFormato = errors.New("no se reconoce el formato de la alerta")

// Linea es un movimiento visto en el banco.
type Linea struct {
	Cuenta      string    `json:"cuenta"`  // clave: bancolombia | bold | bold_datafono
	Sentido     int       `json:"sentido"` // +1 entra, -1 sale
	Monto       int64     `json:"monto"`
	FechaHora   time.Time `json:"fecha_hora"`
	Contraparte string    `json:"contraparte"`
	Tipo        string    `json:"tipo"` // pago_recibido | transferencia | pse | venta_datafono
	Referencia  string    `json:"referencia"`
	Producto    string    `json:"producto,omitempty"` // últimos 4 de la cuenta propia, si la alerta los trae
	Huella      string    `json:"huella"`             // evita cargar dos veces la misma alerta
}

// RemitenteConfiable dice si la dirección pertenece a un dominio de confianza.
func RemitenteConfiable(from string) bool {
	from = strings.ToLower(from)
	if i := strings.LastIndex(from, "<"); i >= 0 {
		from = strings.Trim(from[i:], "<> ")
	}
	at := strings.LastIndex(from, "@")
	if at < 0 {
		return false
	}
	dom := from[at+1:]
	for _, d := range dominiosConfiables {
		if dom == d {
			return true
		}
	}
	return false
}

var (
	loc = func() *time.Location {
		l, err := time.LoadLocation("America/Bogota")
		if err != nil {
			return time.FixedZone("COT", -5*3600)
		}
		return l
	}()
	espacios = regexp.MustCompile(`\s+`)

	// Bancolombia. Todas terminan con fecha y hora: "el 30/12/26 a las 12:46".
	reRecibido     = regexp.MustCompile(`(?i)recibiste (un pago|una transferencia) de (.+?) por ` + valor + ` en tu cuenta \*+(\d{4}).{0,160}? el ` + cuando)
	reRecibidoDe   = regexp.MustCompile(`(?i)recibiste una transferencia por ` + valor + ` de (.+?) en tu cuenta \*+(\d{4}),? el ` + cuando)
	reConsignacion = regexp.MustCompile(`(?i)recibiste una consignaci[oó]n por ` + valor + ` desde (?:el )?corresponsal (.+?),? el ` + cuando)
	reTransfer     = regexp.MustCompile(`(?i)Transferiste ` + valor + ` por (.+?) a (.+?) desde producto \*(\d{4})\.?\s*` + cuando)
	reACuenta      = regexp.MustCompile(`(?i)transferiste ` + valor + ` desde tu cuenta \*+(\d{4}) a la cuenta \*?(\d+) el ` + cuando)
	reALlave       = regexp.MustCompile(`(?i)transferiste ` + valor + ` a la llave (\S+) desde tu cuenta \*+(\d{4}) a (.+?) el ` + cuando)
	reQR           = regexp.MustCompile(`(?i)pagaste ` + valor + ` por c[oó]digo QR desde tu cuenta \*+(\d{4}) a la llave (\S+) el ` + cuando)
	rePagaste      = regexp.MustCompile(`(?i)pagaste ` + valor + ` a (.+?) desde tu producto \*?(\d{4}) el ` + cuando)
	reCompraste    = regexp.MustCompile(`(?i)compraste ` + valor + ` en (.+?) con tu T\.? ?(?:Deb|Cred)\S* \*+(\d{4}),? el ` + cuando)

	// Bold.
	rePSE         = regexp.MustCompile(`(?i)pago v[ií]a PSE desde tu cuenta Bold terminada en \*?(\d{4}) por un valor de ` + valor + `\s*(\d{1,2}:\d{2}\s?[AP]M)?`)
	reBoldLlave   = regexp.MustCompile(`(?i)transferencia a trav[eé]s de llaves por un valor de ` + valor + ` desde tu cuenta terminada en \*?(\d{4})\.?\s*(\d{2}/\d{2}/\d{4}) (\d{1,2}:\d{2}\s?[AP]M)`)
	reBoldTarjeta = regexp.MustCompile(`(?i)te informa compra por ` + valor + ` en (.+?) a las (\d{1,2}:\d{2}\s?[AP]M) del (\d{2}/\d{2}/\d{4}) con tu tarjeta`)
	reCompra      = regexp.MustCompile(`(?i)Compra por ` + valor + ` en`)
	reAprobada    = regexp.MustCompile(`(?i)Transacci[oó]n aprobada ` + valor)
	reAnulada     = regexp.MustCompile(`(?i)monto anulado \$\s?\d`)
	reSinMov      = regexp.MustCompile(`(?i)rechazad|reembolsad|extracto|cierre de ventas`)
	reFechaBold   = regexp.MustCompile(`(\d{4})/(\d{2})/(\d{2}) (\d{2}:\d{2}:\d{2})`)
	reIDBold      = regexp.MustCompile(`(?i)ID de transacci[oó]n Bold\s*([A-Z0-9]+)`)
)

// Monto convierte "$300,000.00", "$123.160,00" o "$280.000" a pesos enteros.
func Monto(s string) (int64, error) {
	s = strings.TrimRight(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "$")), ".,")
	if s == "" {
		return 0, ErrFormato
	}
	// Si el último separador va seguido de exactamente 2 dígitos, son centavos.
	if i := strings.LastIndexAny(s, ".,"); i >= 0 && len(s)-i-1 == 2 {
		s = s[:i]
	}
	s = strings.NewReplacer(".", "", ",", "").Replace(s)
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return 0, ErrFormato
	}
	return n, nil
}

func fechaDMY(f, h string) (time.Time, error) {
	if strings.Count(h, ":") == 1 {
		h += ":00"
	}
	if len(h) == 7 {
		h = "0" + h
	}
	if len(f) == 8 { // 30/12/26
		f = f[:6] + "20" + f[6:]
	}
	return time.ParseInLocation("02/01/2006 15:04:05", f+" "+h, loc)
}

// horaAMPM junta "30/12/2026" con "06:07 AM".
func horaAMPM(f, h string) (time.Time, error) {
	return time.ParseInLocation("02/01/2006 3:04PM", f+" "+strings.ToUpper(strings.ReplaceAll(h, " ", "")), loc)
}

// final deja solo los últimos 4 de una cuenta o llave: el resto no se guarda.
func final(s string) string {
	r := []rune(strings.Trim(s, "*. "))
	if len(r) > 4 {
		r = r[len(r)-4:]
	}
	return string(r)
}

// SinMovimiento dice si el correo es de los que no mueven plata (extracto en
// PDF, cierre de ventas, transferencia rechazada). Solo tiene sentido
// preguntarlo cuando Leer no reconoció el correo.
func SinMovimiento(texto string) bool {
	return reSinMov.MatchString(texto) && !reAnulada.MatchString(texto)
}

// Leer interpreta una alerta. from es el remitente; texto, el asunto y el
// cuerpo en texto plano; recibido, la hora de llegada (para alertas sin fecha).
func Leer(from, texto string, recibido time.Time) (Linea, error) {
	if !RemitenteConfiable(from) {
		return Linea{}, ErrRemitente
	}
	return LeerTexto(texto, recibido)
}

// LeerTexto interpreta el texto sin validar remitente (carga manual por una socia).
func LeerTexto(texto string, recibido time.Time) (Linea, error) {
	t := espacios.ReplaceAllString(strings.NewReplacer("\u00a0", " ", "\u202f", " ").Replace(texto), " ")
	var l Linea
	var err error
	// banco arma una línea de Bancolombia; f y h son la fecha y la hora del texto.
	banco := func(sentido int, monto, contraparte, tipo, referencia, producto, f, h string) {
		l = Linea{Cuenta: "bancolombia", Sentido: sentido, Contraparte: strings.TrimSpace(contraparte), Tipo: tipo, Referencia: strings.TrimSpace(referencia), Producto: producto}
		if l.Monto, err = Monto(monto); err == nil {
			l.FechaHora, err = fechaDMY(f, h)
		}
	}
	var m []string
	es := func(re *regexp.Regexp) bool { m = re.FindStringSubmatch(t); return m != nil }
	switch {
	case reAnulada.MatchString(t):
		return l, ErrFormato // una anulación de verdad la decide una persona
	case es(reRecibido):
		tipo := "pago_recibido"
		if strings.EqualFold(m[1], "una transferencia") {
			tipo = "transferencia"
		}
		banco(1, m[3], m[2], tipo, "", m[4], m[5], m[6])
	case es(reRecibidoDe):
		banco(1, m[1], m[2], "transferencia", "", m[3], m[4], m[5])
	case es(reConsignacion):
		banco(1, m[1], "Corresponsal "+m[2], "consignacion", "", "", m[3], m[4])
	case es(reTransfer):
		banco(-1, m[1], m[3], "transferencia", m[2], m[4], m[5], m[6])
	case es(reACuenta):
		banco(-1, m[1], "Cuenta terminada en "+final(m[3]), "transferencia", "", m[2], m[4], m[5])
	case es(reALlave):
		banco(-1, m[1], m[4], "transferencia", "llave terminada en "+final(m[2]), m[3], m[5], m[6])
	case es(reQR):
		banco(-1, m[1], "Pago por QR, llave terminada en "+final(m[3]), "qr", "", m[2], m[4], m[5])
	case es(rePagaste):
		banco(-1, m[1], m[2], "pago", "", m[3], m[4], m[5])
	case es(reCompraste):
		banco(-1, m[1], m[2], "compra_tarjeta", "tarjeta "+m[3], "", m[4], m[5])
	case es(reBoldTarjeta):
		l = Linea{Cuenta: "bold", Sentido: -1, Contraparte: strings.TrimSpace(m[2]), Tipo: "compra_tarjeta"}
		if l.Monto, err = Monto(m[1]); err == nil {
			l.FechaHora, err = horaAMPM(m[4], m[3])
		}
	case es(reBoldLlave):
		l = Linea{Cuenta: "bold", Sentido: -1, Tipo: "transferencia", Producto: m[2]}
		if l.Monto, err = Monto(m[1]); err == nil {
			l.FechaHora, err = horaAMPM(m[3], m[4])
		}
	case es(rePSE):
		l = Linea{Cuenta: "bold", Sentido: -1, Tipo: "pse", Producto: m[1], FechaHora: recibido.In(loc)}
		l.Monto, err = Monto(m[2])
		if m[3] != "" {
			if h, e := horaAMPM(l.FechaHora.Format("02/01/2006"), m[3]); e == nil {
				l.FechaHora = h
			}
		}
	case reSinMov.MatchString(t):
		return l, ErrFormato
	case es(reCompra), es(reAprobada):
		l = Linea{Cuenta: "bold_datafono", Sentido: 1, Tipo: "venta_datafono", FechaHora: recibido.In(loc)}
		l.Monto, err = Monto(m[1])
		if f := reFechaBold.FindStringSubmatch(t); f != nil {
			if x, e := time.ParseInLocation("2006-01-02 15:04:05", f[1]+"-"+f[2]+"-"+f[3]+" "+f[4], loc); e == nil {
				l.FechaHora = x
			}
		}
		if id := reIDBold.FindStringSubmatch(t); id != nil {
			l.Referencia = id[1]
		}
	default:
		return l, ErrFormato
	}
	if err != nil {
		return Linea{}, ErrFormato
	}
	h := sha256.Sum256([]byte(l.Cuenta + "|" + strconv.Itoa(l.Sentido) + "|" + strconv.FormatInt(l.Monto, 10) + "|" + l.FechaHora.Format(time.RFC3339) + "|" + l.Contraparte + "|" + l.Referencia))
	l.Huella = hex.EncodeToString(h[:16])
	return l, nil
}
