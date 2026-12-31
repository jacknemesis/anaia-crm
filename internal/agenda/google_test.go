package agenda

import (
	"strings"
	"testing"
	"time"
)

func TestLeer(t *testing.T) {
	loc := time.FixedZone("COT", -5*3600)
	ics := strings.ReplaceAll(`BEGIN:VCALENDAR
BEGIN:VEVENT
UID:uno
DTSTART:20261230T150000Z
DTEND:20261230T160000Z
SUMMARY:Spa capilar\, dos per
 sonas
BEGIN:VALARM
SUMMARY:no soy el título
END:VALARM
END:VEVENT
BEGIN:VEVENT
UID:semanal
DTSTART:20261201T090000
DTEND:20261201T093000
RRULE:FREQ=WEEKLY
EXDATE:20261208T090000
SUMMARY:Pedido
END:VEVENT
BEGIN:VEVENT
UID:semanal
RECURRENCE-ID:20261215T090000
DTSTART:20261216T110000
DTEND:20261216T113000
SUMMARY:Pedido movido
END:VEVENT
BEGIN:VEVENT
UID:cancelado
STATUS:CANCELLED
DTSTART:20261220T090000
SUMMARY:No va
END:VEVENT
BEGIN:VEVENT
UID:dia
DTSTART;VALUE=DATE:20261225
SUMMARY:Navidad
END:VEVENT
END:VCALENDAR
`, "\n", "\r\n")
	xs, err := Leer([]byte(ics), time.Date(2026, 12, 1, 0, 0, 0, 0, loc), time.Date(2027, 1, 1, 0, 0, 0, 0, loc), loc)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, x := range xs {
		got = append(got, x.Inicio.Format("02 15:04 ")+x.Titulo)
	}
	want := "01 09:00 Pedido|16 11:00 Pedido movido|22 09:00 Pedido|25 00:00 Navidad|29 09:00 Pedido|30 10:00 Spa capilar, dos personas"
	if strings.Join(got, "|") != want {
		t.Fatalf("\n%s\n%s", strings.Join(got, "|"), want)
	}
	if !xs[3].TodoElDia || xs[3].Fin.Sub(xs[3].Inicio) != 24*time.Hour {
		t.Fatal("todo el día")
	}
	if _, err := Leer([]byte("<html>"), time.Now(), time.Now(), loc); err == nil {
		t.Fatal("aceptó una página web")
	}
}

func TestEnlace(t *testing.T) {
	if _, err := Enlace(" https://calendar.google.com/calendar/ical/spa%40gmail.com/private-0a1b/basic.ics "); err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{"", "http://calendar.google.com/calendar/ical/a/basic.ics", "https://calendar.google.com.evil.com/calendar/ical/a/basic.ics",
		"https://127.0.0.1/calendar/ical/a/basic.ics", "https://calendar.google.com/calendar/ical/../x/basic.ics", "https://calendar.google.com/calendar/u/0/r"} {
		if _, err := Enlace(x); err == nil {
			t.Errorf("aceptó %q", x)
		}
	}
}
