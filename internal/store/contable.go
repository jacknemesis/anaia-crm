package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/contable"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrNoAutorizado = errors.New("usuario o PIN incorrecto")
	ErrMesCerrado   = errors.New("ese mes contable ya está cerrado: registra la corrección como ajuste en un mes abierto")
	ErrNoExiste     = errors.New("no existe")
	// Lo anterior a la fecha de corte vive en el Excel; la plataforma arranca ahí.
	ErrAntesDelArranque = errors.New("ese mes es anterior al arranque de la plataforma: va en el Excel")
)

// ---------- usuarios y sesiones ----------

type Usuario struct {
	ID     int64  `json:"id"`
	Nombre string `json:"nombre"`
	Rol    string `json:"rol"` // socia | staff | turno
	Activo bool   `json:"activo"`
	PinDefinido bool `json:"pin_definido"`
}

func (u Usuario) EsSocia() bool { return u.Rol == "socia" }

func (s *Store) Usuarios(ctx context.Context, soloActivos bool) ([]Usuario, error) {
	q := `SELECT id,nombre,rol,activo,pin_definido FROM usuario`
	if soloActivos {
		q += ` WHERE activo`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY FIELD(rol,'socia','staff','turno'), nombre`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Usuario
	for rows.Next() {
		var u Usuario
		if err := rows.Scan(&u.ID, &u.Nombre, &u.Rol, &u.Activo, &u.PinDefinido); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Login abre una sesión. Con conPIN=false basta elegir el usuario (modo
// temporal pedido por la dueña; se vuelve a exigir con ANAIA_REQUIERE_PIN=true).
func (s *Store) Login(ctx context.Context, usuarioID int64, pin string, conPIN bool) (string, Usuario, error) {
	var u Usuario
	var hash string
	err := s.DB.QueryRowContext(ctx, `SELECT id,nombre,rol,activo,pin_hash FROM usuario WHERE id=? AND activo`, usuarioID).
		Scan(&u.ID, &u.Nombre, &u.Rol, &u.Activo, &hash)
	if err != nil || (conPIN && bcrypt.CompareHashAndPassword([]byte(hash), []byte(pin)) != nil) {
		return "", u, ErrNoAutorizado
	}
	b := make([]byte, 32)
	rand.Read(b)
	tok := hex.EncodeToString(b)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO sesion(token,usuario_id,expira_en) VALUES (?,?,?)`, tok, u.ID, time.Now().Add(30*24*time.Hour))
	return tok, u, err
}

func (s *Store) UsuarioPorToken(ctx context.Context, tok string) (Usuario, error) {
	var u Usuario
	err := s.DB.QueryRowContext(ctx, `SELECT u.id,u.nombre,u.rol,u.activo FROM sesion s JOIN usuario u ON u.id=s.usuario_id
		WHERE s.token=? AND s.expira_en>NOW() AND u.activo`, tok).Scan(&u.ID, &u.Nombre, &u.Rol, &u.Activo)
	if err != nil {
		return u, ErrNoAutorizado
	}
	return u, nil
}

func (s *Store) Logout(ctx context.Context, tok string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM sesion WHERE token=?`, tok)
	return err
}

func (s *Store) CrearUsuario(ctx context.Context, nombre, rol, pin string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO usuario(nombre,rol,pin_hash,pin_definido) VALUES (?,?,?,TRUE)`, nombre, rol, hash)
	return err
}

func (s *Store) ActualizarUsuario(ctx context.Context, id int64, pin string, activo *bool) error {
	if pin != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(pin), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if _, err := s.DB.ExecContext(ctx, `UPDATE usuario SET pin_hash=?, pin_definido=TRUE WHERE id=?`, hash, id); err != nil {
			return err
		}
	}
	if activo != nil {
		if _, err := s.DB.ExecContext(ctx, `UPDATE usuario SET activo=? WHERE id=?`, *activo, id); err != nil {
			return err
		}
		if !*activo {
			s.DB.ExecContext(ctx, `DELETE FROM sesion WHERE usuario_id=?`, id)
		}
	}
	return nil
}

// ---------- catálogo ----------

type Cuenta struct {
	ID           int64  `json:"id"`
	Clave        string `json:"clave"`
	Nombre       string `json:"nombre"`
	Tipo         string `json:"tipo"`
	SaldoInicial int64  `json:"saldo_inicial"`
	Saldo        int64  `json:"saldo"`
	SaldoReal    *int64 `json:"saldo_real"`
	FechaReal    string `json:"fecha_real,omitempty"`
	Congelada    bool   `json:"congelada"`
}

