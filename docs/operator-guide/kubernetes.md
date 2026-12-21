# Kubernetes Deployment

For enterprise scale (**>10,000 registered users**, **200 concurrent active users**, **>30,000 artifacts** per `SPEC-0013`), deploy PanoptiCore using `deploy/k8s/panopticore.yaml`.

## Architecture Topology

```mermaid
flowchart LR
  Ingress["Ingress (TLS)"] --> Web["panopticore-frontend (Nginx)"]
  Ingress -->|"/api & /mcp"| API["panopticore-api (HPA 3..10)"]
  API --> Redis["panopticore-redis"]
  API --> PgBouncer["panopticore-pgbouncer (Transaction Pool)"]
  PgBouncer --> PG[("Managed PostgreSQL 16")]
```

The provided manifest (`deploy/k8s/panopticore.yaml`) provisions:
- **`Namespace`:** `panopticore`
- **`ConfigMap` (`panopticore-config`):** `APP_ENV=production`, `GOMEMLIMIT=400MiB`, `DB_MAX_CONNS=25`, `REDIS_URL`, and rate-limit settings.
- **`panopticore-redis`:** Redis 7.4 Alpine (`256Mi` `allkeys-lru`) for shared multi-replica caching.
- **`panopticore-pgbouncer`:** 2 replicas in `transaction` pool mode (`MAX_CLIENT_CONN=1000`, `DEFAULT_POOL_SIZE=40`).
- **`panopticore-api`:** Deployment + `HorizontalPodAutoscaler` (`3` to `10` replicas) with readiness/liveness probes on `/ready` and `/api/v1/health`.
- **`panopticore-frontend`:** Nginx SPA deployment.

## Step-by-Step Deployment

### 1. Create Secrets
Create `panopticore-secrets` in the `panopticore` namespace before applying the manifest:

```bash
kubectl create namespace panopticore

kubectl -n panopticore create secret generic panopticore-secrets \
  --from-literal=upstream_database_url="postgres://panopticore:<DB_PASS>@<PG_HOST>:5432/panopticore?sslmode=require" \
  --from-literal=database_url="postgres://panopticore:<DB_PASS>@panopticore-pgbouncer:5432/panopticore?sslmode=disable" \
  --from-literal=jwt_secret="$(openssl rand -hex 32)" \
  --from-literal=admin_email="admin@example.com" \
  --from-literal=admin_password="<STRONG_ADMIN_PASSWORD>"
```

### 2. Apply Manifests
```bash
kubectl apply -f deploy/k8s/panopticore.yaml
kubectl -n panopticore rollout status deployment/panopticore-api
```

### 3. Configure Ingress & TLS
Route `/` to `panopticore-frontend:80` and `/api`, `/mcp`, `/ready`, `/metrics` to `panopticore-api:8080` via your cluster Ingress Controller (e.g. `ingress-nginx` + `cert-manager`).

> [!TIP]
> For `/mcp` SSE/Streamable HTTP connections, disable proxy buffering on the `/mcp` Ingress path (`nginx.ingress.kubernetes.io/proxy-buffering: "off"`).

## Observability & Load Testing

- **Prometheus Scraping:** Configure Prometheus to scrape `/metrics` on `panopticore-api` pods.
- **Load Verification:** Run the included `k6` suite (`deploy/loadtest/k6-10k-users.js`) to validate p95/p99 SLO thresholds at 200 concurrent virtual users.
