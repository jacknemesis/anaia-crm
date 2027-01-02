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

	"github.com/jacknemesis/anaia-crm/internal/lector"
	"github.com/jacknemesis/anaia-crm/internal/store"
)

// Del informe a la venta aprobada, con datos inventados y contra una base _prueba.
func TestFresha(t *testing.T) {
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
	for _, q := range []string{`DELETE FROM fresha_pago`, `DELETE FROM fresha_informe`, `DELETE FROM arqueo_caja`, `DELETE FROM saldo_real`, `DELETE FROM movimiento WHERE tipo IN ('venta','abono')`,
		`UPDATE config SET valor='false' WHERE clave='requiere_pin'`, `DELETE FROM acceso_usuario`, `UPDATE usuario SET activo=TRUE`} {
		if _, err := st.DB.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	s := New(st, fstest.MapFS{"index.html": {Data: []byte("ok")}}, t.TempDir(), false, false, "")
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
	subir := func(p, tok, csv string) (int, string) {
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		f, _ := w.CreateFormFile("archivo", "pagos.csv")
		io.WriteString(f, csv)
		w.Close()
		return pedir("POST", p, tok, w.FormDataContentType(), &b)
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

	// Dos días de un mes abierto, ya terminados.
	hoy := s.hoy()
	st.DB.Exec(`UPDATE config SET valor=? WHERE clave='fecha_corte'`, hoy.AddDate(0, -3, 0).Format("2006-01-02"))
	d1 := time.Date(hoy.Year(), hoy.Month()-1, 10, 0, 0, 0, 0, time.UTC)
	d2 := d1.AddDate(0, 0, 1)
	f1, f2 := d1.Format("2006-01-02"), d2.Format("2006-01-02")
	csv := fmt.Sprintf("Fecha de pago,Cliente,Tipo de transacción,Método de pago,Importe\n%s,Ficticia,Venta,Bancolombia,100000\n%s,Ficticia,Venta,Bancolombia,50000\n%s,Ficticia,Venta,Otros,70000\n%s,Ficticia,Canje de tarjeta regalo,Tarjeta regalo,90000\n", f1, f1, f2, f2)
	if c, _ := subir("/api/fresha", staff, csv); c != 403 {
		t.Fatal("planta subió el informe:", c)
	}
	if c, b := subir("/api/extractos/leer", soc, csv); c != 422 || !strings.Contains(b, "Fresha") {
		t.Fatal("lo tomó por extracto del banco:", c, b)
	}
	for i := 0; i < 2; i++ { // subirlo dos veces no duplica
		if c, b := subir("/api/fresha", soc, csv); c != 201 {
			t.Fatal(c, b)
		}
	}
	if contar() != antes {
		t.Fatal("subir el informe tocó las cuentas")
	}
	ver := func() store.MesFresha {
		c, b := js("GET", "/api/fresha?mes="+f1[:7], soc, nil)
		var m store.MesFresha
		if err := json.Unmarshal([]byte(b), &m); c != 200 || err != nil {
			t.Fatal(c, b)
		}
		return m
	}
	m := ver()
	if m.Pagos != 4 || m.Canjes != 90000 || len(m.Dias) != 2 || m.Dias[1].Diferencia != 150000 || m.Dias[1].Estado != "falta" || m.Dias[0].Cuenta != "otros" {
		t.Fatalf("%+v", m)
	}
	aprobar := func(tok, f, cta, destino string, monto int64) int {
		c, _ := js("POST", "/api/fresha/aprobar", tok, map[string]any{"fecha": f, "cuenta": cta, "destino": destino, "monto": monto})
		return c
	}
	if aprobar(staff, f1, "bancolombia", "", 150000) != 403 || aprobar(soc, f1, "bancolombia", "", 149999) != 400 || aprobar(soc, f2, "otros", "", 70000) != 400 || contar() != antes {
		t.Fatal("aprobó algo que no debía")
	}
	var wg sync.WaitGroup // dos toques a la vez: entra uno solo
	cod := make([]int, 2)
	for i := range cod {
		wg.Add(1)
		go func() { defer wg.Done(); cod[i] = aprobar(soc, f1, "bancolombia", "", 150000) }()
	}
	wg.Wait()
	if cod[0]+cod[1] != 201+400 || contar() != antes+1 {
		t.Fatal(cod, contar()-antes)
	}
	if aprobar(soc, f2, "otros", "bancolombia", 70000) != 201 {
		t.Fatal("no aprobó Otros")
	}
	for _, d := range ver().Dias {
		if d.Estado != "cuadra" {
			t.Fatalf("no quedó cuadrado: %+v", d)
		}
	}
	// El cierre del turno del mismo día no vuelve a sumar las ventas.
	if _, err := st.GuardarDia(ctx, store.EntradaDia{Fecha: d1, VentasBancolombia: 150000}, 1); err != store.ErrDiaFresha {
		t.Fatal("el cierre del turno duplicó:", err)
	}
	// Al anular la venta, vuelve a faltar.
	var mov int64
	st.DB.QueryRow(`SELECT movimiento_id FROM fresha_venta WHERE fecha=?`, f1).Scan(&mov)
	if err := st.AnularMovimiento(ctx, mov, "prueba", 1); err != nil {
		t.Fatal(err)
	}
	if d := ver().Dias[1]; d.Estado != "falta" {
		t.Fatalf("%+v", d)
	}
}
