package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/fresha"
	"github.com/jacknemesis/anaia-crm/internal/store"
)

func (s *Server) informeFresha(r *http.Request) (fresha.Informe, error) {
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		return fresha.Informe{}, errors.New("el archivo pesa más de 20 MB")
	}
	f, _, err := r.FormFile("archivo")
	if err != nil {
		return fresha.Informe{}, errors.New("falta el archivo de Fresha")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 20<<20))
	if err != nil {
		return fresha.Informe{}, err
	}
	i, err := fresha.Leer(b)
	if err == nil && i.Hasta > s.hoy().Format("2006-01-02") {
		err = errors.New("el informe trae pagos con fecha futura: revisa el formato de las fechas")
	}
	return i, err
}

// leerFresha muestra lo que trae el archivo, sin guardar nada.
func (s *Server) leerFresha(w http.ResponseWriter, r *http.Request) {
	i, err := s.informeFresha(r)
	if err != nil {
		fail(w, 422, err.Error())
		return
	}
	n, total, err := s.st.FreshaGuardado(r.Context(), i.Desde, i.Hasta)
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"informe": i, "antes": map[string]any{"pagos": n, "total": total}})
}

func (s *Server) guardarFresha(w http.ResponseWriter, r *http.Request) {
	i, err := s.informeFresha(r)
	if err != nil {
		fail(w, 422, err.Error())
		return
	}
	u := usuario(r)
	if err := s.st.GuardarFresha(r.Context(), i, u.ID); err != nil {
		failErr(w, err)
		return
	}
	s.notificar(r.Context(), store.Aviso{Clave: "fresha-" + strconv.FormatInt(time.Now().UnixNano(), 36), Tipo: "banco", Titulo: "Informe de Fresha al día",
		Texto: "Ya se comparó con las ventas registradas.", Ruta: "conciliar/fresha", SoloSocias: true, Autor: u.ID})
	writeJSON(w, 201, map[string]string{"desde": i.Desde, "hasta": i.Hasta})
}

func (s *Server) verFresha(w http.ResponseWriter, r *http.Request) {
	mes, err := s.mes(r, r.URL.Query().Get("mes"))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	m, err := s.st.Fresha(r.Context(), mes, s.hoy())
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, m)
}

func (s *Server) pagosFresha(w http.ResponseWriter, r *http.Request) {
	ps, err := s.st.FreshaPagos(r.Context(), r.URL.Query().Get("fecha"), r.URL.Query().Get("cuenta"))
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 200, ps)
}

func (s *Server) aprobarFresha(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Fecha   string `json:"fecha"`
		Cuenta  string `json:"cuenta"`
		Destino string `json:"destino"`
		Monto   int64  `json:"monto"`
	}
	if err := decode(r, &in); err != nil {
		failErr(w, err)
		return
	}
	fecha, err := time.Parse("2006-01-02", in.Fecha)
	if err != nil {
		fail(w, 400, "fecha inválida")
		return
	}
	id, err := s.st.AprobarFresha(r.Context(), fecha, in.Cuenta, in.Destino, in.Monto, usuario(r).ID, s.hoy())
	if err != nil {
		failErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]int64{"id": id})
}