func (s *Store) Cuentas(ctx context.Context) ([]Cuenta, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT c.id,c.clave,c.nombre,c.tipo,c.saldo_inicial,c.congelada,
		  c.saldo_inicial + COALESCE((SELECT SUM(m.signo*m.monto) FROM movimiento m WHERE m.cuenta_id=c.id),0),
		  (SELECT r.monto FROM saldo_real r WHERE r.cuenta_id=c.id ORDER BY r.fecha DESC, r.id DESC LIMIT 1),
		  (SELECT DATE_FORMAT(r.fecha,'%Y-%m-%d') FROM saldo_real r WHERE r.cuenta_id=c.id ORDER BY r.fecha DESC, r.id DESC LIMIT 1)
		FROM cuenta c ORDER BY c.orden`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Cuenta
	for rows.Next() {
		var c Cuenta
		var real sql.NullInt64
		var fecha sql.NullString
		if err := rows.Scan(&c.ID, &c.Clave, &c.Nombre, &c.Tipo, &c.SaldoInicial, &c.Congelada, &c.Saldo, &real, &fecha); err != nil {
			return nil, err
		}
		if real.Valid {
			c.SaldoReal = &real.Int64
			c.FechaReal = fecha.String
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type Bolsillo struct {
	ID           int64  `json:"id"`
	Clave        string `json:"clave"`
	Nombre       string `json:"nombre"`
	SocioID      *int64 `json:"socio_id"`
	SaldoInicial int64  `json:"saldo_inicial"`
	Saldo        int64  `json:"saldo"`
	SoloUsuario  *int64 `json:"-"` // si no es nil, solo esa usuaria lo ve
}

// VisiblesPara quita los bolsillos reservados a otra usuaria. Para quien no
// los ve, ese dinero queda dentro de la operación.
func VisiblesPara(bols []Bolsillo, usuarioID int64) []Bolsillo {
	out := make([]Bolsillo, 0, len(bols))
	for _, b := range bols {
		if b.SoloUsuario == nil || *b.SoloUsuario == usuarioID {
			out = append(out, b)
		}
	}
	return out
}

func (s *Store) Bolsillos(ctx context.Context) ([]Bolsillo, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT b.id,b.clave,b.nombre,b.socio_id,b.solo_usuario_id,b.saldo_inicial,
		  b.saldo_inicial + COALESCE((SELECT SUM(m.signo*m.monto) FROM movimiento m
		    WHERE m.bolsillo_id=b.id AND m.tipo IN ('retiro_utilidad','asignacion_bolsillo','ajuste','liberacion','causacion','pago_pendiente')),0)
		FROM bolsillo b ORDER BY b.orden`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Bolsillo
	for rows.Next() {
		var b Bolsillo
		var socio, solo sql.NullInt64
		if err := rows.Scan(&b.ID, &b.Clave, &b.Nombre, &socio, &solo, &b.SaldoInicial, &b.Saldo); err != nil {
			return nil, err
		}
		if socio.Valid {
			b.SocioID = &socio.Int64
		}
		if solo.Valid {
			b.SoloUsuario = &solo.Int64
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

type Categoria struct {
	ID            int64             `json:"id"`
	Nombre        string            `json:"nombre"`
	EsFijoMensual bool              `json:"es_fijo_mensual"`
	ReglaMes      contable.ReglaMes `json:"regla_mes"`
	TopeMensual   *int64            `json:"tope_mensual"`
	TipoMov       contable.Tipo     `json:"tipo_mov"`
	Activa        bool              `json:"activa"`
	SocioID       *int64            `json:"socio_id"`
	// Grupo es una de las seis categorías del Excel (Nómina, Administrativo,
	// Servicios, Publicitario, Arriendo, Insumos) u otra agrupación del cierre.
	Grupo string `json:"grupo"`
	// MontoFijo: lo que se paga todos los meses (el arriendo).
	MontoFijo *int64 `json:"monto_fijo"`
}

func (s *Store) Categorias(ctx context.Context) ([]Categoria, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,nombre,es_fijo_mensual,regla_mes,tope_mensual,tipo_mov,activa,socio_id,grupo,monto_fijo FROM categoria_gasto ORDER BY orden,nombre`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Categoria
	for rows.Next() {
		var c Categoria
		var tope, socio, fijo sql.NullInt64
		if err := rows.Scan(&c.ID, &c.Nombre, &c.EsFijoMensual, &c.ReglaMes, &tope, &c.TipoMov, &c.Activa, &socio, &c.Grupo, &fijo); err != nil {
			return nil, err
		}
		if fijo.Valid {
			c.MontoFijo = &fijo.Int64
		}
		if socio.Valid {
			c.SocioID = &socio.Int64
		}
		if tope.Valid {
			c.TopeMensual = &tope.Int64
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) categoria(ctx context.Context, id int64) (Categoria, error) {
	cs, err := s.Categorias(ctx)
	if err != nil {
		return Categoria{}, err
	}
	for _, c := range cs {
		if c.ID == id {
			return c, nil
		}
	}
	return Categoria{}, fmt.Errorf("categoría %d: %w", id, ErrNoExiste)
}

func (s *Store) GuardarCategoria(ctx context.Context, c Categoria) error {
	if c.ReglaMes != contable.MismoMes && c.ReglaMes != contable.MesAnterior && c.ReglaMes != contable.PorCupo {
		return errors.New("regla de mes inválida")
	}
	if c.TipoMov == "" {
		c.TipoMov = contable.Gasto
	}
	if c.ID == 0 {
		if c.Grupo == "" {
			c.Grupo = c.Nombre
		}
		_, err := s.DB.ExecContext(ctx, `INSERT INTO categoria_gasto(nombre,es_fijo_mensual,regla_mes,tope_mensual,tipo_mov,grupo,orden)
			VALUES (?,?,?,?,?,?,(SELECT COALESCE(MAX(orden),0)+1 FROM categoria_gasto c2))`,
			c.Nombre, c.EsFijoMensual, c.ReglaMes, c.TopeMensual, c.TipoMov, c.Grupo)
		return err
	}
	if c.ReglaMes == contable.PorCupo && c.TopeMensual == nil {
		return errors.New("un vale por cupo necesita el tope mensual (el sueldo)")
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE categoria_gasto SET nombre=?,es_fijo_mensual=?,regla_mes=?,tope_mensual=?,tipo_mov=?,activa=? WHERE id=?`,
		c.Nombre, c.EsFijoMensual, c.ReglaMes, c.TopeMensual, c.TipoMov, c.Activa, c.ID)
	return err
}

type Socio struct {
	ID            int64  `json:"id"`
	Nombre        string `json:"nombre"`
	UsuarioID     *int64 `json:"usuario_id"`
	PctBP         *int64 `json:"pct_bp"`
	SueldoMensual *int64 `json:"sueldo_mensual"`
}

func (s *Store) Socios(ctx context.Context) ([]Socio, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,nombre,usuario_id,pct_bp,sueldo_mensual FROM socio ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Socio
	for rows.Next() {
		var so Socio
		var uid, pct, sueldo sql.NullInt64
		if err := rows.Scan(&so.ID, &so.Nombre, &uid, &pct, &sueldo); err != nil {
			return nil, err
		}
		if uid.Valid {
			so.UsuarioID = &uid.Int64
		}
		if pct.Valid {
			so.PctBP = &pct.Int64
		}
		if sueldo.Valid {
			so.SueldoMensual = &sueldo.Int64
		}
		out = append(out, so)
	}
	return out, rows.Err()
}

func (s *Store) ActualizarSocio(ctx context.Context, id int64, pctBP, sueldo *int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE socio SET pct_bp=?, sueldo_mensual=? WHERE id=?`, pctBP, sueldo, id)
	return err
}

func (s *Store) Config(ctx context.Context) (map[string]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT clave,valor FROM config`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		rows.Scan(&k, &v)
		out[k] = v
	}
	return out, rows.Err()
}

func (s *Store) GuardarConfig(ctx context.Context, clave, valor string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO config(clave,valor) VALUES (?,?) ON DUPLICATE KEY UPDATE valor=VALUES(valor)`, clave, valor)
	return err
}

func (s *Store) GuardarSaldoInicial(ctx context.Context, tabla string, id, monto int64) error {
	if tabla != "cuenta" && tabla != "bolsillo" {
		return errors.New("tabla inválida")
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE `+tabla+` SET saldo_inicial=? WHERE id=?`, monto, id)
	return err
}

