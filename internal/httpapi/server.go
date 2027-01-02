// Package httpapi expone el módulo contable por HTTP y sirve la interfaz web.
package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/agenda"
	"github.com/jacknemesis/anaia-crm/internal/buzon"
	"github.com/jacknemesis/anaia-crm/internal/contable"
	"github.com/jacknemesis/anaia-crm/internal/correo"
	"github.com/jacknemesis/anaia-crm/internal/lector"
	"github.com/jacknemesis/anaia-crm/internal/store"
)

type Server struct {
	st           *store.Store
	web          fs.FS
	uploads      string
	cookieSecure bool
	pinForzado   bool // ANAIA_REQUIERE_PIN=true lo fuerza; si no, manda Ajustes
	alertasToken string
	loc          *time.Location
	lector       *lector.Lector
	dominio      string // dominio propio (crm.anaiaspa.com); vacío = sin dominio
	soloDominio  bool   // manda las demás direcciones al dominio propio
	whatsapp     string // dirección interna del servicio de WhatsApp; vacío = sin servicio
	buzon        correo.Buzon
	caja         *correo.Caja
	gmail        buzon.Gmail
	leyendo      sync.Mutex // una sola lectura del correo del banco a la vez

	leyendoAgenda   sync.Mutex
	bajarCalendario func(context.Context, string) ([]byte, error)
	pushPermitido   func(string) bool
	clientePush     *http.Client
}

// SetDominio fija el dominio propio y si las demás direcciones van hacia él.
func (s *Server) SetDominio(d string, solo bool) { s.dominio, s.soloDominio = strings.ToLower(d), solo }

func (s *Server) SetLector(l *lector.Lector) { s.lector = l }

func New(st *store.Store, web fs.FS, uploads string, cookieSecure, pinForzado bool, alertasToken string) *Server {
	loc, err := time.LoadLocation("America/Bogota")
	if err != nil {
		loc = time.FixedZone("COT", -5*3600)
	}
	return &Server{st: st, web: web, uploads: uploads, cookieSecure: cookieSecure, pinForzado: pinForzado, alertasToken: alertasToken, loc: loc,
		bajarCalendario: agenda.Bajar, pushPermitido: servicioPush, clientePush: clientePush}
}

type ctxKey struct{}

