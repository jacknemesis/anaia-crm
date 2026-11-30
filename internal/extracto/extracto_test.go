package extracto

import "testing"

func TestLeerCSVBancolombia(t *testing.T) {
	csv := "Extracto de cuenta\n\nFECHA;DESCRIPCIÓN;DOCUMENTO;VALOR;SALDO\n" +
		"01/11/2026;PAGO PSE ENEL;123;-48.000,00;1.000.000,00\n" +
		"02/11/2026;TRANSFERENCIA DESDE NEQUI;;150.000,00;1.150.000,00\n" +
		";TOTAL;;102.000,00;\n"
	l, err := LeerCSV([]byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Filas) != 2 {
		t.Fatalf("filas = %d, quiero 2", len(l.Filas))
	}
	a, b := l.Filas[0], l.Filas[1]
	if a.Fecha != "2026-11-01" || a.Monto != 48000 || a.Sentido != -1 || a.Referencia != "123" {
		t.Errorf("primera fila mal leída: %+v", a)
	}
	if b.Monto != 150000 || b.Sentido != 1 || b.Saldo == nil || *b.Saldo != 1150000 {
		t.Errorf("segunda fila mal leída: %+v", b)
	}
	if len(l.Avisos) != 1 {
		t.Errorf("esperaba un aviso por la fila de total: %v", l.Avisos)
	}
}

func TestDebitoCredito(t *testing.T) {
	l, err := LeerCSV([]byte("Fecha,Concepto,Débito,Crédito\n2026-11-03,Spotify,\"16,900\",\n2026-11-03,Abono,,\"$ 1,234.50\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if l.Filas[0].Monto != 16900 || l.Filas[0].Sentido != -1 || l.Filas[1].Monto != 1235 || l.Filas[1].Sentido != 1 {
		t.Errorf("mal leído: %+v", l.Filas)
	}
}

func TestHuellasEstables(t *testing.T) {
	f := []Fila{{Fecha: "2026-11-01", Monto: 1000, Sentido: -1, Descripcion: "Cuota  manejo"},
		{Fecha: "2026-11-01", Monto: 1000, Sentido: -1, Descripcion: "cuota manejo"}}
	h1, h2 := Huellas("bancolombia", f), Huellas("bancolombia", f)
	if h1[0] != h2[0] || h1[1] != h2[1] {
		t.Error("la huella cambia entre lecturas")
	}
	if h1[0] == h1[1] {
		t.Error("dos movimientos idénticos el mismo día deben tener huellas distintas")
	}
	if len(h1[0]) != 32 {
		t.Errorf("la huella debe tener 32 caracteres, tiene %d", len(h1[0]))
	}
}

func TestReporteBoldEnCSV(t *testing.T) {
	csv := "ID TRANSACCION,FECHA,OPERACION,VALOR TOTAL,TOTAL DEDUCCION,DEPOSITO EN SALDO DE VENTAS\n" +
		"A1,2026-11-20 10:00:00,Cobro exitoso,150000,4500.5,145499.5\n" +
		"A2,2026-11-20 15:00:00,Cobro rechazado,80000,0,0\n"
	l, err := LeerCSV([]byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	if l.Formato != "bold" {
		t.Errorf("formato = %q, quiero bold", l.Formato)
	}
	// un cobro + descuentos del día + depósito a la cuenta Bold
	if len(l.Filas) != 3 || l.Filas[1].Monto != 4501 || l.Filas[2].Monto != 145500 {
		t.Errorf("filas mal agrupadas: %+v", l.Filas)
	}
}
