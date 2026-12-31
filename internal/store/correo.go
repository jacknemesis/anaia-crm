package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ConfigCorreo es el buzón no-reply. La clave llega y sale cifrada.
type ConfigCorreo struct {
	Clave         []byte
	Aviso         bool
	Destinatarios string
}

func (s *Store) Correo(ctx context.Context) (c ConfigCorreo, ok bool, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT clave,aviso,destinatarios FROM correo_config WHERE id=1`).Scan(&c.Clave, &c.Aviso, &c.Destinatarios)
	if errors.Is(err, sql.ErrNoRows) {
		return c, false, nil
	}
	return c, err == nil, err
}

func (s *Store) GuardarClaveCorreo(ctx context.Context, clave []byte) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO correo_config(id,clave) VALUES (1,?) ON DUPLICATE KEY UPDATE clave=VALUES(clave)`, clave)
	return err
}

func (s *Store) GuardarAviso(ctx context.Context, activo bool, destinatarios string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE correo_config SET aviso=?, destinatarios=? WHERE id=1`, activo, destinatarios)
	return err
}

func (s *Store) DesconectarCorreo(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM correo_config WHERE id=1`)
	return err
}

// TomarAviso reserva el aviso del día: devuelve true una sola vez por fecha.
func (s *Store) TomarAviso(ctx context.Context, dia time.Time) (bool, error) {
	d := dia.Format("2006-01-02")
	r, err := s.DB.ExecContext(ctx, `UPDATE correo_config SET ultimo_aviso=? WHERE id=1 AND aviso AND (ultimo_aviso IS NULL OR ultimo_aviso<?)`, d, d)
	if err != nil {
		return false, err
	}
	n, _ := r.RowsAffected()
	return n == 1, nil
}