func usuario(r *http.Request) store.Usuario { return r.Context().Value(ctxKey{}).(store.Usuario) }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.st.DB.PingContext(r.Context()); err != nil {
			http.Error(w, "db", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /api/usuarios/login", s.usuariosLogin)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("POST /api/enlace-pin", s.enlacePIN)

	todos := []string{"socia", "staff", "turno"}
	socias := []string{"socia"}
	h := func(pat string, roles []string, f http.HandlerFunc) { mux.Handle(pat, s.auth(roles, f)) }

	h("GET /api/me", todos, s.me)
	h("GET /api/catalogo", todos, s.catalogo)
	// Espacio Día (turno y planta): cierre del día y gastos de caja.
	h("GET /api/dia", todos, s.prepararDia)
	h("POST /api/dia", todos, s.guardarDia)
	h("POST /api/movimientos", todos, s.crearMovimiento)
	h("POST /api/comprobantes/leer", todos, s.leerComprobante)
	// Agenda y avisos: todo el equipo.
	h("GET /api/agenda", todos, s.verAgenda)
	h("POST /api/agenda/citas", todos, s.guardarCita)
	h("PUT /api/agenda/citas/{id}", todos, s.guardarCita)
	h("PUT /api/agenda/google", socias, s.conectarGoogle)
	h("DELETE /api/agenda/google", socias, s.desconectarGoogle)
	h("GET /api/avisos", todos, s.verAvisos)
	h("POST /api/avisos/vistos", todos, s.marcarAvisos)
	h("GET /api/push", todos, s.verPush)
	h("POST /api/push", todos, s.activarPush)
	h("DELETE /api/push", todos, s.quitarPush)
	h("POST /api/push/prueba", todos, s.probarPush)
	// Espacio Contabilidad (socias).
	h("GET /api/resumen", socias, s.resumen)
	h("GET /api/movimientos", socias, s.movimientos)
	h("POST /api/traslados", socias, s.traslado)
	h("POST /api/movimientos/{id}/anular", socias, s.anularMovimiento)
	h("GET /api/conciliacion", socias, s.conciliacion)
	h("POST /api/alertas", socias, s.cargarAlerta)
	h("POST /api/conciliacion/{id}", socias, s.resolverLinea)
	h("POST /api/extractos/leer", socias, s.leerExtracto)
	h("POST /api/extractos", socias, s.guardarExtracto)
	h("PUT /api/ajustes/pin", socias, s.activarPIN)
	// Entrada de alertas por correo (buzón de la plataforma), con token.
	mux.HandleFunc("POST /api/alertas/correo", s.alertaCorreo)
	h("GET /api/comprobantes/{nombre}", todos, s.comprobante)
	h("POST /api/saldos-reales", socias, s.saldoReal)
	h("GET /api/cierres/{mes}", socias, s.verCierre)
	h("POST /api/cierres/{mes}", socias, s.cerrar)
	h("GET /api/ajustes", socias, s.ajustes)
	h("PUT /api/ajustes/config", socias, s.guardarConfig)
	h("PUT /api/ajustes/socios/{id}", socias, s.guardarSocio)
	h("POST /api/ajustes/categorias", socias, s.guardarCategoria)
	h("PUT /api/ajustes/fijos/{id}", socias, s.guardarFijo)
	h("PUT /api/ajustes/saldos-iniciales", socias, s.saldosIniciales)
	h("POST /api/ajustes/usuarios", socias, s.crearUsuario)
	h("PUT /api/ajustes/usuarios/{id}", socias, s.actualizarUsuario)

	// Informe de pagos de Fresha: se compara y una socia aprueba lo que falte.
	h("GET /api/fresha", socias, s.verFresha)
	h("GET /api/fresha/pagos", socias, s.pagosFresha)
	h("POST /api/fresha/leer", socias, s.leerFresha)
	h("POST /api/fresha", socias, s.guardarFresha)
	h("POST /api/fresha/aprobar", socias, s.aprobarFresha)

	// Grupo de WhatsApp (solo lectura) y correo no-reply.
	h("GET /api/whatsapp/mensajes", socias, s.mensajesWA)
	h("POST /api/whatsapp/mensajes/{id}", socias, s.resolverWA)
	h("GET /api/whatsapp/estado", socias, s.puenteWA("GET", "/estado"))
	h("POST /api/whatsapp/conectar", socias, s.puenteWA("POST", "/conectar"))
	h("POST /api/whatsapp/desvincular", socias, s.puenteWA("POST", "/desvincular"))
	h("POST /api/whatsapp/grupos/actualizar", socias, s.puenteWA("POST", "/grupos/actualizar"))
	h("PUT /api/whatsapp/grupos", socias, s.puenteWA("PUT", "/grupos"))
	// Alertas del banco que llegan al correo del spa (solo lectura).
	h("GET /api/buzon", socias, s.verBuzon)
	h("PUT /api/buzon", socias, s.conectarBuzon)
	h("DELETE /api/buzon", socias, s.desconectarBuzon)
	h("POST /api/buzon/leer", socias, s.leerBuzonAhora)
	h("POST /api/buzon/correos/{id}", socias, s.resolverCorreoAlerta)
	h("GET /api/correo", socias, s.verCorreo)
	h("PUT /api/correo", socias, s.conectarCorreo)
	h("DELETE /api/correo", socias, s.desconectarCorreo)
	h("PUT /api/correo/aviso", socias, s.guardarAviso)
	h("POST /api/correo/prueba", socias, s.probarCorreo)

	mux.Handle("/", s.static())
	return logRequests(s.soloHTTPS(securityHeaders(mux)))
}

// ---------- utilidades ----------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func failErr(w http.ResponseWriter, err error) {
	var bloqueado store.ErrBloqueado
	switch {
	case errors.As(err, &bloqueado):
		w.Header().Set("Retry-After", strconv.Itoa(int(bloqueado.Falta.Seconds())+1))
		fail(w, http.StatusTooManyRequests, err.Error())
	case errors.Is(err, store.ErrPINIncorrecto), errors.Is(err, store.ErrPINViejo), errors.Is(err, store.ErrEnlace):
		fail(w, http.StatusForbidden, err.Error())
	case errors.Is(err, store.ErrNoAutorizado):
		fail(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, store.ErrMesCerrado):
		fail(w, http.StatusConflict, err.Error())
	default:
		slog.Error("api", "err", err)
		fail(w, http.StatusBadRequest, err.Error())
	}
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("datos inválidos: %w", err)
	}
	return nil
}

