// Package contable contiene las reglas del módulo contable de Anaia Spa.
// No conoce la base de datos ni HTTP: recibe datos y devuelve resultados,
// para poder probar cada regla de forma aislada.
//
// Todos los montos son pesos colombianos enteros (int64). COP no usa centavos.
package contable

import (
	"errors"
	"fmt"
	"time"
)

// Tipo de movimiento (sección 4.3 del brief).
type Tipo string

const (
	Venta             Tipo = "venta"
	Abono             Tipo = "abono"
	Gasto             Tipo = "gasto"
	ComisionBold      Tipo = "comision_bold"
	CargoBancario     Tipo = "cargo_bancario"
	Reintegro         Tipo = "reintegro"
	Traslado          Tipo = "traslado"
	Devolucion        Tipo = "devolucion"
	Anulacion         Tipo = "anulacion"
	RetiroUtilidad    Tipo = "retiro_utilidad"
	AsignacionBolsillo Tipo = "asignacion_bolsillo"
	Ajuste            Tipo = "ajuste"
	// Liberacion pasa el saldo de un bolsillo (p. ej. un sobrante de arqueo
	// sin identificar) a las utilidades del mes como otro ingreso. No mueve
	// plata entre cuentas: solo deja de estar apartada.
	Liberacion Tipo = "liberacion"
	// Causacion deja un gasto fijo del mes (arriendo, sueldo de una socia)
	// como gasto aunque todavía no se haya pagado. La plata queda apartada en
	// el bolsillo "Por pagar" hasta que llega el comprobante.
	Causacion Tipo = "causacion"
	// PagoPendiente paga lo causado: sale de la cuenta y del bolsillo "Por
	// pagar", sin volver a contar como gasto.
	PagoPendiente Tipo = "pago_pendiente"
)

var tiposValidos = map[Tipo]bool{
	Venta: true, Abono: true, Gasto: true, ComisionBold: true, CargoBancario: true,
	Reintegro: true, Traslado: true, Devolucion: true, Anulacion: true,
	RetiroUtilidad: true, AsignacionBolsillo: true, Ajuste: true, Liberacion: true,
	Causacion: true, PagoPendiente: true,
}

func (t Tipo) Valido() bool { return tiposValidos[t] }

// SignoCuenta dice si el tipo hace entrar (+1) o salir (-1) plata de la cuenta.
// Traslado y ajuste no tienen signo fijo: lo decide quien registra (0).
func (t Tipo) SignoCuenta() int {
	switch t {
	case Venta, Abono, Reintegro:
		return 1
	case Gasto, ComisionBold, CargoBancario, Devolucion, Anulacion, RetiroUtilidad, PagoPendiente:
		return -1
	}
	return 0
}

// RequiereCuenta: todos los tipos mueven plata real salvo la asignación a bolsillos.
func (t Tipo) RequiereCuenta() bool {
	return t != AsignacionBolsillo && t != Ajuste && t != Liberacion && t != Causacion
}

// ReglaMes indica a qué mes contable va un gasto.
type ReglaMes string

const (
	MismoMes    ReglaMes = "mismo"
	MesAnterior ReglaMes = "anterior"
	// PorCupo: vales de sueldo de las socias. Llenan primero el mes anterior
	// (si sigue abierto y tiene cupo) y luego el mes del pago, hasta el tope.
	PorCupo ReglaMes = "cupo"
)

// Mes es un mes contable con formato "2026-11".
type Mes string

func MesDe(t time.Time) Mes { return Mes(t.Format("2006-01")) }

func ParseMes(s string) (Mes, error) {
	t, err := time.Parse("2006-01", s)
	if err != nil {
		return "", fmt.Errorf("mes inválido %q: usa el formato AAAA-MM", s)
	}
	return MesDe(t), nil
}

func (m Mes) Inicio() time.Time {
	t, _ := time.Parse("2006-01", string(m))
	return t
}

func (m Mes) Anterior() Mes  { return MesDe(m.Inicio().AddDate(0, -1, 0)) }
func (m Mes) Siguiente() Mes { return MesDe(m.Inicio().AddDate(0, 1, 0)) }

// MesContable aplica la regla de la categoría: el arriendo o la nómina de
// Julieth pagados a inicios de diciembre pertenecen a noviembre.
func MesContable(fechaPago time.Time, regla ReglaMes) Mes {
	m := MesDe(fechaPago)
	if regla == MesAnterior {
		return m.Anterior()
	}
	return m
}

