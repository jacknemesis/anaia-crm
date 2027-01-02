package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/alertas"
	"github.com/jacknemesis/anaia-crm/internal/contable"
	"github.com/jacknemesis/anaia-crm/internal/extracto"
	"github.com/jacknemesis/anaia-crm/internal/fresha"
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
		WhatsappID        int64  `json:"whatsapp_id"`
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
	// Si el cierre viene de un mensaje del turno, se aparta para no cargarlo dos veces.
	u, guardado := usuario(r), false
	if in.WhatsappID != 0 {
		if !u.EsSocia() {
			fail(w, 403, "solo las socias registran lo que llega del grupo")
			return
		}
		if _, err := s.st.WATomar(r.Context(), in.WhatsappID, u.ID); err != nil {
			failErr(w, err)
			return
		}
		defer func() {
			ctx, cerrar := context.WithoutCancel(r.Context()), s.st.WASoltar
			if guardado {
				cerrar = s.st.WARegistrado
			}
			if err := cerrar(ctx, in.WhatsappID, u.ID); err != nil {
				slog.Error("whatsapp: cerrar mensaje", "id", in.WhatsappID, "err", err)
			}
		}()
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
	guardado = true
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
	cuentas, err1 := s.st.CuentasBanco(r.Context(), mes)
	sinBanco, err2 := s.st.RegistrosSinBanco(r.Context(), mes)
	if err := errors.Join(err1, err2); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"mes": mes, "lineas": lineas, "dias": dias, "cuentas": cuentas, "sin_banco": sinBanco})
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
		Accion      string `json:"accion"` // registrar | ignorar | soltar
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
		Activo bool   `json:"activo"`
		PIN    string `json:"pin"` // el de quien lo enciende o apaga
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	if err := s.st.ActivarPIN(r.Context(), in.Activo, usuario(r).ID, in.PIN); err != nil {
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

// leerExtracto convierte el archivo en filas para revisar. No guarda nada.
// CSV y Excel se leen con reglas; foto o PDF, con la IA si está activa.
func (s *Server) leerExtracto(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		fail(w, 400, "el archivo pesa más de 20 MB")
		return
	}
	file, hdr, err := r.FormFile("archivo")
	if err != nil {
		fail(w, 400, "falta el archivo del extracto")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 20<<20))
	if err != nil {
		failErr(w, err)
		return
	}
	nombre := strings.ToLower(hdr.Filename)
	tipo := hdr.Header.Get("Content-Type")
	var lec extracto.Lectura
	if fresha.EsInforme(data) {
		fail(w, 422, "ese es el informe de pagos de Fresha: súbelo en Conciliar, Fresha")
		return
	}
	switch {
	case strings.HasSuffix(nombre, ".csv") || strings.HasSuffix(nombre, ".txt") || tipo == "text/csv":
		lec, err = extracto.LeerCSV(data)
	case strings.HasSuffix(nombre, ".xlsx"):
		lec, err = extracto.LeerXLSX(data)
	case strings.HasSuffix(nombre, ".xls"):
		fail(w, 400, "ese Excel es del formato viejo (.xls): ábrelo y guárdalo como .xlsx o CSV")
		return
	case strings.HasPrefix(tipo, "image/") || tipo == "application/pdf" || strings.HasSuffix(nombre, ".pdf"):
		if !s.lector.Activo() {
			fail(w, 503, "Leer fotos o PDF necesita la lectura automática, que aún no está activa. Sube el extracto en CSV o Excel.")
			return
		}
		if strings.HasSuffix(nombre, ".pdf") {
			tipo = "application/pdf"
		}
		lec, err = s.lector.LeerExtracto(r.Context(), data, tipo, s.hoy())
		if err != nil {
			slog.Warn("lectura de extracto", "err", err)
		}
	default:
		fail(w, 400, "sube el extracto en CSV, Excel (.xlsx), PDF o una captura")
		return
	}
	if err != nil {
		fail(w, 422, err.Error())
		return
	}
	writeJSON(w, 200, lec)
}

// guardarExtracto guarda las filas revisadas y corre el cruce.
func (s *Server) guardarExtracto(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Cuenta  string          `json:"cuenta"`
		Formato string          `json:"formato"`
		Filas   []extracto.Fila `json:"filas"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	if err := dec.Decode(&in); err != nil {
		fail(w, 400, "datos inválidos")
		return
	}
	origen := "extracto"
	if in.Formato == "ia" {
		origen = "extracto_ia"
	}
	res, err := s.st.GuardarExtracto(r.Context(), in.Cuenta, in.Filas, origen, usuario(r).ID)
	if err != nil {
		failErr(w, err)
		return
	}
	if res.Nuevas > 0 {
		u := usuario(r)
		s.notificar(r.Context(), store.Aviso{Clave: "extracto-" + strconv.FormatInt(time.Now().UnixNano(), 36), Tipo: "banco", Titulo: contar(res.Nuevas, "movimiento nuevo del banco", "movimientos nuevos del banco"),
			Texto: "Se subió un extracto y ya se cruzó con lo registrado.", Ruta: "conciliar", SoloSocias: true, Autor: u.ID})
	}
	writeJSON(w, 201, res)
}
