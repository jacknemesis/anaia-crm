package correo

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestCaja(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "claves", "k")
	a, err := AbrirCaja(ruta)
	if err != nil {
		t.Fatal(err)
	}
	c := a.Cifrar("secreta")
	if strings.Contains(string(c), "secreta") {
		t.Fatal("quedó sin cifrar")
	}
	b, _ := AbrirCaja(ruta) // tras reiniciar, la misma llave
	if s, err := b.Descifrar(c); err != nil || s != "secreta" {
		t.Fatal(s, err)
	}
	otra, _ := AbrirCaja(filepath.Join(t.TempDir(), "k"))
	if _, err := otra.Descifrar(c); err == nil {
		t.Fatal("se leyó con otra llave")
	}
}

func TestDirecciones(t *testing.T) {
	if d, err := Direcciones("a@b.co, c@d.co"); err != nil || len(d) != 2 {
		t.Fatal(d, err)
	}
	for _, malo := range []string{"hola", "a@b.co\r\nBcc:x@y.co,<z@z.co>", "a@b.co,b@b.co,c@b.co,d@b.co,e@b.co,f@b.co"} {
		if _, err := Direcciones(malo); err == nil {
			t.Fatalf("aceptó %q", malo)
		}
	}
}

func TestEnviar(t *testing.T) {
	ts := httptest.NewUnstartedServer(nil) // solo por su certificado para 127.0.0.1
	ts.StartTLS()
	cert, pool := ts.TLS.Certificates[0], x509.NewCertPool()
	pool.AddCert(ts.Certificate())
	ts.Close()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	recibido := make(chan string, 1)
	go func() {
		for {
			con, err := ln.Accept()
			if err != nil {
				return
			}
			r, di := bufio.NewReader(con), func(s string) { con.Write([]byte(s + "\r\n")) }
			di("220 hola")
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					break
				}
				switch {
				case strings.HasPrefix(l, "EHLO"):
					di("250-x\r\n250 AUTH PLAIN")
				case strings.HasPrefix(l, "AUTH"):
					b, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(strings.TrimPrefix(l, "AUTH PLAIN ")))
					if strings.HasSuffix(string(b), "\x00buena") {
						di("235 ok")
					} else {
						di("535 no")
					}
				case strings.HasPrefix(l, "DATA"):
					di("354 va")
					var t strings.Builder
					for l != ".\r\n" {
						l, _ = r.ReadString('\n')
						t.WriteString(l)
					}
					recibido <- t.String()
					di("250 ok")
				case strings.HasPrefix(l, "QUIT"):
					di("221 chao")
				default:
					di("250 ok")
				}
			}
			con.Close()
		}
	}()
	b := Buzon{Servidor: ln.Addr().String(), Usuario: "no-reply@ejemplo.co", TLS: &tls.Config{RootCAs: pool}}
	if err := b.Probar("mala"); !errors.Is(err, ErrClave) {
		t.Fatal(err)
	}
	if err := b.Probar("buena"); err != nil {
		t.Fatal(err)
	}
	largo := "Prueba con ñ " + strings.Repeat("x", 300)
	if err := b.Enviar("buena", []string{"a@b.co"}, "Señal", largo); err != nil {
		t.Fatal(err)
	}
	m := <-recibido
	cab, cuerpo, _ := strings.Cut(m, "\r\n\r\n")
	txt, _ := base64.StdEncoding.DecodeString(strings.NewReplacer("\r\n", "", ".", "").Replace(cuerpo))
	if string(txt) != largo || !strings.Contains(cab, "To: a@b.co") || !strings.Contains(cab, "=?utf-8?q?Se=C3=B1al?=") {
		t.Fatal(m)
	}
}