// ---------- movimientos ----------

type NuevoMovimiento struct {
	Tipo         contable.Tipo
	CuentaID     int64
	BolsilloID   int64
	CategoriaID  int64
	Monto        int64
	Signo        int // solo para ajuste
	FechaPago    time.Time
	MesContable  contable.Mes // vacío = se calcula con la regla de la categoría
	Descripcion  string
	Comprobante  string
	RegistradoPor int64
	RelacionadoID int64
	// ExcesoA: qué hacer con lo que pase del tope de un vale: "siguiente" (mes
	// siguiente) o "utilidades" (se descuenta del bolsillo de la socia).
	ExcesoA string
}

// ParteRegistrada describe cómo quedó repartido un vale por cupo.
type ParteRegistrada struct {
	Mes   contable.Mes `json:"mes"`
	Monto int64        `json:"monto"`
	Tipo  string       `json:"tipo"` // gasto | retiro_utilidad
}

func nullable(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func (s *Store) MesCerrado(ctx context.Context, mes contable.Mes) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM cierre_mensual WHERE mes=?`, string(mes)).Scan(&n)
	return n > 0, err
}

// Registrar valida y guarda un movimiento. Es el único camino de escritura.
func (s *Store) Registrar(ctx context.Context, m NuevoMovimiento) (int64, error) {
	if !m.Tipo.Valido() || m.Tipo == contable.Traslado || m.Tipo == contable.AsignacionBolsillo ||
		m.Tipo == contable.Causacion || m.Tipo == contable.PagoPendiente {
		return 0, fmt.Errorf("tipo %q no se registra por esta vía", m.Tipo)
	}
	if m.Monto <= 0 {
		return 0, errors.New("el monto debe ser mayor que cero")
	}
	if m.Tipo.RequiereCuenta() && m.CuentaID == 0 {
		return 0, errors.New("elige la cuenta por donde entró o salió la plata")
	}
	if m.Tipo == contable.RetiroUtilidad && m.BolsilloID == 0 {
		return 0, errors.New("un retiro de utilidades necesita el bolsillo de la socia")
	}
	if m.Tipo == contable.Liberacion {
		if m.BolsilloID == 0 || m.CuentaID != 0 {
			return 0, errors.New("pasar a utilidades sale de un bolsillo y no de una cuenta")
		}
		var saldo int64
		if err := s.DB.QueryRowContext(ctx, `SELECT b.saldo_inicial + COALESCE((SELECT SUM(m.signo*m.monto) FROM movimiento m
			WHERE m.bolsillo_id=b.id AND m.tipo IN ('retiro_utilidad','asignacion_bolsillo','ajuste','liberacion','causacion','pago_pendiente')),0)
			FROM bolsillo b WHERE b.id=?`, m.BolsilloID).Scan(&saldo); err != nil {
			return 0, ErrNoExiste
		}
		if m.Monto > saldo {
			return 0, fmt.Errorf("el bolsillo solo tiene %d", saldo)
		}
		m.Signo = -1
	}
	signo := m.Tipo.SignoCuenta()
	if signo == 0 {
		if m.Signo != 1 && m.Signo != -1 {
			return 0, errors.New("indica si el ajuste suma o resta")
		}
		signo = m.Signo
	}
	if m.CategoriaID != 0 && m.Tipo == contable.Gasto {
		c, err := s.categoria(ctx, m.CategoriaID)
		if err != nil {
			return 0, err
		}
		if c.ReglaMes == contable.PorCupo {
			return 0, errors.New("los vales por cupo se registran con RegistrarConDetalle")
		}
	}
	if m.MesContable == "" {
		regla := contable.MismoMes
		if m.CategoriaID != 0 {
			c, err := s.categoria(ctx, m.CategoriaID)
			if err != nil {
				return 0, err
			}
			regla = c.ReglaMes
		}
		m.MesContable = contable.MesContable(m.FechaPago, regla)
	}
	if cerrado, err := s.MesCerrado(ctx, m.MesContable); err != nil {
		return 0, err
	} else if cerrado {
		return 0, ErrMesCerrado
	}
	if m.MesContable < s.mesArranque(ctx) {
		return 0, ErrAntesDelArranque
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO movimiento
		(tipo,cuenta_id,bolsillo_id,categoria_id,monto,signo,fecha_pago,mes_contable,descripcion,comprobante,registrado_por,movimiento_relacionado_id)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		m.Tipo, nullable(m.CuentaID), nullable(m.BolsilloID), nullable(m.CategoriaID), m.Monto, signo,
		m.FechaPago.Format("2006-01-02"), string(m.MesContable), m.Descripcion, nullIfEmpty(m.Comprobante),
		m.RegistradoPor, nullable(m.RelacionadoID))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Trasladar mueve plata entre cuentas (ej. vuelto devuelto por transferencia:
// sale de Bancolombia, entra a Caja). Son dos filas enlazadas.
func (s *Store) Trasladar(ctx context.Context, origen, destino, monto int64, fecha time.Time, desc string, por int64) error {
	if origen == destino || origen == 0 || destino == 0 {
		return errors.New("elige dos cuentas distintas")
	}
	if monto <= 0 {
		return errors.New("el monto debe ser mayor que cero")
	}
	mes := contable.MesDe(fecha)
	if cerrado, _ := s.MesCerrado(ctx, mes); cerrado {
		return ErrMesCerrado
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := `INSERT INTO movimiento(tipo,cuenta_id,monto,signo,fecha_pago,mes_contable,descripcion,registrado_por,movimiento_relacionado_id)
		VALUES ('traslado',?,?,?,?,?,?,?,?)`
	r, err := tx.ExecContext(ctx, q, origen, monto, -1, fecha.Format("2006-01-02"), string(mes), desc, por, nil)
	if err != nil {
		return err
	}
	salida, _ := r.LastInsertId()
	r, err = tx.ExecContext(ctx, q, destino, monto, 1, fecha.Format("2006-01-02"), string(mes), desc, por, salida)
	if err != nil {
		return err
	}
	entrada, _ := r.LastInsertId()
	if _, err := tx.ExecContext(ctx, `UPDATE movimiento SET movimiento_relacionado_id=? WHERE id=?`, entrada, salida); err != nil {
		return err
	}
	return tx.Commit()
}

type Movimiento struct {
	ID           int64  `json:"id"`
	Tipo         string `json:"tipo"`
	Cuenta       string `json:"cuenta"`
	CuentaClave  string `json:"cuenta_clave"`
	Bolsillo     string `json:"bolsillo"`
	Categoria    string `json:"categoria"`
	Monto        int64  `json:"monto"`
	Signo        int    `json:"signo"`
	FechaPago    string `json:"fecha_pago"`
	MesContable  string `json:"mes_contable"`
	Descripcion  string `json:"descripcion"`
	Comprobante  string `json:"comprobante"`
	RegistradoPor string `json:"registrado_por"`
	Estado       string `json:"estado"`
	CreadoEn     time.Time `json:"creado_en"`
}

// Movimientos lista un mes contable. Si soloCaja, solo los de caja (rol turno).
func (s *Store) Movimientos(ctx context.Context, mes contable.Mes, soloCaja, sinBolsillos bool) ([]Movimiento, error) {
	q := `SELECT m.id,m.tipo,COALESCE(c.nombre,''),COALESCE(c.clave,''),COALESCE(b.nombre,''),COALESCE(g.nombre,''),
		m.monto,m.signo,DATE_FORMAT(m.fecha_pago,'%Y-%m-%d'),m.mes_contable,m.descripcion,COALESCE(m.comprobante,''),
		u.nombre,m.estado,m.creado_en
		FROM movimiento m
		LEFT JOIN cuenta c ON c.id=m.cuenta_id
		LEFT JOIN bolsillo b ON b.id=m.bolsillo_id
		LEFT JOIN categoria_gasto g ON g.id=m.categoria_id
		JOIN usuario u ON u.id=m.registrado_por
		WHERE m.mes_contable=?`
	if soloCaja {
		q += ` AND c.clave='caja'`
	}
	if sinBolsillos {
		q += ` AND m.tipo NOT IN ('retiro_utilidad','asignacion_bolsillo')`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY m.fecha_pago DESC, m.id DESC`, string(mes))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Movimiento{}
	for rows.Next() {
		var m Movimiento
		if err := rows.Scan(&m.ID, &m.Tipo, &m.Cuenta, &m.CuentaClave, &m.Bolsillo, &m.Categoria, &m.Monto, &m.Signo,
			&m.FechaPago, &m.MesContable, &m.Descripcion, &m.Comprobante, &m.RegistradoPor, &m.Estado, &m.CreadoEn); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) lineas(ctx context.Context, mes contable.Mes) ([]contable.Linea, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT tipo,monto,signo,COALESCE(cuenta_id,0),COALESCE(bolsillo_id,0) FROM movimiento WHERE mes_contable=?`, string(mes))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []contable.Linea
	for rows.Next() {
		var l contable.Linea
		if err := rows.Scan(&l.Tipo, &l.Monto, &l.Signo, &l.CuentaID, &l.BolsilloID); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

type GastoCategoria struct {
	Categoria string `json:"categoria"`
	Grupo     string `json:"grupo"`
	Total     int64  `json:"total"`
	Veces     int    `json:"veces"`
}

func (s *Store) GastosPorCategoria(ctx context.Context, mes contable.Mes) ([]GastoCategoria, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT COALESCE(g.nombre,'Sin categoría'), COALESCE(NULLIF(g.grupo,''),g.nombre,'Otros'),
		  SUM(CASE WHEN m.tipo='reintegro' THEN -m.monto ELSE m.monto END), COUNT(*)
		FROM movimiento m LEFT JOIN categoria_gasto g ON g.id=m.categoria_id
		WHERE m.mes_contable=? AND m.tipo IN ('gasto','comision_bold','cargo_bancario','reintegro','causacion')
		GROUP BY g.nombre, g.grupo ORDER BY 3 DESC`, string(mes))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []GastoCategoria{}
	for rows.Next() {
		var g GastoCategoria
		if err := rows.Scan(&g.Categoria, &g.Grupo, &g.Total, &g.Veces); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// ---------- resumen y alertas ----------

type Alerta struct {
	Nivel   string `json:"nivel"` // aviso | problema
	Mensaje string `json:"mensaje"`
}

func (s *Store) Resultado(ctx context.Context, mes contable.Mes) (contable.Resultado, error) {
	ls, err := s.lineas(ctx, mes)
	if err != nil {
		return contable.Resultado{}, err
	}
	return contable.EstadoResultados(ls), nil
}

func (s *Store) Alertas(ctx context.Context, mes contable.Mes, cuentas []Cuenta, inv contable.Invariante) ([]Alerta, error) {
	out := []Alerta{}
	cats, err := s.Categorias(ctx)
	if err != nil {
		return nil, err
	}
	gastos, err := s.GastosPorCategoria(ctx, mes)
	if err != nil {
		return nil, err
	}
	porCat := map[string]GastoCategoria{}
	for _, g := range gastos {
		porCat[g.Categoria] = g
	}
	for _, c := range cats {
		if !c.Activa {
			continue
		}
		g := porCat[c.Nombre]
		if c.EsFijoMensual && g.Veces == 0 {
			out = append(out, Alerta{"aviso", fmt.Sprintf("Falta registrar %s en %s", c.Nombre, nombreMes(mes))})
		}
		if c.EsFijoMensual && g.Veces > 1 {
			out = append(out, Alerta{"problema", fmt.Sprintf("%s aparece %d veces en %s: revisa si está duplicado", c.Nombre, g.Veces, nombreMes(mes))})
		}
		if c.TopeMensual != nil && g.Total > *c.TopeMensual {
			out = append(out, Alerta{"problema", fmt.Sprintf("%s supera el tope por %s: el excedente va como retiro de utilidades", c.Nombre, pesos(g.Total-*c.TopeMensual))})
		}
	}
	for _, c := range cuentas {
		if c.SaldoReal != nil && *c.SaldoReal != c.Saldo {
			d := *c.SaldoReal - c.Saldo
			verbo := "sobran"
			if d < 0 {
				verbo, d = "faltan", -d
			}
			out = append(out, Alerta{"problema", fmt.Sprintf("En %s %s %s frente a lo registrado (corte %s)", c.Nombre, verbo, pesos(d), c.FechaReal)})
		}
	}
	if !inv.Cuadra {
		out = append(out, Alerta{"problema", fmt.Sprintf("Los bolsillos tienen asignado %s más de lo que hay en las cuentas", pesos(-inv.Operacion))})
	}
	var dif int64
	var fecha string
	err = s.DB.QueryRowContext(ctx, `SELECT diferencia, DATE_FORMAT(fecha,'%Y-%m-%d') FROM arqueo_caja ORDER BY fecha DESC, id DESC LIMIT 1`).Scan(&dif, &fecha)
	if err == nil && dif != 0 {
		out = append(out, Alerta{"aviso", fmt.Sprintf("El último arqueo (%s) quedó con diferencia de %s", fecha, pesos(dif))})
	}
	return out, nil
}

var meses = [...]string{"enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}

func nombreMes(m contable.Mes) string {
	t := m.Inicio()
	return fmt.Sprintf("%s %d", meses[t.Month()-1], t.Year())
}

func pesos(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var out []byte
	for i, r := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, r)
	}
	if neg {
		return "−$" + string(out)
	}
	return "$" + string(out)
}