// Linea es lo mínimo que el cálculo del estado de resultados necesita de un movimiento.
type Linea struct {
	Tipo      Tipo
	Monto     int64 // siempre positivo
	Signo     int   // +1 / -1 (solo traslado y ajuste)
	CuentaID  int64
	BolsilloID int64
}

// Resultado es el estado de resultados de un mes contable.
type Resultado struct {
	Ventas          int64           `json:"ventas"`
	VentasPorCuenta map[int64]int64 `json:"ventas_por_cuenta"`
	OtrosIngresos   int64           `json:"otros_ingresos"` // sobrantes pasados de un bolsillo a utilidades
	Gastos          int64           `json:"gastos"`
	Utilidad        int64           `json:"utilidad"`
}

// EstadoResultados suma ventas y gastos. Traslados, asignaciones y retiros de
// utilidades no son ni venta ni gasto: solo mueven plata entre lugares.
func EstadoResultados(lineas []Linea) Resultado {
	r := Resultado{VentasPorCuenta: map[int64]int64{}}
	for _, l := range lineas {
		switch l.Tipo {
		case Venta, Abono:
			r.Ventas += l.Monto
			r.VentasPorCuenta[l.CuentaID] += l.Monto
		case Devolucion, Anulacion:
			r.Ventas -= l.Monto
			r.VentasPorCuenta[l.CuentaID] -= l.Monto
		case Gasto, ComisionBold, CargoBancario, Causacion:
			r.Gastos += l.Monto
		case Reintegro:
			r.Gastos -= l.Monto
		case Liberacion:
			r.OtrosIngresos += l.Monto
		}
	}
	r.Utilidad = r.Ventas + r.OtrosIngresos - r.Gastos
	return r
}

// EfectoCuenta es lo que el movimiento suma o resta al saldo de su cuenta.
func EfectoCuenta(l Linea) int64 {
	if l.CuentaID == 0 {
		return 0
	}
	if s := l.Tipo.SignoCuenta(); s != 0 {
		return int64(s) * l.Monto
	}
	return int64(l.Signo) * l.Monto
}

// EfectoBolsillo es lo que el movimiento suma o resta al bolsillo.
func EfectoBolsillo(l Linea) int64 {
	if l.BolsilloID == 0 {
		return 0
	}
	switch l.Tipo {
	case RetiroUtilidad, PagoPendiente:
		return -l.Monto
	case Causacion:
		return l.Monto
	case AsignacionBolsillo, Ajuste:
		return int64(l.Signo) * l.Monto
	}
	return 0
}

// Socia que participa en el reparto. Pct en puntos básicos: 6900 = 69,00 %.
type Socia struct {
	ID       int64  `json:"id"`
	Nombre   string `json:"nombre"`
	PctBP    int64  `json:"pct_bp"`
	Bolsillo int64  `json:"bolsillo_id"`
}

// EntradaCierre trae los valores manuales del wizard de cierre.
type EntradaCierre struct {
	Utilidad       int64
	DiezmoPctBP    int64 // 1000 = 10 %
	Reinversion    int64
	AhorroEmpleada int64
	AbonoDeuda     int64
	Socias         []Socia
}

type Reparto struct {
	Socia Socia `json:"socia"`
	Monto int64 `json:"monto"`
}

// Cascada es la distribución de utilidades del mes:
// deuda → diezmo (10 % de lo que queda) → reinversión → ahorro → reparto entre socias.
type Cascada struct {
	Utilidad       int64     `json:"utilidad"`
	Diezmo         int64     `json:"diezmo"`
	Reinversion    int64     `json:"reinversion"`
	AhorroEmpleada int64     `json:"ahorro_empleada"`
	AbonoDeuda     int64     `json:"abono_deuda"`
	SaldoARepartir int64     `json:"saldo_a_repartir"`
	Repartos       []Reparto `json:"repartos"`
}

var (
	ErrPctSocias     = errors.New("los porcentajes de las socias deben sumar 100 %")
	ErrManualesAltos = errors.New("deuda, diezmo, reinversión y ahorro suman más que la utilidad del mes")
	ErrNegativo      = errors.New("los valores manuales no pueden ser negativos")
)

