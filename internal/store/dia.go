package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/contable"
)

// Cierre del día del turno: reemplaza el mensaje diario al grupo
// Administrativo. Las ventas se toman por método de pago tal como las da
// Fresha; los canjes de tarjeta regalo se anotan aparte porque no es plata
// que entre ese día.

type SalidaCaja struct {
	Descripcion string `json:"descripcion"`
	Monto       int64  `json:"monto"`
	Tipo        string `json:"tipo"`
}

type PrepDia struct {
	Fecha        string       `json:"fecha"`
	SaldoInicial int64        `json:"saldo_inicial"`
	Salidas      []SalidaCaja `json:"salidas"`
	TotalSalidas int64        `json:"total_salidas"`
	Entradas     int64        `json:"entradas"` // plata que entró a caja ese día fuera de las ventas
	DetalleEntradas []SalidaCaja `json:"detalle_entradas"`
	Cerrado      *CierreDia   `json:"cerrado,omitempty"`
}

type CierreDia struct {
	Fecha             string `json:"fecha"`
	Usuario           string `json:"usuario"`
	VentasEfectivo    int64  `json:"ventas_efectivo"`
	VentasBancolombia int64  `json:"ventas_bancolombia"`
	VentasDatafono    int64  `json:"ventas_datafono"`
	CanjesRegalo      int64  `json:"canjes_regalo"`
	Citas             int    `json:"citas"`
	Esperado          int64  `json:"esperado"`
	Contado           int64  `json:"contado"`
	Diferencia        int64  `json:"diferencia"`
	Nota              string `json:"nota"`
}

type EntradaDia struct {
	Fecha             time.Time
	VentasEfectivo    int64
	VentasBancolombia int64
	VentasDatafono    int64
	CanjesRegalo      int64
	Citas             int
	Contado           int64
	Nota              string
}

var ErrDiaCerrado = errors.New("ese día ya tiene cierre; si hay que corregirlo, regístralo como ajuste")

func (s *Store) cierreDe(ctx context.Context, fecha string) (*CierreDia, error) {
	var c CierreDia
	err := s.DB.QueryRowContext(ctx, `SELECT DATE_FORMAT(a.fecha,'%Y-%m-%d'),u.nombre,a.ventas_efectivo,a.ventas_bancolombia,a.ventas_datafono,
		a.canjes_regalo,a.citas,a.esperado,a.contado,a.diferencia,a.nota
		FROM arqueo_caja a JOIN usuario u ON u.id=a.usuario_id WHERE a.fecha=? ORDER BY a.id DESC LIMIT 1`, fecha).
		Scan(&c.Fecha, &c.Usuario, &c.VentasEfectivo, &c.VentasBancolombia, &c.VentasDatafono, &c.CanjesRegalo, &c.Citas, &c.Esperado, &c.Contado, &c.Diferencia, &c.Nota)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &c, err
}

