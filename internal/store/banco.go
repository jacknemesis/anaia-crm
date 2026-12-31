package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/alertas"
	"github.com/jacknemesis/anaia-crm/internal/contable"
)

// Movimientos vistos en el banco (alertas de Bancolombia y Bold) y su cruce
// con lo registrado. Las entradas por ventas se comparan por día contra el
// cierre del turno; las salidas se emparejan una a una con los gastos.

var ErrLineaRepetida = errors.New("esa alerta ya estaba cargada")

type LineaBanco struct {
	ID          int64     `json:"id"`
	Cuenta      string    `json:"cuenta"`
	CuentaClave string    `json:"cuenta_clave"`
	Sentido     int       `json:"sentido"`
	Monto       int64     `json:"monto"`
	FechaHora   time.Time `json:"fecha_hora"`
	Fecha       string    `json:"fecha"`
	ConHora     bool      `json:"con_hora"` // alertas sí; extractos solo traen el día
	Origen      string    `json:"origen"`
	Contraparte string    `json:"contraparte"`
	Tipo        string    `json:"tipo"`
	Estado      string    `json:"estado"` // por_revisar | emparejada | venta_dia | ignorada
	Movimiento  *int64    `json:"movimiento_id"`
	Sugerida    *int64    `json:"categoria_sugerida"`
}

// GuardarAlerta inserta la línea (sin duplicar) y corre el cruce.
func (s *Store) GuardarAlerta(ctx context.Context, l alertas.Linea, origen string) (int64, error) {
	estado := "por_revisar"
	if l.Sentido > 0 {
		estado = "venta_dia"
	}
	// Si ese movimiento ya entró con un extracto, la alerta se le suma a esa
	// línea en vez de crear otra: la plata se movió una sola vez.
	ya, err := s.sumarAlExtracto(ctx, l)
	if ya > 0 || err != nil {
		return ya, err
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO extracto_linea
		(cuenta_id,fecha,descripcion,monto,sentido,fecha_hora,contraparte,tipo,referencia,origen,huella,estado_match)
		SELECT id,?,?,?,?,?,?,?,?,?,?,? FROM cuenta WHERE clave=?`,
		l.FechaHora.Format("2006-01-02"), strings.TrimSpace(l.Tipo+" "+l.Contraparte), l.Monto, l.Sentido,
		l.FechaHora.Format("2006-01-02 15:04:05"), l.Contraparte, l.Tipo, l.Referencia, origen, l.Huella, estado, l.Cuenta)
	if err != nil {
		if strings.Contains(err.Error(), "Duplicate") {
			return 0, ErrLineaRepetida
		}
		return 0, err
	}
	id, _ := res.LastInsertId()
	if id == 0 {
		return 0, errors.New("la cuenta de la alerta no existe en la plataforma")
	}
	return id, s.Conciliar(ctx)
}

// sumarAlExtracto busca una línea de extracto de la misma cuenta, dirección,
// valor y día que no tenga alerta. La marca con la huella de la alerta y guarda
// la del extracto aparte, para que ninguna de las dos se vuelva a cargar.
func (s *Store) sumarAlExtracto(ctx context.Context, l alertas.Linea) (int64, error) {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM extracto_linea WHERE huella=?`, l.Huella).Scan(&n); err != nil {
		return 0, err
	}
	if n > 0 {
		return 0, ErrLineaRepetida
	}
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT e.id FROM extracto_linea e JOIN cuenta c ON c.id=e.cuenta_id
		WHERE c.clave=? AND e.sentido=? AND e.monto=? AND e.fecha=? AND e.origen LIKE 'extracto%' AND e.huella_extracto IS NULL
		ORDER BY e.id LIMIT 1`, l.Cuenta, l.Sentido, l.Monto, l.FechaHora.Format("2006-01-02")).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE extracto_linea SET huella_extracto=huella, huella=?, fecha_hora=? WHERE id=? AND huella_extracto IS NULL`,
		l.Huella, l.FechaHora.Format("2006-01-02 15:04:05"), id)
	return id, err
}

