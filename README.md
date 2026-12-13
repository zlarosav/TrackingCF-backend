# TrackingCF Backend (Go + Gin)

API REST y motor de tracking competitivo para **TrackingCF**, migrado a **Golang + Gin** con arquitectura por capas.

> El esquema y migraciones SQL viven ahora en el repositorio dedicado [`TrackingCF-database`](https://github.com/zlarosav/TrackingCF-database).  
> El backend legado en Node.js/Express permanece respaldado en la rama `legacy/backend-nodejs`.

## Arquitectura

```text
cmd/
├── api/                     # Servidor HTTP Gin + Cron Jobs + Graceful Shutdown
└── cli/                     # Herramienta CLI (setup, admin, user, tracker, contests, backfill)
internal/
├── app/                     # Ensamblado de dependencias (Container)
├── config/                  # Carga tipada de variables de entorno y .env
├── database/                # Pool PostgreSQL (jackc/pgx/v5) en UTC
├── domain/                  # Entidades de dominio, contratos JSON y errores tipados
├── external/                # Clientes externos (Codeforces, AtCoder, LeetCode, CodeChef, Gemini)
├── repository/              # Acceso a datos SQL parametrizado
├── scheduler/               # 4 Cron Jobs en timezone configurable (America/Lima)
├── service/                 # Lógica de negocio (rachas, scoring, tracking, chat IA, auditoría)
└── transport/http/          # Router Gin, middlewares (CORS, JWT, audit, logger) y handlers
```

## Requisitos

- **Go** 1.24+
- **PostgreSQL** 18 (inicializado con las migraciones de `TrackingCF-database`)
- Credenciales de **Codeforces API** (`API_KEY_CF`, `API_SECRET_CF`)

## Desarrollo Local

```bash
cp .env.example .env
# Configura DB_*, API_KEY_CF, API_SECRET_CF y JWT_SECRET

go run ./cmd/cli setup --admin-user=admin --admin-password=secret --skip-users
go run ./cmd/api
```

## Pruebas y Build

```bash
go vet ./...
go test -v ./...
go build -o bin/trackingcf-api ./cmd/api
go build -o bin/trackingcf-cli ./cmd/cli
```

## CLI Disponible

```bash
trackingcf-cli setup --admin-user=admin --admin-password=secret --users=zlarosav
trackingcf-cli admin create --username=admin --password=secret
trackingcf-cli user create --handle=tourist
trackingcf-cli tracker run
trackingcf-cli contests update
trackingcf-cli backfill
trackingcf-cli avatars normalize
```

## Despliegue en Dokploy

El repositorio incluye `Dockerfile` multi-stage (`golang:alpine` -> `alpine:3.21`) con `tzdata` y `ca-certificates` en el puerto `3001`.
Configura el tipo de build **Dockerfile** en Dokploy y define las variables de `.env.example` (incluyendo `FRONTEND_URL` apuntando a Cloudflare Pages y `BOOTSTRAP_ADMIN_USER`/`BOOTSTRAP_ADMIN_PASSWORD` si deseas crear el primer admin al arrancar).
