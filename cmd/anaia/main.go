// Comando anaia: servidor del sistema de Anaia Spa (API + interfaz web).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jacknemesis/anaia-crm/internal/buzon"
	"github.com/jacknemesis/anaia-crm/internal/correo"
	"github.com/jacknemesis/anaia-crm/internal/httpapi"
	"github.com/jacknemesis/anaia-crm/internal/lector"
	"github.com/jacknemesis/anaia-crm/internal/store"
	"github.com/jacknemesis/anaia-crm/web"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dsn := os.Getenv("ANAIA_DB_DSN") // ej. anaia:clave@tcp(127.0.0.1:3306)/anaia
	if dsn == "" {
		slog.Error("falta ANAIA_DB_DSN")
		os.Exit(1)
	}
	st, err := store.Open(ctx, dsn)
	if err != nil {
		slog.Error("db", "err", err)
		os.Exit(1)
	}
	// ANAIA_PIN_INICIAL solo se usa la primera vez, cuando no hay usuarios.
	if err := st.Migrate(ctx, os.Getenv("ANAIA_PIN_INICIAL")); err != nil {
		slog.Error("migraciones", "err", err)
		os.Exit(1)
	}
	// anaia enlace-pin <nombre>: enlace de un solo uso para poner un PIN olvidado.
	if len(os.Args) == 3 && os.Args[1] == "enlace-pin" {
		codigo, err := st.CrearEnlacePIN(ctx, os.Args[2])
		if err != nil {
			slog.Error("enlace", "err", err)
			os.Exit(1)
		}
		fmt.Printf("https://%s/#/nuevo-pin/%s\n", env("ANAIA_DOMINIO", "localhost"), codigo)
		return
	}
	uploads := env("ANAIA_UPLOADS", "./data/comprobantes")
	if err := os.MkdirAll(uploads, 0o750); err != nil {
		slog.Error("uploads", "err", err)
		os.Exit(1)
	}
	api := httpapi.New(st, web.Dist(), uploads, env("ANAIA_COOKIE_SECURE", "false") == "true",
		// El PIN se enciende desde Ajustes; esta variable solo sirve para forzarlo.
		env("ANAIA_REQUIERE_PIN", "false") == "true",
		os.Getenv("ANAIA_ALERTAS_TOKEN"))
	// Lectura de comprobantes con IA: solo si el servidor tiene la clave.
	api.SetLector(lector.New(os.Getenv("ANTHROPIC_API_KEY")))
	api.SetDominio(os.Getenv("ANAIA_DOMINIO"), env("ANAIA_SOLO_DOMINIO", "false") == "true")
	// La llave que cifra la contraseña del correo vive fuera de la base.
	caja, err := correo.AbrirCaja(env("ANAIA_LLAVE", "./data/claves/correo.llave"))
	if err != nil {
		slog.Error("llave del correo", "err", err)
		os.Exit(1)
	}
	api.SetCorreo(correo.Buzon{Servidor: env("ANAIA_SMTP", "smtp.hostinger.com:465"), Usuario: env("ANAIA_CORREO", "no-reply@anaiaspa.com")}, caja)
	api.SetGmail(buzon.Gmail{Servidor: env("ANAIA_IMAP", "imap.gmail.com:993")})
	api.SetWhatsApp(os.Getenv("ANAIA_WHATSAPP_URL"))
	go api.SeguirWhatsApp(ctx)
	go api.SeguirAvisos(ctx)
	go api.SeguirBuzon(ctx)
	go api.SeguirAgenda(ctx)
	srv := &http.Server{Addr: env("ANAIA_ADDR", ":8080"), Handler: api.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sh, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(sh)
	}()
	slog.Info("Anaia escuchando", "addr", srv.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("http", "err", err)
		os.Exit(1)
	}
}