// ---------- arqueo ----------

func (s *Store) PrepararArqueo(ctx context.Context, fecha time.Time) (contable.Arqueo, error) {
	var a contable.Arqueo
	err := s.DB.QueryRowContext(ctx, `SELECT contado FROM arqueo_caja WHERE fecha<? ORDER BY fecha DESC, id DESC LIMIT 1`, fecha.Format("2006-01-02")).Scan(&a.SaldoInicial)
	if errors.Is(err, sql.ErrNoRows) {
		err = s.DB.QueryRowContext(ctx, `SELECT saldo_inicial FROM cuenta WHERE clave='caja'`).Scan(&a.SaldoInicial)
	}
	if err != nil {
		return a, err
	}
	err = s.DB.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(CASE WHEN m.signo>0 AND m.tipo IN ('venta','abono') THEN m.monto ELSE 0 END),0),
		       COALESCE(SUM(CASE WHEN m.signo<0 THEN m.monto ELSE 0 END),0)
		FROM movimiento m JOIN cuenta c ON c.id=m.cuenta_id
		WHERE c.clave='caja' AND m.fecha_pago=?`, fecha.Format("2006-01-02")).Scan(&a.VentasEfectivo, &a.Vales)
	return a, err
}

func (s *Store) GuardarArqueo(ctx context.Context, fecha time.Time, a contable.Arqueo, nota string, por int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	f := fecha.Format("2006-01-02")
	if _, err := tx.ExecContext(ctx, `INSERT INTO arqueo_caja(fecha,usuario_id,saldo_inicial,ventas_efectivo,vales,esperado,contado,diferencia,nota)
		VALUES (?,?,?,?,?,?,?,?,?)`, f, por, a.SaldoInicial, a.VentasEfectivo, a.Vales, a.Esperado(), a.Contado, a.Diferencia(), nota); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO saldo_real(cuenta_id,fecha,monto,origen,registrado_por)
		SELECT id,?,?,'arqueo',? FROM cuenta WHERE clave='caja'`, f, a.Contado, por); err != nil {
		return err
	}
	return tx.Commit()
}

