package httpapi

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/correo"
	"github.com/jacknemesis/anaia-crm/internal/store"
)

func TestServicioPush(t *testing.T) {
	for x, quiero := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/a": true, "https://web.push.apple.com/a": true, "https://jmt17.google.com/fcm/send/a": true, "https://docs.google.com/a": false, "https://xgoogle.com/fcm/send/a": false,
		"http://fcm.googleapis.com/a": false, "https://127.0.0.1/a": false, "https://fcm.googleapis.com.evil.com/a": false,
		"https://fcm.googleapis.com:8080/a": false, "https://x@fcm.googleapis.com/a": false, "https://evilpush.apple.com/a": false, "": false,
	} {
		if servicioPush(x) != quiero {
			t.Errorf("%q: %v", x, !quiero)
		}
	}
}

// Citas, Google de mentira, avisos por persona y entrega push cifrada.
func TestAgenda(t *testing.T) {
	dsn := os.Getenv("ANAIA_TEST_DSN")
	if dsn == "" {
		t.Skip("sin ANAIA_TEST_DSN")
	}
	if !strings.HasSuffix(strings.Split(dsn, "?")[0], "_prueba") {
		t.Fatal("la base de pruebas debe terminar en _prueba")
	}
	ctx := context.Background()
	st, err := store.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx, "2580"); err != nil {
		t.Fatal(err)
	}
	st.DB.Exec(`DELETE FROM cita; DELETE FROM agenda_evento; DELETE FROM agenda_google; DELETE FROM aviso; DELETE FROM push_equipo; DELETE FROM push_llave; UPDATE config SET valor='false' WHERE clave='requiere_pin'; DELETE FROM acceso_usuario; UPDATE usuario SET activo=TRUE`)
	key, _ := correo.AbrirCaja(filepath.Join(t.TempDir(), "k"))
	s := New(st, fstest.MapFS{"index.html": {Data: []byte("ok")}}, t.TempDir(), false, false, "")
	s.SetCorreo(correo.Buzon{}, key)
	var llegaron, codigo atomic.Int32
	codigo.Store(201)
	push := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(r.Header.Get("Authorization"), "vapid ") {
			t.Error("push sin cifrar o sin firma")
		}
		llegaron.Add(1)
		w.WriteHeader(int(codigo.Load()))
	}))
	defer push.Close()
	s.pushPermitido = func(e string) bool { return strings.HasPrefix(e, push.URL) }
	s.clientePush = push.Client()
	cal, fresha := "BEGIN:VCALENDAR\nEND:VCALENDAR\n", ""
	s.bajarCalendario = func(_ context.Context, e string) ([]byte, error) {
		if strings.Contains(e, "fresha") {
			if fresha == "" {
				return nil, errors.New("caído")
			}
			return []byte(fresha), nil
		}
		return []byte(cal), nil
	}
	srv := s.Handler()
	type m = map[string]any
	tok := map[int]string{}
	pedir := func(quien, quiero int, met, p string, body any, out any) {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(met, p, bytes.NewReader(b))
		r.AddCookie(&http.Cookie{Name: cookie, Value: tok[quien]})
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		if w.Code != quiero {
			t.Fatalf("%s %s: %d %s", met, p, w.Code, w.Body)
		}
		for _, c := range w.Result().Cookies() {
			tok[quien] = c.Value
		}
		if out != nil {
			json.Unmarshal(w.Body.Bytes(), out)
		}
	}
	for u := 1; u <= 3; u++ {
		pedir(u, 200, "POST", "/api/login", m{"usuario_id": u}, nil)
	}
	avisos := func(u int) (xs []store.Aviso) { pedir(u, 200, "GET", "/api/avisos", nil, &xs); return }

	// El equipo de la usuaria 2 recibe push.
	k, _ := ecdh.P256().GenerateKey(rand.Reader)
	sec := make([]byte, 16)
	rand.Read(sec)
	e64 := base64.RawURLEncoding.EncodeToString
	sus := m{"endpoint": push.URL + "/a", "keys": m{"p256dh": e64(k.PublicKey().Bytes()), "auth": e64(sec)}}
	pedir(2, 400, "POST", "/api/push", m{"endpoint": "https://127.0.0.1/x", "keys": m{"p256dh": "a", "auth": "b"}}, nil)
	pedir(2, 200, "POST", "/api/push", sus, nil)
	pedir(2, 200, "POST", "/api/push/prueba", nil, nil)
	if llegaron.Load() != 1 {
		t.Fatal("no llegó la prueba")
	}

	// Una cita avisa a las demás y no a quien la creó.
	pronto := s.reloj().Add(20 * time.Minute)
	pedir(1, 400, "POST", "/api/agenda/citas", m{"inicio": "mañana", "minutos": 60, "clienta": "Ana"}, nil)
	pedir(1, 400, "POST", "/api/agenda/citas", m{"inicio": "2026-12-30T10:00", "minutos": 60, "clienta": " "}, nil)
	var c struct{ ID int64 }
	pedir(1, 200, "POST", "/api/agenda/citas", m{"inicio": pronto.Format("2006-01-02T15:04"), "minutos": 60, "clienta": "Ana Ejemplo"}, &c)
	if a, b := avisos(1), avisos(2); len(a) != 0 || len(b) != 1 || strings.Contains(b[0].Titulo+b[0].Texto, "Ana") {
		t.Fatalf("avisos de cita: %v %v", a, b)
	}
	for i := 0; i < 2; i++ { // el recordatorio sale una sola vez, y también a quien la creó
		if err := s.recordar(ctx, s.reloj()); err != nil {
			t.Fatal(err)
		}
	}
	if a, b := avisos(1), avisos(2); len(a) != 1 || len(b) != 2 {
		t.Fatalf("recordatorio: %d %d", len(a), len(b))
	}
	pedir(2, 200, "POST", "/api/avisos/vistos", m{"id": avisos(2)[0].ID}, nil)
	if b := avisos(2); !b[0].Visto || b[1].Visto {
		t.Fatal("marcó mal los vistos")
	}
	pedir(1, 200, "PUT", fmt.Sprintf("/api/agenda/citas/%d", c.ID), m{"inicio": pronto.Format("2006-01-02T15:04"), "minutos": 30, "clienta": "Ana Ejemplo", "estado": "cancelada"}, nil)
	pedir(1, 400, "PUT", "/api/agenda/citas/99999999", m{"inicio": "2026-12-30T10:00", "minutos": 30, "clienta": "X"}, nil)

	// Google: la planta no lo conecta; la primera lectura no avisa y la segunda sí.
	enlace := "https://calendar.google.com/calendar/ical/a%40b.c/private-1/basic.ics"
	pedir(3, 403, "PUT", "/api/agenda/google", m{"enlace": enlace}, nil)
	pedir(1, 400, "PUT", "/api/agenda/google", m{"enlace": "https://127.0.0.1/basic.ics"}, nil)
	man := time.Now().AddDate(0, 0, 1).UTC().Format("20060102T150405Z")
	ev := func(uid string) string {
		return "BEGIN:VEVENT\nUID:" + uid + "\nDTSTART:" + man + "\nSUMMARY:Masaje\nEND:VEVENT\n"
	}
	cal = "BEGIN:VCALENDAR\n" + ev("a") + "END:VCALENDAR\n"
	pedir(1, 200, "PUT", "/api/agenda/google", m{"enlace": enlace}, nil)
	antes := len(avisos(1))
	cal = "BEGIN:VCALENDAR\n" + ev("a") + ev("b") + "END:VCALENDAR\n"
	if err := s.leerGoogle(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(avisos(1)); n != antes+1 {
		t.Fatalf("aviso de Google: %d", n-antes)
	}
	var ag struct{ Citas, Eventos []m }
	h := s.reloj()
	pedir(3, 200, "GET", "/api/agenda?desde="+h.AddDate(0, 0, -1).Format("2006-01-02")+"&hasta="+h.AddDate(0, 0, 3).Format("2006-01-02"), nil, &ag)
	if len(ag.Citas) != 1 || len(ag.Eventos) != 2 {
		t.Fatalf("agenda: %v", ag)
	}
	var guardado []byte
	st.DB.QueryRow(`SELECT enlace FROM agenda_google`).Scan(&guardado)
	if len(guardado) == 0 || bytes.Contains(guardado, []byte("private")) {
		t.Fatal("el enlace quedó sin cifrar")
	}

	// Segundo calendario: trae lo suyo, no repite la cita copiada y su caída no frena al otro.
	dos := strings.Replace(enlace, "a%40b.c", "fresha%40b.c", 1)
	fresha = "BEGIN:VCALENDAR\nX-WR-CALNAME:Fresha\\, spa\n" + ev("copia") + strings.Replace(ev("f"), "Masaje", "Capilar", 1) + "END:VCALENDAR\n"
	pedir(1, 200, "PUT", "/api/agenda/google", m{"enlace": dos}, nil)
	pedir(1, 200, "PUT", "/api/agenda/google", m{"enlace": strings.Replace(dos, "private-1", "private-2", 1)}, nil)
	var ag2 struct {
		Eventos []m
		Google  struct {
			Error       string
			Calendarios []struct {
				ID            int
				Nombre, Error string
			}
		}
	}
	ver := "/api/agenda?desde=" + h.AddDate(0, 0, -1).Format("2006-01-02") + "&hasta=" + h.AddDate(0, 0, 3).Format("2006-01-02")
	pedir(3, 200, "GET", ver, nil, &ag2)
	cs := ag2.Google.Calendarios
	if len(cs) != 2 || cs[1].Nombre != "Fresha, spa" || len(ag2.Eventos) != 3 {
		t.Fatalf("dos calendarios: %+v", ag2)
	}
	fresha, cal = "", "BEGIN:VCALENDAR\n"+ev("a")+ev("b")+ev("c")+"END:VCALENDAR\n"
	if s.leerGoogle(ctx) == nil {
		t.Fatal("no dijo que uno falló")
	}
	pedir(3, 200, "GET", ver, nil, &ag2)
	if cs = ag2.Google.Calendarios; len(ag2.Eventos) != 4 || cs[0].Error != "" || cs[1].Error == "" {
		t.Fatalf("uno caído: %+v", ag2)
	}
	pedir(3, 403, "DELETE", fmt.Sprintf("/api/agenda/google/%d", cs[1].ID), nil, nil)
	pedir(1, 200, "DELETE", fmt.Sprintf("/api/agenda/google/%d", cs[1].ID), nil, nil)
	pedir(3, 200, "GET", ver, nil, &ag2)
	if len(ag2.Google.Calendarios) != 1 || len(ag2.Eventos) != 3 {
		t.Fatalf("al quitar uno: %+v", ag2)
	}

	// Un equipo que ya no existe se borra solo.
	time.Sleep(200 * time.Millisecond)
	codigo.Store(410)
	pedir(2, 502, "POST", "/api/push/prueba", nil, nil)
	if xs, _ := st.EquiposPara(ctx, false, 0, 2); len(xs) != 0 {
		t.Fatal("quedó el equipo muerto")
	}
}
