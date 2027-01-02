package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/agenda"
	"github.com/jacknemesis/anaia-crm/internal/store"
)

// La agenda junta las citas que se escriben aquí con lo que muestra el
// calendario de Google, que solo se lee.

const (
	cadaCuantoGoogle = 10 * time.Minute
	antesDeLaCita    = 30 * time.Minute
	topeCalendarios  = 5
)

// reloj es la hora de pared de Bogotá, como se guarda en la agenda.
func (s *Server) reloj() time.Time { return time.Now().In(s.loc) }

func (s *Server) verAgenda(w http.ResponseWriter, r *http.Request) {
	desde, err1 := time.Parse("2006-01-02", r.URL.Query().Get("desde"))
	hasta, err2 := time.Parse("2006-01-02", r.URL.Query().Get("hasta"))
	if err1 != nil || err2 != nil || !hasta.After(desde) || hasta.Sub(desde) > 100*24*time.Hour {
		fail(w, 400, "fechas inválidas")
		return
	}
	citas, err1 := s.st.Citas(r.Context(), desde, hasta)
	eventos, err2 := s.st.EventosGoogle(r.Context(), desde, hasta)
	gs, err3 := s.st.CalendariosGoogle(r.Context())
	if err := errors.Join(err1, err2, err3); err != nil {
		failErr(w, err)
		return
	}
	calendarios, mal := []map[string]any{}, ""
	for _, g := range gs {
		c := map[string]any{"id": g.ID, "nombre": g.Nombre, "error": g.Error}
		if g.Leido.Valid {
			c["leido"] = g.Leido.Time
		}
		if mal == "" {
			mal = g.Error
		}
		calendarios = append(calendarios, c)
	}
	google := map[string]any{"conectado": len(gs) > 0, "error": mal, "calendarios": calendarios}
	writeJSON(w, 200, map[string]any{"citas": citas, "eventos": eventos, "google": google})
}

var estadosCita = map[string]bool{"agendada": true, "atendida": true, "no_vino": true, "cancelada": true}

func (s *Server) guardarCita(w http.ResponseWriter, r *http.Request) {
	var c store.Cita
	if err := decode(r, &c); err != nil {
		failErr(w, err)
		return
	}
	c.ID, _ = strconv.ParseInt(r.PathValue("id"), 10, 64)
	nueva := c.ID == 0
	for _, x := range []*string{&c.Clienta, &c.Servicio, &c.Telefono, &c.Nota} {
		*x = strings.TrimSpace(*x)
	}
	if c.Estado == "" {
		c.Estado = "agendada"
	}
	inicio, err := time.Parse("2006-01-02T15:04", c.Inicio)
	largo := func(s string) int { return len([]rune(s)) }
	switch {
	case c.Clienta == "":
		err = errors.New("escribe el nombre de la clienta")
	case err != nil || inicio.Year() < 2020 || inicio.Year() > 2100:
		err = errors.New("revisa el día y la hora")
	case c.Minutos < 5 || c.Minutos > 720:
		err = errors.New("la cita dura entre 5 minutos y 12 horas")
	case largo(c.Clienta) > 120 || largo(c.Servicio) > 160 || largo(c.Telefono) > 30 || largo(c.Nota) > 500:
		err = errors.New("hay un texto demasiado largo")
	case !estadosCita[c.Estado]:
		err = errors.New("estado desconocido")
	}
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	u := usuario(r)
	id, err := s.st.GuardarCita(r.Context(), c, inicio, u.ID)
	if err != nil {
		failErr(w, err)
		return
	}
	if nueva && c.Inicio > s.reloj().Format("2006-01-02T15:04") { // anotar una cita pasada no avisa
		// Sin el nombre de la clienta: puede salir en la pantalla bloqueada.
		s.notificar(r.Context(), store.Aviso{Clave: fmt.Sprintf("cita-nueva-%d", id), Tipo: "cita", Titulo: "Nueva cita", Texto: cuando(inicio), Ruta: "agenda/" + inicio.Format("2006-01-02"), Autor: u.ID})
	}
	writeJSON(w, 200, map[string]int64{"id": id})
}