type ArqueoGuardado struct {
	Fecha      string `json:"fecha"`
	Usuario    string `json:"usuario"`
	Esperado   int64  `json:"esperado"`
	Contado    int64  `json:"contado"`
	Diferencia int64  `json:"diferencia"`
	Nota       string `json:"nota"`
}

func (s *Store) Arqueos(ctx context.Context, limite int) ([]ArqueoGuardado, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DATE_FORMAT(a.fecha,'%Y-%m-%d'),u.nombre,a.esperado,a.contado,a.diferencia,a.nota
		FROM arqueo_caja a JOIN usuario u ON u.id=a.usuario_id ORDER BY a.fecha DESC, a.id DESC LIMIT ?`, limite)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ArqueoGuardado{}
	for rows.Next() {
		var a ArqueoGuardado
		if err := rows.Scan(&a.Fecha, &a.Usuario, &a.Esperado, &a.Contado, &a.Diferencia, &a.Nota); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) RegistrarSaldoReal(ctx context.Context, cuentaID, monto int64, fecha time.Time, por int64) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO saldo_real(cuenta_id,fecha,monto,origen,registrado_por) VALUES (?,?,?,'manual',?)`,
		cuentaID, fecha.Format("2006-01-02"), monto, por)
	return err
}

// ---------- cierre mensual ----------

