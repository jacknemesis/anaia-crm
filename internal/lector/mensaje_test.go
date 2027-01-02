package lector

import "testing"

func TestLimpiarCierre(t *testing.T) {
	m := Mensaje{Clase: "gasto", Lectura: Lectura{Monto: 5}, Cierre: Cierre{Efectivo: 9}}
	m.limpiar()
	if m.Monto != 5 || m.Cierre != sinCierre {
		t.Fatalf("un gasto no lleva cifras de cierre: %+v", m)
	}
	m = Mensaje{Clase: "cierre_dia", Lectura: Lectura{Monto: 5}, Cierre: Cierre{Efectivo: 0, Bancolombia: 7, Bold: -4, Canjes: -1, Caja: 3, Citas: 2}}
	m.limpiar()
	if m.Monto != 0 || m.Cierre != (Cierre{0, 7, -1, -1, 3, 2}) {
		t.Fatalf("%+v", m)
	}
}
