// Package extracto lee extractos bancarios y reportes de pagos para el
// conciliador: CSV o Excel con reglas (detecta las columnas por su
// encabezado), el reporte mensual de Bold y, cuando hay llave de la API de
// Claude, capturas de pantalla o PDF. Nada de esto registra movimientos: solo
// devuelve filas que una persona revisa antes de guardarlas.
package extracto

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// Fila es un movimiento leído del extracto. Monto siempre en pesos enteros y
// positivo; Sentido +1 si entró a la cuenta y -1 si salió.
type Fila struct {
	Fecha       string `json:"fecha"` // AAAA-MM-DD
	Descripcion string `json:"descripcion"`
	Referencia  string `json:"referencia"`
	Monto       int64  `json:"monto"`
	Sentido     int    `json:"sentido"`
	Saldo       *int64 `json:"saldo,omitempty"`
	Confianza   int    `json:"confianza"` // 100 con reglas; la IA da su propio valor
	Tipo        string `json:"tipo"`      // extracto | venta_datafono | comision_bold | deposito_bold
	Forzar      bool   `json:"forzar,omitempty"` // una persona confirmó que no es la misma que ya estaba
	Cuenta      string `json:"cuenta,omitempty"` // clave forzada por el formato (Bold → bold_datafono)
}

// Lectura es lo que sale de un archivo.
type Lectura struct {
	Formato string   `json:"formato"` // csv | xlsx | bold | ia
	Filas   []Fila   `json:"filas"`
	Avisos  []string `json:"avisos"`
}

var ErrSinEncabezado = errors.New("no encontré las columnas de fecha y valor: revisa que el archivo tenga encabezados (Fecha, Descripción, Valor o Débito/Crédito)")

// Validar revisa una fila que vuelve del navegador antes de guardarla.
func (f *Fila) Validar() error {
	if _, err := time.Parse("2006-01-02", f.Fecha); err != nil {
		return fmt.Errorf("fecha inválida: %q", f.Fecha)
	}
	if f.Monto <= 0 {
		return errors.New("el valor debe ser mayor que cero")
	}
	if f.Sentido != 1 && f.Sentido != -1 {
		return errors.New("falta saber si el movimiento entró o salió")
	}
	f.Descripcion = recortar(strings.TrimSpace(f.Descripcion), 300)
	f.Referencia = recortar(strings.TrimSpace(f.Referencia), 60)
	if f.Tipo == "" {
		f.Tipo = "extracto"
	}
	if f.Confianza < 0 || f.Confianza > 100 {
		f.Confianza = 0
	}
	return nil
}

// Huellas calcula una huella por fila que no cambia si el mismo extracto (o
// uno que se solapa) se vuelve a subir. Dos movimientos idénticos el mismo
// día se distinguen por su orden de aparición.
func Huellas(cuenta string, filas []Fila) []string {
	vistos := map[string]int{}
	out := make([]string, len(filas))
	for i, f := range filas {
		base := fmt.Sprintf("%s|%s|%d|%d|%s|%s", cuenta, f.Fecha, f.Sentido, f.Monto, Normalizar(f.Descripcion), f.Referencia)
		vistos[base]++
		sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d", base, vistos[base])))
		out[i] = hex.EncodeToString(sum[:16])
	}
	return out
}

// Normalizar pasa a minúsculas, sin tildes y con espacios simples.
func Normalizar(s string) string {
	return strings.Join(strings.Fields(sinTildes.Replace(strings.ToLower(s))), " ")
}

var sinTildes = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n",
	"Á", "a", "É", "e", "Í", "i", "Ó", "o", "Ú", "u", "Ñ", "n", "\u00a0", " ")

// ---------- CSV y tablas genéricas ----------

// LeerCSV lee los movimientos de un extracto en CSV.
func LeerCSV(b []byte) (Lectura, error) {
	tabla, err := TablaCSV(b)
	if err != nil {
		return Lectura{}, err
	}
	l, err := LeerTabla(tabla)
	if l.Formato == "" {
		l.Formato = "csv"
	}
	return l, err
}

