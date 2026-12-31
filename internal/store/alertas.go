package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/buzon"
	"github.com/jacknemesis/anaia-crm/internal/contable"
)

// Buzon es el correo donde llegan las alertas del banco. La clave va cifrada.
type Buzon struct {
	Correo          string
	Clave           []byte
	Desde           time.Time
	TermBancolombia string
	TermBold        string
	Pos             buzon.Posicion
	Leido           sql.NullTime
	Error           string
}

func (s *Store) Buzon(ctx context.Context) (b Buzon, ok bool, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT correo,clave,desde,term_bancolombia,term_bold,carpeta,uid_validez,ultimo_uid,leido_en,error FROM alerta_buzon WHERE id=1`).
		Scan(&b.Correo, &b.Clave, &b.Desde, &b.TermBancolombia, &b.TermBold, &b.Pos.Carpeta, &b.Pos.Validez, &b.Pos.UID, &b.Leido, &b.Error)
	if errors.Is(err, sql.ErrNoRows) {
		return b, false, nil
	}
	return b, err == nil, err
}

func (s *Store) ConectarBuzon(ctx context.Context, b Buzon) error {
	_, err := s.DB.ExecContext(ctx, `REPLACE INTO alerta_buzon(id,correo,clave,desde,term_bancolombia,term_bold) VALUES (1,?,?,?,?,?)`,
		b.Correo, b.Clave, b.Desde.Format("2006-01-02"), b.TermBancolombia, b.TermBold)
	return err
}

// DesconectarBuzon olvida la contraseña. Lo que ya se leyó se conserva.
func (s *Store) DesconectarBuzon(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM alerta_buzon WHERE id=1`)
	return err
}

// MarcarBuzon guarda hasta dónde se leyó, o por qué no se pudo.
func (s *Store) MarcarBuzon(ctx context.Context, p buzon.Posicion, ahora time.Time, fallo string) error {
	if fallo != "" {
		_, err := s.DB.ExecContext(ctx, `UPDATE alerta_buzon SET error=? WHERE id=1`, recortarTexto(fallo, 300))
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE alerta_buzon SET carpeta=?,uid_validez=?,ultimo_uid=?,leido_en=?,error='' WHERE id=1`,
		p.Carpeta, p.Validez, p.UID, ahora.In(time.Local).Format("2006-01-02 15:04:05"))
	return err
}

type AlertaCorreo struct {
	ID        int64           `json:"id"`
	MensajeID string          `json:"-"`
	Remitente string          `json:"remitente"`
	Asunto    string          `json:"asunto"`
	Texto     string          `json:"texto"`
	Recibido  time.Time       `json:"recibido"`
	Estado    string          `json:"estado"`
	Motivo    string          `json:"motivo"`
	Lectura   json.RawMessage `json:"lectura"`
	Linea     int64           `json:"-"`
}

func (s *Store) AlertaVista(ctx context.Context, mensajeID string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM alerta_correo WHERE mensaje_id=?`, mensajeID).Scan(&n)
	return n > 0, err
}

func (s *Store) GuardarCorreoAlerta(ctx context.Context, a AlertaCorreo) error {
	var lectura, linea, texto any
	if len(a.Lectura) > 0 {
		lectura = string(a.Lectura)
	}
	if a.Linea > 0 {
		linea = a.Linea
	}
	if a.Estado != "cargada" {
		texto = recortarTexto(a.Texto, 6000)
	}
	_, err := s.DB.ExecContext(ctx, `INSERT IGNORE INTO alerta_correo(mensaje_id,remitente,asunto,texto,recibido,estado,motivo,lectura,linea_id) VALUES (?,?,?,?,?,?,?,?,?)`,
		a.MensajeID, a.Remitente, recortarTexto(a.Asunto, 300), texto, a.Recibido.In(time.Local).Format("2006-01-02 15:04:05"), a.Estado, recortarTexto(a.Motivo, 200), lectura, linea)
	return err
}

