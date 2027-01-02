package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// MensajeWA es un mensaje del grupo de contabilidad. Es una propuesta: no toca
// las cuentas hasta que una socia lo registra.
type MensajeWA struct {
	ID          int64           `json:"id"`
	Grupo       string          `json:"-"`
	WaID        string          `json:"-"`
	GrupoNombre string          `json:"grupo"`
	Autor       string          `json:"autor"`
	Enviado     time.Time       `json:"enviado"`
	Tipo        string          `json:"tipo"`
	Texto       string          `json:"texto"`
	Archivo     string          `json:"archivo"`
	Mime        string          `json:"mime"`
	Estado      string          `json:"estado"`
	Lectura     json.RawMessage `json:"lectura"`
	Parecidos   []ParecidoWA    `json:"parecidos,omitempty"`
}

// ParecidoWA es un movimiento ya registrado con el mismo valor y fecha cercana.
type ParecidoWA struct {
	ID          int64  `json:"id"`
	Fecha       string `json:"fecha"`
	Descripcion string `json:"descripcion"`
	Cuenta      string `json:"cuenta"`
}

// CambioWA es lo que entrega el servicio de WhatsApp, en orden.
type CambioWA struct {
	N          int64  `json:"n"`
	Accion     string `json:"accion"` // nuevo | editado | borrado
	ID         string `json:"id"`
	Grupo      string `json:"grupo"`
	NombreG    string `json:"grupo_nombre"`
	Autor      string `json:"autor"`
	TS         int64  `json:"ts"`
	Tipo       string `json:"tipo"`
	Texto      string `json:"texto"`
	Mime       string `json:"mime"`
	ConArchivo bool   `json:"con_archivo"`
	Archivo    string `json:"-"` // nombre con que quedó guardado
}

var ErrWAResuelto = errors.New("ese mensaje ya lo resolvió alguien: actualiza la pantalla")

