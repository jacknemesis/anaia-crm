package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/alertas"
	"github.com/jacknemesis/anaia-crm/internal/buzon"
	"github.com/jacknemesis/anaia-crm/internal/store"
)

// Alertas del banco que llegan al correo del spa. Se leen cada dos minutos, sin
// cambiar nada en el correo. Las que tienen un formato conocido quedan como
// líneas del banco y se cruzan con lo registrado; las demás las lee la IA y
// esperan a que una socia las acepte. Ninguna crea un gasto ni una venta.

const cadaCuantoBuzon = 2 * time.Minute

var cuatro = regexp.MustCompile(`^\d{4}$`)

func (s *Server) SetGmail(g buzon.Gmail) { s.gmail = g }

func (s *Server) verBuzon(w http.ResponseWriter, r *http.Request) {
	b, ok, err1 := s.st.Buzon(r.Context())
	pend, vistos, err2 := s.st.CorreosAlerta(r.Context())
	if err := errors.Join(err1, err2); err != nil {
		failErr(w, err)
		return
	}
	out := map[string]any{"conectado": ok, "pendientes": pend, "vistos": vistos, "ia": s.lector.Activo()}
	if ok {
		out["correo"], out["error"], out["desde"] = b.Correo, b.Error, b.Desde.Format("2006-01-02")
		out["term_bancolombia"], out["term_bold"] = b.TermBancolombia, b.TermBold
		if b.Leido.Valid {
			out["leido"] = b.Leido.Time
		}
	}
	writeJSON(w, 200, out)
}

