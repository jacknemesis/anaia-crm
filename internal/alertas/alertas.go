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
var dominiosConfiables = []string{"ayn.notificacionesbancolombia.com", "bold.co"}

var ErrRemitente = errors.New("el correo no viene de un remitente verificado de Bancolombia o Bold")
var ErrFormato = errors.New("no se reconoce el formato de la alerta")

// Linea es un movimiento visto en el banco.
type Linea struct {
	Cuenta      string    `json:"cuenta"` // clave: bancolombia | bold | bold_datafono
	Sentido     int       `json:"sentido"` // +1 entra, -1 sale
	Monto       int64     `json:"monto"`
	FechaHora   time.Time `json:"fecha_hora"`
	Contraparte string    `json:"contraparte"`
	Tipo        string    `json:"tipo"` // pago_recibido | transferencia | pse | venta_datafono
	Referencia  string    `json:"referencia"`
	Huella      string    `json:"huella"` // evita cargar dos veces la misma alerta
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

	reRecibido = regexp.MustCompile(`(?i)recibiste un pago de (.+?) por \$\s?([\d.,]+) en tu cuenta \*(\d{4}).*? el (\d{2}/\d{2}/\d{4}) a las (\d{1,2}:\d{2})`)
	reTransfer = regexp.MustCompile(`(?i)Transferiste \$\s?([\d.,]+) por (.+?) a (.+?) desde producto \*(\d{4})\.?\s*(\d{2}/\d{2}/\d{4}) (\d{1,2}:\d{2}(?::\d{2})?)`)
	rePSE      = regexp.MustCompile(`(?i)pago via PSE desde tu cuenta Bold terminada en (\d{4}) por un valor de \$\s?([\d.,]+)\.?\s*(\d{1,2}:\d{2}\s?[AP]M)?`)
	reCompra   = regexp.MustCompile(`(?i)Compra por \$\s?([\d.,]+) en`)
	reFechaBold = regexp.MustCompile(`(\d{4})/(\d{2})/(\d{2}) (\d{2}:\d{2}:\d{2})`)
	reIDBold   = regexp.MustCompile(`(?i)ID de transacci[oó]n Bold\s*([A-Z0-9]+)`)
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
	return time.ParseInLocation("02/01/2006 15:04:05", f+" "+h, loc)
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
	switch {
	case reRecibido.MatchString(t):
		m := reRecibido.FindStringSubmatch(t)
		monto, err := Monto(m[2])
		if err != nil {
			return l, err
		}
		fh, err := fechaDMY(m[4], m[5])
		if err != nil {
			return l, ErrFormato
		}
		l = Linea{Cuenta: "bancolombia", Sentido: 1, Monto: monto, FechaHora: fh, Contraparte: strings.TrimSpace(m[1]), Tipo: "pago_recibido"}
	case reTransfer.MatchString(t):
		m := reTransfer.FindStringSubmatch(t)
		monto, err := Monto(m[1])
		if err != nil {
			return l, err
		}
		fh, err := fechaDMY(m[5], m[6])
		if err != nil {
			return l, ErrFormato
		}
		l = Linea{Cuenta: "bancolombia", Sentido: -1, Monto: monto, FechaHora: fh, Contraparte: strings.TrimSpace(m[3]), Tipo: "transferencia", Referencia: strings.TrimSpace(m[2])}
	case rePSE.MatchString(t):
		m := rePSE.FindStringSubmatch(t)
		monto, err := Monto(m[2])
		if err != nil {
			return l, err
		}
		fh := recibido.In(loc)
		if m[3] != "" {
			hh := strings.ToUpper(strings.ReplaceAll(m[3], " ", ""))
			if h, err := time.ParseInLocation("2006-01-02 3:04PM", fh.Format("2006-01-02")+" "+hh, loc); err == nil {
				fh = h
			}
		}
		l = Linea{Cuenta: "bold", Sentido: -1, Monto: monto, FechaHora: fh, Tipo: "pse"}
	case reCompra.MatchString(t):
		m := reCompra.FindStringSubmatch(t)
		monto, err := Monto(m[1])
		if err != nil {
			return l, err
		}
		fh := recibido.In(loc)
		if f := reFechaBold.FindStringSubmatch(t); f != nil {
			if x, err := time.ParseInLocation("2006-01-02 15:04:05", f[1]+"-"+f[2]+"-"+f[3]+" "+f[4], loc); err == nil {
				fh = x
			}
		}
		l = Linea{Cuenta: "bold_datafono", Sentido: 1, Monto: monto, FechaHora: fh, Tipo: "venta_datafono"}
		if id := reIDBold.FindStringSubmatch(t); id != nil {
			l.Referencia = id[1]
		}
	default:
		return l, ErrFormato
	}
	h := sha256.Sum256([]byte(l.Cuenta + "|" + strconv.Itoa(l.Sentido) + "|" + strconv.FormatInt(l.Monto, 10) + "|" + l.FechaHora.Format(time.RFC3339) + "|" + l.Contraparte + "|" + l.Referencia))
	l.Huella = hex.EncodeToString(h[:16])
	return l, nil
}
