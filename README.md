# Anaia CRM

Sistema integral de Anaia Spa. Monorepo en Go. Primera pieza: el **módulo contable**: tres cuentas con saldo vivo, bolsillos, gastos con comprobante, arqueo de caja y cierre mensual con reparto de utilidades.

## Estructura

```
cmd/anaia/            servidor (API + interfaz embebida)
internal/contable/    reglas puras: mes contable, estado de resultados, cascada, arqueo, cuadre
internal/store/       MySQL: migraciones, seed y consultas
internal/httpapi/     rutas HTTP, sesión por PIN, permisos por rol
web/src/              interfaz en TypeScript (tipo iOS, pasteles)
web/public/           index.html, manifest, ícono
tools/buildweb/       compila web/src con esbuild desde Go, sin Node
deploy/               Dockerfile y docker-compose (app + MySQL 8.4)
scripts/dev-mysql.sh  MySQL local con datos en .data/
```

## Desarrollo

```bash
make db      # MySQL local en 127.0.0.1:3307, datos en .data/
make run     # compila web + binario y sirve en http://localhost:8087
make test    # go vet + go test
```

La primera vez, si no hay usuarios, el servidor crea a Jessica, Julieth (socias) y Valentina (planta) con el PIN de `ANAIA_PIN_INICIAL`. Cámbienlo en Ajustes.

Revisión de tipos del frontend (opcional, necesita Node): `cd web && npx -p typescript tsc -p tsconfig.json`.

## Producción

```bash
cp .env.example .env   # define contraseñas y el PIN inicial
make docker
```

Variables: `ANAIA_DB_DSN`, `ANAIA_ADDR` (`:8080`), `ANAIA_UPLOADS` (comprobantes), `ANAIA_PIN_INICIAL`, `ANAIA_COOKIE_SECURE`, `ANAIA_REQUIERE_PIN` (por ahora `false`: se entra eligiendo el nombre).

### Alertas del banco

La plataforma lee las alertas de Bancolombia (`alertasynotificaciones@ayn.notificacionesbancolombia.com`) y Bold (`no-responder@bold.co`): pagos recibidos por QR o llave, transferencias, pagos por PSE desde la cuenta Bold y ventas del datáfono. Se cargan pegando el texto en **Por revisar** o, cuando exista el buzón de la plataforma, por `POST /api/alertas/correo` con `Authorization: Bearer $ANAIA_ALERTAS_TOKEN`. Solo se aceptan remitentes de esos dominios que pasen la verificación de remitente; el texto se lee con reglas fijas y nunca se siguen enlaces.

### Espacios y permisos

- **Día** (turno, planta y socias): cierre del día por método de pago y gastos de caja.
- **Contabilidad** (socias): inicio, movimientos y Por revisar (alertas frente a lo registrado).
- **Utilidades** (solo socias): bolsillos, cierre del mes y ajustes.

El PIN se enciende en Ajustes cuando todas las personas tienen uno propio (`ANAIA_REQUIERE_PIN=true` lo fuerza).

### Despliegue continuo (VM `anaia-crm` en LookerHost)

- Sitio: <https://anaia-crm-0180220a.vps.lookerhost.com> (TLS en el borde de LookerHost; la app escucha en el puerto 80 de la VM).
- Preparar o reparar la VM: `sudo bash scripts/server-setup.sh` (idempotente). Deja Docker, 2 GB de swap, secretos en `/opt/anaia/.env` y `/opt/anaia/jenkins.env`, y Jenkins en `127.0.0.1:8090` (solo local; usuario `admin`).
- Jenkins revisa `main` cada 2 minutos y corre el `Jenkinsfile`: pruebas, imagen y `docker compose up`, y verifica `/healthz`. Un push a `main` llega a producción en unos 3 a 5 minutos.
- Ver Jenkins desde un Mac: `ssh -L 8090:127.0.0.1:8090 <vm>` y abrir `http://127.0.0.1:8090`.

## Reglas implementadas

- **Mes contable**: cada categoría dice si va al mismo mes del pago o al anterior (arriendo, nómina de Julieth).
- **Estado de resultados**: ventas y abonos menos devoluciones y anulaciones; gastos, comisiones Bold y cargos bancarios menos reintegros. Traslados, asignaciones y retiros de utilidades no cuentan.
- **Cuadre**: Σ cuentas = operación + Σ bolsillos. Si los bolsillos superan lo que hay, se avisa. Cada cuenta se compara con su saldo real (arqueo o saldo anotado del banco).
- **Cierre**: diezmo automático (10 %, configurable), reinversión, ahorro de empleada y deuda manuales, reparto por % de socias. Al cerrar se asigna a cada bolsillo y el mes queda bloqueado.
- **Alertas**: gasto fijo faltante o duplicado, categoría sobre su tope (vales de Julieth), diferencia en arqueo o frente al banco.
- **Roles**: socia (todo), planta (ventas, gastos, traslados, arqueo), turno (gastos de caja y arqueo).

## Pendiente (no se inventó)

- Porcentajes exactos de reparto Jessica / Julieth: se configuran en Ajustes.
- Lista final de categorías y cuáles son fijas.
- Fórmula del ahorro de la empleada.
- Conciliación con extractos de Bancolombia y Bold (las tablas `extracto_linea` y `regla_auto` ya existen).
- Reclasificación automática del excedente de vales de Julieth a retiro de utilidades (hoy solo se avisa).