// CorreosAlerta lista los correos que esperan a una persona y los últimos que
// se dejaron de lado.
func (s *Store) CorreosAlerta(ctx context.Context) (pend, vistos []AlertaCorreo, err error) {
	rows, err := s.DB.QueryContext(ctx, `(SELECT id,remitente,asunto,COALESCE(texto,''),recibido,estado,motivo,lectura FROM alerta_correo WHERE estado='por_ver')
		UNION ALL (SELECT id,remitente,asunto,COALESCE(texto,''),recibido,estado,motivo,lectura FROM alerta_correo WHERE estado IN ('sin_movimiento','descartada') ORDER BY recibido DESC LIMIT 40)
		ORDER BY recibido DESC`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	pend, vistos = []AlertaCorreo{}, []AlertaCorreo{}
	for rows.Next() {
		var a AlertaCorreo
		var l []byte
		if err := rows.Scan(&a.ID, &a.Remitente, &a.Asunto, &a.Texto, &a.Recibido, &a.Estado, &a.Motivo, &l); err != nil {
			return nil, nil, err
		}
		if a.Lectura = l; len(l) == 0 {
			a.Lectura = json.RawMessage("null")
		}
		if a.Estado == "por_ver" {
			pend = append(pend, a)
		} else {
			vistos = append(vistos, a)
		}
	}
	return pend, vistos, rows.Err()
}

// MoverAlerta pasa un correo de un estado a otro. Falla si ya cambió, para que
// dos personas no lo resuelvan a la vez.
func (s *Store) MoverAlerta(ctx context.Context, id int64, de []string, a string, linea, por int64) error {
	for _, d := range de {
		var l any
		if linea > 0 {
			l = linea
		}
		r, err := s.DB.ExecContext(ctx, `UPDATE alerta_correo SET estado=?,linea_id=?,resuelto_por=?,resuelto_en=NOW() WHERE id=? AND estado=?`, a, l, por, id, d)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 1 {
			return nil
		}
	}
	return errors.New("ese correo ya se resolvió: actualiza la página")
}

// ---------- análisis de la conciliación ----------

// CuentaBanco resume un mes de una cuenta: lo que vio el banco y cuánto de eso
// ya tiene registro.
type CuentaBanco struct {
	Clave      string `json:"clave"`
	Nombre     string `json:"nombre"`
	Entradas   int64  `json:"entradas"`
	Salidas    int64  `json:"salidas"`
	Lineas     int    `json:"lineas"`
	Resueltas  int    `json:"resueltas"`
	Desde      string `json:"desde"`
	Hasta      string `json:"hasta"`
	Saldo      int64  `json:"saldo"` // según lo registrado
	SaldoReal  *int64 `json:"saldo_real"`
	FechaSaldo string `json:"fecha_saldo"`
}

func (s *Store) CuentasBanco(ctx context.Context, mes contable.Mes) ([]CuentaBanco, error) {
	desde, hasta := mes.Inicio().Format("2006-01-02"), mes.Siguiente().Inicio().Format("2006-01-02")
	rows, err := s.DB.QueryContext(ctx, `SELECT c.clave,
		  COALESCE(SUM(IF(e.sentido>0,e.monto,0)),0), COALESCE(SUM(IF(e.sentido<0,e.monto,0)),0), COUNT(*), SUM(e.estado_match<>'por_revisar'),
		  DATE_FORMAT(MIN(e.fecha),'%Y-%m-%d'), DATE_FORMAT(MAX(e.fecha),'%Y-%m-%d')
		FROM extracto_linea e JOIN cuenta c ON c.id=e.cuenta_id WHERE e.fecha>=? AND e.fecha<? GROUP BY c.clave`, desde, hasta)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	vistas := map[string]CuentaBanco{}
	for rows.Next() {
		var x CuentaBanco
		if err := rows.Scan(&x.Clave, &x.Entradas, &x.Salidas, &x.Lineas, &x.Resueltas, &x.Desde, &x.Hasta); err != nil {
			return nil, err
		}
		vistas[x.Clave] = x
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	cs, err := s.Cuentas(ctx)
	if err != nil {
		return nil, err
	}
	out := []CuentaBanco{}
	for _, c := range cs {
		if !cuentasExtracto[c.Clave] {
			continue
		}
		x := vistas[c.Clave]
		x.Clave, x.Nombre, x.Saldo, x.SaldoReal, x.FechaSaldo = c.Clave, c.Nombre, c.Saldo, c.SaldoReal, c.FechaReal
		out = append(out, x)
	}
	return out, nil
}

// SinBanco son los registros que el banco no muestra: están en la plataforma,
// pero ninguna línea del mismo valor aparece en los días que cubre lo cargado.
type SinBanco struct {
	ID          int64  `json:"id"`
	Fecha       string `json:"fecha"`
	Cuenta      string `json:"cuenta"`
	Clave       string `json:"cuenta_clave"`
	Descripcion string `json:"descripcion"`
	Signo       int    `json:"signo"`
	Monto       int64  `json:"monto"`
}

// RegistrosSinBanco solo mira los días entre la primera y la última línea que
// salieron de un extracto: fuera de ahí no hay con qué comparar. Las ventas se
// comparan por día, no una a una.
func (s *Store) RegistrosSinBanco(ctx context.Context, mes contable.Mes) ([]SinBanco, error) {
	desde, hasta := mes.Inicio().Format("2006-01-02"), mes.Siguiente().Inicio().Format("2006-01-02")
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id,DATE_FORMAT(m.fecha_pago,'%Y-%m-%d'),c.nombre,c.clave,m.descripcion,m.signo,m.monto
		FROM movimiento m JOIN cuenta c ON c.id=m.cuenta_id
		JOIN (SELECT cuenta_id, MIN(fecha) a, MAX(fecha) b FROM extracto_linea
		      WHERE (origen LIKE 'extracto%' OR huella_extracto IS NOT NULL) AND fecha>=? AND fecha<? GROUP BY cuenta_id) p
		  ON p.cuenta_id=m.cuenta_id AND m.fecha_pago BETWEEN p.a AND p.b
		WHERE c.clave IN ('bancolombia','bold') AND m.tipo NOT IN ('venta','abono')
		  AND NOT EXISTS (SELECT 1 FROM extracto_linea e WHERE e.movimiento_id=m.id)
		ORDER BY m.fecha_pago DESC, m.id DESC`, desde, hasta)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SinBanco{}
	for rows.Next() {
		var x SinBanco
		if err := rows.Scan(&x.ID, &x.Fecha, &x.Cuenta, &x.Clave, &x.Descripcion, &x.Signo, &x.Monto); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
