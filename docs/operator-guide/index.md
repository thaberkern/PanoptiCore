# Operator Guide — Architecture & Configuration

This guide covers deploying, configuring, scaling, and maintaining **PanoptiCore** in production environments.

## System Architecture

```mermaid
flowchart TB
  Client["Web Browser / AI Agent"] -->|"HTTPS /api/v1 & /mcp"| Proxy["Ingress / Nginx / CF Router"]
  Proxy -->|"Static SPA"| Web["Frontend (Vue 3)"]
  Proxy -->|"/api/v1 & /mcp"| API["Backend (Go API + MCP Server)"]
  API -->|"pgxpool"| DB[("PostgreSQL 16")]
  API -.->|"Optional (K8s/CF)"| Redis[("Redis Cache")]
  API -.->|"Optional Reminders"| SMTP["SMTP Server"]
```

### Core Components
| Component | Technology | Responsibility |
| :--- | :--- | :--- |
| **Backend (`panopticore-api`)** | Go (`distroless` non-root container) | REST API (`/api/v1`), Native MCP Server (`/mcp`), Auth/RBAC, KPI & Quality Seal background schedulers, Prometheus `/metrics`. |
| **Frontend (`panopticore-web`)** | Vue 3 + TypeScript + Nginx | Harbor Mint SPA, proxies `/api/` and `/mcp` in Docker Compose/Nginx setups. |
| **Database** | PostgreSQL 16 | Typed nodes & edges, append-only version snapshots, `tsvector` + `pg_trgm` GIN indexes, closure table (`SPEC-0013`). |
| **Cache (Optional)** | In-Memory (default) or Redis 7 | Bounded TTL cache with automatic write invalidation (`REDIS_URL`). |

---

## Environment Variables Reference

### Core & Security
| Variable | Default | Description |
| :--- | :--- | :--- |
| `APP_ENV` | `development` | Set to `production` to enforce strong secrets (`JWT_SECRET >= 32` chars, non-default `ADMIN_PASSWORD`) and disable demo data seeding. |
| `HTTP_ADDR` | `:8080` | HTTP listen address. |
| `LOG_LEVEL` | `info` | Structured `slog` level (`debug`, `info`, `warn`, `error`). |
| `APP_BASE_URL` | `http://localhost:5173` | Public base URL used for deep-links in Quality Seal reminder emails. |
| `CORS_ALLOWED_ORIGINS` | `""` | Comma-separated allowed origins for cross-origin API/MCP clients. |

### Database & Scaling (`SPEC-0013`)
| Variable | Default | Description |
| :--- | :--- | :--- |
| `DATABASE_URL` | *(required)* | PostgreSQL connection string (`postgres://user:pass@host:5432/db?sslmode=...`). |
| `DB_MAX_CONNS` | `25` | `pgxpool` maximum connections per API instance. |
| `REDIS_URL` | `""` | Optional Redis connection URL (e.g. `redis://host:6379`). Falls back to bounded in-memory cache when unset. |
| `GOMEMLIMIT` | `400MiB` | Go runtime soft memory limit for container stability. |
| `RATE_LIMIT_RPS` / `RATE_LIMIT_BURST` | `200` / `400` | Global API token-bucket rate limit. |
| `AUTH_RATE_LIMIT_RPS` / `AUTH_RATE_LIMIT_BURST` | `1` / `15` | Strict per-IP brute-force protection on `/api/v1/auth/login` and `/refresh`. |

### Authentication (`ADR-0003`)
| Variable | Default | Description |
| :--- | :--- | :--- |
| `AUTH_PROVIDER` | `local` | `local` (JWT + bcrypt) or `oidc` (Company IdP / SIAM). |
| `JWT_SECRET` | *(dev only)* | Signing key for local JWTs. **Required `>= 32` random characters when `APP_ENV=production`.** |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` | — | Credentials of the first admin. Only used while no active admin exists; later changes have no effect. |

#### Recovering Admin Access
If no admin can sign in, issue a new one-time password on the server. The account must have the Admin role; it is reactivated and all its sessions end.

```bash
docker compose -f deploy/docker-compose.yml exec backend /panopticore-api -reset-admin admin@example.com
```

On other platforms, run `panopticore-api -reset-admin <email>` with the same `DATABASE_URL` as the API. All other accounts are managed under [Admin → Users](/admin-guide/#users-roles).

### Quality Seal & SMTP (`SPEC-0018`)
| Variable | Default | Description |
| :--- | :--- | :--- |
| `KPI_SNAPSHOT_INTERVAL` | `24h` | Background interval for KPI trend snapshots. |
| `QUALITY_SEAL_CHECK_INTERVAL` | `1h` | Background interval for expiring Quality Seals and sending 14-day reminders. |
| `SMTP_HOST` / `SMTP_PORT` | `""` / `587` | SMTP server for Quality Seal reminders. When `SMTP_HOST` is empty, falls back to `LogMailer`. |
| `SMTP_USER` / `SMTP_PASSWORD` | `""` | SMTP authentication credentials. |
| `SMTP_FROM` | — | Sender address for reminder emails. |
| `SMTP_TLS` | `true` | Enforce STARTTLS / TLS. |

---

## Employee Data & Privacy (`SPEC-0024`)

If you use the [organization chart](/user-guide/organization), PanoptiCore stores personal data of people who may not have an account: name, email, location, tags, role, teams, supervisor and optionally an external ID.

- **Visibility:** All signed-in users can see this data. Clarify this with the people responsible for data protection before you import employees.
- **Language models:** The MCP server provides no tools or resources for employee data.
- **Logs:** Changes are logged with the ID of the user and of the employee, without name or email.
- **Deletion:** Deleting an employee removes the data from the database at once. Existing backups still contain it until they expire, and restoring an older backup brings it back. Delete the person again after a restore.

---

## Health, Readiness & Observability

- **Liveness:** `GET /api/v1/health` → `200 OK`
- **Readiness:** `GET /ready` → verifies PostgreSQL connectivity
- **Metrics:** `GET /metrics` → Prometheus exposition format (`panopticore_http_requests_total`, request latency histograms, cache hit/miss counters, Go runtime metrics)

---

## Deployment Targets

Choose your target platform:
- [Docker Compose (Single-Host Linux)](/operator-guide/docker-compose)
- [Kubernetes (High-Availability / >10k Users)](/operator-guide/kubernetes)
- [Cloud Foundry (`cf push`)](/operator-guide/cloud-foundry)