type ManualesCierre struct {
	Reinversion    int64  `json:"reinversion"`
	AhorroEmpleada int64  `json:"ahorro_empleada"`
	AbonoDeuda     int64  `json:"abono_deuda"`
	Nota           string `json:"nota"`
}

type VistaCierre struct {
	Mes       contable.Mes       `json:"mes"`
	Cerrado   bool               `json:"cerrado"`
	CerradoEn *time.Time         `json:"cerrado_en,omitempty"`
	Resultado contable.Resultado `json:"resultado"`
	Gastos    []GastoCategoria   `json:"gastos"`
	Cascada   *contable.Cascada  `json:"cascada,omitempty"`
	Error     string             `json:"error,omitempty"`
	DiezmoPct int64              `json:"diezmo_pct_bp"`
	// Fijos del mes (arriendo, sueldos de las socias) con lo pagado y lo que
	// falta. PorPagar es lo que falta: entra como gasto del mes al cerrar.
	Fijos    []Fijo `json:"fijos"`
	PorPagar int64  `json:"por_pagar"`
}

func (s *Store) entradaCierre(ctx context.Context, utilidad int64, man ManualesCierre) (contable.EntradaCierre, error) {
	cfg, err := s.Config(ctx)
	if err != nil {
		return contable.EntradaCierre{}, err
	}
	diezmo, _ := strconv.ParseInt(cfg["diezmo_pct_bp"], 10, 64)
	socios, err := s.Socios(ctx)
	if err != nil {
		return contable.EntradaCierre{}, err
	}
	bols, err := s.Bolsillos(ctx)
	if err != nil {
		return contable.EntradaCierre{}, err
	}
	e := contable.EntradaCierre{Utilidad: utilidad, DiezmoPctBP: diezmo,
		Reinversion: man.Reinversion, AhorroEmpleada: man.AhorroEmpleada, AbonoDeuda: man.AbonoDeuda}
	for _, so := range socios {
		sc := contable.Socia{ID: so.ID, Nombre: so.Nombre}
		if so.PctBP != nil {
			sc.PctBP = *so.PctBP
		}
		for _, b := range bols {
			if b.SocioID != nil && *b.SocioID == so.ID {
				sc.Bolsillo = b.ID
			}
		}
		e.Socias = append(e.Socias, sc)
	}
	return e, nil
}

func (s *Store) VerCierre(ctx context.Context, mes contable.Mes, man ManualesCierre) (VistaCierre, error) {
	v := VistaCierre{Mes: mes}
	var detalle []byte
	var en time.Time
	err := s.DB.QueryRowContext(ctx, `SELECT detalle_json, cerrado_en FROM cierre_mensual WHERE mes=?`, string(mes)).Scan(&detalle, &en)
	if err == nil {
		v.Cerrado, v.CerradoEn = true, &en
		var c contable.Cascada
		json.Unmarshal(detalle, &c)
		v.Cascada = &c
	} else if !errors.Is(err, sql.ErrNoRows) {
		return v, err
	}
	if v.Resultado, err = s.Resultado(ctx, mes); err != nil {
		return v, err
	}
	if v.Gastos, err = s.GastosPorCategoria(ctx, mes); err != nil {
		return v, err
	}
	if v.Fijos, err = s.Fijos(ctx, mes); err != nil {
		return v, err
	}
	if v.Cerrado {
		return v, nil
	}
	for _, f := range v.Fijos {
		v.PorPagar += f.Pendiente
	}
	e, err := s.entradaCierre(ctx, v.Resultado.Utilidad-v.PorPagar, man)
	if err != nil {
		return v, err
	}
	v.DiezmoPct = e.DiezmoPctBP
	c, cerr := contable.CalcularCascada(e)
	v.Cascada = &c
	if cerr != nil {
		v.Error = cerr.Error()
	}
	return v, nil
}