// Conciliar empareja lo que vio el banco (salidas, y entradas que no son
// ventas del día) con movimientos registrados de la misma cuenta, misma
// dirección, mismo valor y fecha cercana (±3 días), sin repetir parejas.
func (s *Store) Conciliar(ctx context.Context) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,cuenta_id,monto,fecha,sentido FROM extracto_linea
		WHERE estado_match='por_revisar' AND movimiento_id IS NULL`)
	if err != nil {
		return err
	}
	type l struct {
		id, cuenta, monto int64
		fecha             time.Time
		sentido           int
	}
	var pend []l
	for rows.Next() {
		var x l
		if err := rows.Scan(&x.id, &x.cuenta, &x.monto, &x.fecha, &x.sentido); err != nil {
			rows.Close()
			return err
		}
		pend = append(pend, x)
	}
	rows.Close()
	for _, x := range pend {
		var mov int64
		err := s.DB.QueryRowContext(ctx, `SELECT m.id FROM movimiento m
			WHERE m.cuenta_id=? AND m.signo=? AND m.monto=? AND m.fecha_pago BETWEEN ? AND ?
			AND NOT EXISTS (SELECT 1 FROM extracto_linea e WHERE e.movimiento_id=m.id)
			ORDER BY ABS(DATEDIFF(m.fecha_pago, ?)), m.id LIMIT 1`,
			x.cuenta, x.sentido, x.monto, x.fecha.AddDate(0, 0, -3).Format("2006-01-02"), x.fecha.AddDate(0, 0, 3).Format("2006-01-02"), x.fecha.Format("2006-01-02")).Scan(&mov)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE extracto_linea SET movimiento_id=?, estado_match='emparejada' WHERE id=?`, mov, x.id); err != nil {
			return err
		}
		s.DB.ExecContext(ctx, `UPDATE movimiento SET estado='conciliado' WHERE id=? AND estado<>'validado'`, mov)
	}
	return nil
}

