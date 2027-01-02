// Package fresha lee el informe «Transacciones de pago» que se descarga de
// Fresha en Excel o CSV. No registra nada: devuelve los pagos para compararlos
// con las ventas que ya están en la plataforma.
package fresha

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/extracto"
)

// Pago es una fila del informe. Monto lleva signo: un reembolso resta.
type Pago struct {
	Fecha   string `json:"fecha"` // AAAA-MM-DD
	Numero  string `json:"numero"`
	Venta   string `json:"venta"`
	Clienta string `json:"clienta"`
	Tipo    string `json:"tipo"`
	Metodo  string `json:"metodo"`
	Clase   string `json:"clase"`  // pago | reembolso | canje (canje: no es plata que entre ese día)
	Cuenta  string `json:"cuenta"` // bancolombia | bold_datafono | caja | otros
	Monto   int64  `json:"monto"`
}

type Informe struct {
	Pagos  []Pago   `json:"pagos"`
	Desde  string   `json:"desde"`
	Hasta  string   `json:"hasta"`
	Avisos []string `json:"avisos"`
}

// Leer acepta el informe en .xlsx o CSV.
func Leer(b []byte) (Informe, error) {
	t, err := tabla(b)
	if err != nil {
		return Informe{}, err
	}
	return leerTabla(t)
}

// EsInforme reconoce el archivo, para no confundirlo con un extracto del banco.
func EsInforme(b []byte) bool {
	t, err := tabla(b)
	if err != nil {
		return false
	}
	_, _, ok := encabezado(t)
	return ok
}

func tabla(b []byte) ([][]string, error) {
	if bytes.HasPrefix(b, []byte("PK")) {
		return extracto.TablaXLSX(b)
	}
	return extracto.TablaCSV(b)
}

var limpiar = strings.NewReplacer("º", "", "°", "", ".", "", "#", "n")

func norma(s string) string { return extracto.Normalizar(limpiar.Replace(s)) }

// Nombres de columna en español y en inglés, del más preciso al más general.
var nombres = map[string][]string{
	"fecha":     {"fecha de pago", "fecha del pago", "payment date"},
	"metodo":    {"metodo de pago", "forma de pago", "payment method"},
	"monto":     {"importe del pago", "importe de pago", "payment amount", "importe", "monto", "cantidad", "amount"},
	"tipo":      {"tipo de transaccion", "transaction type"},
	"reembolso": {"importe del reembolso", "importe de reembolso", "reembolsos", "reembolso", "refund amount", "refunds"},
	"cambio":    {"importe del cambio", "importe de cambio", "cambio", "change amount"},
	"numero":    {"n de pago", "numero de pago", "pago n", "payment number", "payment no"},
	"venta":     {"n de venta", "numero de venta", "venta n", "sale number", "sale no"},
	"clienta":   {"cliente", "clienta", "client"},
}

func encabezado(t [][]string) (int, map[string]int, bool) {
	for i := 0; i < len(t) && i < 25; i++ {
		col := map[string]int{}
		for campo, opciones := range nombres {
			for _, o := range opciones {
				for j, c := range t[i] {
					if _, ya := col[campo]; !ya && norma(c) == o {
						col[campo] = j
					}
				}
			}
		}
		_, f := col["fecha"]
		_, m := col["metodo"]
		_, v := col["monto"]
		if f && m && v {
			return i, col, true
		}
	}
	return 0, nil, false
}

