package store

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/contable"
	"github.com/jacknemesis/anaia-crm/internal/fresha"
)

// Fresha frente a lo registrado, por día y cuenta. Comparar no crea ni cambia
// movimientos: una venta solo entra cuando una socia la aprueba.

type DiaFresha struct {
	Fecha      string `json:"fecha"`
	Cuenta     string `json:"cuenta"` // clave de la cuenta, u otros
	Fresha     int64  `json:"fresha"`
	Registrado int64  `json:"registrado"`
	Diferencia int64  `json:"diferencia"` // lo que Fresha tiene de más
	// cuadra | falta (se puede aprobar) | hoy (el día no ha terminado) |
	// revisar (esa plata puede estar registrada en otra fecha o cuenta) |
	// sobra (registrado de más frente a Fresha)
	Estado string `json:"estado"`
}

type MesFresha struct {
	Dias    []DiaFresha `json:"dias"`
	Canjes  int64       `json:"canjes"`
	Pagos   int         `json:"pagos"`
	Desde   string      `json:"desde"`
	Hasta   string      `json:"hasta"`
	Subido  string      `json:"subido"`
	Cerrado bool        `json:"cerrado"`
}

type diaCuenta struct{ fecha, cuenta string }

// compararFresha decide qué se puede proponer. Las ventas a veces se registran
// en una sola suma con otra fecha, así que lo registrado de más en el mes
// (o fuera de los días que cubre el informe) frena cualquier propuesta que
// quepa ahí: antes de duplicar una venta, se pide revisarla.
func compararFresha(enFresha, registrado map[diaCuenta]int64, cubre func(string) bool, hoy string) []DiaFresha {
	filas := map[diaCuenta]*DiaFresha{}
	var exceso int64
	for k, v := range enFresha {
		filas[k] = &DiaFresha{Fecha: k.fecha, Cuenta: k.cuenta, Fresha: v}
	}
	for k, v := range registrado {
		if !cubre(k.fecha) {
			exceso += max(v, 0)
			continue
		}
		if filas[k] == nil {
			filas[k] = &DiaFresha{Fecha: k.fecha, Cuenta: k.cuenta}
		}
		filas[k].Registrado = v
	}
	out := make([]DiaFresha, 0, len(filas))
	for _, f := range filas {
		f.Diferencia = f.Fresha - f.Registrado
	}
	// «Otros» no dice a qué cuenta entró: si ese día una cuenta tiene de más al
	// menos ese valor, ya está registrado ahí.
	for k, o := range filas {
		if k.cuenta != "otros" || o.Diferencia <= 0 {
			continue
		}
		for _, c := range []string{"bancolombia", "bold_datafono", "caja", "bold"} {
			if f := filas[diaCuenta{k.fecha, c}]; f != nil && -f.Diferencia >= o.Diferencia {
				f.Registrado -= o.Diferencia
				f.Diferencia += o.Diferencia
				o.Registrado, o.Diferencia = o.Fresha, 0
				break
			}
		}
	}
	for _, f := range filas {
		exceso += max(-f.Diferencia, 0)
	}
	for _, f := range filas {
		if f.Fresha == 0 && f.Registrado == 0 {
			continue
		}
		switch {
		case f.Diferencia == 0:
			f.Estado = "cuadra"
		case f.Diferencia < 0:
			f.Estado = "sobra"
		case f.Fecha >= hoy:
			f.Estado = "hoy"
		case f.Diferencia <= exceso:
			f.Estado = "revisar"
		default:
			f.Estado = "falta"
		}
		out = append(out, *f)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Fecha != out[j].Fecha {
			return out[i].Fecha > out[j].Fecha
		}
		return out[i].Cuenta < out[j].Cuenta
	})
	return out
}

