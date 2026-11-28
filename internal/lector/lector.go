// Package lector lee la foto de un comprobante de pago (Bancolombia, Bold,
// Nequi, una factura) con la API de Claude y propone valor, fecha, por dónde
// salió y a quién se pagó. Solo propone: la persona revisa antes de guardar.
//
// Necesita ANTHROPIC_API_KEY en el entorno del servidor. Sin ella, la
// plataforma funciona igual y el registro se llena a mano.
package lector

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Lectura es lo que se pudo leer del comprobante. Los campos que no se ven
// quedan vacíos o en cero: nunca se inventan.
type Lectura struct {
	Monto        int64   `json:"monto"`
	Fecha        string  `json:"fecha"`  // AAAA-MM-DD
	Origen       string  `json:"origen"` // bancolombia | bold | nequi | efectivo | otro | ""
	Destinatario string  `json:"destinatario"`
	Concepto     string  `json:"concepto"`
	Confianza    float64 `json:"confianza"`
}

var ErrSinClave = errors.New("la lectura automática no está activa")

type Lector struct {
	cli    anthropic.Client
	activo bool
}

func New(apiKey string) *Lector {
	if strings.TrimSpace(apiKey) == "" {
		return &Lector{}
	}
	return &Lector{cli: anthropic.NewClient(option.WithAPIKey(apiKey)), activo: true}
}

func (l *Lector) Activo() bool { return l != nil && l.activo }

var esquema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"monto":        map[string]any{"type": "integer", "description": "Valor pagado en pesos colombianos, sin centavos. 0 si no se ve."},
		"fecha":        map[string]any{"type": "string", "description": "Fecha del pago en formato AAAA-MM-DD. Vacío si no se ve."},
		"origen":       map[string]any{"type": "string", "enum": []string{"bancolombia", "bold", "nequi", "efectivo", "otro", ""}, "description": "Desde dónde salió la plata, según la app o el banco del comprobante."},
		"destinatario": map[string]any{"type": "string", "description": "A quién se le pagó (persona, comercio o empresa). Vacío si no se ve."},
		"concepto":     map[string]any{"type": "string", "description": "Descripción corta del pago tal como aparece (concepto, referencia o comercio). Vacío si no hay."},
		"confianza":    map[string]any{"type": "number", "description": "De 0 a 1, qué tan seguro es el monto leído."},
	},
	"required":             []string{"monto", "fecha", "origen", "destinatario", "concepto", "confianza"},
	"additionalProperties": false,
}

const instrucciones = `Lees comprobantes de pago de un spa en Bogotá, Colombia: capturas de Bancolombia, Bold, Nequi, recibos y facturas.
Devuelve solo lo que se ve en la imagen. Si un dato no aparece, déjalo vacío o en 0; no lo deduzcas ni lo inventes.
Los montos usan punto como separador de miles y coma para decimales ("$ 48.000,00" son 48000 pesos). Redondea los centavos.
Si el comprobante es de Bold, origen es "bold"; si es de la app o sucursal de Bancolombia, "bancolombia"; si es de Nequi, "nequi"; si es una factura o recibo de un comercio sin datos de pago, "otro".
No copies números de cuenta, claves dinámicas ni códigos de seguridad en ningún campo.`

// Leer manda la foto (JPG, PNG, WEBP o PDF) y devuelve lo leído.
func (l *Lector) Leer(ctx context.Context, data []byte, mediaType string, hoy time.Time) (Lectura, error) {
	if !l.Activo() {
		return Lectura{}, ErrSinClave
	}
	b64 := base64.StdEncoding.EncodeToString(data)
	var bloque anthropic.ContentBlockParamUnion
	switch mediaType {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		bloque = anthropic.NewImageBlockBase64(mediaType, b64)
	case "application/pdf":
		bloque = anthropic.NewDocumentBlock(anthropic.Base64PDFSourceParam{Data: b64})
	default:
		return Lectura{}, fmt.Errorf("no puedo leer archivos %s: usa una foto JPG o PNG, o un PDF", mediaType)
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	res, err := l.cli.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.ModelClaudeOpus5_5,
		MaxTokens: 1024,
		System:    []anthropic.TextBlockParam{{Text: instrucciones}},
		Messages: []anthropic.MessageParam{anthropic.NewUserMessage(bloque,
			anthropic.NewTextBlock("Hoy es "+hoy.Format("2006-01-02")+". Lee este comprobante."))},
		OutputConfig: anthropic.OutputConfigParam{Format: anthropic.JSONOutputFormatParam{Schema: esquema}},
	})
	if err != nil {
		return Lectura{}, fmt.Errorf("no se pudo leer el comprobante: %w", err)
	}
	if res.StopReason == anthropic.StopReasonRefusal || res.StopReason == anthropic.StopReasonMaxTokens {
		return Lectura{}, errors.New("no se pudo leer el comprobante: escríbelo a mano")
	}
	var txt strings.Builder
	for _, c := range res.Content {
		if c.Type == "text" {
			txt.WriteString(c.Text)
		}
	}
	var out Lectura
	if err := json.Unmarshal([]byte(txt.String()), &out); err != nil {
		return Lectura{}, errors.New("no se pudo leer el comprobante: escríbelo a mano")
	}
	if out.Monto < 0 {
		out.Monto = 0
	}
	if _, err := time.Parse("2006-01-02", out.Fecha); err != nil {
		out.Fecha = ""
	}
	return out, nil
}
