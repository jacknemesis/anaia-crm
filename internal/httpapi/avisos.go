package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"github.com/jacknemesis/anaia-crm/internal/store"
)

// Avisos: quedan en la app hasta que la persona los cierra y, si encendió las
// notificaciones en su equipo, también llegan con la app cerrada. No llevan
// valores ni nombres, porque pueden verse en la pantalla bloqueada.

// notificar guarda el aviso una sola vez y lo manda a los equipos.
func (s *Server) notificar(ctx context.Context, a store.Aviso) {
	nuevo, err := s.st.CrearAviso(ctx, a)
	if err != nil {
		slog.Warn("aviso", "err", err)
		return
	}
	if nuevo {
		go s.empujar(context.WithoutCancel(ctx), a, 0)
	}
}

func (s *Server) verAvisos(w http.ResponseWriter, r *http.Request) {
	xs, err := s.st.Avisos(r.Context(), usuario(r))
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, xs)
}

// marcarAvisos: {id} marca uno; {hasta} marca todos los que ya se mostraron.
func (s *Server) marcarAvisos(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID, Hasta int64 }
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	id := in.Hasta
	if in.ID > 0 {
		id = in.ID
	}
	if err := s.st.VerAvisos(r.Context(), usuario(r).ID, id, in.ID > 0); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- push ----------

// servicioPush: solo los servicios de Google, Apple, Mozilla y Microsoft. Sin
// esto, cualquiera con sesión haría que el servidor llame a otra dirección.
func servicioPush(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" || len(endpoint) > 1000 {
		return false
	}
	h := strings.ToLower(u.Hostname())
	google := h == "fcm.googleapis.com" || (strings.HasSuffix(h, ".google.com") && strings.HasPrefix(u.Path, "/fcm/send/")) // Chrome reparte entre los dos
	return google || h == "updates.push.services.mozilla.com" ||
		strings.HasSuffix(h, ".push.apple.com") || strings.HasSuffix(h, ".notify.windows.com")
}

func (s *Server) llavePush(ctx context.Context) (publica, privada string, err error) {
	publica, cifrada, err := s.st.LlavePush(ctx, func() (string, []byte, error) {
		priv, pub, err := webpush.GenerateVAPIDKeys()
		return pub, s.caja.Cifrar(priv), err
	})
	if err == nil {
		privada, err = s.caja.Descifrar(cifrada)
	}
	return
}

func (s *Server) verPush(w http.ResponseWriter, r *http.Request) {
	pub, _, err := s.llavePush(r.Context())
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"llave": pub})
}

type suscripcion struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

func (s *Server) activarPush(w http.ResponseWriter, r *http.Request) {
	var in suscripcion
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	if !s.pushPermitido(in.Endpoint) || in.Keys.P256dh == "" || len(in.Keys.P256dh) > 120 || in.Keys.Auth == "" || len(in.Keys.Auth) > 60 {
		fail(w, 400, "este navegador no usa un servicio de notificaciones conocido")
		return
	}
	if err := s.st.GuardarEquipo(r.Context(), usuario(r).ID, store.EquipoPush{Endpoint: in.Endpoint, P256dh: in.Keys.P256dh, Auth: in.Keys.Auth}); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) quitarPush(w http.ResponseWriter, r *http.Request) {
	var in suscripcion
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	if err := s.st.QuitarEquipo(r.Context(), in.Endpoint); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) probarPush(w http.ResponseWriter, r *http.Request) {
	n := s.empujar(r.Context(), store.Aviso{Clave: "prueba", Titulo: "Anaia", Texto: "Las notificaciones funcionan en este equipo.", Ruta: "avisos"}, usuario(r).ID)
	if n == 0 {
		fail(w, 502, "no se pudo entregar la prueba: apaga y vuelve a encender las notificaciones en este equipo")
		return
	}
	writeJSON(w, 200, map[string]int{"equipos": n})
}

var clientePush = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// empujar entrega a los equipos y devuelve a cuántos llegó. solo > 0 limita a
// una persona.
func (s *Server) empujar(ctx context.Context, a store.Aviso, solo int64) int {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	xs, err := s.st.EquiposPara(ctx, a.SoloSocias, a.Autor, solo)
	if err != nil || len(xs) == 0 {
		return 0
	}
	pub, priv, err := s.llavePush(ctx)
	if err != nil {
		slog.Warn("push: llave", "err", err)
		return 0
	}
	quien := "no-reply@anaiaspa.com"
	if s.dominio != "" {
		quien = "https://" + s.dominio
	}
	cuerpo, _ := json.Marshal(map[string]string{"titulo": a.Titulo, "texto": a.Texto, "ruta": a.Ruta, "clave": a.Clave})
	bien := 0
	for _, e := range xs {
		res, err := webpush.SendNotificationWithContext(ctx, cuerpo, &webpush.Subscription{Endpoint: e.Endpoint, Keys: webpush.Keys{P256dh: e.P256dh, Auth: e.Auth}},
			&webpush.Options{HTTPClient: s.clientePush, Subscriber: quien, VAPIDPublicKey: pub, VAPIDPrivateKey: priv, TTL: 12 * 3600, Urgency: webpush.UrgencyHigh})
		if err != nil {
			slog.Warn("push: envío", "equipo", e.ID, "err", "sin respuesta del servicio")
			continue
		}
		io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
		res.Body.Close()
		switch {
		case res.StatusCode < 300:
			bien++
		case res.StatusCode == 404 || res.StatusCode == 410: // ya no existe: desinstaló o quitó el permiso
			s.st.QuitarEquipo(ctx, e.Endpoint)
		default:
			slog.Warn("push: rechazado", "equipo", e.ID, "codigo", strconv.Itoa(res.StatusCode))
		}
	}
	return bien
}
