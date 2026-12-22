# Cloud Foundry Deployment

PanoptiCore can be deployed to any **Cloud Foundry** foundation using `deploy/cf/manifest.yml`, `deploy/cf/Staticfile`, `go_buildpack`, and `staticfile_buildpack`.

## Architecture on Cloud Foundry

```mermaid
flowchart LR
  Router["CF GoRouter (TLS)"] -->|"/"| Web["panopticore-web (staticfile_buildpack)"]
  Router -->|"/api, /mcp, /ready, /metrics"| API["panopticore-api (go_buildpack)"]
  API --> PG[("CF PostgreSQL Service")]
  API --> Redis[("CF Redis Service")]
```

Because `panopticore-web` and `panopticore-api` share the same hostname (`panopticore.<app_domain>`) via **path-based routing**, the frontend calls `/api/v1` and `/mcp` directly with zero CORS issues.

## Prerequisites

- Cloud Foundry CLI (`cf` v8+) logged into your target org & space (`cf login`)
- Node.js 20+ (to build `frontend/dist` before pushing)
- Marketplace PostgreSQL 16 service (and optional Redis service)

## Step-by-Step Deployment

### 1. Provision Backing Services
```bash
cf create-service postgresql-db small panopticore-postgres
cf create-service redis-cache small panopticore-redis
```
*(Adjust service offering and plan names to match `cf marketplace` on your foundation.)*

### 2. Build the Frontend Bundle
```bash
cd frontend
npm ci
npm run build
cp ../deploy/cf/Staticfile dist/Staticfile
cd ..
```

### 3. Push Applications (Without Starting API Yet)
```bash
cf push -f deploy/cf/manifest.yml --var app_domain=apps.example.com --no-start
```

### 4. Configure Secrets & Service Connection Strings
Set production secrets via `cf set-env` (never commit secrets into `manifest.yml`):

```bash
cf set-env panopticore-api JWT_SECRET "$(openssl rand -hex 32)"
cf set-env panopticore-api ADMIN_EMAIL "admin@example.com"
cf set-env panopticore-api ADMIN_PASSWORD "<STRONG_ADMIN_PASSWORD>"
cf set-env panopticore-api APP_BASE_URL "https://panopticore.apps.example.com"

# Extract PostgreSQL & Redis URIs from VCAP_SERVICES or set explicitly:
cf set-env panopticore-api DATABASE_URL "postgres://<user>:<pass>@<host>:<port>/<db>?sslmode=require"
cf set-env panopticore-api REDIS_URL "redis://:<pass>@<host>:<port>"
```

*(Optional SMTP for Quality Seal 14-day reminders:)*
```bash
cf set-env panopticore-api SMTP_HOST "smtp.example.com"
cf set-env panopticore-api SMTP_PORT "587"
cf set-env panopticore-api SMTP_FROM "noreply@example.com"
```

### 5. Map API & MCP Routes and Start
```bash
cf map-route panopticore-api apps.example.com --hostname panopticore --path /api
cf map-route panopticore-api apps.example.com --hostname panopticore --path /mcp
cf map-route panopticore-api apps.example.com --hostname panopticore --path /ready
cf map-route panopticore-api apps.example.com --hostname panopticore --path /metrics

cf start panopticore-api
cf start panopticore-web
```

## Scaling & Health Checks

- `panopticore-api` uses Cloud Foundry HTTP health checks on `/api/v1/health`.
- Scale horizontally at any time:
  ```bash
  cf scale panopticore-api -i 4 -m 512M
  ```
- Inspect structured JSON logs via `cf logs panopticore-api --recent`.