// Cerrar guarda el cierre y asigna a cada bolsillo su parte. Después de esto el
// mes no acepta más movimientos.
func (s *Store) Cerrar(ctx context.Context, mes contable.Mes, man ManualesCierre, por int64) (VistaCierre, error) {
	v, err := s.VerCierre(ctx, mes, man)
	if err != nil {
		return v, err
	}
	if v.Cerrado {
		return v, ErrMesCerrado
	}
	if v.Error != "" {
		return v, errors.New(v.Error)
	}
	c := *v.Cascada
	detalle, _ := json.Marshal(c)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return v, err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, `INSERT INTO cierre_mensual(mes,ventas_total,gastos_total,utilidad,diezmo,reinversion,ahorro_empleada,abono_deuda,detalle_json,nota,cerrado_por)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`, string(mes), v.Resultado.Ventas, v.Resultado.Gastos+v.PorPagar, c.Utilidad,
		c.Diezmo, c.Reinversion, c.AhorroEmpleada, c.AbonoDeuda, detalle, man.Nota, por)
	if err != nil {
		return v, err
	}
	cierreID, _ := r.LastInsertId()
	fecha := mes.Siguiente().Inicio().AddDate(0, 0, -1).Format("2006-01-02") // último día del mes
	asignar := func(clave string, bolsilloID, monto int64) error {
		if monto <= 0 {
			return nil
		}
		q := `INSERT INTO movimiento(tipo,bolsillo_id,monto,signo,fecha_pago,mes_contable,descripcion,registrado_por,cierre_id,estado)
			VALUES ('asignacion_bolsillo',?,?,1,?,?,?,?,?,'validado')`
		if bolsilloID == 0 {
			q = `INSERT INTO movimiento(tipo,bolsillo_id,monto,signo,fecha_pago,mes_contable,descripcion,registrado_por,cierre_id,estado)
				SELECT 'asignacion_bolsillo',id,?,1,?,?,?,?,?,'validado' FROM bolsillo WHERE clave='` + clave + `'`
			_, err := tx.ExecContext(ctx, q, monto, fecha, string(mes), "Cierre "+string(mes), por, cierreID)
			return err
		}
		_, err := tx.ExecContext(ctx, q, bolsilloID, monto, fecha, string(mes), "Cierre "+string(mes), por, cierreID)
		return err
	}
	// Lo que falta pagar de los fijos queda como gasto del mes y apartado en
	// "Por pagar" hasta que llegue el comprobante.
	for _, f := range v.Fijos {
		if f.Pendiente <= 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO movimiento(tipo,bolsillo_id,categoria_id,monto,signo,fecha_pago,mes_contable,descripcion,registrado_por,cierre_id,estado)
			SELECT 'causacion',id,?,?,1,?,?,?,?,?,'validado' FROM bolsillo WHERE clave='por_pagar'`,
			f.CategoriaID, f.Pendiente, fecha, string(mes), "Por pagar al cierre: "+f.Nombre, por, cierreID); err != nil {
			return v, err
		}
	}
	for _, a := range []struct {
		clave string
		monto int64
	}{{"diezmo", c.Diezmo}, {"reinversion", c.Reinversion}, {"ahorro_empleada", c.AhorroEmpleada}, {"deuda", c.AbonoDeuda}} {
		if err := asignar(a.clave, 0, a.monto); err != nil {
			return v, err
		}
	}
	for _, rp := range c.Repartos {
		if rp.Socia.Bolsillo == 0 && rp.Monto > 0 {
			return v, fmt.Errorf("%s no tiene bolsillo de utilidades", rp.Socia.Nombre)
		}
		if err := asignar("", rp.Socia.Bolsillo, rp.Monto); err != nil {
			return v, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE movimiento SET estado='validado' WHERE mes_contable=? AND estado='pendiente'`, string(mes)); err != nil {
		return v, err
	}
	if err := tx.Commit(); err != nil {
		return v, err
	}
	return s.VerCierre(ctx, mes, man)
}

