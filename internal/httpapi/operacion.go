package httpapi

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/alertas"
	"github.com/jacknemesis/anaia-crm/internal/contable"
	"github.com/jacknemesis/anaia-crm/internal/store"
)

func (s *Server) requierePIN(ctx context.Context) bool {
	return s.pinForzado || s.st.RequierePIN(ctx)
}

// ---------- Día: cierre del turno ----------

func (s *Server) prepararDia(w http.ResponseWriter, r *http.Request) {
	fecha, err := s.fecha(r.URL.Query().Get("fecha"))
	if err != nil {
		failErr(w, err)
		return
	}
	p, err := s.st.PrepararDia(r.Context(), fecha)
	if err != nil {
		failErr(w, err)
		return
	}
	cierres, err := s.st.CierresDia(r.Context(), 7)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"dia": p, "ultimos": cierres, "hoy": s.hoy().Format("2006-01-02")})
}

func (s *Server) guardarDia(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Fecha             string `json:"fecha"`
		VentasEfectivo    int64  `json:"ventas_efectivo"`
		VentasBancolombia int64  `json:"ventas_bancolombia"`
		VentasDatafono    int64  `json:"ventas_datafono"`
		CanjesRegalo      int64  `json:"canjes_regalo"`
		Citas             int    `json:"citas"`
		Contado           int64  `json:"contado"`
		Nota              string `json:"nota"`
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
	if fecha.After(s.hoy()) {
		fail(w, 400, "no se puede cerrar un día que todavía no llega")
		return
	}
	c, err := s.st.GuardarDia(r.Context(), store.EntradaDia{
		Fecha: fecha, VentasEfectivo: in.VentasEfectivo, VentasBancolombia: in.VentasBancolombia,
		VentasDatafono: in.VentasDatafono, CanjesRegalo: in.CanjesRegalo, Citas: in.Citas,
		Contado: in.Contado, Nota: strings.TrimSpace(in.Nota),
	}, usuario(r).ID)
	if err != nil {
		if errors.Is(err, store.ErrDiaCerrado) {
			fail(w, 409, err.Error())
			return
		}
		failErr(w, err)
		return
	}
	writeJSON(w, 201, c)
}

// ---------- Contabilidad: banco y conciliación ----------

func (s *Server) conciliacion(w http.ResponseWriter, r *http.Request) {
	mes, err := s.mes(r, r.URL.Query().Get("mes"))
	if err != nil {
		failErr(w, err)
		return
	}
	lineas, err := s.st.LineasBanco(r.Context(), mes)
	if err != nil {
		failErr(w, err)
		return
	}
	dias, err := s.st.ComparacionDias(r.Context(), mes)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"mes": mes, "lineas": lineas, "dias": dias})
}

// cargarAlerta: una socia pega el texto de una alerta (carga manual).
func (s *Server) cargarAlerta(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Texto string `json:"texto"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	l, err := alertas.LeerTexto(in.Texto, time.Now())
	if err != nil {
		fail(w, 400, "no reconozco esa alerta: pega el texto completo del correo de Bancolombia o Bold")
		return
	}
	id, err := s.st.GuardarAlerta(r.Context(), l, "manual")
	if errors.Is(err, store.ErrLineaRepetida) {
		fail(w, 409, err.Error())
		return
	}
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"id": id, "linea": l})
}

// alertaCorreo recibe alertas reenviadas desde el buzón de la plataforma.
// Exige el token del servidor y que el remitente sea de Bancolombia o Bold.
func (s *Server) alertaCorreo(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if s.alertasToken == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(s.alertasToken)) != 1 {
		fail(w, 401, "no autorizado")
		return
	}
	var in struct {
		From     string    `json:"from"`
		Texto    string    `json:"texto"`
		Recibido time.Time `json:"recibido"`
		DKIM     bool      `json:"dkim_ok"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	if !in.DKIM {
		fail(w, 422, "el correo no pasó la verificación de remitente")
		return
	}
	if in.Recibido.IsZero() {
		in.Recibido = time.Now()
	}
	l, err := alertas.Leer(in.From, in.Texto, in.Recibido)
	if err != nil {
		fail(w, 422, err.Error())
		return
	}
	id, err := s.st.GuardarAlerta(r.Context(), l, "correo")
	if errors.Is(err, store.ErrLineaRepetida) {
		writeJSON(w, 200, map[string]any{"repetida": true})
		return
	}
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"id": id})
}

func (s *Server) resolverLinea(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var in struct {
		Accion      string `json:"accion"` // registrar | ignorar
		Tipo        string `json:"tipo"`
		CategoriaID int64  `json:"categoria_id"`
		BolsilloID  int64  `json:"bolsillo_id"`
		Descripcion string `json:"descripcion"`
		Signo       int    `json:"signo"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	m := store.NuevoMovimiento{Tipo: contable.Tipo(in.Tipo), CategoriaID: in.CategoriaID, BolsilloID: in.BolsilloID,
		Descripcion: strings.TrimSpace(in.Descripcion), Signo: in.Signo, RegistradoPor: usuario(r).ID}
	if err := s.st.ResolverLinea(r.Context(), id, in.Accion, m); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) activarPIN(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Activo bool `json:"activo"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	if err := s.st.ActivarPIN(r.Context(), in.Activo); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"requiere_pin": s.requierePIN(r.Context())})
}


func (s *Server) anularMovimiento(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var in struct {
		Motivo string `json:"motivo"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	if err := s.st.AnularMovimiento(r.Context(), id, in.Motivo, usuario(r).ID); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