func (s *Server) hoy() time.Time {
	// ANAIA_HOY (AAAA-MM-DD) fija la fecha solo para pruebas locales.
	if t, err := time.Parse("2006-01-02", os.Getenv("ANAIA_HOY")); err == nil {
		return t
	}
	n := time.Now().In(s.loc)
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
}

func (s *Server) fecha(v string) (time.Time, error) {
	if v == "" {
		return s.hoy(), nil
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		return t, fmt.Errorf("fecha inválida %q", v)
	}
	return t, nil
}

func (s *Server) mes(r *http.Request, v string) (contable.Mes, error) {
	if v == "" {
		return contable.MesDe(s.hoy()), nil
	}
	return contable.ParseMes(v)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// soloHTTPS manda a https lo que llega sin cifrar al dominio propio. Quien pone
// X-Forwarded-Proto es el Caddy de la VM (dominio propio) o el de LookerHost.
func (s *Server) soloHTTPS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.dominio == "" || r.URL.Path == "/healthz" || r.URL.Path == "/api/alertas/correo" {
			next.ServeHTTP(w, r)
			return
		}
		propio := strings.EqualFold(r.Host, s.dominio)
		cifrado := r.Header.Get("X-Forwarded-Proto") == "https"
		if (propio && !cifrado) || (!propio && s.soloDominio) {
			http.Redirect(w, r, "https://"+s.dominio+r.URL.RequestURI(), http.StatusTemporaryRedirect)
			return
		}
		if propio {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t := time.Now()
		next.ServeHTTP(w, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			slog.Info("http", "m", r.Method, "p", r.URL.Path, "ms", time.Since(t).Milliseconds())
		}
	})
}

// ---------- sesión ----------

const cookie = "anaia_sesion"

// sesion devuelve el token de la sesión que hace la petición.
func sesion(r *http.Request) string {
	c, err := r.Cookie(cookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func (s *Server) auth(roles []string, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookie)
		if err != nil {
			fail(w, http.StatusUnauthorized, "inicia sesión")
			return
		}
		u, err := s.st.UsuarioPorToken(r.Context(), c.Value)
		if err != nil {
			fail(w, http.StatusUnauthorized, "tu sesión terminó, vuelve a entrar")
			return
		}
		ok := false
		for _, rol := range roles {
			ok = ok || rol == u.Rol
		}
		if !ok {
			fail(w, http.StatusForbidden, "tu usuario no tiene acceso a esta sección")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	})
}

func (s *Server) usuariosLogin(w http.ResponseWriter, r *http.Request) {
	us, err := s.st.Usuarios(r.Context(), true)
	if err != nil {
		failErr(w, err)
		return
	}
	type pub struct {
		ID     int64  `json:"id"`
		Nombre string `json:"nombre"`
	}
	out := []pub{}
	for _, u := range us {
		out = append(out, pub{u.ID, u.Nombre})
	}
	writeJSON(w, 200, map[string]any{"requiere_pin": s.requierePIN(r.Context()), "usuarios": out})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UsuarioID int64  `json:"usuario_id"`
		PIN       string `json:"pin"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	conPIN := s.requierePIN(r.Context())
	tok, u, err := s.st.Login(r.Context(), in.UsuarioID, in.PIN, conPIN)
	if err != nil {
		slog.Warn("entrada rechazada", "usuario", in.UsuarioID, "motivo", err)
		failErr(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookie, Value: tok, Path: "/", HttpOnly: true, Secure: s.cookieSecure,
		SameSite: http.SameSiteLaxMode, MaxAge: 30 * 24 * 3600})
	writeJSON(w, 200, u)
}

// enlacePIN: sin pin dice de quién es el enlace; con pin lo cambia y lo gasta.
func (s *Server) enlacePIN(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Codigo string `json:"codigo"`
		PIN    string `json:"pin"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	id, nombre, err := s.st.EnlacePIN(r.Context(), in.Codigo)
	if err == nil && in.PIN != "" {
		err = s.st.UsarEnlacePIN(r.Context(), in.Codigo, in.PIN)
		if err == nil {
			slog.Info("PIN puesto con enlace", "usuario", id)
		}
	}
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"nombre": nombre})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookie); err == nil {
		s.st.Logout(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: cookie, Value: "", Path: "/", MaxAge: -1})
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, usuario(r)) }

