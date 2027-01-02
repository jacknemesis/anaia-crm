package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/correo"
	"github.com/jacknemesis/anaia-crm/internal/lector"
	"github.com/jacknemesis/anaia-crm/internal/store"
)

// Del grupo a las cuentas, con datos inventados y contra una base _prueba.
func TestWhatsApp(t *testing.T) {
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
	st.DB.Exec(`DELETE FROM whatsapp_mensaje; DELETE FROM whatsapp_cursor; UPDATE config SET valor='false' WHERE clave='requiere_pin'; DELETE FROM acceso_usuario; UPDATE usuario SET activo=TRUE`)

	// Servicio de WhatsApp de mentira.
	ahora := time.Now().Add(-time.Hour).Unix()
	grupo := fmt.Sprintf("g%d@g.us", time.Now().UnixNano())
	var mu sync.Mutex
	cola := []map[string]any{
		{"n": 1, "accion": "nuevo", "id": "A", "grupo": grupo, "autor": "Ficticia", "ts": ahora, "tipo": "foto", "texto": "Bolsas", "mime": "image/jpeg", "con_archivo": true},
		{"n": 2, "accion": "nuevo", "id": "B", "grupo": grupo, "autor": "Ficticia", "ts": ahora + 1, "tipo": "texto", "texto": "gracias"},
		{"n": 3, "accion": "nuevo", "id": "C", "grupo": grupo, "autor": "Ficticia", "ts": ahora + 2, "tipo": "texto", "texto": "turno 81.000"},
	}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.URL.Path == "/estado":
			writeJSON(w, 200, map[string]any{"serie": "s1", "estado": "conectado"})
		case r.URL.Path == "/mensajes":
			var d int
			fmt.Sscan(r.URL.Query().Get("despues"), &d)
			out := []map[string]any{}
			for _, m := range cola {
				if m["n"].(int) > d {
					out = append(out, m)
				}
			}
			writeJSON(w, 200, map[string]any{"serie": "s1", "mensajes": out})
		case strings.HasPrefix(r.URL.Path, "/archivo/"):
			w.Write([]byte("jpg"))
		}
	}))
	defer fake.Close()

	dir := t.TempDir()
	s := New(st, fstest.MapFS{"index.html": {Data: []byte("ok")}}, dir, false, false, "")
	s.SetWhatsApp(fake.URL)
	caja, _ := correo.AbrirCaja(t.TempDir() + "/k")
	s.SetCorreo(correo.Buzon{Servidor: "127.0.0.1:1", Usuario: "no-reply@ejemplo.co"}, caja)
	s.SetLector(lector.New(""))
	srv := s.Handler()
	pedir := func(m, p, tok, ct string, body io.Reader) (int, string) {
		r := httptest.NewRequest(m, p, body)
		r.Header.Set("Content-Type", ct)
		r.AddCookie(&http.Cookie{Name: cookie, Value: tok})
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	js := func(m, p, tok string, v any) (int, string) {
		b, _ := json.Marshal(v)
		return pedir(m, p, tok, "application/json", bytes.NewReader(b))
	}
	soc, _, err := st.Login(ctx, 1, "", false)
	if err != nil {
		t.Fatal(err)
	}
	staff, _, err := st.Login(ctx, 3, "", false)
	if err != nil {
		t.Fatal(err)
	}
	contar := func() (n int) { st.DB.QueryRow(`SELECT COUNT(*) FROM movimiento`).Scan(&n); return }
	antes := contar()

	for i := 0; i < 2; i++ { // traer dos veces no duplica
		if err := s.traerWA(ctx); err != nil {
			t.Fatal(err)
		}
	}
	st.DB.Exec(`DELETE FROM whatsapp_cursor`) // ni tampoco si se pierde el cursor
	if err := s.traerWA(ctx); err != nil {
		t.Fatal(err)
	}
	ms, err := st.WAPorLeer(ctx, time.Now())
	if err != nil || len(ms) != 3 {
		t.Fatal(len(ms), err)
	}
	if cx, _ := st.WAContexto(ctx, ms[1]); len(cx) != 2 || cx[0].WaID != "A" || cx[1].WaID != "C" {
		t.Fatalf("contexto: %+v", cx)
	}
	st.WALeido(ctx, ms[0], lector.Mensaje{Clase: "gasto", Lectura: lector.Lectura{Monto: 12345}}, true)
	st.WALeido(ctx, ms[1], lector.Mensaje{Clase: "otro"}, false)
	if contar() != antes {
		t.Fatal("recibir o leer mensajes tocó las cuentas")
	}
	for _, p := range []string{"mensajes", "estado"} {
		if c, _ := js("GET", "/api/whatsapp/"+p, staff, nil); c != 403 {
			t.Fatalf("planta ve %s: %d", p, c)
		}
	}

	var cuenta, cat int64
	st.DB.QueryRow(`SELECT id FROM cuenta WHERE clave='bancolombia'`).Scan(&cuenta)
	st.DB.QueryRow(`SELECT id FROM categoria_gasto WHERE nombre='Insumos'`).Scan(&cat)
	registrar := func(tok string, wa, monto int64) (int, string) {
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		for k, v := range map[string]any{"tipo": "gasto", "cuenta_id": cuenta, "categoria_id": cat, "monto": monto, "fecha_pago": time.Now().Format("2006-01-02"), "descripcion": "ficticio", "whatsapp_id": wa} {
			w.WriteField(k, fmt.Sprint(v))
		}
		w.Close()
		return pedir("POST", "/api/movimientos", tok, w.FormDataContentType(), &b)
	}
	estado := func(id int64) (e string) {
		st.DB.QueryRow(`SELECT estado FROM whatsapp_mensaje WHERE id=?`, id).Scan(&e)
		return
	}
	if c, _ := registrar(staff, ms[0].ID, 12345); c != 403 {
		t.Fatal("planta registró un mensaje del grupo")
	}
	if c, b := registrar(soc, ms[2].ID, 81000); c != 400 || estado(ms[2].ID) != "pendiente" {
		t.Fatal("sin captura debe fallar y volver a la lista:", c, b, estado(ms[2].ID))
	}
	// Dos toques a la vez: entra uno solo.
	var wg sync.WaitGroup
	cod := make([]int, 2)
	for i := range cod {
		wg.Add(1)
		go func() { defer wg.Done(); cod[i], _ = registrar(soc, ms[0].ID, 12345) }()
	}
	wg.Wait()
	if cod[0]+cod[1] != 201+400 || contar() != antes+1 || estado(ms[0].ID) != "registrado" {
		t.Fatal(cod, contar()-antes, estado(ms[0].ID))
	}
	var comp string
	st.DB.QueryRow(`SELECT comprobante FROM movimiento ORDER BY id DESC LIMIT 1`).Scan(&comp)
	if b, _ := os.ReadFile(dir + "/" + comp); string(b) != "jpg" {
		t.Fatal("el movimiento no quedó con la foto del grupo:", comp)
	}

	// Otro mensaje por el mismo valor muestra el parecido y se enlaza sin crear nada.
	mu.Lock()
	cola = append(cola, map[string]any{"n": 4, "accion": "nuevo", "id": "D", "grupo": grupo, "autor": "F", "ts": time.Now().Unix() - 300, "tipo": "texto", "texto": "x"},
		map[string]any{"n": 5, "accion": "borrado", "id": "C", "grupo": grupo, "ts": ahora})
	mu.Unlock()
	if err := s.traerWA(ctx); err != nil {
		t.Fatal(err)
	}
	if estado(ms[2].ID) != "borrado" {
		t.Fatal("no se marcó el borrado")
	}
	ms, _ = st.WAPorLeer(ctx, time.Now())
	st.WALeido(ctx, ms[0], lector.Mensaje{Clase: "gasto", Lectura: lector.Lectura{Monto: 12345}}, true)
	p, _ := st.WAPendientes(ctx)
	if len(p) != 1 || len(p[0].Parecidos) == 0 {
		t.Fatalf("%+v", p)
	}
	ruta := fmt.Sprintf("/api/whatsapp/mensajes/%d", p[0].ID)
	mov := p[0].Parecidos[0].ID
	if c, b := js("POST", ruta, soc, map[string]any{"accion": "ya_registrado", "movimiento_id": mov}); c != 200 || contar() != antes+1 {
		t.Fatal(c, b)
	}
	if err := st.AnularMovimiento(ctx, mov, "prueba", 1); err != nil {
		t.Fatal("el enlace estorba al anular:", err)
	}
	if c, _ := js("POST", ruta, soc, map[string]any{"accion": "reabrir"}); c != 200 || estado(p[0].ID) != "pendiente" {
		t.Fatal("no se pudo devolver a la lista")
	}

	// Cierre del turno: se carga una sola vez y, si falla, el mensaje vuelve a la lista.
	st.DB.Exec(`INSERT INTO whatsapp_mensaje(grupo,wa_id,enviado_en,tipo,texto) VALUES (?,'E',NOW(),'texto','cierre')`, grupo)
	var idCierre int64
	st.DB.QueryRow(`SELECT id FROM whatsapp_mensaje WHERE grupo=? AND wa_id='E'`, grupo).Scan(&idCierre)
	f := time.Now().Format("2006-01-02")
	st.DB.Exec(`DELETE FROM arqueo_caja WHERE fecha=?`, f)
	cierre := map[string]any{"fecha": f, "ventas_bancolombia": 1000, "contado": 1, "whatsapp_id": idCierre}
	if c, _ := js("POST", "/api/dia", staff, cierre); c != 403 || estado(idCierre) != "pendiente" {
		t.Fatal("planta cargó un cierre del grupo:", c)
	}
	n0 := contar()
	if c, _ := js("POST", "/api/dia", soc, cierre); c == 201 || estado(idCierre) != "pendiente" || contar() != n0 {
		t.Fatal("sin cuadrar ni explicar no debe entrar:", c, estado(idCierre))
	}
	cierre["nota"] = "ficticio"
	if c, b := js("POST", "/api/dia", soc, cierre); c != 201 || estado(idCierre) != "registrado" || contar() != n0+1 {
		t.Fatal(c, b, estado(idCierre))
	}
	if c, _ := js("POST", "/api/dia", soc, cierre); c == 201 || contar() != n0+1 {
		t.Fatal("el mismo cierre entró dos veces")
	}

	// Correo: solo socias, y una clave que no se pudo comprobar no se guarda.
	if c, _ := js("GET", "/api/correo", staff, nil); c != 403 {
		t.Fatal("planta ve el correo")
	}
	if c, _ := js("PUT", "/api/correo", soc, map[string]string{"clave": "x"}); c != 400 {
		t.Fatal(c)
	}
	st.DB.Exec(`DELETE FROM correo_config`)
	st.GuardarClaveCorreo(ctx, caja.Cifrar("x"))
	st.GuardarAviso(ctx, true, "a@b.co")
	a, _ := st.TomarAviso(ctx, time.Now())
	b, _ := st.TomarAviso(ctx, time.Now())
	if !a || b {
		t.Fatal("el aviso debe salir una vez al día")
	}
	st.DB.Exec(`DELETE FROM correo_config`)
}
