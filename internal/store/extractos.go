package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jacknemesis/anaia-crm/internal/extracto"
)

// Cuentas que pueden traer extracto: los bancos y el datáfono. Las cajas se
// cuadran con arqueo, no con extracto.
var cuentasExtracto = map[string]bool{"bancolombia": true, "bold": true, "bold_datafono": true}

// Cuentas cuyas entradas son ventas del día y se comparan contra el cierre
// del turno (igual que las alertas).
var cuentasVentas = map[string]bool{"bancolombia": true, "bold_datafono": true}

// ResultadoExtracto cuenta lo que pasó con cada fila del archivo.
type ResultadoExtracto struct {
	Nuevas      int    `json:"nuevas"`
	Repetidas   int    `json:"repetidas"`     // ya se habían subido en otro extracto
	YaPorAlerta int    `json:"ya_por_alerta"` // ya estaban por una alerta del banco
	Emparejadas int    `json:"emparejadas"`   // salidas que encontraron su gasto
	SaldoReal   *int64 `json:"saldo_real,omitempty"`
	FechaSaldo  string `json:"fecha_saldo,omitempty"`
}

// GuardarExtracto guarda las filas que una socia revisó. No crea movimientos:
// solo deja lo que vio el banco para cruzarlo con lo registrado. Una fila que
// ya llegó por alerta (misma cuenta, dirección, valor y día) no se duplica.
// Si el extracto trae saldo, el último queda como saldo real de la cuenta.
func (s *Store) GuardarExtracto(ctx context.Context, cuentaClave string, filas []extracto.Fila, origen string, por int64) (ResultadoExtracto, error) {
	var res ResultadoExtracto
	if len(filas) == 0 {
		return res, errors.New("no hay movimientos para guardar")
	}
	if len(filas) > 3000 {
		return res, errors.New("el extracto tiene demasiadas filas: súbelo por meses")
	}
	// Agrupa por cuenta: el reporte de Bold fija la suya en cada fila.
	grupos := map[string][]extracto.Fila{}
	orden := []string{}
	for i := range filas {
		f := filas[i]
		if err := f.Validar(); err != nil {
			return res, fmt.Errorf("fila %d: %w", i+1, err)
		}
		c := cuentaClave
		if f.Cuenta != "" {
			c = f.Cuenta
		}
		if !cuentasExtracto[c] {
			return res, errors.New("elige la cuenta del extracto: Bancolombia, Bold o el datáfono")
		}
		if grupos[c] == nil {
			orden = append(orden, c)
		}
		grupos[c] = append(grupos[c], f)
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()
	for _, clave := range orden {
		var cuentaID int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM cuenta WHERE clave=?`, clave).Scan(&cuentaID); err != nil {
			return res, fmt.Errorf("la cuenta %s no existe en la plataforma", clave)
		}
		fs := grupos[clave]
		huellas := extracto.Huellas(clave, fs)
		for i, f := range fs {
			h := huellas[i]
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM extracto_linea WHERE huella=? OR huella_extracto=?`, h, h).Scan(&n); err != nil {
				return res, err
			}
			if n > 0 {
				res.Repetidas++
				continue
			}
			// ¿Ya la avisó el banco por alerta? Se marca para no contarla dos veces.
			var alerta int64
			err := tx.QueryRowContext(ctx, `SELECT id FROM extracto_linea
				WHERE cuenta_id=? AND sentido=? AND monto=? AND fecha=? AND origen IN ('manual','correo') AND huella_extracto IS NULL
				ORDER BY id LIMIT 1`, cuentaID, f.Sentido, f.Monto, f.Fecha).Scan(&alerta)
			if err == nil {
				if _, err := tx.ExecContext(ctx, `UPDATE extracto_linea SET huella_extracto=? WHERE id=?`, h, alerta); err != nil {
					return res, err
				}
				res.YaPorAlerta++
				continue
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return res, err
			}
			estado := "por_revisar"
			if f.Sentido > 0 && cuentasVentas[clave] && (f.Tipo == "extracto" || f.Tipo == "venta_datafono") {
				estado = "venta_dia"
			}
			desc := f.Descripcion
			if desc == "" {
				desc = "Movimiento del extracto"
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO extracto_linea
				(cuenta_id,fecha,descripcion,monto,sentido,contraparte,tipo,referencia,origen,huella,estado_match)
				VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
				cuentaID, f.Fecha, desc, f.Monto, f.Sentido, recortarTexto(desc, 160), f.Tipo, recortarTexto(f.Referencia, 80), origen, h, estado); err != nil {
				return res, err
			}
			res.Nuevas++
		}
		if clave == cuentaClave || len(orden) == 1 {
			if saldo, fecha, ok := ultimoSaldo(fs); ok {
				if _, err := tx.ExecContext(ctx, `INSERT INTO saldo_real(cuenta_id,fecha,monto,origen,registrado_por)
					SELECT ?,?,?,'extracto',? FROM DUAL WHERE NOT EXISTS
					(SELECT 1 FROM saldo_real WHERE cuenta_id=? AND fecha=? AND monto=? AND origen='extracto')`,
					cuentaID, fecha, saldo, por, cuentaID, fecha, saldo); err != nil {
					return res, err
				}
				res.SaldoReal, res.FechaSaldo = &saldo, fecha
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	var antes int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM extracto_linea WHERE estado_match='emparejada'`).Scan(&antes)
	if err := s.Conciliar(ctx); err != nil {
		return res, err
	}
	var despues int
	s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM extracto_linea WHERE estado_match='emparejada'`).Scan(&despues)
	res.Emparejadas = despues - antes
	return res, nil
}

// ultimoSaldo toma el saldo de la fila más reciente. Los bancos ordenan el
// extracto de viejo a nuevo o al revés: con varias filas del último día, el
// saldo final es la última (orden ascendente) o la primera (descendente).
func ultimoSaldo(fs []extracto.Fila) (int64, string, bool) {
	max := ""
	for _, f := range fs {
		if f.Saldo != nil && f.Fecha > max {
			max = f.Fecha
		}
	}
	if max == "" {
		return 0, "", false
	}
	asc := fs[0].Fecha <= fs[len(fs)-1].Fecha
	var elegido *int64
	for _, f := range fs {
		if f.Saldo == nil || f.Fecha != max {
			continue
		}
		if asc || elegido == nil {
			v := *f.Saldo
			elegido = &v
		}
	}
	return *elegido, max, true
}

func recortarTexto(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
