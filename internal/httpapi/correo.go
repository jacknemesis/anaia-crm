package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/correo"
)

const horaAviso = 19 // 7 p. m., hora de Bogotá

func (s *Server) SetCorreo(b correo.Buzon, c *correo.Caja) { s.buzon, s.caja = b, c }

func (s *Server) enviar(ctx context.Context, para []string, asunto, texto string) error {
	c, ok, err := s.st.Correo(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("primero conecta el correo")
	}
	clave, err := s.caja.Descifrar(c.Clave)
	if err != nil {
		return err
	}
	return s.buzon.Enviar(clave, para, asunto, texto)
}

func (s *Server) verCorreo(w http.ResponseWriter, r *http.Request) {
	c, ok, err := s.st.Correo(r.Context())
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"buzon": s.buzon.Usuario, "conectado": ok, "aviso": c.Aviso, "destinatarios": c.Destinatarios})
}

// conectarCorreo guarda la contraseña del buzón solo si el servidor la acepta.
func (s *Server) conectarCorreo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Clave string `json:"clave"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	if in.Clave == "" || len(in.Clave) > 200 {
		fail(w, 400, "escribe la contraseña del buzón")
		return
	}
	if err := s.buzon.Probar(in.Clave); err != nil {
		slog.Warn("correo: conectar", "err", err)
		fail(w, 400, err.Error())
		return
	}
	if err := s.st.GuardarClaveCorreo(r.Context(), s.caja.Cifrar(in.Clave)); err != nil {
		failErr(w, err)
		return
	}
	s.verCorreo(w, r)
}

func (s *Server) desconectarCorreo(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DesconectarCorreo(r.Context()); err != nil {
		failErr(w, err)
		return
	}
	s.verCorreo(w, r)
}

func (s *Server) guardarAviso(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Aviso         bool   `json:"aviso"`
		Destinatarios string `json:"destinatarios"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	para, err := correo.Direcciones(in.Destinatarios)
	if err == nil && in.Aviso && len(para) == 0 {
		err = errors.New("escribe a qué correo llega el aviso")
	}
	if err == nil {
		err = s.st.GuardarAviso(r.Context(), in.Aviso, strings.Join(para, ", "))
	}
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	s.verCorreo(w, r)
}

func (s *Server) probarCorreo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Para string `json:"para"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	para, err := correo.Direcciones(in.Para)
	if err == nil {
		err = s.enviar(r.Context(), para, "Prueba del correo de Anaia", "Este es un correo de prueba. El envío desde "+s.buzon.Usuario+" funciona.\n")
	}
	if err != nil {
		slog.Warn("correo: prueba", "err", err)
		fail(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// SeguirAvisos manda el aviso diario de lo que falta por revisar. No lleva
// valores ni nombres: solo cuántos hay y el enlace para entrar.
func (s *Server) SeguirAvisos(ctx context.Context) {
	for {
		if err := s.avisar(ctx, time.Now().In(s.loc)); err != nil && ctx.Err() == nil {
			slog.Warn("correo: aviso", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Minute):
		}
	}
}

func (s *Server) avisar(ctx context.Context, ahora time.Time) error {
	if ahora.Hour() < horaAviso {
		return nil
	}
	n, err := s.st.WAContarPendientes(ctx)
	if err != nil || n == 0 {
		return err
	}
	c, ok, err := s.st.Correo(ctx)
	if err != nil || !ok || !c.Aviso {
		return err
	}
	para, err := correo.Direcciones(c.Destinatarios)
	if err != nil || len(para) == 0 {
		return err
	}
	// Se reserva antes de enviar: si el envío falla, no se repite cada 5 minutos.
	if toca, err := s.st.TomarAviso(ctx, ahora); err != nil || !toca {
		return err
	}
	que := fmt.Sprintf("%d gastos", n)
	if n == 1 {
		que = "1 gasto"
	}
	return s.enviar(ctx, para, "Anaia: "+que+" por revisar", "Hay "+que+" del grupo de WhatsApp por revisar.\n\nEntra a revisarlos: https://"+s.dominio+"/#/revisar\n")
}
