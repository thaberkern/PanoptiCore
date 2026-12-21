@AGENTS.md

## Claude Code Notes

- This project was originally built with OpenCode; `AGENTS.md` (imported above) is the shared source of truth for commands and conventions. Keep it tool-neutral and put Claude-specific notes here.
- The ADR skill exists in both `.claude/skills/panopticore-adr/` and `.opencode/skills/panopticore-adr/`; keep the two copies identical.
- If Go is not installed locally, run backend checks in a container:
  `docker run --rm -v "$PWD/backend":/src -w /src golang:1.26 sh -c 'go vet ./... && go test ./...'`
- **Migrations:** `PostgresStore.migrate` runs every `migrations/*.up.sql` on every startup without a tracking table. Every migration must be idempotent (`CREATE ... IF NOT EXISTS`, `ADD COLUMN IF NOT EXISTS`, guarded seeds).
- **Release version** lives in two places: `backend/cmd/panopticore-api/main.go` (`appVersion`) and `frontend/package.json` (`version`). Bump both and add a `CHANGELOG.MD` entry.
- New features follow the existing flow: spec (`spec/NNNN-*.md`, registered in `ARCHITECTURE.MD`) → TaskMage tasks in `TASKS.md` → migration + `PostgresStore` **and** `MemoryStore` → REST handler + `backend/api/openapi.v1.yml` → MCP tool (if relevant, update `docs/mcp.md`) → Vue UI with DE/EN i18n → `PLAN.MD` / `CHANGELOG.MD`.
