// Package buzon lee las alertas del banco en un correo de Gmail. Solo lee: abre
// la carpeta con EXAMINE y pide los mensajes con PEEK, así que nada cambia, se
// borra ni queda marcado como leído. Solo pide los correos de Bancolombia y Bold.
package buzon

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/textproto"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
	"golang.org/x/text/encoding/htmlindex"
)

var ErrClave = errors.New("Google no aceptó esa contraseña: tiene que ser una contraseña de aplicación de 16 letras de ese mismo correo")

const (
	porVuelta = 50      // mensajes por lectura
	maxBytes  = 2 << 20 // un aviso del banco pesa unos 100 KB
)

type Gmail struct {
	Servidor string      // host:puerto con TLS directo
	TLS      *tls.Config // solo pruebas; nil usa los certificados del sistema
}

// Posicion es hasta dónde se leyó. Si Google cambia la validez, se vuelve a
// empezar desde la fecha de conexión; los repetidos se descartan por ID.
type Posicion struct {
	Carpeta string
	Validez uint32
	UID     uint32
}

type Mensaje struct {
	ID        string // huella del Message-ID
	De        string // dirección sola, en minúsculas
	Asunto    string
	Texto     string
	Recibido  time.Time
	Autentico bool // Google verificó que sí lo mandó ese dominio
}

func (g Gmail) entrar(usuario, clave string) (*client.Client, error) {
	host, _, err := net.SplitHostPort(g.Servidor)
	if err != nil {
		return nil, err
	}
	cfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if g.TLS != nil {
		cfg.RootCAs = g.TLS.RootCAs
	}
	c, err := client.DialWithDialerTLS(&net.Dialer{Timeout: 15 * time.Second}, g.Servidor, cfg)
	if err != nil {
		return nil, errors.New("no hay conexión con Gmail: prueba en un minuto")
	}
	c.Timeout = 45 * time.Second
	if err := c.Login(usuario, clave); err != nil {
		c.Terminate()
		if t := strings.ToLower(err.Error()); strings.Contains(t, "credential") || strings.Contains(t, "password") || strings.Contains(t, "authenticat") {
			return nil, ErrClave
		}
		return nil, errors.New("Gmail no dejó entrar: prueba en un minuto")
	}
	return c, nil
}

// Probar entra y sale, sin leer nada.
func (g Gmail) Probar(usuario, clave string) error {
	c, err := g.entrar(usuario, clave)
	if err != nil {
		return err
	}
	return c.Logout()
}

// todos busca la carpeta "Todos los mensajes" (cambia de nombre según el
// idioma): así también se leen las alertas que un filtro archive.
func todos(c *client.Client) (string, error) {
	ch := make(chan *imap.MailboxInfo, 50)
	fin := make(chan error, 1)
	go func() { fin <- c.List("", "*", ch) }()
	nombre := "INBOX"
	for m := range ch {
		for _, a := range m.Attributes {
			if strings.EqualFold(a, `\All`) {
				nombre = m.Name
			}
		}
	}
	return nombre, <-fin
}

func de(dominio string) *imap.SearchCriteria {
	return &imap.SearchCriteria{Header: textproto.MIMEHeader{"From": {dominio}}}
}

// Leer trae las alertas nuevas desde pos. mas dice si quedaron pendientes.
func (g Gmail) Leer(usuario, clave string, desde time.Time, pos Posicion) (ms []Mensaje, nueva Posicion, mas bool, err error) {
	c, err := g.entrar(usuario, clave)
	if err != nil {
		return nil, pos, false, err
	}
	defer c.Logout()
	if pos.Carpeta == "" {
		if pos.Carpeta, err = todos(c); err != nil {
			return nil, pos, false, err
		}
	}
	est, err := c.Select(pos.Carpeta, true)
	if err != nil {
		pos.Carpeta = "" // la próxima vez se busca otra vez
		return nil, pos, false, err
	}
	if est.UidValidity != pos.Validez {
		pos.Validez, pos.UID = est.UidValidity, 0
	}
	cr := imap.NewSearchCriteria()
	cr.Since = desde.AddDate(0, 0, -1) // Gmail compara en otra zona horaria; el día exacto se filtra al final
	cr.Uid = new(imap.SeqSet)
	cr.Uid.AddRange(pos.UID+1, 0)
	cr.Or = [][2]*imap.SearchCriteria{{de("notificacionesbancolombia.com"), {Or: [][2]*imap.SearchCriteria{{de("bold.co"), de("boldcf.co")}}}}}
	uids, err := c.UidSearch(cr)
	if err != nil {
		return nil, pos, false, err
	}
	sort.Slice(uids, func(i, j int) bool { return uids[i] < uids[j] })
	for len(uids) > 0 && uids[0] <= pos.UID { // "n:*" siempre devuelve el último
		uids = uids[1:]
	}
	if len(uids) > porVuelta {
		uids, mas = uids[:porVuelta], true
	}
	if len(uids) > 0 {
		set := new(imap.SeqSet)
		set.AddNum(uids...)
		sec := &imap.BodySectionName{Peek: true, Partial: []int{0, maxBytes}}
		ch := make(chan *imap.Message, porVuelta)
		fin := make(chan error, 1)
		go func() {
			fin <- c.UidFetch(set, []imap.FetchItem{imap.FetchUid, imap.FetchInternalDate, sec.FetchItem()}, ch)
		}()
		n := 0
		for m := range ch {
			var crudo []byte
			for _, b := range m.Body {
				if b != nil {
					crudo, _ = io.ReadAll(b)
				}
			}
			if len(crudo) == 0 {
				continue
			}
			n++
			if x, ok := Abrir(crudo, m.InternalDate); ok && !m.InternalDate.Before(desde) {
				ms = append(ms, x)
			}
		}
		if err := <-fin; err != nil {
			return nil, pos, false, err
		}
		if n < len(uids) {
			return nil, pos, false, errors.New("Gmail no entregó todos los correos: se intenta otra vez")
		}
		pos.UID = uids[len(uids)-1]
	}
	if !mas && est.UidNext > pos.UID+1 {
		pos.UID = est.UidNext - 1
	}
	return ms, pos, mas, nil
}

