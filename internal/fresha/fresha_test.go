package fresha

import (
	"strings"
	"testing"
)

func TestLeerEspanol(t *testing.T) {
	csv := "Transacciones de pago\n\n" +
		"Fecha de pago,N.º de pago,N.º de venta,Cliente,Tipo de transacción,Método de pago,Importe\n" +
		"\"28 nov 2026, 18:24\",1,10,Ficticia Uno,Venta,Bancolombia,\"150.000,00 COP\"\n" +
		"29/11/2026,2,11,Ficticia Dos,Venta,Datafono BOLD,\"90.000,00 COP\"\n" +
		"2026-11-29,3,12,Ficticia Tres,Venta,Efectivo,\"50.000,00 COP\"\n" +
		"2026-11-29,4,12,Ficticia Tres,Canje de tarjeta regalo,Tarjeta regalo,\"80.000,00 COP\"\n" +
		"2026-11-30,5,13,Ficticia Uno,Reembolso,Bancolombia,\"20.000,00 COP\"\n" +
		"2026-11-30,6,14,Ficticia Uno,Venta,Otros,\"70.000,00 COP\"\n" +
		"Total,,,,,,\"420.000,00 COP\"\n"
	i, err := Leer([]byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	quiero := []struct {
		fecha, clase, cuenta string
		monto                int64
	}{{"2026-11-28", "pago", "bancolombia", 150000}, {"2026-11-29", "pago", "bold_datafono", 90000}, {"2026-11-29", "pago", "caja", 50000},
		{"2026-11-29", "canje", "", 80000}, {"2026-11-30", "reembolso", "bancolombia", -20000}, {"2026-11-30", "pago", "otros", 70000}}
	if len(i.Pagos) != len(quiero) || i.Desde != "2026-11-28" || i.Hasta != "2026-11-30" {
		t.Fatalf("%+v", i)
	}
	for n, q := range quiero {
		if p := i.Pagos[n]; p.Fecha != q.fecha || p.Clase != q.clase || p.Cuenta != q.cuenta || p.Monto != q.monto {
			t.Errorf("fila %d: %+v, quiero %+v", n, p, q)
		}
	}
}

func TestLeerIngles(t *testing.T) {
	i, err := Leer([]byte("Payment date,Payment method,Transaction type,Amount,Refunds\n\"Nov 3, 2026\",Cash,Sale,COP 30000.00,0\n3 Nov 2026,Cash,Refund,0,COP 5000.00\n"))
	if err != nil || len(i.Pagos) != 2 || i.Pagos[0].Monto != 30000 || i.Pagos[1].Monto != -5000 || i.Pagos[1].Fecha != "2026-11-03" {
		t.Fatal(i, err)
	}
}

func TestNoAdivina(t *testing.T) {
	enc := "Fecha de pago,Método de pago,Importe\n"
	for _, mala := range []string{"31 feb 2026,Efectivo,1000\n", ",Efectivo,1000\n", "2026-11-01,Efectivo,mil\n", "2026-11-01,,1000\n", "11/28/2026,Efectivo,1000\n"} {
		if _, err := Leer([]byte(enc + "2026-11-01,Efectivo,1000\n" + mala)); err == nil {
			t.Errorf("aceptó %q", mala)
		}
	}
	if _, err := Leer([]byte("Método de pago,N.º de pagos,Importe del pago\nEfectivo,2,1000\n")); err == nil || !strings.Contains(err.Error(), "Resumen de pagos") {
		t.Error("no explicó que es otro informe:", err)
	}
	if EsInforme([]byte("FECHA;DESCRIPCIÓN;VALOR\n01/11/2026;PAGO;1000\n")) {
		t.Error("tomó un extracto del banco por informe de Fresha")
	}
}