func recorta(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// WACursor dice hasta dónde se recibió de esa cola. Una serie distinta es una cola nueva.
func (s *Store) WACursor(ctx context.Context, serie string) (int64, error) {
	var n int64
	err := s.DB.QueryRowContext(ctx, `SELECT n FROM whatsapp_cursor WHERE id=1 AND serie=?`, serie).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return n, err
}

// WARecibir guarda un tramo de mensajes y mueve el cursor en la misma transacción.
func (s *Store) WARecibir(ctx context.Context, serie string, cambios []CambioWA) error {
	if len(cambios) == 0 {
		return nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, c := range cambios {
		switch c.Accion {
		case "nuevo":
			_, err = tx.ExecContext(ctx, `INSERT INTO whatsapp_mensaje(grupo,wa_id,grupo_nombre,autor,enviado_en,tipo,texto,archivo,mime,estado)
				VALUES (?,?,?,?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE id=id`, c.Grupo, c.ID, recorta(c.NombreG, 160), recorta(c.Autor, 120),
				time.Unix(c.TS, 0), c.Tipo, nullIfEmpty(recorta(c.Texto, 4000)), nullIfEmpty(c.Archivo), c.Mime, "pendiente")
		case "editado": // se vuelve a leer, salvo que ya lo hayan resuelto
			_, err = tx.ExecContext(ctx, `UPDATE whatsapp_mensaje SET texto=?, lectura=NULL, intentos=0, estado='pendiente'
				WHERE grupo=? AND wa_id=? AND estado IN ('pendiente','contexto')`, recorta(c.Texto, 4000), c.Grupo, c.ID)
		case "borrado":
			_, err = tx.ExecContext(ctx, `UPDATE whatsapp_mensaje SET estado='borrado'
				WHERE grupo=? AND wa_id=? AND estado IN ('pendiente','contexto')`, c.Grupo, c.ID)
		}
		if err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_cursor(id,serie,n) VALUES (1,?,?)
		ON DUPLICATE KEY UPDATE serie=VALUES(serie), n=VALUES(n)`, serie, cambios[len(cambios)-1].N); err != nil {
		return err
	}
	return tx.Commit()
}

const colsWA = `id,grupo,wa_id,grupo_nombre,autor,enviado_en,tipo,COALESCE(texto,''),COALESCE(archivo,''),mime,estado,lectura`

func (s *Store) mensajesWA(ctx context.Context, cola string, args ...any) ([]MensajeWA, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+colsWA+` FROM whatsapp_mensaje `+cola, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MensajeWA{}
	for rows.Next() {
		var m MensajeWA
		var lec []byte
		if err := rows.Scan(&m.ID, &m.Grupo, &m.WaID, &m.GrupoNombre, &m.Autor, &m.Enviado, &m.Tipo, &m.Texto, &m.Archivo, &m.Mime, &m.Estado, &lec); err != nil {
			return nil, err
		}
		if len(lec) > 0 {
			m.Lectura = lec
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// WAPorLeer: mensajes que la IA no ha leído. Espera un poco porque la foto y su
// explicación suelen llegar en mensajes seguidos.
func (s *Store) WAPorLeer(ctx context.Context, hasta time.Time) ([]MensajeWA, error) {
	return s.mensajesWA(ctx, `WHERE estado='pendiente' AND lectura IS NULL AND intentos<3 AND tipo<>'audio' AND enviado_en<=? ORDER BY enviado_en,id LIMIT 20`, hasta)
}

// WAContexto: los mensajes cercanos del mismo grupo, en orden, sin el propio.
func (s *Store) WAContexto(ctx context.Context, m MensajeWA) ([]MensajeWA, error) {
	antes, err := s.mensajesWA(ctx, `WHERE grupo=? AND id<? AND enviado_en>=? AND estado<>'borrado' ORDER BY id DESC LIMIT 4`, m.Grupo, m.ID, m.Enviado.Add(-15*time.Minute))
	if err != nil {
		return nil, err
	}
	despues, err := s.mensajesWA(ctx, `WHERE grupo=? AND id>? AND enviado_en<=? AND estado<>'borrado' ORDER BY id LIMIT 3`, m.Grupo, m.ID, m.Enviado.Add(10*time.Minute))
	if err != nil {
		return nil, err
	}
	for i, j := 0, len(antes)-1; i < j; i, j = i+1, j-1 {
		antes[i], antes[j] = antes[j], antes[i]
	}
	return append(antes, despues...), nil
}

// WALeido guarda lo que propuso la IA. Solo si el mensaje sigue igual que cuando se leyó.
func (s *Store) WALeido(ctx context.Context, m MensajeWA, lectura any, esGasto bool) error {
	b, err := json.Marshal(lectura)
	if err != nil {
		return err
	}
	estado := "contexto"
	if esGasto {
		estado = "pendiente"
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE whatsapp_mensaje SET lectura=?, estado=? WHERE id=? AND estado='pendiente' AND lectura IS NULL AND COALESCE(texto,'')=?`,
		string(b), estado, m.ID, m.Texto)
	return err
}

func (s *Store) WAFallo(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE whatsapp_mensaje SET intentos=intentos+1 WHERE id=?`, id)
	return err
}

// WAPendientes lista lo que falta por revisar, con los registros parecidos.
func (s *Store) WAPendientes(ctx context.Context) ([]MensajeWA, error) {
	ms, err := s.mensajesWA(ctx, `WHERE estado IN ('pendiente','registrando') ORDER BY enviado_en DESC, id DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	for i, m := range ms {
		var l struct {
			Monto int64
			Fecha string
			Clase string
		}
		if json.Unmarshal(m.Lectura, &l) != nil || l.Monto <= 0 {
			continue
		}
		signo := -1
		if l.Clase == "ingreso" {
			signo = 1
		}
		dia := m.Enviado
		if f, err := time.ParseInLocation("2006-01-02", l.Fecha, m.Enviado.Location()); err == nil {
			dia = f
		}
		rows, err := s.DB.QueryContext(ctx, `SELECT m.id, DATE_FORMAT(m.fecha_pago,'%Y-%m-%d'), m.descripcion, COALESCE(c.nombre,'')
			FROM movimiento m LEFT JOIN cuenta c ON c.id=m.cuenta_id
			WHERE m.monto=? AND m.signo=? AND m.fecha_pago BETWEEN ? AND ? ORDER BY m.fecha_pago DESC, m.id DESC LIMIT 3`,
			l.Monto, signo, dia.AddDate(0, 0, -5).Format("2006-01-02"), dia.AddDate(0, 0, 5).Format("2006-01-02"))
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var p ParecidoWA
			if err := rows.Scan(&p.ID, &p.Fecha, &p.Descripcion, &p.Cuenta); err != nil {
				rows.Close()
				return nil, err
			}
			ms[i].Parecidos = append(ms[i].Parecidos, p)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return ms, nil
}

// WARevisados: lo que ya se resolvió o no se leyó como gasto, por si hay que rescatarlo.
func (s *Store) WARevisados(ctx context.Context) ([]MensajeWA, error) {
	return s.mensajesWA(ctx, `WHERE estado IN ('contexto','descartado','registrado') ORDER BY enviado_en DESC, id DESC LIMIT 60`)
}

func (s *Store) WAContarPendientes(ctx context.Context) (n int, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM whatsapp_mensaje WHERE estado IN ('pendiente','registrando')`).Scan(&n)
	return
}

func (s *Store) cambiarWA(ctx context.Context, id, por int64, a string, mov any, desde ...string) error {
	args := []any{a, mov, por, time.Now(), id}
	for _, d := range desde {
		args = append(args, d)
	}
	r, err := s.DB.ExecContext(ctx, `UPDATE whatsapp_mensaje SET estado=?, movimiento_id=?, resuelto_por=?, resuelto_en=?
		WHERE id=? AND estado IN (?`+strings.Repeat(",?", len(desde)-1)+`)`, args...)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrWAResuelto
	}
	return nil
}

// WATomar aparta el mensaje mientras se registra: dos personas a la vez no lo duplican.
func (s *Store) WATomar(ctx context.Context, id, por int64) (MensajeWA, error) {
	if err := s.cambiarWA(ctx, id, por, "registrando", nil, "pendiente"); err != nil {
		return MensajeWA{}, err
	}
	ms, err := s.mensajesWA(ctx, `WHERE id=?`, id)
	if err != nil || len(ms) == 0 {
		return MensajeWA{}, errors.Join(err, s.WASoltar(ctx, id, por))
	}
	return ms[0], nil
}

func (s *Store) WASoltar(ctx context.Context, id, por int64) error {
	return s.cambiarWA(ctx, id, por, "pendiente", nil, "registrando")
}

func (s *Store) WARegistrado(ctx context.Context, id, por int64) error {
	return s.cambiarWA(ctx, id, por, "registrado", nil, "registrando")
}

func (s *Store) WADescartar(ctx context.Context, id, por int64) error {
	return s.cambiarWA(ctx, id, por, "descartado", nil, "pendiente", "registrando")
}

// WAYaRegistrado enlaza el mensaje con un movimiento que ya existía, sin tocarlo.
func (s *Store) WAYaRegistrado(ctx context.Context, id, por, mov int64) error {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM movimiento WHERE id=?`, mov).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNoExiste
	}
	return s.cambiarWA(ctx, id, por, "registrado", mov, "pendiente", "registrando")
}

func (s *Store) WAReabrir(ctx context.Context, id, por int64) error {
	return s.cambiarWA(ctx, id, por, "pendiente", nil, "contexto", "descartado", "registrado", "registrando")
}
