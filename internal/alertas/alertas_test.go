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