var diasSemana = [...]string{"domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"}
var nombresMes = [...]string{"", "enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}

func horaCorta(t time.Time) string {
	return strings.NewReplacer("AM", "a.\u00a0m.", "PM", "p.\u00a0m.").Replace(t.Format("3:04 PM"))
}

func cuando(t time.Time) string {
	d := diasSemana[t.Weekday()]
	return strings.ToUpper(d[:1]) + d[1:] + fmt.Sprintf(" %d de %s, %s", t.Day(), nombresMes[t.Month()], horaCorta(t))
}

func (s *Server) conectarGoogle(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enlace string `json:"enlace"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	enlace, err := agenda.Enlace(in.Enlace)
	if err == nil {
		// Se guarda solo si Google devuelve un calendario de verdad.
		var b []byte
		if b, err = s.bajarCalendario(r.Context(), enlace); err == nil {
			_, err = agenda.Leer(b, time.Now(), time.Now().AddDate(0, 0, 1), s.loc)
		}
	}
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.leyendoAgenda.Lock()
	defer s.leyendoAgenda.Unlock()
	gs, err := s.st.CalendariosGoogle(r.Context())
	if err != nil {
		failErr(w, err)
		return
	}
	g := store.CalendarioGoogle{}
	for _, x := range gs { // volver a pegar el mismo calendario cambia su enlace, no lo repite
		if e, err := s.caja.Descifrar(x.Enlace); err == nil && agenda.Calendario(e) == agenda.Calendario(enlace) {
			g = x
		}
	}
	if g.ID == 0 && len(gs) >= topeCalendarios {
		fail(w, 400, "ya hay cinco calendarios conectados: quita uno antes de agregar otro")
		return
	}
	g.Enlace, g.Error = s.caja.Cifrar(enlace), ""
	if g.ID, err = s.st.ConectarCalendario(r.Context(), g.ID, g.Enlace); err == nil {
		err = s.leerCalendario(r.Context(), g)
	}
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"conectado": true})
}

func (s *Server) desconectarGoogle(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		fail(w, 400, "ese calendario no existe")
		return
	}
	s.leyendoAgenda.Lock()
	defer s.leyendoAgenda.Unlock()
	if err := s.st.DesconectarCalendario(r.Context(), id); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// leerGoogle lee todos; si uno falla, los demás siguen.
func (s *Server) leerGoogle(ctx context.Context) error {
	s.leyendoAgenda.Lock()
	defer s.leyendoAgenda.Unlock()
	gs, err := s.st.CalendariosGoogle(ctx)
	for _, g := range gs {
		err = errors.Join(err, s.leerCalendario(ctx, g))
	}
	return err
}

// leerCalendario se llama con leyendoAgenda tomado.
func (s *Server) leerCalendario(ctx context.Context, g store.CalendarioGoogle) error {
	enlace, err := s.caja.Descifrar(g.Enlace)
	var b []byte
	if err == nil {
		b, err = s.bajarCalendario(ctx, enlace)
	}
	ahora := time.Now()
	var xs []agenda.Evento
	if err == nil {
		xs, err = agenda.Leer(b, ahora.AddDate(0, -3, 0), ahora.AddDate(0, 6, 0), s.loc)
	}
	if err != nil {
		if ctx.Err() == nil {
			s.st.ErrorCalendario(ctx, g.ID, err.Error())
			if g.Error == "" {
				s.notificar(ctx, store.Aviso{Clave: fmt.Sprintf("google-mal-%d-%s", g.ID, s.reloj().Format("2006-01-02")), Tipo: "problema", Titulo: "Google Calendar dejó de actualizarse", Texto: "Revisa la conexión en Ajustes.", Ruta: "ajustes/calendario", SoloSocias: true})
			}
		}
		return err
	}
	nombre := agenda.Nombre(b)
	n, err := s.st.ReemplazarEventos(ctx, g.ID, nombre, xs, ahora)
	if err == nil && n > 0 {
		s.notificar(ctx, store.Aviso{Clave: fmt.Sprintf("google-%d-%s", g.ID, strconv.FormatInt(ahora.UnixNano(), 36)), Tipo: "cita", Titulo: contar(n, "cita nueva", "citas nuevas") + " en Google Calendar", Texto: "Calendario " + nombre + ".", Ruta: "agenda"})
	}
	return err
}

// SeguirAgenda trae Google cada diez minutos y recuerda lo que está por empezar.
func (s *Server) SeguirAgenda(ctx context.Context) {
	var leido time.Time
	for {
		if time.Since(leido) >= cadaCuantoGoogle {
			leido = time.Now()
			if err := s.leerGoogle(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("agenda: google", "err", err)
			}
		}
		if err := s.recordar(ctx, s.reloj()); err != nil && ctx.Err() == nil {
			slog.Warn("agenda: recordar", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}

func (s *Server) recordar(ctx context.Context, ahora time.Time) error {
	hasta := ahora.Add(antesDeLaCita)
	citas, err1 := s.st.Citas(ctx, ahora, hasta)
	eventos, err2 := s.st.EventosGoogle(ctx, ahora, hasta)
	aviso := func(clave, inicio string) {
		t, err := time.Parse("2006-01-02T15:04", inicio)
		if err != nil || inicio <= ahora.Format("2006-01-02T15:04") {
			return
		}
		s.notificar(ctx, store.Aviso{Clave: clave + "-" + inicio, Tipo: "cita", Titulo: "Cita a las " + horaCorta(t), Texto: "Empieza en menos de media hora.", Ruta: "agenda/" + inicio[:10]})
	}
	for _, c := range citas {
		if c.Estado == "agendada" {
			aviso(fmt.Sprintf("cita-%d", c.ID), c.Inicio)
		}
	}
	for _, e := range eventos {
		if !e.TodoElDia {
			aviso("google-"+e.Clave, e.Inicio)
		}
	}
	return errors.Join(err1, err2)
}

func contar(n int, uno, varios string) string {
	if n == 1 {
		return "1 " + uno
	}
	return fmt.Sprintf("%d %s", n, varios)
}