// ---------- lectura ----------

func (s *Server) cuentasVisibles(ctx context.Context, u store.Usuario) ([]store.Cuenta, error) {
	cs, err := s.st.Cuentas(ctx)
	if err != nil || u.Rol != "turno" {
		return cs, err
	}
	var out []store.Cuenta
	for _, c := range cs {
		if c.Clave == "caja" {
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *Server) catalogo(w http.ResponseWriter, r *http.Request) {
	u := usuario(r)
	cs, err := s.cuentasVisibles(r.Context(), u)
	if err != nil {
		failErr(w, err)
		return
	}
	cats, err := s.st.Categorias(r.Context())
	if err != nil {
		failErr(w, err)
		return
	}
	out := map[string]any{"cuentas": cs, "categorias": cats, "hoy": s.hoy().Format("2006-01-02"), "bolsillos": []store.Bolsillo{},
		"lectura": s.lector.Activo(), "cupos": []store.CupoVale{}}
	if u.EsSocia() {
		cupos, err := s.st.CuposVales(r.Context(), s.hoy())
		if err != nil {
			failErr(w, err)
			return
		}
		out["cupos"] = cupos
		if out["mes_abierto"], err = s.st.MesAbierto(r.Context(), s.hoy()); err != nil {
			failErr(w, err)
			return
		}
		b, err := s.st.Bolsillos(r.Context())
		if err != nil {
			failErr(w, err)
			return
		}
		out["bolsillos"] = store.VisiblesPara(b, u.ID)
	}
	writeJSON(w, 200, out)
}

func (s *Server) resumen(w http.ResponseWriter, r *http.Request) {
	u := usuario(r)
	ctx := r.Context()
	mes, err := s.mes(r, r.URL.Query().Get("mes"))
	if err != nil {
		failErr(w, err)
		return
	}
	cuentas, err := s.st.Cuentas(ctx)
	if err != nil {
		failErr(w, err)
		return
	}
	bols, err := s.st.Bolsillos(ctx)
	if err != nil {
		failErr(w, err)
		return
	}
	bols = store.VisiblesPara(bols, u.ID)
	var sc, sb []int64
	for _, c := range cuentas {
		sc = append(sc, c.Saldo)
	}
	for _, b := range bols {
		sb = append(sb, b.Saldo)
	}
	inv := contable.CalcularInvariante(sc, sb)
	res, err := s.st.Resultado(ctx, mes)
	if err != nil {
		failErr(w, err)
		return
	}
	gastos, err := s.st.GastosPorCategoria(ctx, mes)
	if err != nil {
		failErr(w, err)
		return
	}
	alertas, err := s.st.Alertas(ctx, mes, cuentas, inv)
	if err != nil {
		failErr(w, err)
		return
	}
	cerrado, _ := s.st.MesCerrado(ctx, mes)
	out := map[string]any{"mes": mes, "cerrado": cerrado, "resultado": res, "gastos": gastos}
	switch u.Rol {
	case "socia":
		out["cuentas"], out["bolsillos"], out["invariante"], out["alertas"] = cuentas, bols, inv, alertas
	case "staff":
		out["cuentas"] = cuentas
	case "turno":
		vis, _ := s.cuentasVisibles(ctx, u)
		out = map[string]any{"mes": mes, "cerrado": cerrado, "cuentas": vis}
	}
	if arq, err := s.st.Arqueos(ctx, 5); err == nil {
		out["arqueos"] = arq
	}
	writeJSON(w, 200, out)
}

func (s *Server) movimientos(w http.ResponseWriter, r *http.Request) {
	u := usuario(r)
	mes, err := s.mes(r, r.URL.Query().Get("mes"))
	if err != nil {
		failErr(w, err)
		return
	}
	ms, err := s.st.Movimientos(r.Context(), mes, u.Rol == "turno", !u.EsSocia())
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, ms)
}

// ---------- escritura ----------

var imagenes = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "image/heic": ".heic", "application/pdf": ".pdf"}

