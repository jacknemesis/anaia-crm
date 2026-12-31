package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/agenda"
)

const fechaHora = "2006-01-02 15:04:05"

// Las horas de la agenda son de Bogotá y viajan como texto (AAAA-MM-DDTHH:MM).
type Cita struct {
	ID       int64  `json:"id"`
	Inicio   string `json:"inicio"`
	Minutos  int    `json:"minutos"`
	Clienta  string `json:"clienta"`
	Servicio string `json:"servicio"`
	Telefono string `json:"telefono"`
	Nota     string `json:"nota"`
	Estado   string `json:"estado"`
	Creo     string `json:"creo"`
}

type EventoGoogle struct {
	Inicio    string `json:"inicio"`
	Fin       string `json:"fin"`
	TodoElDia bool   `json:"todo_el_dia"`
	Titulo    string `json:"titulo"`
	Clave     string `json:"-"`
}

func (s *Store) Citas(ctx context.Context, desde, hasta time.Time) ([]Cita, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id,DATE_FORMAT(c.inicio,'%Y-%m-%dT%H:%i'),c.minutos,c.clienta,c.servicio,c.telefono,c.nota,c.estado,u.nombre
		FROM cita c JOIN usuario u ON u.id=c.creada_por WHERE c.inicio>=? AND c.inicio<? ORDER BY c.inicio,c.id`, desde.Format(fechaHora), hasta.Format(fechaHora))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Cita{}
	for rows.Next() {
		var c Cita
		if err := rows.Scan(&c.ID, &c.Inicio, &c.Minutos, &c.Clienta, &c.Servicio, &c.Telefono, &c.Nota, &c.Estado, &c.Creo); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GuardarCita crea (ID 0) o cambia una cita. Cancelar es un estado: no se borra.
func (s *Store) GuardarCita(ctx context.Context, c Cita, inicio time.Time, por int64) (int64, error) {
	if c.ID == 0 {
		r, err := s.DB.ExecContext(ctx, `INSERT INTO cita(inicio,minutos,clienta,servicio,telefono,nota,estado,creada_por) VALUES (?,?,?,?,?,?,?,?)`,
			inicio.Format(fechaHora), c.Minutos, c.Clienta, c.Servicio, c.Telefono, c.Nota, c.Estado, por)
		if err != nil {
			return 0, err
		}
		return r.LastInsertId()
	}
	r, err := s.DB.ExecContext(ctx, `UPDATE cita SET inicio=?,minutos=?,clienta=?,servicio=?,telefono=?,nota=?,estado=?,cambiada_por=?,cambiada_en=? WHERE id=?`,
		inicio.Format(fechaHora), c.Minutos, c.Clienta, c.Servicio, c.Telefono, c.Nota, c.Estado, por, time.Now(), c.ID)
	if err != nil {
		return 0, err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		var existe int
		if s.DB.QueryRowContext(ctx, `SELECT 1 FROM cita WHERE id=?`, c.ID).Scan(&existe) != nil {
			return 0, ErrNoExiste
		}
	}
	return c.ID, nil
}

func (s *Store) EventosGoogle(ctx context.Context, desde, hasta time.Time) ([]EventoGoogle, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT clave,DATE_FORMAT(inicio,'%Y-%m-%dT%H:%i'),DATE_FORMAT(fin,'%Y-%m-%dT%H:%i'),todo_el_dia,titulo
		FROM agenda_evento WHERE inicio<? AND (fin>? OR inicio>=?) ORDER BY inicio,titulo`, hasta.Format(fechaHora), desde.Format(fechaHora), desde.Format(fechaHora))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EventoGoogle{}
	for rows.Next() {
		var e EventoGoogle
		if err := rows.Scan(&e.Clave, &e.Inicio, &e.Fin, &e.TodoElDia, &e.Titulo); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

type CalendarioGoogle struct {
	Enlace []byte
	Leido  sql.NullTime
	Error  string
}

func (s *Store) CalendarioGoogle(ctx context.Context) (c CalendarioGoogle, ok bool, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT enlace,leido_en,error FROM agenda_google WHERE id=1`).Scan(&c.Enlace, &c.Leido, &c.Error)
	if errors.Is(err, sql.ErrNoRows) {
		return c, false, nil
	}
	return c, err == nil, err
}

func (s *Store) ConectarCalendario(ctx context.Context, enlace []byte) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM agenda_evento`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `REPLACE INTO agenda_google(id,enlace) VALUES (1,?)`, enlace); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DesconectarCalendario(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM agenda_google; DELETE FROM agenda_evento`)
	return err
}

func (s *Store) ErrorCalendario(ctx context.Context, msg string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE agenda_google SET error=? WHERE id=1`, msg)
	return err
}

// ReemplazarEventos deja la copia igual a Google y dice cuántos eventos que no
// estaban empiezan después de ahora. La primera lectura no cuenta como nueva.
func (s *Store) ReemplazarEventos(ctx context.Context, xs []agenda.Evento, ahora time.Time) (int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var leido sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT leido_en FROM agenda_google WHERE id=1 FOR UPDATE`).Scan(&leido); err != nil {
		return 0, err
	}
	antes := map[string]bool{}
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT clave FROM agenda_evento`)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			rows.Close()
			return 0, err
		}
		antes[c] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM agenda_evento`); err != nil {
		return 0, err
	}
	nuevos := map[string]bool{}
	for _, e := range xs {
		if _, err := tx.ExecContext(ctx, `INSERT IGNORE INTO agenda_evento(clave,inicio,fin,todo_el_dia,titulo) VALUES (?,?,?,?,?)`,
			e.Clave, e.Inicio.Format(fechaHora), e.Fin.Format(fechaHora), e.TodoElDia, e.Titulo); err != nil {
			return 0, err
		}
		if leido.Valid && !antes[e.Clave] && e.Inicio.After(ahora) {
			nuevos[e.Clave] = true
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agenda_google SET leido_en=?, error='' WHERE id=1`, ahora); err != nil {
		return 0, err
	}
	return len(nuevos), tx.Commit()
}