// RegistrarVale reparte un vale de sueldo de una socia: llena primero el mes
// anterior (si sigue abierto) y luego el mes del pago, sin pasar el tope. Lo
// que sobra va al mes siguiente o a sus utilidades, según m.ExcesoA.
func (s *Store) RegistrarVale(ctx context.Context, m NuevoMovimiento, c Categoria) ([]ParteRegistrada, error) {
	if c.TopeMensual == nil || *c.TopeMensual <= 0 {
		return nil, fmt.Errorf("%s no tiene tope configurado: ponlo en Ajustes", c.Nombre)
	}
	actual := contable.MesDe(m.FechaPago)
	candidatos, usado, err := s.cupoVale(ctx, c, actual, m.MesContable)
	if err != nil {
		return nil, err
	}
	partesCupo, exceso := contable.RepartirCupo(m.Monto, *c.TopeMensual, candidatos, usado)
	var partes []ParteRegistrada
	for _, p := range partesCupo {
		partes = append(partes, ParteRegistrada{Mes: p.Mes, Monto: p.Monto, Tipo: "gasto"})
	}
	var bolsillo int64
	if exceso > 0 {
		if m.ExcesoA == "utilidades" {
			if c.SocioID == nil {
				return nil, fmt.Errorf("%s no está ligada a una socia", c.Nombre)
			}
			if err := s.DB.QueryRowContext(ctx, `SELECT id FROM bolsillo WHERE socio_id=?`, *c.SocioID).Scan(&bolsillo); err != nil {
				return nil, fmt.Errorf("la socia no tiene bolsillo de utilidades: %w", err)
			}
			partes = append(partes, ParteRegistrada{Mes: actual, Monto: exceso, Tipo: "retiro_utilidad"})
		} else {
			partes = append(partes, ParteRegistrada{Mes: candidatos[len(candidatos)-1].Siguiente(), Monto: exceso, Tipo: "gasto"})
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for i, p := range partes {
		desc := m.Descripcion
		if len(partes) > 1 {
			desc = strings.TrimSpace(fmt.Sprintf("%s (parte %d de %d)", desc, i+1, len(partes)))
		}
		var catID, bolID any = c.ID, nil
		if p.Tipo == "retiro_utilidad" {
			catID, bolID = nil, bolsillo
			desc = strings.TrimSpace("Excedente de vale " + m.Descripcion)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO movimiento
			(tipo,cuenta_id,bolsillo_id,categoria_id,monto,signo,fecha_pago,mes_contable,descripcion,comprobante,registrado_por)
			VALUES (?,?,?,?,?,-1,?,?,?,?,?)`, p.Tipo, nullable(m.CuentaID), bolID, catID, p.Monto,
			m.FechaPago.Format("2006-01-02"), string(p.Mes), desc, nullIfEmpty(m.Comprobante), m.RegistradoPor); err != nil {
			return nil, err
		}
	}
	return partes, tx.Commit()
}

// RegistrarConDetalle registra un movimiento y dice en qué mes(es) quedó.
// Es la entrada que usa la API: los vales por cupo pueden partirse.
func (s *Store) RegistrarConDetalle(ctx context.Context, m NuevoMovimiento) ([]ParteRegistrada, error) {
	// Si la categoría tiene algo causado sin pagar (el arriendo de un mes ya
	// cerrado, el sueldo que una socia no alcanzó a sacar), este pago lo
	// cubre primero y no vuelve a contar como gasto.
	if m.CategoriaID != 0 && m.Tipo == contable.Gasto && m.Monto > 0 && m.CuentaID != 0 {
		pend, err := s.PorPagar(ctx)
		if err != nil {
			return nil, err
		}
		if p := pend[m.CategoriaID]; p > 0 {
			parte := min(p, m.Monto)
			resto := m
			resto.Monto -= parte
			var partes []ParteRegistrada
			if resto.Monto > 0 {
				if partes, err = s.registrarSinPendiente(ctx, resto); err != nil {
					return nil, err
				}
			}
			mes, err := s.MesAbierto(ctx, m.FechaPago)
			if err != nil {
				return nil, err
			}
			if _, err := s.DB.ExecContext(ctx, `INSERT INTO movimiento
				(tipo,cuenta_id,bolsillo_id,categoria_id,monto,signo,fecha_pago,mes_contable,descripcion,comprobante,registrado_por)
				SELECT 'pago_pendiente',?,id,?,?,-1,?,?,?,?,? FROM bolsillo WHERE clave='por_pagar'`,
				m.CuentaID, m.CategoriaID, parte, m.FechaPago.Format("2006-01-02"), string(mes),
				strings.TrimSpace(m.Descripcion+" (estaba por pagar)"), nullIfEmpty(m.Comprobante), m.RegistradoPor); err != nil {
				return nil, err
			}
			return append([]ParteRegistrada{{Mes: mes, Monto: parte, Tipo: "pago_pendiente"}}, partes...), nil
		}
	}
	return s.registrarSinPendiente(ctx, m)
}

func (s *Store) registrarSinPendiente(ctx context.Context, m NuevoMovimiento) ([]ParteRegistrada, error) {
	if m.CategoriaID != 0 && m.Tipo == contable.Gasto {
		c, err := s.categoria(ctx, m.CategoriaID)
		if err != nil {
			return nil, err
		}
		// Un fijo (el arriendo) va al mes abierto más antiguo que aún no lo
		// tenga pagado: el del 3 de diciembre es de noviembre si noviembre
		// sigue abierto; si se paga antes, es del mes en curso.
		if m.MesContable == "" && c.ReglaMes != contable.PorCupo && c.MontoFijo != nil && *c.MontoFijo > 0 {
			if meses, usado, err := s.cupoVale(ctx, c, contable.MesDe(m.FechaPago), ""); err == nil {
				m.MesContable = meses[len(meses)-1]
				for _, mes := range meses {
					if usado[mes] < *c.MontoFijo {
						m.MesContable = mes
						break
					}
				}
			}
		}
		if c.ReglaMes == contable.PorCupo {
			if m.Monto <= 0 {
				return nil, errors.New("el monto debe ser mayor que cero")
			}
			if m.CuentaID == 0 {
				return nil, errors.New("elige la cuenta por donde salió la plata")
			}
			return s.RegistrarVale(ctx, m, c)
		}
	}
	id, err := s.Registrar(ctx, m)
	if err != nil {
		return nil, err
	}
	var mes string
	if err := s.DB.QueryRowContext(ctx, `SELECT mes_contable FROM movimiento WHERE id=?`, id).Scan(&mes); err != nil {
		return nil, err
	}
	return []ParteRegistrada{{Mes: contable.Mes(mes), Monto: m.Monto, Tipo: string(m.Tipo)}}, nil
}

// AnularMovimiento quita un registro equivocado (una prueba, un valor mal
// digitado) de un mes abierto. Guarda una copia completa en
// movimiento_anulado con el motivo y quién lo hizo. Un traslado se anula con
// su pareja. No se puede anular lo que ya está emparejado con el banco o
// asignado en un cierre.
func (s *Store) AnularMovimiento(ctx context.Context, id int64, motivo string, por int64) error {
	motivo = strings.TrimSpace(motivo)
	if motivo == "" {
		return errors.New("escribe por qué se anula")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ids := []int64{id}
	var mes string
	var rel sql.NullInt64
	var cierre sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT mes_contable, movimiento_relacionado_id, cierre_id FROM movimiento WHERE id=? FOR UPDATE`, id).Scan(&mes, &rel, &cierre)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoExiste
	} else if err != nil {
		return err
	}
	if cierre.Valid {
		return errors.New("ese registro viene de un cierre de mes: corrígelo con un ajuste")
	}
	var tipo string
	tx.QueryRowContext(ctx, `SELECT tipo FROM movimiento WHERE id=?`, id).Scan(&tipo)
	if tipo == string(contable.Traslado) && rel.Valid {
		ids = append(ids, rel.Int64)
	}
	if cerrado, err := s.MesCerrado(ctx, contable.Mes(mes)); err != nil {
		return err
	} else if cerrado {
		return ErrMesCerrado
	}
	for _, x := range ids {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM extracto_linea WHERE movimiento_id=?`, x).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return errors.New("ese registro ya está emparejado con el banco: deshaz el emparejamiento primero")
		}
	}
	// Romper referencias entre las dos filas de un traslado antes de borrar.
	for _, x := range ids {
		if _, err := tx.ExecContext(ctx, `UPDATE movimiento SET movimiento_relacionado_id=NULL WHERE id=?`, x); err != nil {
			return err
		}
	}
	for _, x := range ids {
		if _, err := tx.ExecContext(ctx, `INSERT INTO movimiento_anulado(movimiento_id,datos,motivo,anulado_por)
			SELECT id, JSON_OBJECT('tipo',tipo,'cuenta_id',cuenta_id,'bolsillo_id',bolsillo_id,'categoria_id',categoria_id,
			  'monto',monto,'signo',signo,'fecha_pago',fecha_pago,'mes_contable',mes_contable,'descripcion',descripcion,
			  'comprobante',comprobante,'registrado_por',registrado_por,'creado_en',creado_en), ?, ?
			FROM movimiento WHERE id=?`, motivo, por, x); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM movimiento WHERE id=?`, x); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// mesArranque es el mes de la fecha de corte (config fecha_corte). Ningún
// movimiento puede caer antes: eso quedó en el Excel.
func (s *Store) mesArranque(ctx context.Context) contable.Mes {
	var f string
	s.DB.QueryRowContext(ctx, `SELECT valor FROM config WHERE clave='fecha_corte'`).Scan(&f)
	if t, err := time.Parse("2006-01-02", f); err == nil {
		return contable.MesDe(t)
	}
	return ""
}