// TablaCSV detecta el separador (; , o tabulador) y devuelve las celdas.
func TablaCSV(b []byte) ([][]string, error) {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	// El separador se decide por la línea que más campos tiene entre las
	// primeras: los bancos ponen títulos sueltos antes del encabezado.
	sep, mejor := ',', 0
	for i, linea := range strings.SplitN(string(b), "\n", 15) {
		if i == 14 {
			break
		}
		for _, c := range []rune{';', '\t', ','} {
			if n := strings.Count(linea, string(c)); n > mejor {
				sep, mejor = c, n
			}
		}
	}
	r := csv.NewReader(bytes.NewReader(b))
	r.Comma = sep
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	tabla, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("no pude leer el CSV: %w", err)
	}
	return tabla, nil
}

type columnas struct{ fecha, desc, ref, valor, credito, debito, saldo int }

func detectar(enc []string) (columnas, bool) {
	c := columnas{-1, -1, -1, -1, -1, -1, -1}
	for i, h := range enc {
		n := Normalizar(h)
		switch {
		case n == "":
		case strings.HasPrefix(n, "fecha") && c.fecha < 0:
			c.fecha = i
		case strings.Contains(n, "saldo") && c.saldo < 0:
			c.saldo = i
		case (strings.Contains(n, "credito") || strings.Contains(n, "abono") || strings.Contains(n, "ingreso") || strings.Contains(n, "entrada")) && c.credito < 0:
			c.credito = i
		case (strings.Contains(n, "debito") || strings.Contains(n, "cargo") || strings.Contains(n, "egreso") || strings.Contains(n, "retiro") || strings.Contains(n, "salida")) && c.debito < 0:
			c.debito = i
		case (strings.Contains(n, "valor") || strings.Contains(n, "monto") || strings.Contains(n, "importe")) && c.valor < 0:
			c.valor = i
		case (strings.Contains(n, "referencia") || strings.Contains(n, "documento") || strings.Contains(n, "dcto") || strings.Contains(n, "comprobante")) && c.ref < 0:
			c.ref = i
		case (strings.Contains(n, "descripcion") || strings.Contains(n, "detalle") || strings.Contains(n, "concepto") || strings.Contains(n, "movimiento") || strings.Contains(n, "transaccion")) && c.desc < 0:
			c.desc = i
		}
	}
	return c, c.fecha >= 0 && (c.valor >= 0 || c.credito >= 0 || c.debito >= 0)
}

// LeerTabla busca el encabezado en las primeras filas y convierte el resto.
// Las filas sin fecha o sin valor (totales, títulos) se saltan.
func LeerTabla(tabla [][]string) (Lectura, error) {
	if EsReporteBold(tabla) {
		return LeerBold(tabla)
	}
	ini, cols := -1, columnas{}
	for i := 0; i < len(tabla) && i < 25; i++ {
		if c, ok := detectar(tabla[i]); ok {
			ini, cols = i, c
			break
		}
	}
	if ini < 0 {
		return Lectura{}, ErrSinEncabezado
	}
	celda := func(fila []string, i int) string {
		if i < 0 || i >= len(fila) {
			return ""
		}
		return strings.TrimSpace(fila[i])
	}
	out := Lectura{Filas: []Fila{}}
	saltadas := 0
	for _, fila := range tabla[ini+1:] {
		fecha, err := Fecha(celda(fila, cols.fecha))
		if err != nil {
			if strings.Join(fila, "") != "" {
				saltadas++
			}
			continue
		}
		var monto int64
		var sentido int
		if cols.credito >= 0 || cols.debito >= 0 {
			cr, _ := Pesos(celda(fila, cols.credito))
			db, _ := Pesos(celda(fila, cols.debito))
			switch {
			case cr != 0:
				monto, sentido = abs(cr), 1
			case db != 0:
				monto, sentido = abs(db), -1
			}
		}
		if monto == 0 && cols.valor >= 0 {
			v, _ := Pesos(celda(fila, cols.valor))
			monto, sentido = abs(v), 1
			if v < 0 {
				sentido = -1
			}
		}
		if monto == 0 {
			saltadas++
			continue
		}
		f := Fila{Fecha: fecha.Format("2006-01-02"), Descripcion: celda(fila, cols.desc), Referencia: celda(fila, cols.ref),
			Monto: monto, Sentido: sentido, Confianza: 100, Tipo: "extracto"}
		if cols.saldo >= 0 {
			if s, err := Pesos(celda(fila, cols.saldo)); err == nil {
				f.Saldo = &s
			}
		}
		out.Filas = append(out.Filas, f)
	}
	if saltadas > 0 {
		out.Avisos = append(out.Avisos, fmt.Sprintf("Se saltaron %d filas sin fecha o sin valor (títulos o totales).", saltadas))
	}
	if len(out.Filas) == 0 {
		return out, errors.New("el archivo no tiene movimientos con fecha y valor")
	}
	return out, nil
}