// LineasBanco lista lo visto en el banco en un mes, con categoría sugerida
// para las salidas que nadie registró (p. ej. ENEL → Luz).
func (s *Store) LineasBanco(ctx context.Context, mes contable.Mes) ([]LineaBanco, error) {
	desde := mes.Inicio()
	rows, err := s.DB.QueryContext(ctx, `SELECT e.id,c.nombre,c.clave,e.sentido,e.monto,COALESCE(e.fecha_hora,e.fecha),DATE_FORMAT(e.fecha,'%Y-%m-%d'),e.fecha_hora IS NOT NULL,e.origen,e.contraparte,e.tipo,e.estado_match,e.movimiento_id,
		(SELECT r.categoria_id FROM regla_auto r WHERE r.categoria_id IS NOT NULL AND UPPER(e.contraparte) LIKE CONCAT('%',r.patron_texto,'%') LIMIT 1)
		FROM extracto_linea e JOIN cuenta c ON c.id=e.cuenta_id
		WHERE e.fecha>=? AND e.fecha<? ORDER BY e.fecha DESC, e.id DESC`, desde.Format("2006-01-02"), desde.AddDate(0, 1, 0).Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LineaBanco{}
	for rows.Next() {
		var x LineaBanco
		var mov, sug sql.NullInt64
		if err := rows.Scan(&x.ID, &x.Cuenta, &x.CuentaClave, &x.Sentido, &x.Monto, &x.FechaHora, &x.Fecha, &x.ConHora, &x.Origen, &x.Contraparte, &x.Tipo, &x.Estado, &mov, &sug); err != nil {
			return nil, err
		}
		if mov.Valid {
			x.Movimiento = &mov.Int64
		}
		if sug.Valid {
			x.Sugerida = &sug.Int64
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// DiaBanco compara, por día y cuenta, las ventas que reportó el turno con
// el dinero que el banco avisó que entró. Una diferencia puede ser una alerta
// que no llegó, un pago que no entró (p. ej. un QR cambiado) o un error de cierre.
type DiaBanco struct {
	Fecha      string `json:"fecha"`
	Cuenta     string `json:"cuenta"`
	Reportado  int64  `json:"reportado"`
	Banco      int64  `json:"banco"`
	Diferencia int64  `json:"diferencia"`
}

func (s *Store) ComparacionDias(ctx context.Context, mes contable.Mes) ([]DiaBanco, error) {
	desde, hasta := mes.Inicio().Format("2006-01-02"), mes.Siguiente().Inicio().Format("2006-01-02")
	rows, err := s.DB.QueryContext(ctx, `
		SELECT f, nombre, SUM(rep), SUM(ban) FROM (
		  SELECT DATE_FORMAT(m.fecha_pago,'%Y-%m-%d') f, c.nombre, m.monto rep, 0 ban
		    FROM movimiento m JOIN cuenta c ON c.id=m.cuenta_id
		    WHERE m.tipo IN ('venta','abono') AND c.clave IN ('bancolombia','bold_datafono') AND m.fecha_pago>=? AND m.fecha_pago<?
		  UNION ALL
		  SELECT DATE_FORMAT(e.fecha,'%Y-%m-%d'), c.nombre, 0, e.monto
		    FROM extracto_linea e JOIN cuenta c ON c.id=e.cuenta_id
		    WHERE e.estado_match='venta_dia' AND e.sentido>0 AND e.fecha>=? AND e.fecha<?
		) t GROUP BY f, nombre HAVING SUM(ban) > 0 OR SUM(rep) > 0 ORDER BY f DESC, nombre`, desde, hasta, desde, hasta)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DiaBanco{}
	for rows.Next() {
		var d DiaBanco
		if err := rows.Scan(&d.Fecha, &d.Cuenta, &d.Reportado, &d.Banco); err != nil {
			return nil, err
		}
		d.Diferencia = d.Banco - d.Reportado
		out = append(out, d)
	}
	return out, rows.Err()
}

// ResolverLinea crea el movimiento que faltaba a partir de una línea del banco,
// o la marca como ignorada (p. ej. una entrada que no es venta).
func (s *Store) ResolverLinea(ctx context.Context, id int64, accion string, m NuevoMovimiento) error {
	var cuentaID, monto int64
	var sentido int
	var fecha time.Time
	var contraparte, estado string
	if err := s.DB.QueryRowContext(ctx, `SELECT cuenta_id,monto,sentido,fecha,contraparte,estado_match FROM extracto_linea WHERE id=?`, id).
		Scan(&cuentaID, &monto, &sentido, &fecha, &contraparte, &estado); err != nil {
		return ErrNoExiste
	}
	if accion == "ignorar" {
		_, err := s.DB.ExecContext(ctx, `UPDATE extracto_linea SET estado_match='ignorada' WHERE id=?`, id)
		return err
	}
	if accion == "soltar" {
		return s.soltarLinea(ctx, id)
	}
	if estado == "emparejada" {
		return errors.New("esa línea ya está emparejada")
	}
	m.CuentaID, m.Monto, m.FechaPago = cuentaID, monto, fecha
	if m.Descripcion == "" {
		m.Descripcion = contraparte
	}
	if sentido < 0 && m.Tipo.SignoCuenta() > 0 || sentido > 0 && m.Tipo.SignoCuenta() < 0 {
		return errors.New("el tipo elegido no coincide con la dirección del movimiento")
	}
	movID, err := s.Registrar(ctx, m)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE extracto_linea SET movimiento_id=?, estado_match='emparejada' WHERE id=?`, movID, id)
	return err
}

// soltarLinea deshace una pareja (o un "ya revisado") para corregirla. El
// movimiento no se toca: solo deja de figurar como conciliado.
func (s *Store) soltarLinea(ctx context.Context, id int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var mov sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT movimiento_id FROM extracto_linea WHERE id=? AND estado_match IN ('emparejada','ignorada') FOR UPDATE`, id).Scan(&mov); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("ese movimiento del banco ya está por resolver")
		}
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE extracto_linea SET movimiento_id=NULL, estado_match='por_revisar' WHERE id=?`, id); err != nil {
		return err
	}
	if mov.Valid {
		if _, err := tx.ExecContext(ctx, `UPDATE movimiento SET estado='pendiente' WHERE id=? AND estado='conciliado'`, mov.Int64); err != nil {
			return err
		}
	}
	return tx.Commit()
}