func (s *Server) crearMovimiento(w http.ResponseWriter, r *http.Request) {
	u := usuario(r)
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		fail(w, 400, "el comprobante pesa más de 12 MB o el formulario llegó incompleto")
		return
	}
	f := r.FormValue
	num := func(k string) int64 { n, _ := strconv.ParseInt(strings.ReplaceAll(f(k), ".", ""), 10, 64); return n }
	fecha, err := s.fecha(f("fecha_pago"))
	if err != nil {
		failErr(w, err)
		return
	}
	m := store.NuevoMovimiento{
		Tipo: contable.Tipo(f("tipo")), CuentaID: num("cuenta_id"), BolsilloID: num("bolsillo_id"),
		CategoriaID: num("categoria_id"), Monto: num("monto"), Signo: int(num("signo")), FechaPago: fecha,
		Descripcion: strings.TrimSpace(f("descripcion")), RegistradoPor: u.ID, ExcesoA: f("exceso_a"),
	}
	if v := f("mes_contable"); v != "" {
		if m.MesContable, err = contable.ParseMes(v); err != nil {
			failErr(w, err)
			return
		}
	}
	// Permisos por rol (brief 4.2).
	if !u.EsSocia() {
		switch m.Tipo {
		case contable.RetiroUtilidad, contable.Ajuste:
			fail(w, 403, "solo las socias registran retiros de utilidades y ajustes")
			return
		}
		m.BolsilloID = 0
	}
	if u.Rol == "turno" {
		cs, _ := s.cuentasVisibles(r.Context(), u)
		if len(cs) == 0 || m.CuentaID != cs[0].ID || m.Tipo != contable.Gasto {
			fail(w, 403, "en turno solo se registran gastos de la caja")
			return
		}
	}
	if file, hdr, err := r.FormFile("comprobante"); err == nil {
		defer file.Close()
		ext, ok := imagenes[hdr.Header.Get("Content-Type")]
		if !ok {
			fail(w, 400, "el comprobante debe ser una foto (JPG, PNG, WEBP, HEIC) o un PDF")
			return
		}
		b := make([]byte, 12)
		rand.Read(b)
		nombre := time.Now().Format("20060102") + "-" + hex.EncodeToString(b) + ext
		dst, err := os.Create(filepath.Join(s.uploads, nombre))
		if err != nil {
			failErr(w, err)
			return
		}
		if _, err := io.Copy(dst, file); err != nil {
			dst.Close()
			failErr(w, err)
			return
		}
		dst.Close()
		m.Comprobante = nombre
	}
	// Un gasto que viene del grupo usa la foto del mensaje como comprobante.
	waID, registrado := num("whatsapp_id"), false
	if waID != 0 {
		if !u.EsSocia() {
			fail(w, 403, "solo las socias registran lo que llega del grupo")
			return
		}
		msg, err := s.st.WATomar(r.Context(), waID, u.ID)
		if err != nil {
			failErr(w, err)
			return
		}
		if m.Comprobante == "" {
			m.Comprobante = msg.Archivo
		}
		defer func() {
			// Aunque la persona cierre la página, el mensaje no queda a medias.
			ctx := context.WithoutCancel(r.Context())
			cerrar := s.st.WASoltar
			if registrado {
				cerrar = s.st.WARegistrado
			}
			if err := cerrar(ctx, waID, u.ID); err != nil {
				slog.Error("whatsapp: cerrar mensaje", "id", waID, "err", err)
			}
		}()
	}
	// Todo pago por banco lleva la captura del comprobante.
	if m.Comprobante == "" && (m.Tipo == contable.Gasto || m.Tipo == contable.ComisionBold || m.Tipo == contable.CargoBancario) && m.CuentaID != 0 {
		if cs, err := s.st.Cuentas(r.Context()); err == nil {
			for _, c := range cs {
				if c.ID == m.CuentaID && (c.Clave == "bancolombia" || c.Clave == "bold") {
					fail(w, 400, "adjunta la captura del pago: todo pago por "+c.Nombre+" lleva comprobante")
					return
				}
			}
		}
	}
	partes, err := s.st.RegistrarConDetalle(r.Context(), m)
	if err != nil {
		failErr(w, err)
		return
	}
	registrado = true
	s.cruzar(r)
	writeJSON(w, 201, map[string]any{"partes": partes})
}

