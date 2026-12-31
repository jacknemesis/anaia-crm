package alertas

import (
	"testing"
	"time"
)

// Textos con el formato real de las alertas; nombres y cuentas inventados.
const (
	recibido = "Bancolombia: ANAIA SPA, recibiste un pago de MARIA PEREZ GOMEZ por $300,000.00 en tu cuenta *1234 conectado a la llave 0000000000 el 27/11/2026 a las 13:43. Con codigo QR es facil y de una."
	transfer = "Bancolombia: Transferiste $288,130.00 por Boton Bancolombia a ENEL COLOMBIA SA ESP desde producto *1234. 27/11/2026 11:17:55 ¿Dudas? 018000000000."
	pse      = "Hola Fulana, Bold CF: Se ha realizado un pago via PSE desde tu cuenta Bold terminada en 9999 por un valor de $123.160,00. 07:12 PM."
	compra   = "Compra por $280.000 en Anaia Spa Transacción aprobada $ 280.000 Anaia Spa 2026/11/26 14:59:35 Código único ABC123 ID de transacción Bold CP3XYZ Método de pago ***0000"
)

func TestMonto(t *testing.T) {
	for in, want := range map[string]int64{"$300,000.00": 300000, "$123.160,00": 123160, "$280.000": 280000, "1.250": 1250, "$ 50.000": 50000, "$123.160,00.": 123160} {
		if got, err := Monto(in); err != nil || got != want {
			t.Errorf("Monto(%q)=%d,%v quería %d", in, got, err, want)
		}
	}
}

func TestLeer(t *testing.T) {
	llega := time.Date(2026, 11, 27, 19, 13, 0, 0, loc)
	l, err := Leer("Alertas <alertasynotificaciones@ayn.notificacionesbancolombia.com>", recibido, llega)
	if err != nil || l.Sentido != 1 || l.Monto != 300000 || l.Cuenta != "bancolombia" || l.Contraparte != "MARIA PEREZ GOMEZ" || l.FechaHora.Hour() != 13 {
		t.Fatalf("recibido: %+v %v", l, err)
	}
	l, err = LeerTexto(transfer, llega)
	if err != nil || l.Sentido != -1 || l.Monto != 288130 || l.Contraparte != "ENEL COLOMBIA SA ESP" || l.FechaHora.Minute() != 17 {
		t.Fatalf("transfer: %+v %v", l, err)
	}
	l, err = Leer("no-responder@bold.co", pse, llega)
	if err != nil || l.Cuenta != "bold" || l.Monto != 123160 || l.FechaHora.Hour() != 19 || l.FechaHora.Day() != 27 {
		t.Fatalf("pse: %+v %v", l, err)
	}
	l, err = LeerTexto(compra, llega)
	if err != nil || l.Cuenta != "bold_datafono" || l.Monto != 280000 || l.FechaHora.Day() != 26 || l.Referencia != "CP3XYZ" {
		t.Fatalf("compra: %+v %v", l, err)
	}
}

func TestRemitente(t *testing.T) {
	if _, err := Leer("alertas@notificaciones-bancolombia.co", recibido, time.Now()); err != ErrRemitente {
		t.Error("un dominio parecido no debe aceptarse")
	}
	if _, err := Leer("x@bold.co.evil.com", recibido, time.Now()); err != ErrRemitente {
		t.Error("subdominio falso no debe aceptarse")
	}
	if _, err := LeerTexto("Tu QR cambió, entra aquí", time.Now()); err != ErrFormato {
		t.Error("texto desconocido debe rechazarse")
	}
}