// conectarBuzon guarda la contraseña de aplicación solo si Google la acepta.
func (s *Server) conectarBuzon(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Correo          string `json:"correo"`
		Clave           string `json:"clave"`
		Desde           string `json:"desde"`
		TermBancolombia string `json:"term_bancolombia"`
		TermBold        string `json:"term_bold"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	dir, err := buzon.Direccion(in.Correo)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	clave := strings.Join(strings.Fields(in.Clave), "") // Google la muestra en grupos de cuatro
	if clave == "" || len(clave) > 200 {
		fail(w, 400, "escribe la contraseña de aplicación")
		return
	}
	if !cuatro.MatchString(in.TermBancolombia) || !cuatro.MatchString(in.TermBold) {
		fail(w, 400, "escribe los últimos 4 números de cada cuenta")
		return
	}
	desde, err := s.fecha(in.Desde)
	if err != nil || desde.After(s.hoy()) {
		fail(w, 400, "revisa desde qué día se leen las alertas")
		return
	}
	if err := s.gmail.Probar(dir, clave); err != nil {
		slog.Warn("buzón: conectar", "err", err)
		fail(w, 400, err.Error())
		return
	}
	s.leyendo.Lock()
	err = s.st.ConectarBuzon(r.Context(), store.Buzon{Correo: dir, Clave: s.caja.Cifrar(clave), Desde: desde, TermBancolombia: in.TermBancolombia, TermBold: in.TermBold})
	s.leyendo.Unlock()
	if err != nil {
		failErr(w, err)
		return
	}
	s.verBuzon(w, r)
}

func (s *Server) desconectarBuzon(w http.ResponseWriter, r *http.Request) {
	s.leyendo.Lock()
	defer s.leyendo.Unlock()
	if err := s.st.DesconectarBuzon(r.Context()); err != nil {
		failErr(w, err)
		return
	}
	s.verBuzon(w, r)
}

func (s *Server) leerBuzonAhora(w http.ResponseWriter, r *http.Request) {
	n, err := s.leerBuzon(r.Context())
	if err != nil {
		fail(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, map[string]int{"nuevos": n})
}

// SeguirBuzon lee el correo del banco mientras el servidor esté encendido.
func (s *Server) SeguirBuzon(ctx context.Context) {
	for {
		if _, err := s.leerBuzon(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("buzón", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(cadaCuantoBuzon):
		}
	}
}

func (s *Server) leerBuzon(ctx context.Context) (int, error) {
	s.leyendo.Lock()
	defer s.leyendo.Unlock()
	nuevos := 0
	ultima, err := s.st.UltimaAlerta(ctx)
	if err != nil {
		return 0, err
	}
	defer func() {
		if n, err := s.st.AlertasDesde(ctx, ultima); err == nil && n > 0 {
			s.notificar(ctx, store.Aviso{Clave: fmt.Sprintf("banco-%d", ultima), Tipo: "banco", Titulo: contar(n, "aviso nuevo del banco", "avisos nuevos del banco"), Texto: "Llegó al Gmail y ya se cruzó con lo registrado.", Ruta: "conciliar", SoloSocias: true})
		}
	}()
	for {
		b, ok, err := s.st.Buzon(ctx)
		if err != nil || !ok {
			return nuevos, err
		}
		n, mas, err := s.vueltaBuzon(ctx, b)
		nuevos += n
		if err != nil {
			s.st.MarcarBuzon(ctx, b.Pos, time.Now(), err.Error())
			if b.Error == "" && ctx.Err() == nil {
				s.notificar(ctx, store.Aviso{Clave: "gmail-mal-" + s.reloj().Format("2006-01-02"), Tipo: "problema", Titulo: "Dejaron de llegar los avisos del banco", Texto: "Revisa la conexión del Gmail en Ajustes.", Ruta: "ajustes/banco", SoloSocias: true})
			}
			return nuevos, err
		}
		if !mas {
			return nuevos, nil
		}
	}
}

func (s *Server) vueltaBuzon(ctx context.Context, b store.Buzon) (int, bool, error) {
	clave, err := s.caja.Descifrar(b.Clave)
	if err != nil {
		return 0, false, err
	}
	desde := time.Date(b.Desde.Year(), b.Desde.Month(), b.Desde.Day(), 0, 0, 0, 0, s.loc)
	ms, pos, mas, err := s.gmail.Leer(b.Correo, clave, desde, b.Pos)
	if err != nil {
		return 0, false, err
	}
	nuevos := 0
	for _, m := range ms {
		if !alertas.EsDireccionAlerta(m.De) {
			continue // facturas, publicidad y soporte de los mismos bancos
		}
		vista, err := s.st.AlertaVista(ctx, m.ID)
		if err != nil {
			return nuevos, false, err
		}
		if vista {
			continue
		}
		if err := s.recibirAlerta(ctx, b, m); err != nil {
			return nuevos, false, err
		}
		nuevos++
	}
	return nuevos, mas, s.st.MarcarBuzon(ctx, pos, time.Now(), "")
}

// recibirAlerta decide qué hacer con un correo nuevo del banco.
func (s *Server) recibirAlerta(ctx context.Context, b store.Buzon, m buzon.Mensaje) error {
	a := store.AlertaCorreo{MensajeID: m.ID, Remitente: m.De, Asunto: m.Asunto, Texto: m.Texto, Recibido: m.Recibido, Estado: "por_ver"}
	todo := m.Asunto + " " + m.Texto
	if !m.Autentico {
		// No se lee ni se propone nada de un correo que pudo ser falsificado.
		a.Motivo = "Google no confirmó que lo haya enviado el banco. Puede ser falso: no abras sus enlaces."
		return s.st.GuardarCorreoAlerta(ctx, a)
	}
	l, err := alertas.LeerTexto(todo, m.Recibido)
	if err == nil {
		propia := map[string]string{"bancolombia": b.TermBancolombia, "bold": b.TermBold}[l.Cuenta]
		if l.Producto != "" && propia != "" && l.Producto != propia {
			a.Motivo = fmt.Sprintf("Es de una cuenta terminada en %s, que no es la del spa.", l.Producto)
			a.Lectura, _ = json.Marshal(propuestaDe(l))
			return s.st.GuardarCorreoAlerta(ctx, a)
		}
		id, err := s.st.GuardarAlerta(ctx, l, "correo")
		if errors.Is(err, store.ErrLineaRepetida) {
			a.Motivo = "Ya hay una alerta igual: mismo valor, hora y persona. Agrégala solo si fueron dos pagos."
			a.Lectura, _ = json.Marshal(propuestaDe(l))
			return s.st.GuardarCorreoAlerta(ctx, a)
		}
		if err != nil {
			return err
		}
		a.Estado, a.Linea = "cargada", id
		return s.st.GuardarCorreoAlerta(ctx, a)
	}
	if alertas.SinMovimiento(todo) {
		a.Estado, a.Motivo = "sin_movimiento", "No mueve plata."
		return s.st.GuardarCorreoAlerta(ctx, a)
	}
	a.Motivo = "El banco usó un formato nuevo."
	if x, err := s.lector.LeerAlerta(ctx, m.Asunto, m.Texto, m.Recibido.In(s.loc)); err == nil {
		if x.EsMovimiento {
			a.Motivo += " Esto es lo que leyó la IA."
			a.Lectura, _ = json.Marshal(x)
		} else {
			a.Estado, a.Motivo = "sin_movimiento", "La IA no encontró un movimiento de plata."
		}
	} else if s.lector.Activo() {
		slog.Warn("buzón: lectura con IA", "err", err)
	}
	return s.st.GuardarCorreoAlerta(ctx, a)
}

func propuestaDe(l alertas.Linea) map[string]any {
	return map[string]any{"es_movimiento": true, "cuenta": l.Cuenta, "sentido": l.Sentido, "monto": l.Monto, "fecha": l.FechaHora.Format("2006-01-02"), "contraparte": l.Contraparte}
}

// resolverCorreoAlerta: una socia agrega el movimiento que revisó, descarta el
// correo o lo devuelve a la lista.
func (s *Server) resolverCorreoAlerta(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var in struct {
		Accion      string `json:"accion"` // agregar | descartar | reabrir
		Cuenta      string `json:"cuenta"`
		Sentido     int    `json:"sentido"`
		Monto       int64  `json:"monto"`
		Fecha       string `json:"fecha"`
		Contraparte string `json:"contraparte"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	ctx, por := r.Context(), usuario(r).ID
	var err error
	switch in.Accion {
	case "descartar":
		err = s.st.MoverAlerta(ctx, id, []string{"por_ver"}, "descartada", 0, por)
	case "reabrir":
		err = s.st.MoverAlerta(ctx, id, []string{"descartada", "sin_movimiento"}, "por_ver", 0, por)
	case "agregar":
		var l alertas.Linea
		if l, err = s.lineaRevisada(id, in.Cuenta, in.Sentido, in.Monto, in.Fecha, in.Contraparte); err != nil {
			break
		}
		// Primero se aparta el correo, para que dos toques no lo carguen dos veces.
		if err = s.st.MoverAlerta(ctx, id, []string{"por_ver"}, "cargada", 0, por); err != nil {
			break
		}
		if _, err = s.st.GuardarAlerta(ctx, l, "correo"); err != nil && !errors.Is(err, store.ErrLineaRepetida) {
			s.st.MoverAlerta(ctx, id, []string{"cargada"}, "por_ver", 0, por)
			break
		}
		err = nil
	default:
		err = errors.New("acción desconocida")
	}
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) lineaRevisada(id int64, cuenta string, sentido int, monto int64, fecha, quien string) (alertas.Linea, error) {
	var l alertas.Linea
	if cuenta != "bancolombia" && cuenta != "bold" && cuenta != "bold_datafono" {
		return l, errors.New("elige la cuenta")
	}
	if sentido != 1 && sentido != -1 {
		return l, errors.New("elige si entró o salió")
	}
	if monto <= 0 {
		return l, errors.New("escribe el valor")
	}
	f, err := s.fecha(fecha)
	if fecha == "" || err != nil || f.After(s.hoy()) {
		return l, errors.New("revisa la fecha")
	}
	quien = strings.TrimSpace(quien)
	if r := []rune(quien); len(r) > 160 {
		quien = string(r[:160])
	}
	return alertas.Linea{Cuenta: cuenta, Sentido: sentido, Monto: monto, FechaHora: f, Contraparte: quien, Tipo: "revisada", Huella: fmt.Sprintf("correo-%d", id)}, nil
}