// leerComprobante recibe la foto de un pago y devuelve lo que la IA lee en
// ella. No guarda nada: el registro lo confirma la persona.
func (s *Server) leerComprobante(w http.ResponseWriter, r *http.Request) {
	if !s.lector.Activo() {
		fail(w, 503, lector.ErrSinClave.Error())
		return
	}
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		fail(w, 400, "la foto pesa más de 12 MB")
		return
	}
	file, hdr, err := r.FormFile("comprobante")
	if err != nil {
		fail(w, 400, "falta la foto del comprobante")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 12<<20))
	if err != nil {
		failErr(w, err)
		return
	}
	l, err := s.lector.Leer(r.Context(), data, hdr.Header.Get("Content-Type"), s.hoy())
	if err != nil {
		slog.Warn("lectura de comprobante", "err", err)
		fail(w, 422, "No pude leer el comprobante. Escribe el valor a mano.")
		return
	}
	writeJSON(w, 200, l)
}

func (s *Server) guardarFijo(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var in struct {
		Monto int64 `json:"monto"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	if err := s.st.GuardarMontoFijo(r.Context(), id, in.Monto); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) comprobante(w http.ResponseWriter, r *http.Request) {
	nombre := filepath.Base(r.PathValue("nombre"))
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, r, filepath.Join(s.uploads, nombre))
}

func (s *Server) traslado(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Origen, Destino, Monto int64
		Fecha, Descripcion     string
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	fecha, err := s.fecha(in.Fecha)
	if err != nil {
		failErr(w, err)
		return
	}
	if err := s.st.Trasladar(r.Context(), in.Origen, in.Destino, in.Monto, fecha, in.Descripcion, usuario(r).ID); err != nil {
		failErr(w, err)
		return
	}
	s.cruzar(r)
	writeJSON(w, 201, map[string]bool{"ok": true})
}

func (s *Server) prepararArqueo(w http.ResponseWriter, r *http.Request) {
	fecha, err := s.fecha(r.URL.Query().Get("fecha"))
	if err != nil {
		failErr(w, err)
		return
	}
	a, err := s.st.PrepararArqueo(r.Context(), fecha)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"fecha": fecha.Format("2006-01-02"), "arqueo": a, "esperado": a.Esperado()})
}

func (s *Server) guardarArqueo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Fecha string          `json:"fecha"`
		Arq   contable.Arqueo `json:"arqueo"`
		Nota  string          `json:"nota"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	fecha, err := s.fecha(in.Fecha)
	if err != nil {
		failErr(w, err)
		return
	}
	if in.Arq.Diferencia() != 0 && strings.TrimSpace(in.Nota) == "" {
		fail(w, 400, "la caja no cuadra: escribe una nota con lo que pasó")
		return
	}
	if err := s.st.GuardarArqueo(r.Context(), fecha, in.Arq, in.Nota, usuario(r).ID); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]int64{"diferencia": in.Arq.Diferencia()})
}

