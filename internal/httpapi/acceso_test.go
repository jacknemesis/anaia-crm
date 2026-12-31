package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/jacknemesis/anaia-crm/internal/store"
)

// Recorrido completo del acceso contra MySQL. Solo corre con ANAIA_TEST_DSN y
// solo contra una base cuyo nombre termine en _prueba: nunca con datos reales.
func TestAcceso(t *testing.T) {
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
	srv := New(st, fstest.MapFS{"index.html": {Data: []byte("ok")}}, t.TempDir(), false, false, "").Handler()

	pedir := func(m, p, tok string, body any) (int, string, string) {
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(m, p, strings.NewReader(string(b)))
		if tok != "" {
			r.AddCookie(&http.Cookie{Name: cookie, Value: tok})
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		nuevo := ""
		for _, c := range w.Result().Cookies() {
			nuevo = c.Value
		}
		return w.Code, w.Body.String(), nuevo
	}
	espera := func(que string, quiero, tengo int, cuerpo string) {
		t.Helper()
		if quiero != tengo {
			t.Fatalf("%s: esperaba %d, llegó %d %s", que, quiero, tengo, cuerpo)
		}
	}
	type m = map[string]any
	entrar := func(id int, pin string) (int, string, string) {
		return pedir("POST", "/api/login", "", m{"usuario_id": id, "pin": pin})
	}

	c, b, ajena := entrar(1, "")
	espera("modo sin PIN sigue igual", 200, c, b)
	_, _, jes := entrar(1, "")
	pins := []string{"", "258046", "731952", "604813"}

	c, b, _ = pedir("PUT", "/api/ajustes/pin", jes, m{"activo": true, "pin": "2580"})
	espera("no enciende si faltan PIN", 400, c, b)
	c, b, _ = pedir("PUT", "/api/ajustes/usuarios/1", jes, m{"pin": "2580"})
	espera("rechaza PIN corto", 400, c, b)
	for i := 1; i <= 3; i++ {
		c, b, _ = pedir("PUT", fmt.Sprintf("/api/ajustes/usuarios/%d", i), jes, m{"pin": pins[i], "activo": true})
		espera("poner PIN", 200, c, b)
	}
	c, b, _ = pedir("GET", "/api/me", ajena, nil)
	espera("cambiar el PIN cierra las otras sesiones", 401, c, b)
	c, b, _ = pedir("GET", "/api/me", jes, nil)
	espera("y conserva la propia", 200, c, b)

	c, b, _ = pedir("PUT", "/api/ajustes/pin", jes, m{"activo": true, "pin": "999000"})
	espera("encender exige el PIN propio", 403, c, b)
	_, _, val := entrar(3, "")
	c, b, _ = pedir("PUT", "/api/ajustes/pin", val, m{"activo": false, "pin": pins[3]})
	espera("solo socias", 403, c, b)
	c, b, _ = pedir("PUT", "/api/ajustes/pin", jes, m{"activo": true, "pin": pins[1]})
	espera("encender", 200, c, b)
	for _, tok := range []string{jes, val} {
		c, b, _ = pedir("GET", "/api/me", tok, nil)
		espera("encender cierra todas las sesiones", 401, c, b)
	}
	c, b, _ = entrar(1, "")
	espera("sin PIN ya no entra", 401, c, b)
	c, b, jes = entrar(1, pins[1])
	espera("con PIN entra", 200, c, b)

	// 40 intentos a la vez: solo 5 llegan a compararse.
	var mu sync.Mutex
	cuenta := map[int]int{}
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, _, _ := entrar(2, "000001")
			mu.Lock()
			cuenta[c]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	if cuenta[401] != 4 || cuenta[429] != 36 {
		t.Fatalf("bloqueo con intentos simultáneos: %v", cuenta)
	}
	c, b, _ = entrar(2, pins[2])
	espera("bloqueada aunque el PIN sea correcto", 429, c, b)
	c, b, _ = pedir("GET", "/api/me", jes, nil)
	espera("el bloqueo no afecta a otra persona", 200, c, b)
	if _, err := st.DB.Exec(`UPDATE acceso_usuario SET bloqueado_hasta=bloqueado_hasta - INTERVAL 16 MINUTE WHERE usuario_id=2`); err != nil {
		t.Fatal(err)
	}
	c, b, _ = entrar(2, pins[2])
	espera("pasado el bloqueo entra", 200, c, b)

	// Avisa cuántos intentos quedan y los fallos viejos no se suman.
	for i := 4; i > 0; i-- {
		c, b, _ = entrar(3, "000001")
		espera("fallo", 401, c, b)
		if !strings.Contains(b, fmt.Sprint(i)) {
			t.Fatalf("debía decir que quedan %d: %s", i, b)
		}
	}
	if _, err := st.DB.Exec(`UPDATE acceso_usuario SET ultimo_fallo=ultimo_fallo - INTERVAL 16 MINUTE WHERE usuario_id=3`); err != nil {
		t.Fatal(err)
	}
	c, b, _ = entrar(3, "000001")
	espera("los fallos viejos caducan", 401, c, b)

	// Enlace de un solo uso: quita el bloqueo, cambia el PIN y no sirve dos veces.
	for i := 0; i < 5; i++ {
		entrar(3, "000001")
	}
	c, b, _ = entrar(3, pins[3])
	espera("bloqueada", 429, c, b)
	cod, err := st.CrearEnlacePIN(ctx, "Valentina")
	if err != nil {
		t.Fatal(err)
	}
	c, b, _ = pedir("POST", "/api/enlace-pin", "", m{"codigo": "abc", "pin": "840261"})
	espera("código inventado", 403, c, b)
	c, b, _ = pedir("POST", "/api/enlace-pin", "", m{"codigo": cod, "pin": "123456"})
	espera("PIN fácil no gasta el enlace", 400, c, b)
	c, b, _ = pedir("POST", "/api/enlace-pin", "", m{"codigo": cod, "pin": "840261"})
	espera("poner PIN con enlace", 200, c, b)
	c, b, _ = entrar(3, "840261")
	espera("entra con el nuevo", 200, c, b)
	c, b, _ = pedir("POST", "/api/enlace-pin", "", m{"codigo": cod, "pin": "951372"})
	espera("el enlace no sirve dos veces", 403, c, b)
	cod, _ = st.CrearEnlacePIN(ctx, "Valentina")
	st.DB.Exec(`UPDATE acceso_enlace SET expira_en=expira_en - INTERVAL 31 MINUTE`)
	c, b, _ = pedir("POST", "/api/enlace-pin", "", m{"codigo": cod, "pin": "951372"})
	espera("enlace vencido", 403, c, b)

	c, b, _ = entrar(99, "123")
	espera("usuario inexistente", 401, c, b)
	c, b, _ = pedir("PUT", "/api/ajustes/config", jes, m{"requiere_pin": "false"})
	espera("no se apaga por otra vía", 400, c, b)
	c, b, _ = pedir("PUT", "/api/ajustes/pin", jes, m{"activo": false, "pin": "111222"})
	espera("apagar exige el PIN propio", 403, c, b)
}

func TestSoloHTTPS(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) })
	for _, c := range []struct {
		host, proto string
		solo        bool
		ruta        string
		quiero      int
	}{
		{"crm.anaiaspa.com", "", false, "/", 307},
		{"crm.anaiaspa.com", "https", false, "/", 204},
		{"vieja.lookerhost.com", "https", false, "/", 204},
		{"vieja.lookerhost.com", "https", true, "/", 307},
		{"127.0.0.1", "", true, "/healthz", 204},
	} {
		s := &Server{}
		s.SetDominio("crm.anaiaspa.com", c.solo)
		r := httptest.NewRequest("GET", c.ruta, nil)
		r.Host = c.host
		r.Header.Set("X-Forwarded-Proto", c.proto)
		w := httptest.NewRecorder()
		s.soloHTTPS(ok).ServeHTTP(w, r)
		if w.Code != c.quiero {
			t.Errorf("%+v: llegó %d", c, w.Code)
		}
	}
}
