package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	maxFallos      = 5
	tiempoBloqueo  = 15 * time.Minute
	duracionSesion = 30 * 24 * time.Hour
)

var (
	ErrPINIncorrecto = errors.New("ese no es tu PIN")
	ErrPINViejo      = errors.New("tu PIN es de los anteriores: pídele a una socia que te ponga uno nuevo en Ajustes")
)

// ErrBloqueado: demasiados PIN equivocados seguidos.
type ErrBloqueado struct{ Falta time.Duration }

func (e ErrBloqueado) Error() string {
	m := int(math.Ceil(e.Falta.Minutes()))
	if m <= 1 {
		return "demasiados intentos: espera un minuto y vuelve a probar"
	}
	return fmt.Sprintf("demasiados intentos: espera %d minutos y vuelve a probar", m)
}

// ValidarPIN aplica la regla para los PIN nuevos.
func ValidarPIN(pin string) error {
	if len(pin) < 6 || len(pin) > 8 {
		return errors.New("el PIN debe tener entre 6 y 8 números")
	}
	for _, c := range pin {
		if c < '0' || c > '9' {
			return errors.New("el PIN solo lleva números")
		}
	}
	// Todos los pasos iguales: 111111, 123456, 987654.
	paso, facil := int(pin[1])-int(pin[0]), true
	for i := 2; i < len(pin); i++ {
		facil = facil && int(pin[i])-int(pin[i-1]) == paso
	}
	if facil && paso >= -1 && paso <= 1 {
		return errors.New("ese PIN es muy fácil de adivinar: usa otro")
	}
	return nil
}

// verificarPIN compara el PIN y lleva la cuenta de fallos. La fila de
// acceso_usuario queda tomada mientras se compara, así que varios intentos a la
// vez se cuentan uno por uno.
func (s *Store) verificarPIN(ctx context.Context, usuarioID int64, pin string) (seguro bool, err error) {
	if _, err := s.DB.ExecContext(ctx, `INSERT IGNORE INTO acceso_usuario(usuario_id) SELECT id FROM usuario WHERE id=? AND activo`, usuarioID); err != nil {
		return false, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var fallos int
	var hasta sql.NullTime
	err = tx.QueryRowContext(ctx, `SELECT fallos,bloqueado_hasta,pin_seguro FROM acceso_usuario WHERE usuario_id=? FOR UPDATE`, usuarioID).
		Scan(&fallos, &hasta, &seguro)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNoAutorizado
	}
	if err != nil {
		return false, err
	}
	ahora := time.Now()
	if hasta.Valid {
		if falta := hasta.Time.Sub(ahora); falta > 0 {
			return false, ErrBloqueado{falta}
		}
		fallos = 0
	}
	var hash string
	if err := tx.QueryRowContext(ctx, `SELECT pin_hash FROM usuario WHERE id=? AND activo`, usuarioID).Scan(&hash); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, ErrNoAutorizado
		}
		return false, err
	}
	var res error
	var nuevo any
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(pin)) == nil {
		fallos = 0
	} else {
		fallos++
		res = ErrNoAutorizado
		if fallos >= maxFallos {
			nuevo, res = ahora.Add(tiempoBloqueo), ErrBloqueado{tiempoBloqueo}
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE acceso_usuario SET fallos=?, bloqueado_hasta=? WHERE usuario_id=?`, fallos, nuevo, usuarioID); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return seguro, res
}

// Login abre una sesión. Con conPIN=false basta elegir el usuario (modo
// temporal; se apaga al encender el PIN en Ajustes).
func (s *Store) Login(ctx context.Context, usuarioID int64, pin string, conPIN bool) (string, Usuario, error) {
	var u Usuario
	if conPIN {
		seguro, err := s.verificarPIN(ctx, usuarioID, pin)
		if err != nil {
			return "", u, err
		}
		if !seguro && s.RequierePIN(ctx) {
			return "", u, ErrPINViejo
		}
	}
	err := s.DB.QueryRowContext(ctx, `SELECT id,nombre,rol,activo FROM usuario WHERE id=? AND activo`, usuarioID).
		Scan(&u.ID, &u.Nombre, &u.Rol, &u.Activo)
	if err != nil {
		return "", u, ErrNoAutorizado
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", u, err
	}
	tok := hex.EncodeToString(b)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO sesion(token,usuario_id,expira_en) VALUES (?,?,?)`, tok, u.ID, time.Now().Add(duracionSesion))
	return tok, u, err
}

