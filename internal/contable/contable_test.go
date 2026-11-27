package contable

import (
	"testing"
	"time"
)

func fecha(s string) time.Time { t, _ := time.Parse("2006-01-02", s); return t }

func TestMesContable(t *testing.T) {
	cases := []struct {
		pago  string
		regla ReglaMes
		want  Mes
	}{
		{"2026-12-02", MesAnterior, "2026-11"}, // arriendo de diciembre va en el corte de noviembre
		{"2026-12-03", MesAnterior, "2026-11"}, // nómina de Julieth
		{"2027-01-05", MesAnterior, "2026-12"}, // cruce de año
		{"2026-11-24", MismoMes, "2026-11"},
	}
	for _, c := range cases {
		if got := MesContable(fecha(c.pago), c.regla); got != c.want {
			t.Errorf("MesContable(%s,%s)=%s, quería %s", c.pago, c.regla, got, c.want)
		}
	}
}

func TestEstadoResultados(t *testing.T) {
	r := EstadoResultados([]Linea{
		{Tipo: Abono, Monto: 50000, CuentaID: 1},
		{Tipo: Venta, Monto: 300000, CuentaID: 2},
		{Tipo: Anulacion, Monto: 100000, CuentaID: 2},
		{Tipo: Gasto, Monto: 120000, CuentaID: 3},
		{Tipo: ComisionBold, Monto: 30000, CuentaID: 2},
		{Tipo: CargoBancario, Monto: 2180, CuentaID: 1},
		{Tipo: Reintegro, Monto: 780, CuentaID: 1},
		{Tipo: Traslado, Monto: 40000, Signo: -1, CuentaID: 1},
		{Tipo: RetiroUtilidad, Monto: 90000, CuentaID: 1, BolsilloID: 5},
	})
	if r.Ventas != 250000 || r.Gastos != 151400 || r.Utilidad != 98600 {
		t.Fatalf("resultado inesperado: %+v", r)
	}
	if r.VentasPorCuenta[2] != 200000 {
		t.Fatalf("ventas Bold = %d", r.VentasPorCuenta[2])
	}
}

func TestEfectos(t *testing.T) {
	if EfectoCuenta(Linea{Tipo: Gasto, Monto: 10, CuentaID: 1}) != -10 {
		t.Error("gasto debe restar")
	}
	if EfectoCuenta(Linea{Tipo: Traslado, Monto: 10, Signo: 1, CuentaID: 1}) != 10 {
		t.Error("traslado entrante debe sumar")
	}
	if EfectoBolsillo(Linea{Tipo: RetiroUtilidad, Monto: 10, CuentaID: 1, BolsilloID: 2}) != -10 {
		t.Error("retiro debe restar al bolsillo")
	}
	if EfectoCuenta(Linea{Tipo: AsignacionBolsillo, Monto: 10, Signo: 1, BolsilloID: 2}) != 0 {
		t.Error("asignación no mueve cuentas")
	}
}

func TestCascada(t *testing.T) {
	socias := []Socia{{ID: 1, PctBP: 6950}, {ID: 2, PctBP: 3050}}
	c, err := CalcularCascada(EntradaCierre{
		Utilidad: 10_000_001, DiezmoPctBP: 1000, Reinversion: 200_000,
		AhorroEmpleada: 300_000, AbonoDeuda: 1_000_000, Socias: socias,
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Diezmo != 1_000_000 {
		t.Errorf("diezmo=%d", c.Diezmo)
	}
	if c.SaldoARepartir != 7_500_001 {
		t.Errorf("saldo=%d", c.SaldoARepartir)
	}
	if c.Repartos[0].Monto+c.Repartos[1].Monto != c.SaldoARepartir {
		t.Error("el reparto debe sumar exacto")
	}
	if _, err := CalcularCascada(EntradaCierre{Utilidad: 1000, DiezmoPctBP: 1000, AbonoDeuda: 950, Socias: socias}); err != ErrManualesAltos {
		t.Errorf("esperaba ErrManualesAltos, llegó %v", err)
	}
	if _, err := CalcularCascada(EntradaCierre{Utilidad: 1000, Socias: []Socia{{PctBP: 6900}}}); err != ErrPctSocias {
		t.Errorf("esperaba ErrPctSocias, llegó %v", err)
	}
	p, err := CalcularCascada(EntradaCierre{Utilidad: -5000, DiezmoPctBP: 1000, Socias: socias})
	if err != nil || p.Diezmo != 0 || p.SaldoARepartir != 0 {
		t.Errorf("pérdida no debe repartir: %+v %v", p, err)
	}
}

func TestArqueoEInvariante(t *testing.T) {
	a := Arqueo{SaldoInicial: 200_000, VentasEfectivo: 150_000, Vales: 10_000, Contado: 335_000}
	if a.Esperado() != 340_000 || a.Diferencia() != -5_000 {
		t.Errorf("arqueo: esperado=%d dif=%d", a.Esperado(), a.Diferencia())
	}
	inv := CalcularInvariante([]int64{1_000, 2_000}, []int64{2_500, 1_000})
	if inv.Cuadra || inv.Operacion != -500 {
		t.Errorf("invariante: %+v", inv)
	}
}
