// Package agenda lee un calendario de Google por su dirección secreta en
// formato iCal. Es de solo lectura: con ese enlace no se puede escribir.
package agenda

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/teambition/rrule-go"
)

type Evento struct {
	Clave     string
	Inicio    time.Time
	Fin       time.Time
	TodoElDia bool
	Titulo    string
}

var enlaceGoogle = regexp.MustCompile(`^https://calendar\.google\.com/calendar/ical/[A-Za-z0-9%@._+/-]+/basic\.ics$`)

// Enlace revisa que sea la dirección iCal de Google y no otra página.
func Enlace(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) > 800 || strings.Contains(s, "..") || !enlaceGoogle.MatchString(s) {
		if s == "" {
			return "", errors.New("pega primero el enlace del calendario")
		}
		if strings.HasPrefix(s, "https://calendar.google.com/") || strings.HasPrefix(s, "https://calendar.app.google/") {
			return "", errors.New("ese es otro enlace de Google Calendar. El que sirve se llama «Dirección secreta en formato iCal» y termina en basic.ics")
		}
		return "", errors.New("pega la «dirección secreta en formato iCal»: empieza por https://calendar.google.com/calendar/ical/ y termina en basic.ics")
	}
	return s, nil
}

// Calendario dice de qué calendario es un enlace; la clave secreta puede cambiar.
func Calendario(enlace string) string {
	id, _, _ := strings.Cut(strings.TrimPrefix(enlace, "https://calendar.google.com/calendar/ical/"), "/")
	return strings.ToLower(strings.ReplaceAll(id, "%40", "@"))
}

var nombreCalendario = regexp.MustCompile(`(?m)^X-WR-CALNAME[^:\n]*:(.*)$`)

// Nombre es como se llama el calendario en Google.
func Nombre(b []byte) string {
	texto := strings.NewReplacer("\n ", "", "\n\t", "").Replace(strings.ReplaceAll(string(b[:min(len(b), 20000)]), "\r\n", "\n"))
	m := nombreCalendario.FindStringSubmatch(texto)
	if m == nil {
		return "Google Calendar"
	}
	r := []rune(strings.TrimSpace(strings.ToValidUTF8(destapar(m[1]), "")))
	if len(r) == 0 {
		return "Google Calendar"
	}
	return string(r[:min(len(r), 120)])
}

var cliente = &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Bajar trae el calendario. Los errores nunca llevan el enlace, que es secreto.
func Bajar(ctx context.Context, enlace string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", enlace, nil)
	if err != nil {
		return nil, errors.New("el enlace del calendario no sirve")
	}
	res, err := cliente.Do(req)
	if err != nil {
		return nil, errors.New("no hubo respuesta de Google Calendar")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New("Google no reconoce el enlace del calendario: cópialo otra vez")
	}
	const tope = 15 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, tope+1))
	if err != nil {
		return nil, errors.New("se cortó la lectura de Google Calendar")
	}
	if len(b) > tope {
		return nil, errors.New("el calendario es demasiado grande")
	}
	return b, nil
}

type vevento struct {
	uid, titulo, estado, regla string
	inicio, fin                time.Time
	dia                        bool
	fuera                      []time.Time
	reemplaza                  time.Time
	dura                       time.Duration
}

const maxEventos = 5000