func leerTabla(t [][]string) (Informe, error) {
	ini, col, ok := encabezado(t)
	if !ok {
		for i := 0; i < len(t) && i < 25; i++ {
			for _, c := range t[i] {
				if n := norma(c); n == "n de pagos" || n == "number of payments" {
					return Informe{}, errors.New("ese es el «Resumen de pagos», que no trae las fechas. Descarga «Transacciones de pago», también en Informes, Finanzas")
				}
			}
		}
		return Informe{}, errors.New("no encontré las columnas de fecha de pago, método de pago e importe. Descarga de Fresha el informe «Transacciones de pago» en Excel o CSV")
	}
	out := Informe{Pagos: []Pago{}, Avisos: []string{}}
	var cambio int64
	for i, fila := range t[ini+1:] {
		celda := func(campo string) string {
			if j, ok := col[campo]; ok && j < len(fila) {
				return strings.TrimSpace(fila[j])
			}
			return ""
		}
		if strings.TrimSpace(strings.Join(fila, "")) == "" || celda("metodo") == "" && esTotal(fila) {
			continue
		}
		// Una fila que no se entiende detiene todo: saltarla daría un total falso.
		mal := func(que, v string) (Informe, error) {
			return Informe{}, fmt.Errorf("fila %d: no entiendo %s %q. No se leyó nada del archivo", ini+i+2, que, v)
		}
		fecha, err := leerFecha(celda("fecha"))
		if err != nil {
			return mal("la fecha", celda("fecha"))
		}
		p := Pago{Fecha: fecha.Format("2006-01-02"), Numero: celda("numero"), Venta: celda("venta"), Clienta: celda("clienta"),
			Tipo: celda("tipo"), Metodo: celda("metodo"), Clase: "pago"}
		if p.Metodo == "" {
			return mal("el método de pago", "")
		}
		if v := celda("monto"); v != "" {
			if p.Monto, err = extracto.Pesos(v); err != nil {
				return mal("el valor", v)
			}
		}
		if v := celda("reembolso"); v != "" && p.Monto == 0 {
			if p.Monto, err = extracto.Pesos(v); err != nil {
				return mal("el reembolso", v)
			}
			p.Monto = -abs(p.Monto)
		}
		if p.Monto == 0 {
			continue
		}
		if v := celda("cambio"); v != "" {
			c, err := extracto.Pesos(v)
			if err != nil {
				return mal("el cambio", v)
			}
			cambio += abs(c)
		}
		p.Cuenta = cuentaDe(p.Metodo)
		tipo := norma(p.Tipo)
		switch {
		case contiene(tipo, "canje", "redemption", "redencion") || esCanje(norma(p.Metodo)):
			p.Clase, p.Cuenta = "canje", ""
		case p.Monto < 0 || contiene(tipo, "reembolso", "refund", "devolucion"):
			p.Clase, p.Monto = "reembolso", -abs(p.Monto)
		}
		if out.Desde == "" || p.Fecha < out.Desde {
			out.Desde = p.Fecha
		}
		if p.Fecha > out.Hasta {
			out.Hasta = p.Fecha
		}
		out.Pagos = append(out.Pagos, p)
	}
	if len(out.Pagos) == 0 {
		return out, errors.New("el informe no tiene pagos")
	}
	if cambio > 0 {
		out.Avisos = append(out.Avisos, "El informe trae vueltas en efectivo. Compara el total de efectivo con el Resumen de pagos de Fresha antes de guardar.")
	}
	return out, nil
}

func esTotal(fila []string) bool {
	for _, c := range fila {
		if n := norma(c); n != "" {
			return n == "total" || n == "totales"
		}
	}
	return false
}

func esCanje(metodo string) bool {
	return contiene(metodo, "tarjeta regalo", "tarjeta de regalo", "gift card", "canje") || strings.HasPrefix(metodo, "deposit")
}

func cuentaDe(metodo string) string {
	switch n := norma(metodo); {
	case contiene(n, "bancolombia"):
		return "bancolombia"
	case contiene(n, "bold", "datafono"):
		return "bold_datafono"
	case contiene(n, "efectivo", "cash"):
		return "caja"
	}
	return "otros"
}

func contiene(s string, partes ...string) bool {
	for _, p := range partes {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

var meses = map[string]int{"ene": 1, "jan": 1, "feb": 2, "mar": 3, "abr": 4, "apr": 4, "may": 5, "jun": 6, "jul": 7, "ago": 8, "aug": 8, "sep": 9, "set": 9, "oct": 10, "nov": 11, "dic": 12, "dec": 12}

var (
	diaMes = regexp.MustCompile(`^(?:[a-z]+\.?,? )?(\d{1,2})[ -](?:de )?([a-z]{3})[a-z]*\.?,?[ -](?:de )?(\d{4})\b`)
	mesDia = regexp.MustCompile(`^(?:[a-z]+\.?,? )?([a-z]{3})[a-z]*\.? (\d{1,2}),? (\d{4})\b`)
	corta  = regexp.MustCompile(`^(\d{4}[-/]\d{2}[-/]\d{2}|\d{1,2}[-/]\d{1,2}[-/]\d{4}|\d{5}(?:\.\d+)?$)`)
)

func leerFecha(s string) (time.Time, error) {
	n := extracto.Normalizar(s)
	armar := func(d, m, a string) (time.Time, error) {
		dd, _ := strconv.Atoi(d)
		aa, _ := strconv.Atoi(a)
		t := time.Date(aa, time.Month(meses[m]), dd, 0, 0, 0, 0, time.UTC)
		if meses[m] == 0 || t.Day() != dd {
			return t, errors.New("fecha inválida")
		}
		return t, nil
	}
	if x := diaMes.FindStringSubmatch(n); x != nil {
		return armar(x[1], x[2], x[3])
	}
	if x := mesDia.FindStringSubmatch(n); x != nil {
		return armar(x[2], x[1], x[3])
	}
	return extracto.Fecha(corta.FindString(n))
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