// Abrir interpreta un correo completo. ok es falso si no se entiende o si trae
// más de un remitente.
func Abrir(crudo []byte, recibido time.Time) (Mensaje, bool) {
	m, err := mail.ReadMessage(bytes.NewReader(crudo))
	if err != nil {
		return Mensaje{}, false
	}
	if len(m.Header["From"]) != 1 {
		return Mensaje{}, false
	}
	dir, err := (&mail.AddressParser{WordDecoder: palabras}).Parse(m.Header.Get("From"))
	if err != nil {
		return Mensaje{}, false
	}
	out := Mensaje{De: strings.ToLower(dir.Address), Recibido: recibido}
	id := m.Header.Get("Message-Id")
	if id == "" {
		id = string(crudo)
	}
	h := sha256.Sum256([]byte(id))
	out.ID = hex.EncodeToString(h[:])
	if out.Asunto, err = palabras.DecodeHeader(m.Header.Get("Subject")); err != nil {
		out.Asunto = m.Header.Get("Subject")
	}
	out.Autentico = autentico(m.Header["Authentication-Results"], out.De)
	plano, web := partes(m.Header.Get("Content-Type"), m.Header.Get("Content-Transfer-Encoding"), m.Body, 0)
	out.Texto = limpio(plano)
	if len(out.Texto) < 40 { // hay avisos con la parte de texto vacía
		out.Texto = limpio(sinHTML(web))
	}
	return out, true
}

var (
	palabras = &mime.WordDecoder{CharsetReader: func(cs string, r io.Reader) (io.Reader, error) {
		e, err := htmlindex.Get(cs)
		if err != nil {
			return nil, err
		}
		return e.NewDecoder().Reader(r), nil
	}}
	comentarios = regexp.MustCompile(`\([^()]*\)|"[^"]*"`)
	oculto      = regexp.MustCompile(`(?is)<(style|script|head|title)\b.*?</(style|script|head|title)>|<!--.*?-->`)
	etiquetas   = regexp.MustCompile(`(?s)<[^>]*>`)
	espacios    = regexp.MustCompile(`[\s\x{00a0}\x{202f}\x{200b}\x{200c}\x{feff}]+`)
)

// autentico mira solo la verificación que escribió Google (la primera): exige
// firma válida y que el remitente que se ve sea el que firmó.
func autentico(res []string, de string) bool {
	if len(res) == 0 {
		return false
	}
	partes := strings.Split(comentarios.ReplaceAllString(res[0], ""), ";")
	if strings.TrimSpace(partes[0]) != "mx.google.com" {
		return false
	}
	dom := de[strings.LastIndex(de, "@")+1:]
	dkim, dmarc := false, false
	for _, p := range partes[1:] {
		f := strings.Fields(p)
		if len(f) == 0 {
			continue
		}
		switch f[0] {
		case "dkim=pass":
			dkim = true
		case "dmarc=pass":
			for _, x := range f[1:] {
				dmarc = dmarc || strings.EqualFold(x, "header.from="+dom)
			}
		}
	}
	return dkim && dmarc
}

func partes(tipo, codif string, r io.Reader, nivel int) (plano, web string) {
	mt, params, err := mime.ParseMediaType(tipo)
	if err != nil {
		mt = "text/plain"
	}
	if strings.HasPrefix(mt, "multipart/") {
		if nivel > 5 {
			return
		}
		mr := multipart.NewReader(r, params["boundary"])
		for {
			p, err := mr.NextRawPart()
			if err != nil {
				return
			}
			a, b := partes(p.Header.Get("Content-Type"), p.Header.Get("Content-Transfer-Encoding"), p, nivel+1)
			plano, web = plano+a, web+b
		}
	}
	if mt != "text/plain" && mt != "text/html" {
		return
	}
	switch strings.ToLower(strings.TrimSpace(codif)) {
	case "quoted-printable":
		r = quotedprintable.NewReader(r)
	case "base64":
		r = base64.NewDecoder(base64.StdEncoding, r)
	}
	if e, err := htmlindex.Get(params["charset"]); err == nil {
		r = e.NewDecoder().Reader(r)
	}
	b, _ := io.ReadAll(io.LimitReader(r, maxBytes))
	t := strings.ToValidUTF8(string(b), "")
	if mt == "text/html" {
		return "", t
	}
	return t, ""
}

func sinHTML(t string) string {
	return html.UnescapeString(etiquetas.ReplaceAllString(oculto.ReplaceAllString(t, " "), " "))
}

func limpio(t string) string { return strings.TrimSpace(espacios.ReplaceAllString(t, " ")) }

// Direccion valida el correo que se va a leer.
func Direccion(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s {
		return "", fmt.Errorf("%q no es un correo válido", s)
	}
	return s, nil
}