// marcarPIN deja anotado que el PIN cumple la regla nueva y borra los fallos.
func marcarPIN(ctx context.Context, tx *sql.Tx, usuarioID int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO acceso_usuario(usuario_id,pin_seguro) VALUES (?,TRUE)
		ON DUPLICATE KEY UPDATE pin_seguro=TRUE, fallos=0, bloqueado_hasta=NULL`, usuarioID)
	return err
}

func (s *Store) CrearUsuario(ctx context.Context, nombre, rol, pin string) error {
	if err := ValidarPIN(pin); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO usuario(nombre,rol,pin_hash,pin_definido) VALUES (?,?,?,TRUE)`, nombre, rol, hash)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if err := marcarPIN(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit()
}

// ActualizarUsuario cambia el PIN o el permiso de entrar. Cambiar el PIN cierra
// las demás sesiones de esa persona; sesionActual es la única que se conserva.
func (s *Store) ActualizarUsuario(ctx context.Context, id int64, pin string, activo *bool, sesionActual string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if pin != "" {
		if err := ValidarPIN(pin); err != nil {
			return err
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE usuario SET pin_hash=?, pin_definido=TRUE WHERE id=?`, hash, id); err != nil {
			return err
		}
		if err := marcarPIN(ctx, tx, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sesion WHERE usuario_id=? AND token<>?`, id, sesionActual); err != nil {
			return err
		}
	}
	if activo != nil {
		if _, err := tx.ExecContext(ctx, `UPDATE usuario SET activo=? WHERE id=?`, *activo, id); err != nil {
			return err
		}
		if !*activo {
			if _, err := tx.ExecContext(ctx, `DELETE FROM sesion WHERE usuario_id=?`, id); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *Store) RequierePIN(ctx context.Context) bool {
	var v string
	err := s.DB.QueryRowContext(ctx, `SELECT valor FROM config WHERE clave='requiere_pin'`).Scan(&v)
	// Si la base falla, se pide PIN: ante la duda, cerrado.
	return v == "true" || (err != nil && !errors.Is(err, sql.ErrNoRows))
}

// ActivarPIN enciende o apaga el PIN. Quien lo hace confirma con el suyo: así
// nadie se queda afuera por un PIN mal escrito ni lo apaga con un celular ajeno.
// Al encenderlo se cierran todas las sesiones abiertas.
func (s *Store) ActivarPIN(ctx context.Context, activo bool, usuarioID int64, pin string) error {
	if activo {
		us, err := s.Usuarios(ctx, true)
		if err != nil {
			return err
		}
		var faltan []string
		for _, u := range us {
			if !u.PinDefinido {
				faltan = append(faltan, u.Nombre)
			}
		}
		if len(faltan) > 0 {
			return fmt.Errorf("antes de pedir PIN, ponle uno de 6 a 8 números a: %s", strings.Join(faltan, ", "))
		}
	}
	if _, err := s.verificarPIN(ctx, usuarioID, pin); err != nil {
		if errors.Is(err, ErrNoAutorizado) {
			return ErrPINIncorrecto
		}
		return err
	}
	v := "false"
	if activo {
		v = "true"
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO config(clave,valor) VALUES ('requiere_pin',?) ON DUPLICATE KEY UPDATE valor=VALUES(valor)`, v); err != nil {
		return err
	}
	if activo {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sesion`); err != nil {
			return err
		}
	}
	return tx.Commit()
}
