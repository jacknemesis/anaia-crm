// Package correo envía los avisos de la plataforma desde el buzón no-reply y
// guarda su contraseña cifrada.
package correo

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ErrClave: el buzón no aceptó la contraseña.
var ErrClave = errors.New("Hostinger no aceptó esa contraseña: revisa que sea la del buzón, no la de la cuenta de Hostinger")

type Buzon struct {
	Servidor string // host:puerto con TLS directo
	Usuario  string
	TLS      *tls.Config // solo pruebas; nil usa los certificados del sistema
}

func (b Buzon) conectar(clave string) (*smtp.Client, error) {
	host, _, err := net.SplitHostPort(b.Servidor)
	if err != nil {
		return nil, err
	}
	cfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if b.TLS != nil {
		cfg.RootCAs = b.TLS.RootCAs
	}
	con, err := tls.DialWithDialer(&net.Dialer{Timeout: 15 * time.Second}, "tcp", b.Servidor, cfg)
	if err != nil {
		return nil, fmt.Errorf("no hay conexión con el correo: %w", err)
	}
	con.SetDeadline(time.Now().Add(45 * time.Second))
	c, err := smtp.NewClient(con, host)
	if err != nil {
		con.Close()
		return nil, err
	}
	if err := c.Auth(smtp.PlainAuth("", b.Usuario, clave, host)); err != nil {
		c.Close()
		if strings.HasPrefix(err.Error(), "535") {
			return nil, ErrClave
		}
		return nil, fmt.Errorf("el correo no dejó entrar: %w", err)
	}
	return c, nil
}

// Probar entra al buzón sin enviar nada.
func (b Buzon) Probar(clave string) error {
	c, err := b.conectar(clave)
	if err != nil {
		return err
	}
	return c.Quit()
}

// Enviar manda un correo de texto. para ya viene validado por Direcciones.
func (b Buzon) Enviar(clave string, para []string, asunto, texto string) error {
	if len(para) == 0 {
		return errors.New("falta a quién enviarlo")
	}
	c, err := b.conectar(clave)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.Mail(b.Usuario); err != nil {
		return err
	}
	for _, p := range para {
		if err := c.Rcpt(p); err != nil {
			return fmt.Errorf("no se pudo enviar a %s: %w", p, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	id := make([]byte, 12)
	rand.Read(id)
	dominio := b.Usuario[strings.LastIndex(b.Usuario, "@")+1:]
	cuerpo := base64.StdEncoding.EncodeToString([]byte(texto))
	var lineas strings.Builder
	for len(cuerpo) > 76 {
		lineas.WriteString(cuerpo[:76] + "\r\n")
		cuerpo = cuerpo[76:]
	}
	lineas.WriteString(cuerpo)
	fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%x@%s>\r\nAuto-Submitted: auto-generated\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n%s\r\n",
		(&mail.Address{Name: "Anaia Spa", Address: b.Usuario}).String(), strings.Join(para, ", "), mime.QEncoding.Encode("utf-8", asunto),
		time.Now().Format(time.RFC1123Z), id, dominio, lineas.String())
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// Direcciones valida una lista separada por comas (máximo 5).
func Direcciones(s string) ([]string, error) {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == ' ' }) {
		a, err := mail.ParseAddress(p)
		if err != nil || a.Address != p {
			return nil, fmt.Errorf("%q no es un correo válido", p)
		}
		out = append(out, p)
	}
	if len(out) > 5 {
		return nil, errors.New("máximo 5 correos")
	}
	return out, nil
}

// Caja cifra con una llave que vive en un archivo aparte de la base: un respaldo
// de la base solo no sirve para leer la contraseña.
type Caja struct{ aead cipher.AEAD }

func AbrirCaja(ruta string) (*Caja, error) {
	llave, err := os.ReadFile(ruta)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(ruta), 0o700); err != nil {
			return nil, err
		}
		llave = make([]byte, 32)
		rand.Read(llave)
		err = os.WriteFile(ruta, llave, 0o600)
	}
	if err != nil {
		return nil, err
	}
	bl, err := aes.NewCipher(llave)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(bl)
	return &Caja{g}, err
}

func (c *Caja) Cifrar(t string) []byte {
	n := make([]byte, c.aead.NonceSize())
	rand.Read(n)
	return c.aead.Seal(n, n, []byte(t), nil)
}

func (c *Caja) Descifrar(b []byte) (string, error) {
	n := c.aead.NonceSize()
	if len(b) < n {
		return "", errors.New("la contraseña del correo guardada no se puede leer: vuelve a escribirla")
	}
	t, err := c.aead.Open(nil, b[:n], b[n:], nil)
	if err != nil {
		return "", errors.New("la contraseña del correo guardada no se puede leer: vuelve a escribirla")
	}
	return string(t), nil
}
