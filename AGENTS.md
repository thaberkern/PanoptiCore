# AGENTS.md

## Repository Layout

- `backend/` — Go API & native MCP server (scaffolded via `github.com/SchwarzIT/go-template`). Entrypoint: `backend/cmd/panopticore-api/main.go`.
- `frontend/` — Vue 3 + TypeScript (`strict: true`) + Vite + Pinia + own Harbor components (`src/components/ui/`) + Vue Flow (`@vue-flow/core`) + `elkjs`. Entrypoint: `frontend/src/main.ts`.
- `deploy/docker-compose.yml` — Local PostgreSQL 16, backend, and frontend stack.
- `PLAN.MD` — Living phased roadmap (keep updated as tasks complete).
- `ARCHITECTURE.MD` — Architecture overview linking to `/adr/` and `/spec/`.
- `adr/` — Architecture Decision Records (record all architectural/technical decisions here and link in `ARCHITECTURE.MD`).
- `spec/` — Numbered functional and technical specifications (`spec/NNNN-<slug>.md`, 4-digit zero-padded sequence starting at `0001`, matching `adr/`).
- `CHANGELOG.MD` — Keep a Changelog / SemVer log (update on every versioned change).
- `TASKS.md` & `.taskmage.toml` — TaskMage task board (status pipeline: `In Planung` → `Offen` → `In Umsetzung` → `In Test` → `Erledigt`).

## Backend Commands (`backend/`)

> If `/go` is read-only in the container, prefix Go commands with `GOPATH=$HOME/go`.

- Run server: `make run` (serves `:8080`, `GET /api/v1/health`, `GET /ready`)
- Compile check: `make test-build`
- All tests: `make test`
- Single test: `go test ./internal/server -run TestHealthEndpoints`
- PostgreSQL integration tests (`//go:build integration`): `TEST_DATABASE_URL="postgres://panopticore:panopticore_dev_password@localhost:5432/panopticore?sslmode=disable" go test -tags=integration ./internal/store -run TestPostgresStoreIntegration`
- Format & lint: `make fmt` / `make lint` (`golangci-lint`)
- Production binary: `make build`

## Frontend Commands (`frontend/`)

- Install deps: `npm install`
- Dev server: `npm run dev` (proxies `/api` and `/mcp` to `http://localhost:8080`)
- Typecheck: `npm run typecheck` (`vue-tsc --noEmit -p tsconfig.app.json`)
- Production build (typecheck + Vite): `npm run build`
- All tests: `npm test` (`vitest run`)
- Single test file: `npx vitest run src/stores/__tests__/auth.spec.ts`

## Key Conventions

- **Go:** Never use `http.DefaultServeMux` (always construct `http.NewServeMux()`), set explicit HTTP/network timeouts, propagate `context.Context`, and use `log/slog` via `internal/log`.
- **Vue / Harbor UI:** Use Composition API (`<script setup lang="ts">`) and keep templates logic-free. Build UI from the Harbor components in `frontend/src/components/ui/` (`HButton`, `HTable`, … — `adr/0006-*`, `spec/0022-*`), the `pc-*` primitives and the Harbor CSS variables in `mokka-theme.css`. Use the `*-text` tokens (`--accent-text`, `--warn-text`, …) for colored text. No Tailwind CSS and no third-party component library.
- **Auth:** Keep auth behind `internal/auth` (`AUTH_PROVIDER=local|oidc`) and `useAuthStore` (`VITE_AUTH_PROVIDER=local|oidc`) so Company IdP SSO can be enabled without touching domain handlers or views.
- **Docs:** Update `PLAN.MD`, `CHANGELOG.MD`, `/adr/`, and `/spec/` as part of feature work. Always number new specifications sequentially as `spec/NNNN-<slug>.md` (4-digit zero-padded, e.g. `spec/0011-...`), use `# SPEC-NNNN: <Title>` as the heading, and register them in `ARCHITECTURE.MD`.
- **TaskMage:** Proactively manage task statuses in `TASKS.md` (via TaskMage MCP tools `taskmage_*` when connected, or directly in `TASKS.md` using the TaskMage GFM format `@status("...")` / `<!-- id: ... -->`): move tasks to `In Umsetzung` when starting, `In Test` while verifying, and `Erledigt` (`- [x]`) upon completion.
