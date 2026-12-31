package httpapi

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/emersion/go-imap/backend/memory"
	"github.com/emersion/go-imap/server"

	"github.com/jacknemesis/anaia-crm/internal/buzon"
	"github.com/jacknemesis/anaia-crm/internal/correo"
	"github.com/jacknemesis/anaia-crm/internal/extracto"
	"github.com/jacknemesis/anaia-crm/internal/lector"
	"github.com/jacknemesis/anaia-crm/internal/store"
)

// Del correo a la conciliación, contra un Gmail de mentira y una base _prueba.
func TestBuzon(t *testing.T) {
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
	st.DB.Exec(`DELETE FROM alerta_correo; DELETE FROM alerta_buzon; DELETE FROM extracto_linea; UPDATE config SET valor='false' WHERE clave='requiere_pin'; DELETE FROM acceso_usuario; UPDATE usuario SET activo=TRUE`)
	contar := func(q string) (n int) { st.DB.QueryRow(q).Scan(&n); return }
	movs := contar(`SELECT COUNT(*) FROM movimiento`)

	// Gmail de mentira con TLS.
	cs := httptest.NewUnstartedServer(nil)
	cs.StartTLS()
	pool := x509.NewCertPool()
	pool.AddCert(cs.Certificate())
	cert := cs.TLS.Certificates[0]
	cs.Close()
	be := memory.New()
	im := server.New(be)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	go im.Serve(ln)
	defer im.Close()
	u, _ := be.Login(nil, "username", "password")
	caja, _ := u.GetMailbox("INBOX")
	hoy := time.Now()
	dia := hoy.Format("02/01/2006")
	n := 0
	llega := func(de, asunto, texto string, autentico bool, cuando time.Time) {
		n++
		dom := de[strings.LastIndex(de, "@")+1:]
		res := "pass"
		if !autentico {
			res = "fail"
		}
		c := fmt.Sprintf("Authentication-Results: mx.google.com; dkim=%s header.i=@%s; dmarc=%s header.from=%s\r\nFrom: Banco <%s>\r\nSubject: %s\r\nMessage-ID: <%d@x>\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n", res, dom, res, dom, de, asunto, n, texto)
		if err := caja.CreateMessage(nil, cuando, bytes.NewBufferString(c)); err != nil {
			t.Fatal(err)
		}
	}
	const banco, bold = "alertasynotificaciones@an.notificacionesbancolombia.com", "no-responder@bold.co"
	sale := func(valor, cuenta, quien string) string {
		return fmt.Sprintf("FULANA, transferiste $%s a la llave 0009999 desde tu cuenta *%s a %s el %s a las 00:01", valor, cuenta, quien, dia)
	}
	llega(banco, "Viejo", sale("1000.00", "1234", "ANTES"), true, hoy.AddDate(0, 0, -3)) // antes de conectar
	llega(banco, "Alertas", sale("48000.00", "1234", "ANA LOPEZ"), true, hoy)
	llega(banco, "Alertas", sale("77000.00", "5555", "OTRA CUENTA"), true, hoy)
	llega(banco, "Alertas", sale("99000.00", "1234", "FALSO"), false, hoy)
	llega(banco, "Alertas", sale("60000.00", "1234", "YA EN EXTRACTO"), true, hoy)
	llega(banco, "Novedad", "Tu plata cambió de formato: $5.000", true, hoy)
	llega(bold, "Tu extracto", "Ya puedes ver tu extracto del mes", true, hoy)
	llega("mifactura@bold.co", "Factura", "Compra por $9.000 en algo", true, hoy)
	llega("ventas@bold.co.evil.com", "Compra por $8.000 en Anaia", "x", true, hoy)

	key, _ := correo.AbrirCaja(filepath.Join(t.TempDir(), "k"))
	s := New(st, fstest.MapFS{"index.html": {Data: []byte("ok")}}, t.TempDir(), false, false, "")
	s.SetLector(lector.New(""))
	s.SetCorreo(correo.Buzon{}, key)
	s.SetGmail(buzon.Gmail{Servidor: ln.Addr().String(), TLS: &tls.Config{RootCAs: pool}})
	srv := s.Handler()
	tok := ""
	pedir := func(quiero int, m, p string, body any) map[string]any {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(m, p, bytes.NewReader(b))
		r.AddCookie(&http.Cookie{Name: cookie, Value: tok})
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		if w.Code != quiero {
			t.Fatalf("%s %s: %d %s", m, p, w.Code, w.Body)
		}
		for _, c := range w.Result().Cookies() {
			tok = c.Value
		}
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	type m = map[string]any
	pedir(200, "POST", "/api/login", m{"usuario_id": 1})

	// Ese pago ya había entrado con el extracto.
	if _, err := st.GuardarExtracto(ctx, "bancolombia", []extracto.Fila{{Fecha: hoy.Format("2006-01-02"), Descripcion: "TRANSFERENCIA", Monto: 60000, Sentido: -1}}, "extracto", 1); err != nil {
		t.Fatal(err)
	}

	con := m{"correo": "no", "clave": "pass word", "desde": hoy.Format("2006-01-02"), "term_bancolombia": "1234", "term_bold": "9999"}
	pedir(400, "PUT", "/api/buzon", con)
	// El servidor de prueba usa "username", que no es un correo: se guarda directo.
	if err := s.gmail.Probar("username", "mala"); err != buzon.ErrClave && err == nil {
		t.Fatal("aceptó una contraseña mala")
	}
	if err := s.gmail.Probar("username", "password"); err != nil {
		t.Fatal(err)
	}
	st.ConectarBuzon(ctx, store.Buzon{Correo: "username", Clave: key.Cifrar("password"), Desde: hoy, TermBancolombia: "1234", TermBold: "9999"})
	var guardada []byte
	st.DB.QueryRow(`SELECT clave FROM alerta_buzon`).Scan(&guardada)
	if bytes.Contains(guardada, []byte("password")) {
		t.Fatal("la contraseña quedó sin cifrar")
	}

	if r := pedir(200, "POST", "/api/buzon/leer", nil); r["nuevos"] != float64(6) {
		t.Fatalf("nuevos: %v", r)
	}
	if r := pedir(200, "POST", "/api/buzon/leer", nil); r["nuevos"] != float64(0) {
		t.Fatalf("no debía releer: %v", r)
	}
	if x := contar(`SELECT COUNT(*) FROM extracto_linea`); x != 2 { // ANA LOPEZ y la del extracto, una sola vez
		t.Fatalf("líneas: %d", x)
	}
	b := pedir(200, "GET", "/api/buzon", nil)
	pend := b["pendientes"].([]any)
	if len(pend) != 3 || len(b["vistos"].([]any)) != 1 {
		t.Fatalf("pendientes %d: %v", len(pend), b)
	}
	porAsunto := func(motivo string) m {
		for _, p := range pend {
			if strings.Contains(p.(m)["motivo"].(string), motivo) {
				return p.(m)
			}
		}
		t.Fatalf("falta %q", motivo)
		return nil
	}
	if falso := porAsunto("Puede ser falso"); falso["lectura"] != nil {
		t.Fatal("no se propone nada de un correo sin verificar")
	}
	porAsunto("terminada en 5555")
	nuevo := fmt.Sprintf("/api/buzon/correos/%v", porAsunto("formato nuevo")["id"])
	pedir(400, "POST", nuevo, m{"accion": "agregar", "cuenta": "bancolombia", "sentido": -1, "monto": 0, "fecha": hoy.Format("2006-01-02")})
	pedir(200, "POST", nuevo, m{"accion": "agregar", "cuenta": "bancolombia", "sentido": -1, "monto": 5000, "fecha": hoy.Format("2006-01-02"), "contraparte": "X"})
	pedir(400, "POST", nuevo, m{"accion": "agregar", "cuenta": "bancolombia", "sentido": -1, "monto": 5000, "fecha": hoy.Format("2006-01-02")})
	falso := fmt.Sprintf("/api/buzon/correos/%v", porAsunto("Puede ser falso")["id"])
	pedir(200, "POST", falso, m{"accion": "descartar"})
	pedir(200, "POST", falso, m{"accion": "reabrir"})

	c := pedir(200, "GET", "/api/conciliacion?mes="+hoy.Format("2006-01"), nil)
	bc := c["cuentas"].([]any)[0].(m)
	if bc["clave"] != "bancolombia" || bc["salidas"] != float64(113000) || bc["lineas"] != float64(3) {
		t.Fatalf("cuentas: %v", bc)
	}
	// El mismo pago en una captura, en el extracto y en otra captura con otra letra.
	fila := func(desc string, forzar bool) []extracto.Fila {
		return []extracto.Fila{{Fecha: hoy.Format("2006-01-02"), Descripcion: desc, Monto: 31000, Sentido: -1, Forzar: forzar}}
	}
	for i, x := range []struct {
		desc, origen               string
		forzar                     bool
		nuevas, rep, otra, posible int
	}{
		{"Pago a Luz", "extracto_ia", false, 1, 0, 0, 0},
		{"Pago a Luz", "extracto_ia", false, 0, 1, 0, 0},
		{"PAGO PSE LUZ", "extracto", false, 0, 0, 1, 0},
		{"PAGO PSE LUZ", "extracto", false, 0, 1, 0, 0},
		{"Pago luz", "extracto_ia", false, 0, 0, 0, 1},
		{"Pago luz", "extracto_ia", true, 1, 0, 0, 0},
	} {
		r, err := st.GuardarExtracto(ctx, "bancolombia", fila(x.desc, x.forzar), x.origen, 1)
		if err != nil || r.Nuevas != x.nuevas || r.Repetidas != x.rep || r.YaPorAlerta != x.otra || len(r.Posibles) != x.posible {
			t.Fatalf("carga %d: %+v %v", i, r, err)
		}
	}
	// Dos pagos distintos del mismo día y valor en un solo archivo son dos; y al
	// subirlo otra vez con uno nuevo antes, los que ya estaban se reconocen.
	dos := func(ds ...string) (fs []extracto.Fila) {
		for _, d := range ds {
			fs = append(fs, extracto.Fila{Fecha: hoy.Format("2006-01-02"), Descripcion: d, Monto: 32000, Sentido: -1})
		}
		return
	}
	if r, err := st.GuardarExtracto(ctx, "bancolombia", dos("PAGO A", "PAGO B"), "extracto", 1); err != nil || r.Nuevas != 2 || len(r.Posibles) != 0 {
		t.Fatalf("dos distintos: %+v %v", r, err)
	}
	if r, err := st.GuardarExtracto(ctx, "bancolombia", dos("PAGO C", "PAGO A", "PAGO B"), "extracto", 1); err != nil || r.Nuevas != 1 || r.Repetidas != 2 {
		t.Fatalf("nuevo junto a los que ya estaban: %+v %v", r, err)
	}
	st.DB.Exec(`DELETE FROM extracto_linea WHERE monto IN (31000,32000)`)
	// Un gasto registrado después del extracto se cuadra solo; se puede separar.
	cat, cta := contar(`SELECT id FROM categoria_gasto WHERE nombre='Otros'`), contar(`SELECT id FROM cuenta WHERE clave='bancolombia'`)
	st.DB.Exec(`DELETE FROM movimiento WHERE descripcion='prueba cruce'`)
	linea := contar(`SELECT id FROM extracto_linea WHERE monto=5000`)
	if _, err := st.Registrar(ctx, store.NuevoMovimiento{Tipo: "gasto", CuentaID: int64(cta), CategoriaID: int64(cat), Monto: 5000, FechaPago: hoy, Descripcion: "prueba cruce", RegistradoPor: 1}); err != nil {
		t.Fatal(err)
	}
	pedir(201, "POST", "/api/traslados", m{"origen": cta, "destino": contar(`SELECT id FROM cuenta WHERE clave='caja'`), "monto": 1234, "descripcion": "prueba cruce"})
	estado := func() (e string) {
		st.DB.QueryRow(`SELECT CONCAT(e.estado_match,' ',COALESCE(m.estado,'')) FROM extracto_linea e LEFT JOIN movimiento m ON m.descripcion='prueba cruce' AND m.monto=5000 WHERE e.id=?`, linea).Scan(&e)
		return
	}
	if e := estado(); e != "emparejada conciliado" {
		t.Fatalf("no se cuadró al registrar: %s", e)
	}
	pedir(200, "POST", fmt.Sprintf("/api/conciliacion/%d", linea), m{"accion": "soltar"})
	if e := estado(); e != "por_revisar pendiente" {
		t.Fatalf("no se separó: %s", e)
	}
	st.DB.Exec(`UPDATE movimiento SET movimiento_relacionado_id=NULL WHERE descripcion='prueba cruce'`)
	st.DB.Exec(`DELETE FROM movimiento WHERE descripcion='prueba cruce'`)
	pedir(200, "DELETE", "/api/buzon", nil)
	if contar(`SELECT COUNT(*) FROM alerta_buzon`) != 0 || contar(`SELECT COUNT(*) FROM extracto_linea`) != 3 {
		t.Fatal("desconectar olvida la contraseña y conserva lo leído")
	}
	if contar(`SELECT COUNT(*) FROM movimiento`) != movs {
		t.Fatal("el correo no debe crear movimientos")
	}
}
