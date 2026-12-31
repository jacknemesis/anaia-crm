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
	Nuevas      int `json:"nuevas"`
	Repetidas   int `json:"repetidas"`     // ya se habían subido en otro extracto
	YaPorAlerta int `json:"ya_por_alerta"` // ya estaban por una alerta del banco
	Emparejadas int `json:"emparejadas"`   // salidas que encontraron su gasto
	// Mismo día, valor y dirección que una línea que ya estaba, con otra
	// descripción (dos capturas del mismo pago, por ejemplo). No se guardan
	// hasta que una persona diga si son otro movimiento.
	Posibles   []extracto.Fila `json:"posibles"`
	SaldoReal  *int64          `json:"saldo_real,omitempty"`
	FechaSaldo string          `json:"fecha_saldo,omitempty"`
}

// GuardarExtracto guarda las filas que una socia revisó. No crea movimientos:
// solo deja lo que vio el banco para cruzarlo con lo registrado. Una fila que
// ya llegó por alerta o por otro tipo de archivo (misma cuenta, dirección, valor
// y día) no se duplica.
// Si el extracto trae saldo, el último queda como saldo real de la cuenta.
func (s *Store) GuardarExtracto(ctx context.Context, cuentaClave string, filas []extracto.Fila, origen string, por int64) (ResultadoExtracto, error) {
	res := ResultadoExtracto{Posibles: []extracto.Fila{}}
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
		usadas := map[int64]bool{} // líneas que ya correspondieron a una fila de este archivo
		listas := make([]bool, len(fs))
		// Por vueltas y no fila por fila: primero se reconoce lo que es idéntico,
		// para que otra fila del mismo día y valor no se quede con su línea.
		for _, paso := range []string{"exacta", "otra_fuente", "posible"} {
			for i, f := range fs {
				if listas[i] {
					continue
				}
				iguales, err := lineasIguales(ctx, tx, cuentaID, f, huellas[i], origen)
				if err != nil {
					return res, err
				}
				for _, x := range iguales {
					if usadas[x.id] || paso == "exacta" && !x.exacta || paso == "otra_fuente" && (!x.libre || f.Forzar) || paso == "posible" && f.Forzar {
						continue
					}
					usadas[x.id], listas[i] = true, true
					switch paso {
					case "exacta":
						res.Repetidas++
					case "otra_fuente": // la avisó el banco, o vino en otra clase de archivo
						if _, err := tx.ExecContext(ctx, `UPDATE extracto_linea SET huella_extracto=? WHERE id=?`, huellas[i], x.id); err != nil {
							return res, err
						}
						res.YaPorAlerta++
					default:
						res.Posibles = append(res.Posibles, f)
					}
					break
				}
			}
		}
		for i, f := range fs {
			if listas[i] {
				continue
			}
			h := huellas[i]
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

type lineaIgual struct {
	id     int64
	exacta bool // es esta misma fila, ya cargada
	libre  bool // vino de otra fuente y todavía no se ha cruzado con un archivo
}

// lineasIguales busca lo ya cargado con la misma cuenta, dirección, valor y día.
func lineasIguales(ctx context.Context, tx *sql.Tx, cuenta int64, f extracto.Fila, huella, origen string) ([]lineaIgual, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, COALESCE(huella=? OR huella_extracto=?,huella=?,FALSE), huella_extracto IS NULL AND origen<>?
		FROM extracto_linea WHERE cuenta_id=? AND sentido=? AND monto=? AND fecha=? ORDER BY id`,
		huella, huella, huella, origen, cuenta, f.Sentido, f.Monto, f.Fecha)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []lineaIgual
	for rows.Next() {
		var x lineaIgual
		if err := rows.Scan(&x.id, &x.exacta, &x.libre); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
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
