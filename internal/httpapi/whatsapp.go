package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/store"
)

// El servicio de WhatsApp corre aparte y solo lee. Aquí se le pide lo nuevo, se
// lee con la IA y queda como propuesta en Por revisar: nada se registra solo.

const esperaLectura = 2 * time.Minute

var clienteWA = &http.Client{Timeout: 40 * time.Second}

func (s *Server) SetWhatsApp(url string) { s.whatsapp = url }

func (s *Server) pedirWA(ctx context.Context, metodo, ruta string, cuerpo []byte) (*http.Response, error) {
	if s.whatsapp == "" {
		return nil, errors.New("el servicio de WhatsApp no está instalado")
	}
	req, err := http.NewRequestWithContext(ctx, metodo, s.whatsapp+ruta, bytes.NewReader(cuerpo))
	if err != nil {
		return nil, err
	}
	res, err := clienteWA.Do(req)
	if err != nil {
		slog.Warn("whatsapp", "ruta", ruta, "err", err)
		return nil, errors.New("el servicio de WhatsApp no responde: prueba en un minuto")
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, fmt.Errorf("el servicio de WhatsApp respondió %d", res.StatusCode)
	}
	return res, nil
}

// puenteWA pasa la petición de una socia al servicio y devuelve su estado.
func (s *Server) puenteWA(metodo, ruta string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cuerpo, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
		res, err := s.pedirWA(r.Context(), metodo, ruta, cuerpo)
		if err != nil {
			fail(w, http.StatusServiceUnavailable, err.Error())
			return
		}
		defer res.Body.Close()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store") // lleva el código para vincular
		io.Copy(w, io.LimitReader(res.Body, 1<<20))
	}
}

func (s *Server) mensajesWA(w http.ResponseWriter, r *http.Request) {
	p, err1 := s.st.WAPendientes(r.Context())
	v, err2 := s.st.WARevisados(r.Context())
	if err := errors.Join(err1, err2); err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"instalado": s.whatsapp != "", "pendientes": p, "revisados": v})
}

func (s *Server) resolverWA(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var in struct {
		Accion       string `json:"accion"`
		MovimientoID int64  `json:"movimiento_id"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	por := usuario(r).ID
	var err error
	switch in.Accion {
	case "descartar":
		err = s.st.WADescartar(r.Context(), id, por)
	case "ya_registrado":
		err = s.st.WAYaRegistrado(r.Context(), id, por, in.MovimientoID)
	case "reabrir":
		err = s.st.WAReabrir(r.Context(), id, por)
	default:
		err = errors.New("acción desconocida")
	}
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// SeguirWhatsApp trae y lee lo nuevo hasta que se apague el servidor.
func (s *Server) SeguirWhatsApp(ctx context.Context) {
	if s.whatsapp == "" {
		return
	}
	_, ultimo, _ := s.st.WANuevos(ctx, 0)
	for {
		if err := s.traerWA(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("whatsapp: traer", "err", err)
		}
		if err := s.leerWA(ctx, time.Now().Add(-esperaLectura)); err != nil && ctx.Err() == nil {
			slog.Warn("whatsapp: leer", "err", err)
		}
		if n, u, err := s.st.WANuevos(ctx, ultimo); err == nil && n > 0 {
			ultimo = u
			s.notificar(ctx, store.Aviso{Clave: fmt.Sprintf("grupo-%d", u), Tipo: "grupo", Titulo: contar(n, "mensaje de los grupos", "mensajes de los grupos") + " por revisar", Texto: "Llegó por WhatsApp.", Ruta: "conciliar", SoloSocias: true})
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(20 * time.Second):
		}
	}
}

func (s *Server) traerWA(ctx context.Context) error {
	var est struct {
		Serie string `json:"serie"`
	}
	if err := s.jsonWA(ctx, "/estado", &est); err != nil {
		return err
	}
	n, err := s.st.WACursor(ctx, est.Serie)
	if err != nil {
		return err
	}
	for {
		var lote struct {
			Serie    string           `json:"serie"`
			Mensajes []store.CambioWA `json:"mensajes"`
		}
		if err := s.jsonWA(ctx, fmt.Sprintf("/mensajes?despues=%d", n), &lote); err != nil {
			return err
		}
		if len(lote.Mensajes) == 0 || lote.Serie != est.Serie {
			return nil
		}
		for i := range lote.Mensajes {
			if m := &lote.Mensajes[i]; m.ConArchivo {
				if m.Archivo, err = s.guardarArchivoWA(ctx, *m); err != nil {
					return err
				}
			}
		}
		if err := s.st.WARecibir(ctx, lote.Serie, lote.Mensajes); err != nil {
			return err
		}
		n = lote.Mensajes[len(lote.Mensajes)-1].N
	}
}

func (s *Server) jsonWA(ctx context.Context, ruta string, v any) error {
	res, err := s.pedirWA(ctx, "GET", ruta, nil)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(v)
}

// guardarArchivoWA deja la foto junto a los demás comprobantes. El nombre sale
// del mensaje: si se repite la entrega, se escribe el mismo archivo.
func (s *Server) guardarArchivoWA(ctx context.Context, m store.CambioWA) (string, error) {
	ext, ok := imagenes[m.Mime]
	if !ok {
		return "", nil
	}
	res, err := s.pedirWA(ctx, "GET", fmt.Sprintf("/archivo/%d", m.N), nil)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 13<<20))
	if err != nil {
		return "", err
	}
	h := sha256.Sum256([]byte(m.Grupo + "/" + m.ID))
	nombre := time.Unix(m.TS, 0).In(s.loc).Format("20060102") + "-wa" + hex.EncodeToString(h[:12]) + ext
	return nombre, os.WriteFile(filepath.Join(s.uploads, nombre), b, 0o640)
}

func (s *Server) leerWA(ctx context.Context, hasta time.Time) error {
	if !s.lector.Activo() {
		return nil // sin IA los mensajes quedan pendientes y se registran a mano
	}
	ms, err := s.st.WAPorLeer(ctx, hasta)
	if err != nil {
		return err
	}
	for _, m := range ms {
		cerca, err := s.st.WAContexto(ctx, m)
		if err != nil {
			return err
		}
		var contexto []string
		for _, c := range cerca {
			t := c.Texto
			if t == "" {
				t = "[" + c.Tipo + "]"
			}
			contexto = append(contexto, c.Autor+": "+t)
		}
		var foto []byte
		if m.Archivo != "" && m.Mime != "image/heic" {
			if foto, err = os.ReadFile(filepath.Join(s.uploads, m.Archivo)); err != nil {
				return err
			}
		}
		l, err := s.lector.LeerMensaje(ctx, foto, m.Mime, m.GrupoNombre, m.Autor, m.Texto, contexto, m.Enviado.In(s.loc))
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Warn("whatsapp: no se pudo leer un mensaje", "id", m.ID, "err", err)
			if err := s.st.WAFallo(ctx, m.ID); err != nil {
				return err
			}
			continue
		}
		// Ante la duda, se muestra: una foto con valor nunca se esconde.
		mostrar := l.Clase != "otro" || (m.Archivo != "" && l.Monto > 0) || (m.Tipo == "foto" && m.Archivo == "")
		if err := s.st.WALeido(ctx, m, l, mostrar); err != nil {
			return err
		}
	}
	return nil
}
