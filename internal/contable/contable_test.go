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
	// Deuda y ahorro primero; el diezmo es el 10 % de lo que queda.
	c, err := CalcularCascada(EntradaCierre{
		Utilidad: 10_000_000, DiezmoPctBP: 1000, Reinversion: 200_000,
		AhorroEmpleada: 300_000, AbonoDeuda: 1_000_000, Socias: socias,
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.Diezmo != 870_000 {
		t.Errorf("diezmo=%d, esperaba 870.000 (10%% de 8.700.000)", c.Diezmo)
	}
	if c.SaldoARepartir != 7_630_000 {
		t.Errorf("saldo=%d", c.SaldoARepartir)
	}
	if c.Repartos[0].Monto+c.Repartos[1].Monto != c.SaldoARepartir {
		t.Error("el reparto debe sumar exacto")
	}
	// Noviembre 2026 del Excel: 12.428.948 − 500.000 − 426.300 → diezmo 1.150.265.
	nov, _ := CalcularCascada(EntradaCierre{Utilidad: 12_428_948, DiezmoPctBP: 1000, Reinversion: 300_000,
		AhorroEmpleada: 426_300, AbonoDeuda: 500_000, Socias: []Socia{{ID: 1, PctBP: 6599}, {ID: 2, PctBP: 3401}}})
	if nov.Diezmo != 1_150_265 || nov.SaldoARepartir != 10_052_383 {
		t.Errorf("noviembre: diezmo=%d saldo=%d, el Excel dice 1.150.265 y 10.052.383", nov.Diezmo, nov.SaldoARepartir)
	}
	sinDeuda, _ := CalcularCascada(EntradaCierre{Utilidad: 1_000_001, DiezmoPctBP: 1000, Socias: socias})
	if sinDeuda.Diezmo != 100_000 {
		t.Errorf("diezmo sin deuda=%d", sinDeuda.Diezmo)
	}
	if _, err := CalcularCascada(EntradaCierre{Utilidad: 1000, DiezmoPctBP: 1000, Reinversion: 950, Socias: socias}); err != ErrManualesAltos {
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

func TestRepartirCupo(t *testing.T) {
	nov, dic := Mes("2026-11"), Mes("2026-12")
	usado := map[Mes]int64{nov: 900_000}
	partes, exceso := RepartirCupo(300_000, 1_000_000, []Mes{nov, dic}, usado)
	if len(partes) != 2 || partes[0] != (ParteCupo{nov, 100_000}) || partes[1] != (ParteCupo{dic, 200_000}) || exceso != 0 {
		t.Fatalf("partes=%+v exceso=%d", partes, exceso)
	}
	usado = map[Mes]int64{nov: 1_000_000, dic: 950_000}
	partes, exceso = RepartirCupo(100_000, 1_000_000, []Mes{nov, dic}, usado)
	if len(partes) != 1 || partes[0].Monto != 50_000 || exceso != 50_000 {
		t.Fatalf("partes=%+v exceso=%d", partes, exceso)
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

func TestLiberacionSumaAUtilidad(t *testing.T) {
	r := EstadoResultados([]Linea{
		{Tipo: Venta, Monto: 1000, CuentaID: 1},
		{Tipo: Gasto, Monto: 400, CuentaID: 1},
		{Tipo: Liberacion, Monto: 150, Signo: -1, BolsilloID: 7},
	})
	if r.Ventas != 1000 || r.OtrosIngresos != 150 || r.Utilidad != 750 {
		t.Fatalf("resultado inesperado: %+v", r)
	}
	if Liberacion.RequiereCuenta() {
		t.Error("pasar un bolsillo a utilidades no usa cuenta")
	}
}

func TestCausacionEsGastoYApartaEnBolsillo(t *testing.T) {
	ls := []Linea{
		{Tipo: Venta, Monto: 1000, CuentaID: 1},
		{Tipo: Causacion, Monto: 300, BolsilloID: 9},
	}
	r := EstadoResultados(ls)
	if r.Gastos != 300 || r.Utilidad != 700 {
		t.Fatalf("causación debe contar como gasto: %+v", r)
	}
	if EfectoCuenta(ls[1]) != 0 || EfectoBolsillo(ls[1]) != 300 {
		t.Fatal("la causación no mueve cuentas y aparta en el bolsillo")
	}
	pago := Linea{Tipo: PagoPendiente, Monto: 300, CuentaID: 1, BolsilloID: 9}
	if r := EstadoResultados([]Linea{pago}); r.Gastos != 0 {
		t.Fatal("pagar lo causado no vuelve a ser gasto")
	}
	if EfectoCuenta(pago) != -300 || EfectoBolsillo(pago) != -300 {
		t.Fatal("el pago sale de la cuenta y del bolsillo")
	}
}