func (s *Server) saldoReal(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CuentaID int64  `json:"cuenta_id"`
		Monto    int64  `json:"monto"`
		Fecha    string `json:"fecha"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	fecha, err := s.fecha(in.Fecha)
	if err != nil {
		failErr(w, err)
		return
	}
	if err := s.st.RegistrarSaldoReal(r.Context(), in.CuentaID, in.Monto, fecha, usuario(r).ID); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]bool{"ok": true})
}

func manuales(r *http.Request) store.ManualesCierre {
	q := r.URL.Query()
	n := func(k string) int64 { v, _ := strconv.ParseInt(q.Get(k), 10, 64); return v }
	return store.ManualesCierre{Reinversion: n("reinversion"), AhorroEmpleada: n("ahorro_empleada"), AbonoDeuda: n("abono_deuda")}
}

func (s *Server) verCierre(w http.ResponseWriter, r *http.Request) {
	mes, err := contable.ParseMes(r.PathValue("mes"))
	if err != nil {
		failErr(w, err)
		return
	}
	v, err := s.st.VerCierre(r.Context(), mes, manuales(r))
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) cerrar(w http.ResponseWriter, r *http.Request) {
	mes, err := contable.ParseMes(r.PathValue("mes"))
	if err != nil {
		failErr(w, err)
		return
	}
	if mes >= contable.MesDe(s.hoy()) {
		fail(w, 400, "solo se cierran meses que ya terminaron")
		return
	}
	var man store.ManualesCierre
	if err := decode(r, &man); err != nil {
		failErr(w, err)
		return
	}
	v, err := s.st.Cerrar(r.Context(), mes, man, usuario(r).ID)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, v)
}

// ---------- ajustes ----------

func (s *Server) ajustes(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u := usuario(r)
	cfg, err1 := s.st.Config(ctx)
	socios, err2 := s.st.Socios(ctx)
	us, err3 := s.st.Usuarios(ctx, false)
	cats, err4 := s.st.Categorias(ctx)
	cs, err5 := s.st.Cuentas(ctx)
	bs, err6 := s.st.Bolsillos(ctx)
	if err := errors.Join(err1, err2, err3, err4, err5, err6); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"config": cfg, "socios": socios, "usuarios": us, "categorias": cats, "cuentas": cs, "bolsillos": store.VisiblesPara(bs, u.ID)})
}

func (s *Server) guardarConfig(w http.ResponseWriter, r *http.Request) {
	var in map[string]string
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	permitidas := map[string]bool{"diezmo_pct_bp": true, "fecha_corte": true}
	for k, v := range in {
		if !permitidas[k] {
			fail(w, 400, "ajuste desconocido: "+k)
			return
		}
		if err := s.st.GuardarConfig(r.Context(), k, v); err != nil {
			failErr(w, err)
			return
		}
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) guardarSocio(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var in struct {
		PctBP  *int64 `json:"pct_bp"`
		Sueldo *int64 `json:"sueldo_mensual"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	if in.PctBP != nil && (*in.PctBP < 0 || *in.PctBP > 10000) {
		fail(w, 400, "el porcentaje va entre 0 y 100")
		return
	}
	if err := s.st.ActualizarSocio(r.Context(), id, in.PctBP, in.Sueldo); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) guardarCategoria(w http.ResponseWriter, r *http.Request) {
	var c store.Categoria
	if err := decode(r, &c); err != nil {
		failErr(w, err)
		return
	}
	if strings.TrimSpace(c.Nombre) == "" {
		fail(w, 400, "escribe el nombre de la categoría")
		return
	}
	if err := s.st.GuardarCategoria(r.Context(), c); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) saldosIniciales(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Cuentas   map[string]int64 `json:"cuentas"`
		Bolsillos map[string]int64 `json:"bolsillos"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	for tabla, m := range map[string]map[string]int64{"cuenta": in.Cuentas, "bolsillo": in.Bolsillos} {
		for k, v := range m {
			id, _ := strconv.ParseInt(k, 10, 64)
			if err := s.st.GuardarSaldoInicial(r.Context(), tabla, id, v); err != nil {
				failErr(w, err)
				return
			}
		}
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) crearUsuario(w http.ResponseWriter, r *http.Request) {
	var in struct{ Nombre, Rol, PIN string }
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	if in.Rol != "socia" && in.Rol != "staff" && in.Rol != "turno" {
		fail(w, 400, "rol inválido")
		return
	}
	if err := s.st.CrearUsuario(r.Context(), strings.TrimSpace(in.Nombre), in.Rol, in.PIN); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]bool{"ok": true})
}

func (s *Server) actualizarUsuario(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var in struct {
		PIN    string `json:"pin"`
		Activo *bool  `json:"activo"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	if in.Activo != nil && !*in.Activo && id == usuario(r).ID {
		fail(w, 400, "no puedes desactivar tu propio usuario")
		return
	}
	if err := s.st.ActualizarUsuario(r.Context(), id, in.PIN, in.Activo, sesion(r)); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- estáticos (SPA) ----------

func (s *Server) static() http.Handler {
	files := http.FileServer(http.FS(s.web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(s.web, p); err != nil {
			r.URL.Path = "/" // rutas del cliente → index.html
		}
		if strings.HasSuffix(p, ".html") || p == "sw.js" || r.URL.Path == "/" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

// cruzar busca en lo que ya vio el banco la pareja de lo recién registrado. Si
// falla no se pierde el registro: se vuelve a intentar con el siguiente.
func (s *Server) cruzar(r *http.Request) {
	if err := s.st.Conciliar(context.WithoutCancel(r.Context())); err != nil {
		slog.Warn("conciliar", "err", err)
	}
}