// Un ejemplo inventado por cada formato que mandan los bancos.
func TestFormatos(t *testing.T) {
	llega := time.Date(2026, 12, 30, 20, 0, 0, 0, loc)
	for _, c := range []struct {
		texto, cuenta, quien, producto, fecha string
		sentido                               int
		monto                                 int64
	}{
		{"FULANA, recibiste una transferencia de PEDRO RUIZ por $50000.00 en tu cuenta *1234 conectada a la llave 000 el 14/12/26 a las 09:05", "bancolombia", "PEDRO RUIZ", "1234", "2026-12-14 09:05", 1, 50000},
		{"Recibiste una transferencia por $50000 de PEDRO RUIZ en tu cuenta **1234, el 26/12/2026 a las 10:25", "bancolombia", "PEDRO RUIZ", "1234", "2026-12-26 10:25", 1, 50000},
		{"Recibiste una consignacion por $400000 desde el corresponsal TIENDA UNO en BOGOTÁ, el 30/11/26 12:50", "bancolombia", "Corresponsal TIENDA UNO en BOGOTÁ", "", "2026-11-30 12:50", 1, 400000},
		{"Transferiste $54200.00 desde tu cuenta *1234 a la cuenta *00000005678 el 30/12/26 a las 12:46", "bancolombia", "Cuenta terminada en 5678", "1234", "2026-12-30 12:46", -1, 54200},
		{"FULANA, transferiste $48000.00 a la llave 0000009999 desde tu cuenta *1234 a ANA LOPEZ el 29/12/26 a las 12:03", "bancolombia", "ANA LOPEZ", "1234", "2026-12-29 12:03", -1, 48000},
		{"FULANA pagaste $15000.00 por codigo QR desde tu cuenta *1234 a la llave 0000009999 el 14/12/2026 a las 13:54", "bancolombia", "Pago por QR, llave terminada en 9999", "1234", "2026-12-14 13:54", -1, 15000},
		{"Pagaste $460710.00 a EMPRESA DOS desde tu producto 1234 el 03/12/2026 17:35:52", "bancolombia", "EMPRESA DOS", "1234", "2026-12-03 17:35", -1, 460710},
		{"Compraste $51.200,00 en MERCADO TRES con tu T.Deb *4321, el 26/12/2026 a las 15:45", "bancolombia", "MERCADO TRES", "", "2026-12-26 15:45", -1, 51200},
		{"Bold: te informa compra por $33.334,00 en ANUNCIOS *ABC a las 06:07 AM del 30/12/2026 con tu tarjeta debito terminada en 4321", "bold", "ANUNCIOS *ABC", "", "2026-12-30 06:07", -1, 33334},
		{"BoldCF: Realizaste una transferencia a través de llaves por un valor de $156.000,00 desde tu cuenta terminada en *9999. 24/12/2026 05:26PM", "bold", "", "9999", "2026-12-24 17:26", -1, 156000},
		{"Pagos Transacción aprobada $ 312.000 Anaia Spa 2026/12/29 18:40:19 ID de transacción Bold CPABC Anulación exitosa Monto anulado $ -", "bold_datafono", "", "", "2026-12-29 18:40", 1, 312000},
	} {
		l, err := LeerTexto(c.texto, llega)
		if err != nil {
			t.Errorf("%.40s: %v", c.texto, err)
			continue
		}
		if l.Cuenta != c.cuenta || l.Contraparte != c.quien || l.Producto != c.producto || l.Sentido != c.sentido || l.Monto != c.monto || l.FechaHora.Format("2006-01-02 15:04") != c.fecha {
			t.Errorf("%.40s: %+v", c.texto, l)
		}
	}
	for _, sin := range []string{"Tu transferencia por $50.000 fue rechazada", "Tu extracto de diciembre", "Cierre de ventas del día: Compra por $90.000 en total"} {
		if _, err := LeerTexto(sin, llega); err != ErrFormato || !SinMovimiento(sin) {
			t.Errorf("%q no mueve plata: %v", sin, err)
		}
	}
	anulada := "Transacción aprobada $ 312.000 Anulación exitosa Monto anulado $ 312.000"
	if _, err := LeerTexto(anulada, llega); err != ErrFormato || SinMovimiento(anulada) {
		t.Error("una anulación la decide una persona")
	}
	if EsDireccionAlerta("mifactura@bold.co") || !EsDireccionAlerta("No-Responder@bold.co") {
		t.Error("direcciones")
	}
}