// Leer devuelve lo que ocurre entre desde y hasta, con lo repetido ya abierto.
func Leer(b []byte, desde, hasta time.Time, loc *time.Location) ([]Evento, error) {
	texto := strings.ReplaceAll(string(b), "\r\n", "\n")
	if !strings.HasPrefix(strings.TrimSpace(texto), "BEGIN:VCALENDAR") {
		return nil, errors.New("Google no devolvió un calendario")
	}
	texto = strings.NewReplacer("\n ", "", "\n\t", "").Replace(texto) // líneas partidas
	var todos []vevento
	var v *vevento
	otro := 0 // dentro de VALARM y similares
	for _, l := range strings.Split(texto, "\n") {
		k, val, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		if strings.Contains(k, `"`) { // un parámetro entre comillas puede llevar ":"
			if i := finClave(l); i > 0 {
				k, val = l[:i], l[i+1:]
			}
		}
		nombre, params, _ := strings.Cut(k, ";")
		switch nombre = strings.ToUpper(nombre); {
		case nombre == "BEGIN" && val == "VEVENT":
			v, otro = &vevento{}, 0
			continue
		case v == nil:
			continue
		case nombre == "BEGIN":
			otro++
			continue
		case nombre == "END" && val == "VEVENT":
			if !v.inicio.IsZero() && v.uid != "" {
				todos = append(todos, *v)
			}
			v = nil
			continue
		case nombre == "END":
			otro--
			continue
		case otro > 0:
			continue
		}
		switch nombre {
		case "UID":
			v.uid = val
		case "SUMMARY":
			v.titulo = destapar(val)
		case "STATUS":
			v.estado = strings.ToUpper(val)
		case "RRULE":
			v.regla = val
		case "DTSTART":
			v.inicio, v.dia, _ = hora(params, val, loc)
		case "DTEND":
			v.fin, _, _ = hora(params, val, loc)
		case "DURATION":
			v.dura = duracion(val)
		case "RECURRENCE-ID":
			v.reemplaza, _, _ = hora(params, val, loc)
		case "EXDATE":
			for _, x := range strings.Split(val, ",") {
				if t, _, err := hora(params, x, loc); err == nil {
					v.fuera = append(v.fuera, t)
				}
			}
		}
	}

	// Una repetición movida o cancelada reemplaza a la original.
	cambiadas := map[string]map[int64]bool{}
	for _, x := range todos {
		if !x.reemplaza.IsZero() {
			if cambiadas[x.uid] == nil {
				cambiadas[x.uid] = map[int64]bool{}
			}
			cambiadas[x.uid][x.reemplaza.Unix()] = true
		}
	}
	out := []Evento{}
	for _, x := range todos {
		if x.estado == "CANCELLED" {
			continue
		}
		largo := x.dura
		if !x.fin.IsZero() {
			largo = x.fin.Sub(x.inicio)
		} else if x.dia && largo == 0 {
			largo = 24 * time.Hour
		}
		if largo < 0 {
			largo = 0
		}
		h := sha256.Sum256([]byte(x.uid))
		poner := func(t time.Time) {
			if t.Before(hasta) && (t.Add(largo).After(desde) || !t.Before(desde)) {
				out = append(out, Evento{Clave: hex.EncodeToString(h[:]), Inicio: t.In(loc), Fin: t.Add(largo).In(loc), TodoElDia: x.dia, Titulo: x.titulo})
			}
		}
		if x.regla == "" || !x.reemplaza.IsZero() {
			poner(x.inicio)
		} else {
			fuera := map[int64]bool{}
			for _, t := range x.fuera {
				fuera[t.Unix()] = true
			}
			for _, t := range repetir(x, desde.Add(-largo), hasta, loc) {
				if !fuera[t.Unix()] && !cambiadas[x.uid][t.Unix()] {
					poner(t)
				}
			}
		}
		if len(out) > maxEventos {
			return nil, errors.New("el calendario tiene demasiados eventos")
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Inicio.Before(out[j].Inicio) })
	return out, nil
}

func repetir(x vevento, desde, hasta time.Time, loc *time.Location) []time.Time {
	op, err := rrule.StrToROptionInLocation(x.regla, loc)
	if err != nil || op.Freq > rrule.DAILY { // cada hora o cada segundo no es una agenda
		return []time.Time{x.inicio}
	}
	op.Dtstart = x.inicio
	r, err := rrule.NewRRule(*op)
	if err != nil {
		return []time.Time{x.inicio}
	}
	return r.Between(desde, hasta, true)
}

func finClave(l string) int {
	dentro := false
	for i, c := range l {
		if c == '"' {
			dentro = !dentro
		} else if c == ':' && !dentro {
			return i
		}
	}
	return -1
}

func destapar(s string) string {
	s = strings.NewReplacer(`\\`, `\`, `\n`, " ", `\N`, " ", `\,`, ",", `\;`, ";").Replace(s)
	if r := []rune(s); len(r) > 300 {
		s = string(r[:300])
	}
	return s
}

func hora(params, val string, loc *time.Location) (time.Time, bool, error) {
	if len(val) == 8 {
		t, err := time.ParseInLocation("20060102", val, loc)
		return t, true, err
	}
	if strings.HasSuffix(val, "Z") {
		t, err := time.Parse("20060102T150405Z", val)
		return t.In(loc), false, err
	}
	zona := loc
	for _, p := range strings.Split(params, ";") {
		if k, v, _ := strings.Cut(p, "="); strings.EqualFold(k, "TZID") {
			if z, err := time.LoadLocation(strings.Trim(v, `"`)); err == nil {
				zona = z
			}
		}
	}
	t, err := time.ParseInLocation("20060102T150405", val, zona)
	return t, false, err
}

var partesDuracion = regexp.MustCompile(`^P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

func duracion(s string) time.Duration {
	m := partesDuracion.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	var d time.Duration
	for i, u := range []time.Duration{7 * 24 * time.Hour, 24 * time.Hour, time.Hour, time.Minute, time.Second} {
		n := 0
		for _, c := range m[i+1] {
			if n < 100000 {
				n = n*10 + int(c-'0')
			}
		}
		d += time.Duration(n) * u
	}
	return d
}
