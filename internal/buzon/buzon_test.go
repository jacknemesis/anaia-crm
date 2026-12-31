package buzon

import (
	"strings"
	"testing"
	"time"
)

const authOK = "Authentication-Results: mx.google.com;\r\n dkim=pass header.i=@boldcf.co header.s=x;\r\n spf=pass (google.com: domain of a@boldcf.co) smtp.mailfrom=a@boldcf.co;\r\n dmarc=pass (p=REJECT) header.from=boldcf.co\r\n"

func correo(auth, from, resto string) []byte {
	return []byte(auth + "From: " + from + "\r\nSubject: =?iso-8859-1?Q?Transacci=F3n?=\r\nMessage-ID: <1@x>\r\n" + resto)
}

func TestAbrir(t *testing.T) {
	cuerpo := "Content-Type: multipart/alternative; boundary=B\r\n\r\n--B\r\nContent-Type: text/plain; charset=iso-8859-1\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\nRealizaste una transferencia a trav=E9s de llaves por un =\r\nvalor de $1.000,00\r\n--B\r\nContent-Type: text/html\r\n\r\n<b>otro</b>\r\n--B--\r\n"
	m, ok := Abrir(correo(authOK, "Bold <Notificaciones@boldcf.co>", cuerpo), time.Now())
	if !ok || m.De != "notificaciones@boldcf.co" || !m.Autentico || m.Asunto != "Transacción" || m.Texto != "Realizaste una transferencia a través de llaves por un valor de $1.000,00" {
		t.Fatalf("%v %+v", ok, m)
	}
	html := "Content-Type: text/html; charset=utf-8\r\n\r\n<html><style>.a{color:red}</style><p>Transferiste&nbsp;$5.000 a <b>PEDRO</b></p><p>el 30/12/26 a las 12:46, gracias por usarnos</p></html>"
	if m, _ := Abrir(correo(authOK, "a@boldcf.co", html), time.Now()); m.Texto != "Transferiste $5.000 a PEDRO el 30/12/26 a las 12:46, gracias por usarnos" {
		t.Fatalf("%q", m.Texto)
	}
	if _, ok := Abrir(correo(authOK, "a@boldcf.co\r\nFrom: b@boldcf.co", "\r\nx"), time.Now()); ok {
		t.Error("dos remitentes")
	}
}

func TestAutentico(t *testing.T) {
	for nombre, auth := range map[string]string{
		"sin verificación":     "",
		"otro servidor":        strings.Replace(authOK, "mx.google.com", "mx.evil.com", 1),
		"dmarc falla":          strings.Replace(authOK, "dmarc=pass", "dmarc=fail", 1),
		"otro dominio":         strings.Replace(authOK, "header.from=boldcf.co", "header.from=evil.com", 1),
		"dentro de comillas":   "Authentication-Results: mx.google.com; dkim=pass; spf=pass smtp.mailfrom=\"x; dmarc=pass header.from=boldcf.co\"@evil.com; dmarc=fail header.from=boldcf.co\r\n",
		"la segunda no cuenta": "Authentication-Results: mx.google.com; dkim=fail; dmarc=fail header.from=boldcf.co\r\n" + authOK,
	} {
		if m, _ := Abrir(correo(auth, "a@boldcf.co", "\r\nhola"), time.Now()); m.Autentico {
			t.Errorf("%s: no debía aceptarse", nombre)
		}
	}
}
