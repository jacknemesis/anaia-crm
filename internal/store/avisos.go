package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"
)

type Aviso struct {
	ID         int64     `json:"id"`
	Clave      string    `json:"-"`
	Tipo       string    `json:"tipo"`
	Titulo     string    `json:"titulo"`
	Texto      string    `json:"texto"`
	Ruta       string    `json:"ruta"`
	SoloSocias bool      `json:"-"`
	Autor      int64     `json:"-"`
	Visto      bool      `json:"visto"`
	Creado     time.Time `json:"creado"`
}

// CrearAviso devuelve false si ese aviso ya había salido.
func (s *Store) CrearAviso(ctx context.Context, a Aviso) (bool, error) {
	var autor any
	if a.Autor > 0 {
		autor = a.Autor
	}
	r, err := s.DB.ExecContext(ctx, `INSERT INTO aviso(clave,tipo,titulo,texto,ruta,solo_socias,autor,creado_en) VALUES (?,?,?,?,?,?,?,?) ON DUPLICATE KEY UPDATE id=id`,
		a.Clave, a.Tipo, a.Titulo, a.Texto, a.Ruta, a.SoloSocias, autor, time.Now())
	if err != nil {
		return false, err
	}
	n, _ := r.RowsAffected()
	return n == 1, nil
}

// Avisos son los del último mes que le tocan a esa persona.
func (s *Store) Avisos(ctx context.Context, u Usuario) ([]Aviso, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id,a.tipo,a.titulo,a.texto,a.ruta,a.creado_en,v.usuario_id IS NOT NULL
		FROM aviso a LEFT JOIN aviso_visto v ON v.aviso_id=a.id AND v.usuario_id=?
		WHERE a.creado_en>? AND (NOT a.solo_socias OR ?) AND (a.autor IS NULL OR a.autor<>?)
		ORDER BY a.id DESC LIMIT 60`, u.ID, time.Now().AddDate(0, 0, -30), u.EsSocia(), u.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Aviso{}
	for rows.Next() {
		var a Aviso
		if err := rows.Scan(&a.ID, &a.Tipo, &a.Titulo, &a.Texto, &a.Ruta, &a.Creado, &a.Visto); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// VerAvisos marca como vistos hasta ese número, o solo ese si uno es true.
func (s *Store) VerAvisos(ctx context.Context, usuario, id int64, uno bool) error {
	q := `INSERT IGNORE INTO aviso_visto(aviso_id,usuario_id) SELECT id,? FROM aviso WHERE id<=?`
	if uno {
		q = `INSERT IGNORE INTO aviso_visto(aviso_id,usuario_id) SELECT id,? FROM aviso WHERE id=?`
	}
	_, err := s.DB.ExecContext(ctx, q, usuario, id)
	return err
}

// LlavePush devuelve la llave guardada; si no hay, guarda la que recibe.
func (s *Store) LlavePush(ctx context.Context, nueva func() (string, []byte, error)) (publica string, privada []byte, err error) {
	leer := func() error {
		return s.DB.QueryRowContext(ctx, `SELECT publica,privada FROM push_llave WHERE id=1`).Scan(&publica, &privada)
	}
	if leer() == nil {
		return
	}
	pub, priv, err := nueva()
	if err != nil {
		return "", nil, err
	}
	if _, err = s.DB.ExecContext(ctx, `INSERT IGNORE INTO push_llave(id,publica,privada) VALUES (1,?,?)`, pub, priv); err != nil {
		return "", nil, err
	}
	err = leer()
	return
}

type EquipoPush struct {
	ID                     int64
	Endpoint, P256dh, Auth string
}

func huella(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

// GuardarEquipo: un equipo avisa a una sola persona, la última que entró en él.
func (s *Store) GuardarEquipo(ctx context.Context, usuario int64, e EquipoPush) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO push_equipo(usuario_id,huella,endpoint,p256dh,auth) VALUES (?,?,?,?,?)
		ON DUPLICATE KEY UPDATE usuario_id=VALUES(usuario_id),p256dh=VALUES(p256dh),auth=VALUES(auth)`, usuario, huella(e.Endpoint), e.Endpoint, e.P256dh, e.Auth)
	return err
}

func (s *Store) QuitarEquipo(ctx context.Context, endpoint string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM push_equipo WHERE huella=?`, huella(endpoint))
	return err
}

// EquiposPara lista a dónde mandar: solo personas activas y con permiso.
func (s *Store) EquiposPara(ctx context.Context, soloSocias bool, menos, solo int64) ([]EquipoPush, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT e.id,e.endpoint,e.p256dh,e.auth FROM push_equipo e JOIN usuario u ON u.id=e.usuario_id
		WHERE u.activo AND (NOT ? OR u.rol='socia') AND u.id<>? AND (?=0 OR u.id=?)`, soloSocias, menos, solo, solo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EquipoPush
	for rows.Next() {
		var e EquipoPush
		if err := rows.Scan(&e.ID, &e.Endpoint, &e.P256dh, &e.Auth); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// UltimaAlerta y AlertasDesde cuentan lo que trajo una lectura del correo.
func (s *Store) UltimaAlerta(ctx context.Context) (id int64, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(id),0) FROM alerta_correo`).Scan(&id)
	return
}

func (s *Store) AlertasDesde(ctx context.Context, id int64) (n int, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM alerta_correo WHERE id>? AND estado IN ('cargada','por_ver')`, id).Scan(&n)
	return
}

// WANuevos cuenta los gastos del grupo ya leídos que llegaron después de ese id.
func (s *Store) WANuevos(ctx context.Context, desde int64) (n int, ultimo int64, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(MAX(id),?) FROM whatsapp_mensaje WHERE estado='pendiente' AND lectura IS NOT NULL AND id>?`, desde, desde).Scan(&n, &ultimo)
	return
}
