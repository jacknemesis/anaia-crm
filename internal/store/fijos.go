package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/contable"
)

// Fijo es un pago que se repite cada mes: el arriendo (categoría con
// monto_fijo) y el sueldo de cada socia (vales por cupo, el tope es el sueldo).
type Fijo struct {
	CategoriaID int64  `json:"categoria_id"`
	Nombre      string `json:"nombre"`
	Monto       int64  `json:"monto"`
	Pagado      int64  `json:"pagado"`
	Pendiente   int64  `json:"pendiente"`
	Sueldo      bool   `json:"sueldo"`
}

// Fijos dice, para un mes, cuánto se ha pagado de cada fijo y cuánto falta.
func (s *Store) Fijos(ctx context.Context, mes contable.Mes) ([]Fijo, error) {
	cats, err := s.Categorias(ctx)
	if err != nil {
		return nil, err
	}
	out := []Fijo{}
	for _, c := range cats {
		if !c.Activa {
			continue
		}
		f := Fijo{CategoriaID: c.ID, Nombre: c.Nombre}
		switch {
		case c.ReglaMes == contable.PorCupo && c.TopeMensual != nil && *c.TopeMensual > 0:
			f.Monto, f.Sueldo = *c.TopeMensual, true
			f.Nombre = "Sueldo " + strings.TrimSpace(strings.TrimPrefix(c.Nombre, "Vales"))
		case c.MontoFijo != nil && *c.MontoFijo > 0:
			f.Monto = *c.MontoFijo
		default:
			continue
		}
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN tipo='reintegro' THEN -monto ELSE monto END),0)
			FROM movimiento WHERE categoria_id=? AND mes_contable=? AND tipo IN ('gasto','causacion','reintegro')`,
			c.ID, string(mes)).Scan(&f.Pagado); err != nil {
			return nil, err
		}
		f.Pendiente = max(0, f.Monto-f.Pagado)
		out = append(out, f)
	}
	return out, nil
}

// PorPagar es lo causado en cierres anteriores que todavía no se ha pagado,
// por categoría.
func (s *Store) PorPagar(ctx context.Context) (map[int64]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT categoria_id, SUM(CASE WHEN tipo='causacion' THEN monto ELSE -monto END)
		FROM movimiento WHERE tipo IN ('causacion','pago_pendiente') AND categoria_id IS NOT NULL GROUP BY categoria_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var id, n int64
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		if n > 0 {
			out[id] = n
		}
	}
	return out, rows.Err()
}

// cupoVale arma los meses a los que puede ir un vale (el anterior si sigue
// abierto, y el del pago) y cuánto se ha usado del sueldo en cada uno. Si
// quien registra fija el mes, el vale solo puede ir a ese mes.
func (s *Store) cupoVale(ctx context.Context, c Categoria, actual, fijo contable.Mes) ([]contable.Mes, map[contable.Mes]int64, error) {
	opciones := []contable.Mes{actual.Anterior(), actual}
	if fijo != "" {
		opciones = []contable.Mes{fijo}
	}
	var candidatos []contable.Mes
	for _, mes := range opciones {
		if mes < s.mesArranque(ctx) {
			continue
		}
		cerrado, err := s.MesCerrado(ctx, mes)
		if err != nil {
			return nil, nil, err
		}
		if !cerrado {
			candidatos = append(candidatos, mes)
		}
	}
	if len(candidatos) == 0 {
		return nil, nil, ErrMesCerrado
	}
	usado := map[contable.Mes]int64{}
	for _, mes := range candidatos {
		var n int64
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(monto),0) FROM movimiento WHERE categoria_id=? AND mes_contable=? AND tipo='gasto'`, c.ID, string(mes)).Scan(&n); err != nil {
			return nil, nil, err
		}
		usado[mes] = n
	}
	return candidatos, usado, nil
}

// CupoVale es lo que el registro rápido muestra antes de guardar un vale.
type CupoVale struct {
	CategoriaID int64        `json:"categoria_id"`
	Disponible  int64        `json:"disponible"`  // lo que queda del sueldo en los meses abiertos
	PorPagar    int64        `json:"por_pagar"`   // sueldo de un mes cerrado que falta sacar
	Meses       []contable.Mes `json:"meses"`
}

func (s *Store) CuposVales(ctx context.Context, hoy time.Time) ([]CupoVale, error) {
	cats, err := s.Categorias(ctx)
	if err != nil {
		return nil, err
	}
	pend, err := s.PorPagar(ctx)
	if err != nil {
		return nil, err
	}
	out := []CupoVale{}
	for _, c := range cats {
		if c.ReglaMes != contable.PorCupo || c.TopeMensual == nil || !c.Activa {
			continue
		}
		cv := CupoVale{CategoriaID: c.ID, PorPagar: pend[c.ID]}
		meses, usado, err := s.cupoVale(ctx, c, contable.MesDe(hoy), "")
		if err != nil && !errors.Is(err, ErrMesCerrado) {
			return nil, err
		}
		for _, m := range meses {
			cv.Disponible += max(0, *c.TopeMensual-usado[m])
		}
		cv.Meses = meses
		out = append(out, cv)
	}
	return out, nil
}

// GuardarMontoFijo fija (o quita, con 0) lo que se paga cada mes en una categoría.
func (s *Store) GuardarMontoFijo(ctx context.Context, categoriaID, monto int64) error {
	if monto < 0 {
		return errors.New("el valor no puede ser negativo")
	}
	var v any = monto
	if monto == 0 {
		v = nil
	}
	r, err := s.DB.ExecContext(ctx, `UPDATE categoria_gasto SET monto_fijo=? WHERE id=?`, v, categoriaID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		var x int
		if s.DB.QueryRowContext(ctx, `SELECT 1 FROM categoria_gasto WHERE id=?`, categoriaID).Scan(&x) != nil {
			return ErrNoExiste
		}
	}
	return nil
}

// MesAbierto es el mes más antiguo sin cerrar desde el arranque: el que toca
// cerrar. Nunca pasa del mes en curso.
func (s *Store) MesAbierto(ctx context.Context, hoy time.Time) (contable.Mes, error) {
	actual := contable.MesDe(hoy)
	m := s.mesArranque(ctx)
	if m == "" || m > actual {
		return actual, nil
	}
	for m < actual {
		cerrado, err := s.MesCerrado(ctx, m)
		if err != nil {
			return "", err
		}
		if !cerrado {
			return m, nil
		}
		m = m.Siguiente()
	}
	return actual, nil
}