func (s *Store) sumarPorDia(ctx context.Context, q string, args ...any) (map[diaCuenta]int64, error) {
	rows, err := s.DB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[diaCuenta]int64{}
	for rows.Next() {
		var k diaCuenta
		var v int64
		if err := rows.Scan(&k.fecha, &k.cuenta, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

// Fresha compara el mes: lo que dice el informe y las ventas registradas.
func (s *Store) Fresha(ctx context.Context, mes contable.Mes, hoy time.Time) (MesFresha, error) {
	r := MesFresha{Dias: []DiaFresha{}}
	ini, err := time.Parse("2006-01", string(mes))
	if err != nil {
		return r, err
	}
	desde, hasta := ini.Format("2006-01-02"), ini.AddDate(0, 1, 0).Format("2006-01-02")
	if r.Cerrado, err = s.MesCerrado(ctx, mes); err != nil {
		return r, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT DATE_FORMAT(desde,'%Y-%m-%d'),DATE_FORMAT(hasta,'%Y-%m-%d'),DATE_FORMAT(subido_en,'%Y-%m-%dT%H:%i:%sZ')
		FROM fresha_informe WHERE desde<? AND hasta>=? ORDER BY id`, hasta, desde)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	var tramos [][2]string
	for rows.Next() {
		var t [2]string
		if err := rows.Scan(&t[0], &t[1], &r.Subido); err != nil {
			return r, err
		}
		if r.Desde == "" || t[0] < r.Desde {
			r.Desde = t[0]
		}
		r.Hasta = max(r.Hasta, t[1])
		tramos = append(tramos, t)
	}
	if err := rows.Err(); err != nil || len(tramos) == 0 {
		return r, err
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(CASE WHEN clase='canje' THEN monto ELSE 0 END),0)
		FROM fresha_pago WHERE fecha>=? AND fecha<?`, desde, hasta).Scan(&r.Pagos, &r.Canjes); err != nil {
		return r, err
	}
	enFresha, err := s.sumarPorDia(ctx, `SELECT DATE_FORMAT(fecha,'%Y-%m-%d'),cuenta,SUM(monto) FROM fresha_pago
		WHERE clase<>'canje' AND fecha>=? AND fecha<? GROUP BY fecha,cuenta`, desde, hasta)
	if err != nil {
		return r, err
	}
	registrado, err := s.sumarPorDia(ctx, `SELECT DATE_FORMAT(m.fecha_pago,'%Y-%m-%d'),c.clave,SUM(m.signo*m.monto) FROM movimiento m
		JOIN cuenta c ON c.id=m.cuenta_id WHERE m.tipo IN ('venta','abono') AND m.fecha_pago>=? AND m.fecha_pago<? GROUP BY m.fecha_pago,c.clave`, desde, hasta)
	if err != nil {
		return r, err
	}
	r.Dias = compararFresha(enFresha, registrado, func(f string) bool {
		for _, t := range tramos {
			if t[0] <= f && f <= t[1] {
				return true
			}
		}
		return false
	}, hoy.Format("2006-01-02"))
	return r, nil
}

// FreshaGuardado cuenta lo que ya se había leído en esos días.
func (s *Store) FreshaGuardado(ctx context.Context, desde, hasta string) (n int, total int64, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(CASE WHEN clase<>'canje' THEN monto ELSE 0 END),0) FROM fresha_pago
		WHERE fecha BETWEEN ? AND ?`, desde, hasta).Scan(&n, &total)
	return
}

// GuardarFresha reemplaza lo leído en los días del informe, porque en Fresha un
// pago se puede corregir después. Nunca toca las ventas registradas.
func (s *Store) GuardarFresha(ctx context.Context, i fresha.Informe, por int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM fresha_pago WHERE fecha BETWEEN ? AND ?`, i.Desde, i.Hasta); err != nil {
		return err
	}
	for _, p := range i.Pagos {
		if _, err := tx.ExecContext(ctx, `INSERT INTO fresha_pago(fecha,numero,venta,clienta,tipo,metodo,clase,cuenta,monto) VALUES (?,?,?,?,?,?,?,?,?)`,
			p.Fecha, recortarTexto(p.Numero, 40), recortarTexto(p.Venta, 40), recortarTexto(p.Clienta, 160), recortarTexto(p.Tipo, 80),
			recortarTexto(p.Metodo, 80), p.Clase, p.Cuenta, p.Monto); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO fresha_informe(desde,hasta,pagos,subido_por,subido_en) VALUES (?,?,?,?,UTC_TIMESTAMP())`,
		i.Desde, i.Hasta, len(i.Pagos), por); err != nil {
		return err
	}
	return tx.Commit()
}

// FreshaPagos lista los pagos de un día y cuenta, para revisarlos.
func (s *Store) FreshaPagos(ctx context.Context, fecha, cuenta string) ([]fresha.Pago, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DATE_FORMAT(fecha,'%Y-%m-%d'),numero,venta,clienta,tipo,metodo,clase,cuenta,monto
		FROM fresha_pago WHERE fecha=? AND cuenta=? ORDER BY id`, fecha, cuenta)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []fresha.Pago{}
	for rows.Next() {
		var p fresha.Pago
		if err := rows.Scan(&p.Fecha, &p.Numero, &p.Venta, &p.Clienta, &p.Tipo, &p.Metodo, &p.Clase, &p.Cuenta, &p.Monto); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

var ErrFreshaCambio = errors.New("eso cambió mientras lo revisabas: vuelve a abrirlo")

// AprobarFresha registra la venta que falta. Vuelve a comparar bajo candado:
// dos toques a la vez, o un valor viejo en pantalla, no registran de más.
func (s *Store) AprobarFresha(ctx context.Context, fecha time.Time, cuenta, destino string, monto, por int64, hoy time.Time) (int64, error) {
	if cuenta != "otros" {
		destino = cuenta
	}
	if destino != "bancolombia" && destino != "bold_datafono" && destino != "caja" {
		return 0, errors.New("elige a qué cuenta entró")
	}
	con, err := s.DB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer con.Close()
	var libre int
	if err := con.QueryRowContext(ctx, `SELECT COALESCE(GET_LOCK(CONCAT(DATABASE(),'.fresha'),10),0)`).Scan(&libre); err != nil || libre != 1 {
		return 0, errors.Join(ErrFreshaCambio, err)
	}
	defer con.ExecContext(context.WithoutCancel(ctx), `DO RELEASE_LOCK(CONCAT(DATABASE(),'.fresha'))`)
	r, err := s.Fresha(ctx, contable.MesDe(fecha), hoy)
	if err != nil {
		return 0, err
	}
	f := fecha.Format("2006-01-02")
	for _, d := range r.Dias {
		if d.Fecha != f || d.Cuenta != cuenta {
			continue
		}
		if d.Estado != "falta" || d.Diferencia != monto {
			return 0, ErrFreshaCambio
		}
		var id int64
		if err := s.DB.QueryRowContext(ctx, `SELECT id FROM cuenta WHERE clave=?`, destino).Scan(&id); err != nil {
			return 0, err
		}
		mov, err := s.Registrar(ctx, NuevoMovimiento{Tipo: contable.Venta, CuentaID: id, Monto: monto, FechaPago: fecha, Descripcion: "Ventas del día según Fresha", RegistradoPor: por})
		if err != nil {
			return 0, err
		}
		_, err = s.DB.ExecContext(ctx, `INSERT INTO fresha_venta(movimiento_id,fecha) VALUES (?,?)`, mov, f)
		return mov, err
	}
	return 0, ErrFreshaCambio
}

// ErrDiaFresha evita contar dos veces: el cierre del turno suma las mismas ventas.
var ErrDiaFresha = errors.New("las ventas de ese día ya se aprobaron desde Fresha. Para usar el cierre del turno, una socia debe anularlas primero en Movimientos")

func (s *Store) diaConFresha(ctx context.Context, fecha string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM fresha_venta WHERE fecha=?`, fecha).Scan(&n)
	return n > 0, err
}