// PrepararDia arma lo que el turno necesita para cerrar: cuánto había en caja
// y qué salió de la caja ese día (gastos, vales, recojos).
func (s *Store) PrepararDia(ctx context.Context, fecha time.Time) (PrepDia, error) {
	f := fecha.Format("2006-01-02")
	p := PrepDia{Fecha: f, Salidas: []SalidaCaja{}, DetalleEntradas: []SalidaCaja{}}
	var err error
	if p.Cerrado, err = s.cierreDe(ctx, f); err != nil {
		return p, err
	}
	// Lo que había al abrir es el último conteo real de la caja antes de este
	// día (el cierre del turno o un arqueo de una socia). Si nunca se ha
	// contado, se toma el saldo de la caja según los registros.
	err = s.DB.QueryRowContext(ctx, `SELECT sr.monto FROM saldo_real sr JOIN cuenta c ON c.id=sr.cuenta_id
		WHERE c.clave='caja' AND sr.fecha<? ORDER BY sr.fecha DESC, sr.id DESC LIMIT 1`, f).Scan(&p.SaldoInicial)
	if errors.Is(err, sql.ErrNoRows) {
		err = s.DB.QueryRowContext(ctx, `SELECT c.saldo_inicial + COALESCE((SELECT SUM(m.signo*m.monto) FROM movimiento m
			WHERE m.cuenta_id=c.id AND m.fecha_pago<?),0) FROM cuenta c WHERE c.clave='caja'`, f).Scan(&p.SaldoInicial)
	}
	if err != nil {
		return p, err
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT COALESCE(NULLIF(m.descripcion,''), g.nombre, m.tipo), m.monto, m.tipo, m.signo
		FROM movimiento m JOIN cuenta c ON c.id=m.cuenta_id LEFT JOIN categoria_gasto g ON g.id=m.categoria_id
		WHERE c.clave='caja' AND m.fecha_pago=? AND NOT (m.tipo IN ('venta','abono') AND m.descripcion='Cierre del día')
		ORDER BY m.id`, f)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var x SalidaCaja
		var signo int
		if err := rows.Scan(&x.Descripcion, &x.Monto, &x.Tipo, &signo); err != nil {
			return p, err
		}
		if signo < 0 {
			p.Salidas = append(p.Salidas, x)
			p.TotalSalidas += x.Monto
		} else {
			p.Entradas += x.Monto
			p.DetalleEntradas = append(p.DetalleEntradas, x)
		}
	}
	return p, rows.Err()
}

// GuardarDia registra las ventas del día por cuenta y el conteo de la caja.
func (s *Store) GuardarDia(ctx context.Context, e EntradaDia, por int64) (CierreDia, error) {
	f := e.Fecha.Format("2006-01-02")
	mes := contable.MesDe(e.Fecha)
	if cerrado, err := s.MesCerrado(ctx, mes); err != nil {
		return CierreDia{}, err
	} else if cerrado {
		return CierreDia{}, ErrMesCerrado
	}
	if e.VentasEfectivo < 0 || e.VentasBancolombia < 0 || e.VentasDatafono < 0 || e.CanjesRegalo < 0 || e.Contado < 0 {
		return CierreDia{}, errors.New("los valores no pueden ser negativos")
	}
	p, err := s.PrepararDia(ctx, e.Fecha)
	if err != nil {
		return CierreDia{}, err
	}
	if p.Cerrado != nil {
		return CierreDia{}, ErrDiaCerrado
	}
	esperado := p.SaldoInicial + e.VentasEfectivo + p.Entradas - p.TotalSalidas
	dif := e.Contado - esperado
	if dif != 0 && e.Nota == "" {
		return CierreDia{}, fmt.Errorf("la caja no cuadra por %s: escribe en la nota qué pasó", pesos(dif))
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return CierreDia{}, err
	}
	defer tx.Rollback()
	for clave, monto := range map[string]int64{"caja": e.VentasEfectivo, "bancolombia": e.VentasBancolombia, "bold_datafono": e.VentasDatafono} {
		if monto == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO movimiento(tipo,cuenta_id,monto,signo,fecha_pago,mes_contable,descripcion,registrado_por)
			SELECT 'venta', id, ?, 1, ?, ?, 'Cierre del día', ? FROM cuenta WHERE clave=?`, monto, f, string(mes), por, clave); err != nil {
			return CierreDia{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO arqueo_caja(fecha,usuario_id,saldo_inicial,ventas_efectivo,vales,esperado,contado,diferencia,nota,
		ventas_bancolombia,ventas_datafono,canjes_regalo,citas) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		f, por, p.SaldoInicial, e.VentasEfectivo, p.TotalSalidas-p.Entradas, esperado, e.Contado, dif, e.Nota,
		e.VentasBancolombia, e.VentasDatafono, e.CanjesRegalo, e.Citas); err != nil {
		return CierreDia{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO saldo_real(cuenta_id,fecha,monto,origen,registrado_por)
		SELECT id,?,?,'arqueo',? FROM cuenta WHERE clave='caja'`, f, e.Contado, por); err != nil {
		return CierreDia{}, err
	}
	if err := tx.Commit(); err != nil {
		return CierreDia{}, err
	}
	c, err := s.cierreDe(ctx, f)
	if err != nil || c == nil {
		return CierreDia{}, err
	}
	return *c, nil
}

// CierresDia lista los últimos cierres del turno.
func (s *Store) CierresDia(ctx context.Context, limite int) ([]CierreDia, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DATE_FORMAT(a.fecha,'%Y-%m-%d'),u.nombre,a.ventas_efectivo,a.ventas_bancolombia,a.ventas_datafono,
		a.canjes_regalo,a.citas,a.esperado,a.contado,a.diferencia,a.nota
		FROM arqueo_caja a JOIN usuario u ON u.id=a.usuario_id ORDER BY a.fecha DESC, a.id DESC LIMIT ?`, limite)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CierreDia{}
	for rows.Next() {
		var c CierreDia
		if err := rows.Scan(&c.Fecha, &c.Usuario, &c.VentasEfectivo, &c.VentasBancolombia, &c.VentasDatafono, &c.CanjesRegalo, &c.Citas, &c.Esperado, &c.Contado, &c.Diferencia, &c.Nota); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---------- PIN ----------

func (s *Store) RequierePIN(ctx context.Context) bool {
	var v string
	s.DB.QueryRowContext(ctx, `SELECT valor FROM config WHERE clave='requiere_pin'`).Scan(&v)
	return v == "true"
}

// ActivarPIN enciende o apaga el PIN. Para encenderlo, todas las personas
// activas deben tener un PIN propio puesto desde Ajustes.
func (s *Store) ActivarPIN(ctx context.Context, activo bool) error {
	if activo {
		var faltan []string
		rows, err := s.DB.QueryContext(ctx, `SELECT nombre FROM usuario WHERE activo AND NOT pin_definido ORDER BY nombre`)
		if err != nil {
			return err
		}
		for rows.Next() {
			var n string
			rows.Scan(&n)
			faltan = append(faltan, n)
		}
		rows.Close()
		if len(faltan) > 0 {
			return fmt.Errorf("antes de pedir PIN, ponle uno a: %s", strings.Join(faltan, ", "))
		}
	}
	v := "false"
	if activo {
		v = "true"
	}
	return s.GuardarConfig(ctx, "requiere_pin", v)
}
