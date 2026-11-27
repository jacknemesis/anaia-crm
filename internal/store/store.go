// Package store guarda y lee el módulo contable en MySQL.
package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"sort"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"golang.org/x/crypto/bcrypt"
)

//go:embed migrations/*.sql
var migraciones embed.FS

type Store struct{ DB *sql.DB }

// Open conecta y espera a que MySQL acepte conexiones (en Docker arranca después).
func Open(ctx context.Context, dsn string) (*Store, error) {
	if !strings.Contains(dsn, "?") {
		dsn += "?"
	} else {
		dsn += "&"
	}
	dsn += "parseTime=true&multiStatements=true&charset=utf8mb4&loc=Local"
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)
	var last error
	for i := 0; i < 30; i++ {
		if last = db.PingContext(ctx); last == nil {
			return &Store{DB: db}, nil
		}
		time.Sleep(time.Second)
	}
	return nil, fmt.Errorf("MySQL no responde: %w", last)
}

// Migrate aplica en orden los archivos de migrations/ que aún no se aplicaron.
// En una base nueva, el catálogo base (Seed) se carga justo después de la
// primera migración, para que las siguientes lo ajusten igual que en producción.
func (s *Store) Migrate(ctx context.Context, pinInicial string) error {
	if _, err := s.DB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		nombre VARCHAR(120) PRIMARY KEY, aplicada_en TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP)`); err != nil {
		return err
	}
	entries, err := migraciones.ReadDir("migrations")
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations WHERE nombre=?`, e.Name()).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		body, _ := migraciones.ReadFile("migrations/" + e.Name())
		if _, err := s.DB.ExecContext(ctx, string(body)); err != nil {
			return fmt.Errorf("migración %s: %w", e.Name(), err)
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO schema_migrations(nombre) VALUES (?)`, e.Name()); err != nil {
			return err
		}
		if strings.HasPrefix(e.Name(), "001_") {
			if err := s.Seed(ctx, pinInicial); err != nil {
				return fmt.Errorf("seed: %w", err)
			}
		}
	}
	return nil
}

// Seed crea el catálogo base si la base está vacía. Lo que el brief marca como
// "TODO: confirmar" (porcentajes de socias, lista final de categorías) queda
// editable en Ajustes y no se inventa.
func (s *Store) Seed(ctx context.Context, pinInicial string) error {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM cuenta`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	exec := func(q string, args ...any) {
		if err != nil {
			return
		}
		_, err = tx.ExecContext(ctx, q, args...)
	}
	exec(`INSERT INTO config(clave,valor) VALUES ('diezmo_pct_bp','1000'),('fecha_corte','2026-12-01')`)
	exec(`INSERT INTO cuenta(clave,nombre,tipo,orden) VALUES
		('bancolombia','Bancolombia','banco',1),('bold','Bold','banco',2),('caja','Caja efectivo','caja',3)`)
	exec(`INSERT INTO socio(nombre) VALUES ('Jessica'),('Julieth')`)
	exec(`INSERT INTO bolsillo(clave,nombre,socio_id,orden) VALUES
		('diezmo','Diezmo',NULL,1),('reinversion','Reinversión',NULL,2),
		('ahorro_empleada','Ahorro empleada',NULL,3),('deuda','Deuda',NULL,4),
		('util_jessica','Utilidades Jessica',(SELECT id FROM socio WHERE nombre='Jessica'),5),
		('util_julieth','Utilidades Julieth',(SELECT id FROM socio WHERE nombre='Julieth'),6)`)
	// Categorías tomadas del brief. TODO: confirmar la lista vigente con la dueña.
	exec(`INSERT INTO categoria_gasto(nombre,es_fijo_mensual,regla_mes,tope_mensual,tipo_mov,orden) VALUES
		('Arriendo',TRUE,'anterior',NULL,'gasto',1),
		('Nómina Julieth',TRUE,'anterior',NULL,'gasto',2),
		('Nómina',FALSE,'mismo',NULL,'gasto',3),
		('Turnos fin de semana',FALSE,'mismo',NULL,'gasto',4),
		('Honorarios community',TRUE,'mismo',NULL,'gasto',5),
		('Fresha',TRUE,'mismo',NULL,'gasto',6),
		('Luz',TRUE,'mismo',NULL,'gasto',7),
		('TV e internet',TRUE,'mismo',NULL,'gasto',8),
		('Insumos y productos',FALSE,'mismo',NULL,'gasto',9),
		('Cafetería y cortesías',FALSE,'mismo',NULL,'gasto',10),
		('Publicidad TikTok',FALSE,'mismo',NULL,'gasto',11),
		('Publicidad Meta',FALSE,'mismo',NULL,'gasto',12),
		('Vales Julieth',FALSE,'mismo',2000000,'gasto',13),
		('Descuentos Bold',FALSE,'mismo',NULL,'comision_bold',14),
		('Cargos bancarios',FALSE,'mismo',NULL,'cargo_bancario',15),
		('Otros',FALSE,'mismo',NULL,'gasto',16)`)
	exec(`INSERT INTO regla_auto(patron_texto,categoria_id) SELECT '4X1000', id FROM categoria_gasto WHERE nombre='Cargos bancarios'`)
	exec(`INSERT INTO regla_auto(patron_texto,categoria_id) SELECT 'PLAN ORO', id FROM categoria_gasto WHERE nombre='Cargos bancarios'`)
	exec(`INSERT INTO regla_auto(patron_texto,categoria_id) SELECT 'SPOTIFY', id FROM categoria_gasto WHERE nombre='Cargos bancarios'`)
	exec(`INSERT INTO regla_auto(patron_texto,categoria_id) SELECT 'TIKTOK', id FROM categoria_gasto WHERE nombre='Publicidad TikTok'`)
	exec(`INSERT INTO regla_auto(patron_texto,categoria_id) SELECT 'FRESHA', id FROM categoria_gasto WHERE nombre='Fresha'`)
	if pinInicial != "" {
		hash, herr := bcrypt.GenerateFromPassword([]byte(pinInicial), bcrypt.DefaultCost)
		if herr != nil {
			return herr
		}
		exec(`INSERT INTO usuario(nombre,rol,pin_hash) VALUES ('Jessica','socia',?),('Julieth','socia',?),('Valentina','staff',?)`, hash, hash, hash)
		exec(`UPDATE socio s JOIN usuario u ON u.nombre=s.nombre SET s.usuario_id=u.id`)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