// CalcularCascada reparte la utilidad. Si el mes dio pérdida, no hay nada que
// repartir y todo queda en cero.
func CalcularCascada(e EntradaCierre) (Cascada, error) {
	c := Cascada{Utilidad: e.Utilidad}
	if e.Reinversion < 0 || e.AhorroEmpleada < 0 || e.AbonoDeuda < 0 {
		return c, ErrNegativo
	}
	var suma int64
	for _, s := range e.Socias {
		suma += s.PctBP
	}
	if len(e.Socias) == 0 || suma != 10000 {
		return c, ErrPctSocias
	}
	if e.Utilidad <= 0 {
		for _, s := range e.Socias {
			c.Repartos = append(c.Repartos, Reparto{Socia: s})
		}
		return c, nil
	}
	// Orden real de Anaia (CONTROL UTILIDADES): se separan el abono a deuda y
	// el ahorro de la empleada, y el diezmo es el 10 % de lo que queda. La
	// reinversión sale después y no baja el diezmo.
	c.Reinversion, c.AhorroEmpleada, c.AbonoDeuda = e.Reinversion, e.AhorroEmpleada, e.AbonoDeuda
	if base := e.Utilidad - c.AbonoDeuda - c.AhorroEmpleada; base > 0 {
		c.Diezmo = redondear(base*e.DiezmoPctBP, 10000)
	}
	c.SaldoARepartir = e.Utilidad - c.AbonoDeuda - c.Diezmo - c.Reinversion - c.AhorroEmpleada
	if c.SaldoARepartir < 0 {
		return c, ErrManualesAltos
	}
	// La última socia recibe el residuo del redondeo para que la suma sea exacta.
	var repartido int64
	for i, s := range e.Socias {
		m := redondear(c.SaldoARepartir*s.PctBP, 10000)
		if i == len(e.Socias)-1 {
			m = c.SaldoARepartir - repartido
		}
		repartido += m
		c.Repartos = append(c.Repartos, Reparto{Socia: s, Monto: m})
	}
	return c, nil
}

// redondear divide redondeando al peso más cercano.
func redondear(n, d int64) int64 {
	if n >= 0 {
		return (n + d/2) / d
	}
	return -((-n + d/2) / d)
}

// Arqueo de caja: saldo inicial + ventas en efectivo − vales = esperado.
type Arqueo struct {
	SaldoInicial   int64 `json:"saldo_inicial"`
	VentasEfectivo int64 `json:"ventas_efectivo"`
	Vales          int64 `json:"vales"`
	Contado        int64 `json:"contado"`
}

func (a Arqueo) Esperado() int64   { return a.SaldoInicial + a.VentasEfectivo - a.Vales }
func (a Arqueo) Diferencia() int64 { return a.Contado - a.Esperado() }

// Invariante: Σ saldo de cuentas = operación + Σ bolsillos.
// La operación es lo que queda libre; si da negativa, los bolsillos tienen
// asignada plata que no existe en las cuentas.
type Invariante struct {
	TotalCuentas   int64 `json:"total_cuentas"`
	TotalBolsillos int64 `json:"total_bolsillos"`
	Operacion      int64 `json:"operacion"`
	Cuadra         bool  `json:"cuadra"`
}

func CalcularInvariante(cuentas, bolsillos []int64) Invariante {
	var inv Invariante
	for _, c := range cuentas {
		inv.TotalCuentas += c
	}
	for _, b := range bolsillos {
		inv.TotalBolsillos += b
	}
	inv.Operacion = inv.TotalCuentas - inv.TotalBolsillos
	inv.Cuadra = inv.Operacion >= 0
	return inv
}

// ParteCupo es el pedazo de un vale que cae en un mes contable.
type ParteCupo struct {
	Mes   Mes   `json:"mes"`
	Monto int64 `json:"monto"`
}

// RepartirCupo reparte un vale entre los meses candidatos (en orden) sin
// pasar el tope de cada mes. usado[m] es lo ya consumido en ese mes. Lo que
// no cabe se devuelve como exceso: va al mes siguiente o a utilidades.
func RepartirCupo(monto, tope int64, candidatos []Mes, usado map[Mes]int64) ([]ParteCupo, int64) {
	var partes []ParteCupo
	resto := monto
	for _, m := range candidatos {
		if resto <= 0 {
			break
		}
		libre := tope - usado[m]
		if libre <= 0 {
			continue
		}
		p := min(libre, resto)
		partes = append(partes, ParteCupo{Mes: m, Monto: p})
		resto -= p
	}
	return partes, resto
}