// ---------- Reporte mensual de Bold ----------

// EsReporteBold reconoce el Excel "Reporte mensual de transacciones" de Bold.
func EsReporteBold(tabla [][]string) bool {
	for i := 0; i < len(tabla) && i < 10; i++ {
		j := strings.Join(tabla[i], "|")
		n := Normalizar(j)
		if strings.Contains(n, "id transaccion") && strings.Contains(n, "deposito en saldo de ventas") {
			return true
		}
	}
	return false
}

// LeerBold convierte el reporte de Bold: cada cobro exitoso es una entrada al
// datáfono; los descuentos y el depósito a la cuenta Bold se agrupan por día.
func LeerBold(tabla [][]string) (Lectura, error) {
	ini := -1
	idx := map[string]int{}
	for i := 0; i < len(tabla) && i < 10; i++ {
		n := Normalizar(strings.Join(tabla[i], "|"))
		if strings.Contains(n, "id transaccion") {
			ini = i
			for j, h := range tabla[i] {
				idx[Normalizar(h)] = j
			}
			break
		}
	}
	col := func(nombre string) int {
		if j, ok := idx[nombre]; ok {
			return j
		}
		return -1
	}
	cID, cFecha, cOp, cTotal := col("id transaccion"), col("fecha"), col("operacion"), col("valor total")
	cDed, cDep, cFran, cTipoT := col("total deduccion"), col("deposito en saldo de ventas"), col("franquicia"), col("tipo tarjeta")
	if ini < 0 || cFecha < 0 || cTotal < 0 || cDed < 0 || cDep < 0 {
		return Lectura{}, errors.New("el reporte de Bold no trae las columnas FECHA, VALOR TOTAL, TOTAL DEDUCCIÓN y DEPOSITO EN SALDO DE VENTAS")
	}
	celda := func(f []string, i int) string {
		if i < 0 || i >= len(f) {
			return ""
		}
		return strings.TrimSpace(f[i])
	}
	type dia struct {
		ded, dep float64
		n        int
	}
	dias := map[string]*dia{}
	orden := []string{}
	out := Lectura{Formato: "bold", Filas: []Fila{}}
	otras := 0
	for _, f := range tabla[ini+1:] {
		if strings.Join(f, "") == "" {
			continue
		}
		if cOp >= 0 && Normalizar(celda(f, cOp)) != "cobro exitoso" {
			otras++
			continue
		}
		fecha, err := Fecha(celda(f, cFecha))
		if err != nil {
			otras++
			continue
		}
		total, _ := decimal(celda(f, cTotal))
		ded, _ := decimal(celda(f, cDed))
		dep, _ := decimal(celda(f, cDep))
		if total <= 0 {
			continue
		}
		d := fecha.Format("2006-01-02")
		desc := strings.TrimSpace("Cobro datáfono " + strings.TrimSpace(celda(f, cFran)+" "+strings.ToLower(celda(f, cTipoT))))
		out.Filas = append(out.Filas, Fila{Fecha: d, Descripcion: desc, Referencia: celda(f, cID), Monto: redondear(total),
			Sentido: 1, Confianza: 100, Tipo: "venta_datafono", Cuenta: "bold_datafono"})
		if dias[d] == nil {
			dias[d] = &dia{}
			orden = append(orden, d)
		}
		dias[d].ded += ded
		dias[d].dep += dep
		dias[d].n++
	}
	for _, d := range orden {
		x := dias[d]
		if v := redondear(x.ded); v > 0 {
			out.Filas = append(out.Filas, Fila{Fecha: d, Descripcion: fmt.Sprintf("Descuentos Bold del día (%d cobros)", x.n), Monto: v,
				Sentido: -1, Confianza: 100, Tipo: "comision_bold", Cuenta: "bold_datafono"})
		}
		if v := redondear(x.dep); v > 0 {
			out.Filas = append(out.Filas, Fila{Fecha: d, Descripcion: fmt.Sprintf("Depósito a la cuenta Bold (%d cobros)", x.n), Monto: v,
				Sentido: -1, Confianza: 100, Tipo: "deposito_bold", Cuenta: "bold_datafono"})
		}
	}
	if otras > 0 {
		out.Avisos = append(out.Avisos, fmt.Sprintf("%d filas no son cobros exitosos (rechazados, anulados) y no se cargan.", otras))
	}
	if len(out.Filas) == 0 {
		return out, errors.New("el reporte de Bold no tiene cobros exitosos")
	}
	return out, nil
}

// ---------- Números y fechas ----------

// Pesos lee un valor con signo en cualquier formato habitual ("-48.000,00",
// "$ 1,234.50", "(48000)", "448553.12") y lo redondea a pesos.
func Pesos(s string) (int64, error) {
	f, err := decimal(s)
	if err != nil {
		return 0, err
	}
	return redondear(f), nil
}

func decimal(s string) (float64, error) {
	s = strings.TrimSpace(s)
	neg := false
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		neg, s = true, strings.Trim(s, "()")
	}
	s = strings.NewReplacer("$", "", "COP", "", " ", "", " ", "").Replace(s)
	if strings.HasPrefix(s, "-") {
		neg, s = true, s[1:]
	} else if strings.HasSuffix(s, "-") {
		neg, s = true, s[:len(s)-1]
	}
	s = strings.TrimPrefix(s, "+")
	if s == "" {
		return 0, errors.New("vacío")
	}
	if strings.ContainsAny(s, "eE") { // notación científica de Excel
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return 0, err
		}
		if neg {
			f = -f
		}
		return f, nil
	}
	puntos, comas := strings.Count(s, "."), strings.Count(s, ",")
	dec := byte(0)
	switch {
	case puntos > 0 && comas > 0:
		dec = s[strings.LastIndexAny(s, ".,")]
	case puntos == 1 || comas == 1:
		sep := "."
		if comas == 1 {
			sep = ","
		}
		if len(s)-strings.LastIndex(s, sep)-1 != 3 {
			dec = sep[0]
		}
	}
	ent, frac := s, ""
	if dec != 0 {
		i := strings.LastIndexByte(s, dec)
		ent, frac = s[:i], s[i+1:]
	}
	ent = strings.NewReplacer(".", "", ",", "").Replace(ent)
	f, err := strconv.ParseFloat(ent+"."+frac+"0", 64)
	if err != nil {
		return 0, fmt.Errorf("valor inválido: %q", s)
	}
	if neg {
		f = -f
	}
	return f, nil
}

func redondear(f float64) int64 { return int64(math.Round(f)) }

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

var formatosFecha = []string{
	"2006-01-02", "2006/01/02", "02/01/2006", "2/1/2006", "02-01-2006", "2-1-2006", "20060102",
	"2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006/01/02 15:04:05", "02/01/2006 15:04:05", "02/01/2006 15:04",
	"2/1/2006 15:04:05", "2/1/2006 15:04", "02/01/06", "2006-01-02 15:04",
}

// Fecha entiende los formatos de los bancos colombianos (día primero) y el
// número de serie de Excel.
func Fecha(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, errors.New("vacía")
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil && n > 20000 && n < 80000 && !strings.ContainsAny(s, "/-") && len(s) != 8 {
		return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).Add(time.Duration(n * 24 * float64(time.Hour))).Truncate(24 * time.Hour), nil
	}
	if len(s) > 19 && s[10] == 'T' {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t, nil
		}
		s = s[:19]
	}
	for _, f := range formatosFecha {
		if t, err := time.Parse(f, s); err == nil && t.Year() > 2000 {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("fecha no reconocida: %q", s)
}

func recortar(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
