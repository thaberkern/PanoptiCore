package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/panopticore/panopticore/backend/api"
	"github.com/panopticore/panopticore/backend/internal/arm"
	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/cache"
	"github.com/panopticore/panopticore/backend/internal/csvimport"
	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/mcp"
	"github.com/panopticore/panopticore/backend/internal/org"
	"github.com/panopticore/panopticore/backend/internal/roadmap"
	"github.com/panopticore/panopticore/backend/internal/store"
	"github.com/panopticore/panopticore/backend/internal/survey"
	"github.com/panopticore/panopticore/backend/internal/tasks"
	"github.com/panopticore/panopticore/backend/internal/tech"
)

const (
	defaultReadHeaderTimeout = 5 * time.Second
	defaultReadTimeout       = 15 * time.Second
	defaultWriteTimeout      = 30 * time.Second
	defaultIdleTimeout       = 60 * time.Second
)

// Config holds HTTP server settings and dependencies.
type Config struct {
	Addr          string
	Version       string
	Repo          store.Repository
	Authenticator auth.Authenticator
	// Technology runs the background updates. Without it, no source is contacted automatically.
	Technology *tech.Service
	// Tasks delivers emails. Without it, tasks work in the UI only.
	Tasks *tasks.Service
}

// HealthResponse is the JSON payload for liveness and readiness probes.
type HealthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
	Version string `json:"version"`
}

type apiHandler struct {
	logger    *slog.Logger
	version   string
	repo      store.Repository
	auth      auth.Authenticator
	csvEngine *csvimport.Engine
	cache     cache.Cache
	metrics   *metricsCollector
	jobs      *asyncJobRegistry
	tech      *tech.Service
	tasks     *tasks.Service
	surveys   *survey.Service
	roadmap   *roadmap.Service
}

// routeFunc registers a route for a role and all roles above it.
type routeFunc func(mux *http.ServeMux, pattern string, minimum domain.Role, fn http.HandlerFunc)

// NewHandler builds a dedicated ServeMux with all PanoptiCore v1 routes and default edge middlewares.
func NewHandler(logger *slog.Logger, version string, repo store.Repository, authenticator auth.Authenticator) http.Handler {
	return NewHandlerWithMiddleware(logger, version, repo, authenticator, middlewareConfigFromEnv())
}

// NewHandlerWithMiddleware builds the ServeMux wrapped with explicit CORS and rate-limiting settings.
func NewHandlerWithMiddleware(
	logger *slog.Logger,
	version string,
	repo store.Repository,
	authenticator auth.Authenticator,
	mwCfg MiddlewareConfig,
) http.Handler {
	return newHandler(logger, Config{Version: version, Repo: repo, Authenticator: authenticator}, mwCfg)
}

func newHandler(logger *slog.Logger, cfg Config, mwCfg MiddlewareConfig) http.Handler {
	version, repo, authenticator := cfg.Version, cfg.Repo, cfg.Authenticator
	if cfg.Technology == nil {
		cfg.Technology = tech.NewService(repo, logger)
	}
	if cfg.Tasks == nil {
		cfg.Tasks = tasks.NewService(repo, logger, nil, "", 0)
	}
	h := &apiHandler{
		logger:    logger,
		version:   version,
		repo:      repo,
		auth:      authenticator,
		csvEngine: csvimport.NewEngine(),
		cache:     cache.NewFromEnv(os.Getenv("REDIS_URL")),
		metrics:   &metricsCollector{},
		jobs:      newAsyncJobRegistry(),
		tech:      cfg.Technology,
		tasks:     cfg.Tasks,
		surveys:   survey.NewService(repo, cfg.Tasks),
		roadmap:   roadmap.NewService(repo),
	}
	h.tasks.AddCheck(func(ctx context.Context, now time.Time) error { return h.surveys.Sync(ctx, now) })
	h.tech.OnChange(h.cache.InvalidateAll)

	mux := http.NewServeMux()

	// Public probes, Prometheus metrics & OpenAPI contract
	mux.HandleFunc("GET /api/v1/health", h.handleHealth)
	mux.HandleFunc("GET /ready", h.handleHealth)
	mux.HandleFunc("GET /metrics", handlePrometheusMetrics(h.metrics, h.cache))
	mux.HandleFunc("GET /api/v1/openapi.yaml", h.handleOpenAPI)

	// Public auth endpoints (protected by dedicated auth brute-force rate limiter)
	mux.Handle("POST /api/v1/auth/login", withAuthRateLimit(h.handleLogin))
	mux.Handle("POST /api/v1/auth/refresh", withAuthRateLimit(h.handleRefresh))

	// Authenticated routes
	protect := func(roles []domain.Role, fn http.HandlerFunc) http.Handler {
		var target http.Handler = fn
		if len(roles) > 0 {
			target = auth.RequireRole(roles, target)
		}
		return auth.RequireAuth(authenticator, target)
	}

	readRoles := []domain.Role{domain.RoleViewer, domain.RoleContributor, domain.RoleArchitect, domain.RoleAdmin}
	writeRoles := []domain.Role{domain.RoleContributor, domain.RoleArchitect, domain.RoleAdmin}
	archRoles := []domain.Role{domain.RoleArchitect, domain.RoleAdmin}
	adminRoles := []domain.Role{domain.RoleAdmin}

	route := func(mux *http.ServeMux, pattern string, minimum domain.Role, fn http.HandlerFunc) {
		roles := map[domain.Role][]domain.Role{
			domain.RoleViewer: readRoles, domain.RoleContributor: writeRoles,
			domain.RoleArchitect: archRoles, domain.RoleAdmin: adminRoles,
		}[minimum]
		mux.Handle(pattern, protect(roles, fn))
	}
	h.registerTechnology(mux, route)
	h.registerTasks(mux, route)
	h.registerRoadmap(mux, route)

	mux.Handle("GET /api/v1/auth/me", auth.RequireAuthAllowPending(authenticator, http.HandlerFunc(h.handleMe)))
	mux.Handle("PUT /api/v1/auth/password", withAuthRateLimit(
		auth.RequireAuthAllowPending(authenticator, h.localOnly(h.handleChangeOwnPassword)).ServeHTTP))
	mux.Handle("GET /api/v1/auth/tokens", protect(nil, h.handleListAPITokens))
	mux.Handle("POST /api/v1/auth/tokens", protect(nil, h.handleCreateAPIToken))
	mux.Handle("DELETE /api/v1/auth/tokens/{id}", protect(nil, h.handleRevokeAPIToken))
	mux.Handle("GET /api/v1/users", protect(readRoles, h.handleListUsers))

	// Local user management (SPEC-0023)
	mux.Handle("GET /api/v1/admin/users", protect(adminRoles, h.localOnly(h.handleListManagedUsers)))
	mux.Handle("POST /api/v1/admin/users", protect(adminRoles, h.localOnly(h.handleCreateUser)))
	mux.Handle("PATCH /api/v1/admin/users/{id}", protect(adminRoles, h.localOnly(h.handleUpdateUser)))
	mux.Handle("POST /api/v1/admin/users/{id}/reset-password", protect(adminRoles, h.localOnly(h.handleResetUserPassword)))
	mux.Handle("POST /api/v1/admin/users/{id}/deactivate", protect(adminRoles, h.localOnly(h.handleDeactivateUser)))
	mux.Handle("POST /api/v1/admin/users/{id}/reactivate", protect(adminRoles, h.localOnly(h.handleReactivateUser)))

	mux.Handle("GET /api/v1/metamodel", protect(readRoles, h.handleGetMetaModel))

	mux.Handle("GET /api/v1/subscriptions", protect(readRoles, h.handleListSubscriptions))
	mux.Handle("POST /api/v1/subscriptions", protect(writeRoles, h.handleCreateSubscription))
	mux.Handle("DELETE /api/v1/subscriptions/{id}", protect(writeRoles, h.handleDeleteSubscription))

	mux.Handle("GET /api/v1/components", protect(readRoles, h.handleListComponents))
	mux.Handle("POST /api/v1/components/query", protect(readRoles, h.handleQueryComponents))
	mux.Handle("POST /api/v1/components/tree", protect(readRoles, h.handleQueryComponentTree))
	mux.Handle("POST /api/v1/components/bulk", protect(writeRoles, h.handleBulkComponents))
	mux.Handle("POST /api/v1/components", protect(writeRoles, h.handleCreateComponent))

	mux.Handle("GET /api/v1/inventory/columns", protect(readRoles, h.handleGetUserInventoryColumns))
	mux.Handle("PUT /api/v1/inventory/columns", protect(readRoles, h.handleSaveUserInventoryColumns))
	mux.Handle("DELETE /api/v1/inventory/columns", protect(readRoles, h.handleResetUserInventoryColumns))
	mux.Handle("GET /api/v1/admin/inventory-columns", protect(readRoles, h.handleGetGlobalInventoryColumns))
	mux.Handle("PUT /api/v1/admin/inventory-columns", protect(adminRoles, h.handleSaveGlobalInventoryColumns))

	// Admin 4-Phase CSV Import Wizard (SPEC-0014)
	mux.Handle("POST /api/v1/admin/imports/csv/parse", protect(adminRoles, h.handleCSVParse))
	mux.Handle("POST /api/v1/admin/imports/csv/{sessionId}/distinct-values", protect(adminRoles, h.handleCSVDistinctValues))
	mux.Handle("POST /api/v1/admin/imports/csv/{sessionId}/validate", protect(adminRoles, h.handleCSVValidate))
	mux.Handle("POST /api/v1/admin/imports/csv/{sessionId}/execute", protect(adminRoles, h.handleCSVExecute))
	mux.Handle("GET /api/v1/admin/imports/templates", protect(adminRoles, h.handleListCSVTemplates))
	mux.Handle("POST /api/v1/admin/imports/templates", protect(adminRoles, h.handleSaveCSVTemplate))
	mux.Handle("DELETE /api/v1/admin/imports/templates/{id}", protect(adminRoles, h.handleDeleteCSVTemplate))

	mux.Handle("GET /api/v1/filters", protect(readRoles, h.handleListSavedFilters))
	mux.Handle("POST /api/v1/filters", protect(readRoles, h.handleSaveFilter))
	mux.Handle("DELETE /api/v1/filters/{id}", protect(readRoles, h.handleDeleteSavedFilter))
	mux.Handle("GET /api/v1/components/{id}", protect(readRoles, h.handleGetComponent))
	mux.Handle("PUT /api/v1/components/{id}", protect(writeRoles, h.handleUpdateComponent))
	mux.Handle("PATCH /api/v1/components/{id}", protect(writeRoles, h.handlePatchComponent))
	mux.Handle("DELETE /api/v1/components/{id}", protect(archRoles, h.handleDeleteComponent))
	mux.Handle("POST /api/v1/components/{id}/quality-seal/confirm", protect(writeRoles, h.handleConfirmQualitySeal))
	mux.Handle("GET /api/v1/admin/quality-seal/settings", protect(readRoles, h.handleGetQualitySealSettings))
	mux.Handle("PUT /api/v1/admin/quality-seal/settings", protect(adminRoles, h.handleUpdateQualitySealSettings))
	mux.Handle("GET /api/v1/admin/quality-seal/assets", protect(adminRoles, h.handleListQualitySealAssets))
	mux.Handle("PUT /api/v1/admin/quality-seal/assets/{id}", protect(adminRoles, h.handleSetQualitySealAssetInterval))

	mux.Handle("GET /api/v1/components/{id}/versions", protect(readRoles, h.handleListComponentVersions))
	mux.Handle("GET /api/v1/components/{id}/bom", protect(readRoles, h.handleListBOMEntries))
	mux.Handle("POST /api/v1/components/{id}/bom", protect(writeRoles, h.handleAddBOMEntry))
	mux.Handle("DELETE /api/v1/components/{id}/bom/{entryId}", protect(writeRoles, h.handleDeleteBOMEntry))
	mux.Handle("PUT /api/v1/components/{id}/bom/import", protect(writeRoles, h.handleImportBOM))

	mux.Handle("GET /api/v1/relations", protect(readRoles, h.handleListRelations))
	mux.Handle("POST /api/v1/relations", protect(writeRoles, h.handleCreateRelation))
	mux.Handle("DELETE /api/v1/relations/{id}", protect(archRoles, h.handleDeleteRelation))

	// Phase 3: Automatic ARM Diagrams, Pinned Layouts, Impact Analysis & Capability Map
	mux.Handle("GET /api/v1/arm/diagrams/generate", protect(readRoles, h.handleGenerateARMDiagram))
	mux.Handle("GET /api/v1/arm/diagrams", protect(readRoles, h.handleListDiagrams))
	mux.Handle("POST /api/v1/arm/diagrams", protect(writeRoles, h.handleSaveDiagram))
	mux.Handle("GET /api/v1/arm/diagrams/{id}", protect(readRoles, h.handleGetDiagram))
	mux.Handle("DELETE /api/v1/arm/diagrams/{id}", protect(archRoles, h.handleDeleteDiagram))
	mux.Handle("GET /api/v1/arm/impact/{id}", protect(readRoles, h.handleGetImpact))
	mux.Handle("GET /api/v1/capabilities/map", protect(readRoles, h.handleGetCapabilityMap))
	mux.Handle("GET /api/v1/capabilities/analytics", protect(readRoles, h.handleGetCapabilityAnalytics))
	mux.Handle("POST /api/v1/capabilities/analytics", protect(readRoles, h.handlePostCapabilityAnalytics))

	// Data-Driven EAM KPIs & Target Management (SPEC-0010)
	mux.Handle("GET /api/v1/kpis", protect(readRoles, h.handleListKPIs))
	mux.Handle("POST /api/v1/kpis", protect(archRoles, h.handleCreateKPI))
	mux.Handle("GET /api/v1/kpis/evaluate", protect(readRoles, h.handleEvaluateKPIs))
	mux.Handle("POST /api/v1/kpis/snapshots", protect(archRoles, h.handleRecordKPISnapshots))
	mux.Handle("GET /api/v1/kpis/{id}", protect(readRoles, h.handleGetKPI))
	mux.Handle("PUT /api/v1/kpis/{id}", protect(archRoles, h.handleUpdateKPI))
	mux.Handle("PATCH /api/v1/kpis/{id}", protect(archRoles, h.handlePatchKPI))
	mux.Handle("DELETE /api/v1/kpis/{id}", protect(adminRoles, h.handleDeleteKPI))
	mux.Handle("PUT /api/v1/kpis/{id}/targets", protect(archRoles, h.handleUpsertKPITarget))
	mux.Handle("DELETE /api/v1/kpis/{id}/targets/{targetId}", protect(archRoles, h.handleDeleteKPITarget))
	mux.Handle("GET /api/v1/kpis/{id}/snapshots", protect(readRoles, h.handleListKPISnapshots))
	mux.Handle("GET /api/v1/kpis/{id}/landscape", protect(readRoles, h.handleKPILandscape))

	// Architecture Decision Records & Configurable ADR Types (SPEC-0017)
	mux.Handle("GET /api/v1/admin/adr-types", protect(readRoles, h.handleListADRTypes))
	mux.Handle("POST /api/v1/admin/adr-types", protect(adminRoles, h.handleCreateADRType))
	mux.Handle("PUT /api/v1/admin/adr-types/{id}", protect(adminRoles, h.handleUpdateADRType))
	mux.Handle("DELETE /api/v1/admin/adr-types/{id}", protect(adminRoles, h.handleDeleteADRType))

	mux.Handle("GET /api/v1/adrs", protect(readRoles, h.handleListADRs))
	mux.Handle("POST /api/v1/adrs", protect(writeRoles, h.handleCreateADR))
	mux.Handle("GET /api/v1/adrs/{id}", protect(readRoles, h.handleGetADR))
	mux.Handle("PUT /api/v1/adrs/{id}", protect(writeRoles, h.handleUpdateADR))
	mux.Handle("PATCH /api/v1/adrs/{id}", protect(writeRoles, h.handlePatchADR))
	mux.Handle("DELETE /api/v1/adrs/{id}", protect(archRoles, h.handleDeleteADR))

	// Admin: Capability Levels & Custom Attributes
	mux.Handle("GET /api/v1/admin/capability-levels", protect(readRoles, h.handleListCapabilityLevels))
	mux.Handle("PUT /api/v1/admin/capability-levels/reorder", protect(adminRoles, h.handleReorderCapabilityLevels))
	mux.Handle("PUT /api/v1/admin/capability-levels/{level}", protect(adminRoles, h.handleUpsertCapabilityLevel))
	mux.Handle("DELETE /api/v1/admin/capability-levels/{level}", protect(adminRoles, h.handleDeleteCapabilityLevel))

	mux.Handle("GET /api/v1/admin/attributes", protect(readRoles, h.handleListAttributes))
	mux.Handle("POST /api/v1/admin/attributes", protect(adminRoles, h.handleCreateAttribute))
	mux.Handle("PUT /api/v1/admin/attributes/{id}", protect(adminRoles, h.handleUpdateAttribute))
	mux.Handle("DELETE /api/v1/admin/attributes/{id}", protect(adminRoles, h.handleDeleteAttribute))

	mux.Handle("GET /api/v1/admin/element-types", protect(readRoles, h.handleListElementTypes))
	mux.Handle("POST /api/v1/admin/element-types", protect(adminRoles, h.handleCreateElementType))
	mux.Handle("PUT /api/v1/admin/element-types/{id}", protect(adminRoles, h.handleUpdateElementType))
	mux.Handle("DELETE /api/v1/admin/element-types/{id}", protect(adminRoles, h.handleDeleteElementType))

	mux.Handle("GET /api/v1/admin/attribute-sets", protect(readRoles, h.handleListAttributeSets))
	mux.Handle("POST /api/v1/admin/attribute-sets", protect(adminRoles, h.handleCreateAttributeSet))
	mux.Handle("PUT /api/v1/admin/attribute-sets/{id}", protect(adminRoles, h.handleUpdateAttributeSet))
	mux.Handle("DELETE /api/v1/admin/attribute-sets/{id}", protect(adminRoles, h.handleDeleteAttributeSet))

	// Phase 4: Native MCP Server (Streamable HTTP JSON-RPC 2.0)
	mcpSrv := mcp.NewServer(logger, version, repo, h.tech)
	mux.Handle("GET /mcp", protect(readRoles, mcpSrv.ServeHTTP))
	mux.Handle("POST /mcp", protect(readRoles, mcpSrv.ServeHTTP))

	// Teams, employees and organization chart (SPEC-0024)
	mux.Handle("GET /api/v1/employees", protect(readRoles, h.handleListEmployees))
	mux.Handle("POST /api/v1/employees", protect(writeRoles, h.handleCreateEmployee))
	mux.Handle("GET /api/v1/employees/{id}", protect(readRoles, h.handleGetEmployee))
	mux.Handle("PATCH /api/v1/employees/{id}", protect(writeRoles, h.handleUpdateEmployee))
	mux.Handle("DELETE /api/v1/employees/{id}", protect(archRoles, h.deleteEntry(org.DeleteEmployee)))
	mux.Handle("POST /api/v1/employees/bulk", protect(writeRoles, h.handleBulkEmployees))
	mux.Handle("POST /api/v1/employees/import/csv", protect(writeRoles, h.handleImportEmployees))
	mux.Handle("GET /api/v1/teams/{id}/members", protect(readRoles, h.handleGetTeamMembers))
	mux.Handle("PUT /api/v1/teams/{id}/members", protect(writeRoles, h.handleSetTeamMembers))
	mux.Handle("GET /api/v1/organization/teams", protect(readRoles, h.handleListOrgTeams))
	mux.Handle("GET /api/v1/organization/chart", protect(readRoles, h.handleOrgChart))
	mux.Handle("GET /api/v1/organization/tags", protect(readRoles, h.handleListEmployeeTags))
	mux.Handle("GET /api/v1/organization/locations", protect(readRoles, h.handleListLocations))
	mux.Handle("GET /api/v1/organization/roles", protect(readRoles, h.handleListOrgRoles))
	mux.Handle("POST /api/v1/admin/organization/tags", protect(adminRoles, saveListEntry(h, org.SaveTag, tagAccess)))
	mux.Handle("PATCH /api/v1/admin/organization/tags/{id}", protect(adminRoles, saveListEntry(h, org.SaveTag, tagAccess)))
	mux.Handle("DELETE /api/v1/admin/organization/tags/{id}", protect(adminRoles, h.deleteEntry(org.DeleteTag)))
	mux.Handle("POST /api/v1/admin/organization/locations", protect(adminRoles, saveListEntry(h, org.SaveLocation, locationAccess)))
	mux.Handle("PATCH /api/v1/admin/organization/locations/{id}", protect(adminRoles, saveListEntry(h, org.SaveLocation, locationAccess)))
	mux.Handle("DELETE /api/v1/admin/organization/locations/{id}", protect(adminRoles, h.deleteEntry(org.DeleteLocation)))
	mux.Handle("POST /api/v1/admin/organization/roles", protect(adminRoles, saveListEntry(h, org.SaveRole, roleAccess)))
	mux.Handle("PATCH /api/v1/admin/organization/roles/{id}", protect(adminRoles, saveListEntry(h, org.SaveRole, roleAccess)))
	mux.Handle("DELETE /api/v1/admin/organization/roles/{id}", protect(adminRoles, h.deleteEntry(org.DeleteRole)))

	// Asynchronous Background Jobs (SPEC-0013)
	mux.Handle("POST /api/v1/jobs/export", protect(readRoles, h.handleStartExportJob))
	mux.Handle("GET /api/v1/jobs/{id}", protect(readRoles, h.handleGetJob))

	var handler http.Handler = mux
	handler = withCacheInvalidation(h.cache, handler)
	handler = withTechnologyUpdate(h.tech, handler)
	handler = withTaskUpdate(logger, repo, h.tasks, h.surveys, handler)
	handler = withMaxBodyBytes(defaultJSONMaxBodyBytes, handler)
	handler = withIdempotency(handler)
	handler = withRateLimit(mwCfg.RateLimitRPS, mwCfg.RateLimitBurst, handler)
	handler = withCORS(mwCfg.CORSAllowedOrigins, handler)
	handler = withGzip(handler)
	handler = withSecurityHeaders(handler)
	handler = withMetrics(h.metrics, handler)
	handler = withRequestID(handler)
	return handler
}

// New constructs an HTTP server with explicit timeouts.
func New(logger *slog.Logger, cfg Config) *http.Server {
	addr := cfg.Addr
	if addr == "" {
		addr = ":8080"
	}

	return &http.Server{
		Addr:              addr,
		Handler:           newHandler(logger, cfg, middlewareConfigFromEnv()),
		ReadHeaderTimeout: defaultReadHeaderTimeout,
		ReadTimeout:       defaultReadTimeout,
		WriteTimeout:      defaultWriteTimeout,
		IdleTimeout:       defaultIdleTimeout,
	}
}

func (h *apiHandler) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(r.Context(), h.logger, w, http.StatusOK, HealthResponse{
		Status:  "ok",
		Service: "panopticore-api",
		Version: h.version,
	})
}

func (h *apiHandler) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(api.OpenAPIV1YAML); err != nil {
		h.logger.ErrorContext(r.Context(), "writing openapi specification", slog.String("error", err.Error()))
	}
}

func (h *apiHandler) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	pair, err := h.auth.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(r.Context(), h.logger, w, http.StatusOK, pair)
}

func (h *apiHandler) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	pair, err := h.auth.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(r.Context(), h.logger, w, http.StatusOK, pair)
}

func (h *apiHandler) handleMe(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		writeError(r.Context(), h.logger, w, http.StatusUnauthorized, "unauthorized")
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, map[string]any{
		"provider":  h.auth.ProviderName(),
		"principal": principal,
	})
}

func (h *apiHandler) handleGetMetaModel(w http.ResponseWriter, r *http.Request) {
	if cached, ok := h.cache.Get("metamodel"); ok {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("X-Cache", "HIT")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(cached)
		return
	}
	mm, err := h.repo.GetMetaModel(r.Context())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	if raw, mErr := json.Marshal(mm); mErr == nil {
		h.cache.Set("metamodel", raw, 5*time.Minute)
	}
	w.Header().Set("X-Cache", "MISS")
	writeJSON(r.Context(), h.logger, w, http.StatusOK, mm)
}

func (h *apiHandler) handleListComponents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, offset := parsePagination(r)

	page, err := h.repo.ListComponents(r.Context(), domain.ComponentFilter{
		Query:          q.Get("q"),
		Type:           q.Get("type"),
		LifecyclePhase: q.Get("lifecycle_phase"),
		Tag:            q.Get("tag"),
		SortBy:         q.Get("sort_by"),
		SortDir:        q.Get("sort_dir"),
		Cursor:         q.Get("cursor"),
		Limit:          limit,
		Offset:         offset,
	})
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	if sortParam := strings.TrimSpace(q.Get("sort")); sortParam != "" {
		sortComponents(page.Items, sortParam)
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, page)
}

func sortComponents(items []domain.Component, sortParam string) {
	field, dir, _ := strings.Cut(sortParam, ":")
	desc := strings.EqualFold(dir, "desc")
	slices.SortStableFunc(items, func(a, b domain.Component) int {
		var cmp int
		switch field {
		case "name":
			cmp = strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		case "type":
			cmp = strings.Compare(a.Type, b.Type)
		case "lifecycle_phase":
			cmp = strings.Compare(string(a.LifecyclePhase), string(b.LifecyclePhase))
		case "created_at":
			cmp = a.CreatedAt.Compare(b.CreatedAt)
		case "updated_at":
			cmp = a.UpdatedAt.Compare(b.UpdatedAt)
		default:
			return 0
		}
		if desc {
			return -cmp
		}
		return cmp
	})
}

func (h *apiHandler) handleCreateComponent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Type           string                `json:"type"`
		ElementTypeID  *string               `json:"element_type_id"`
		ParentID       *domain.ComponentID   `json:"parent_id"`
		Name           string                `json:"name"`
		Description    string                `json:"description"`
		LifecyclePhase domain.LifecyclePhase `json:"lifecycle_phase"`
		LifecycleDates map[string]string     `json:"lifecycle_dates"`
		OwnerTeamID    *domain.ComponentID   `json:"owner_team_id"`
		OwnerUserID    *domain.UserID        `json:"owner_user_id"`
		Tags           []string              `json:"tags"`
		Attributes     map[string]any        `json:"attributes"`
		ChangeReason   string                `json:"change_reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}

	principal, _ := auth.PrincipalFromContext(r.Context())
	created, err := h.repo.CreateComponent(r.Context(), domain.Component{
		Type:           req.Type,
		ElementTypeID:  req.ElementTypeID,
		ParentID:       req.ParentID,
		Name:           req.Name,
		Description:    req.Description,
		LifecyclePhase: req.LifecyclePhase,
		LifecycleDates: req.LifecycleDates,
		OwnerTeamID:    req.OwnerTeamID,
		OwnerUserID:    req.OwnerUserID,
		Tags:           req.Tags,
		Attributes:     req.Attributes,
	}, principal.Email, req.ChangeReason)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(created.Version, 10))
	writeJSON(r.Context(), h.logger, w, http.StatusCreated, created)
}

func (h *apiHandler) handleGetComponent(w http.ResponseWriter, r *http.Request) {
	id := domain.ComponentID(r.PathValue("id"))
	comp, err := h.repo.GetComponent(r.Context(), id)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}

	w.Header().Set("ETag", strconv.FormatInt(comp.Version, 10))
	if !hasIncludeParam(r.URL.Query().Get("include"), "relations") {
		writeJSON(r.Context(), h.logger, w, http.StatusOK, comp)
		return
	}

	rels, err := h.repo.ListRelations(r.Context(), id)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}

	type enrichedRelation struct {
		domain.Relation
		SourceName string `json:"source_name"`
		SourceType string `json:"source_type"`
		TargetName string `json:"target_name"`
		TargetType string `json:"target_type"`
	}

	nameCache := map[domain.ComponentID]domain.Component{comp.ID: comp}
	lookup := func(cid domain.ComponentID) (string, string) {
		if c, ok := nameCache[cid]; ok {
			return c.Name, c.Type
		}
		if c, err := h.repo.GetComponent(r.Context(), cid); err == nil {
			nameCache[cid] = c
			return c.Name, c.Type
		}
		return string(cid), ""
	}

	enriched := make([]enrichedRelation, len(rels))
	for i, rel := range rels {
		srcName, srcType := lookup(rel.SourceID)
		tgtName, tgtType := lookup(rel.TargetID)
		enriched[i] = enrichedRelation{
			Relation:   rel,
			SourceName: srcName,
			SourceType: srcType,
			TargetName: tgtName,
			TargetType: tgtType,
		}
	}

	writeJSON(r.Context(), h.logger, w, http.StatusOK, struct {
		domain.Component
		Relations []enrichedRelation `json:"relations"`
	}{
		Component: comp,
		Relations: enriched,
	})
}

func hasIncludeParam(raw, target string) bool {
	for _, part := range strings.Split(raw, ",") {
		if strings.EqualFold(strings.TrimSpace(part), target) {
			return true
		}
	}
	return false
}

func (h *apiHandler) handleUpdateComponent(w http.ResponseWriter, r *http.Request) {
	id := domain.ComponentID(r.PathValue("id"))
	var req struct {
		Type           string                `json:"type"`
		ElementTypeID  *string               `json:"element_type_id"`
		ParentID       *domain.ComponentID   `json:"parent_id"`
		Name           string                `json:"name"`
		Description    string                `json:"description"`
		LifecyclePhase domain.LifecyclePhase `json:"lifecycle_phase"`
		LifecycleDates map[string]string     `json:"lifecycle_dates"`
		OwnerTeamID    *domain.ComponentID   `json:"owner_team_id"`
		OwnerUserID    *domain.UserID        `json:"owner_user_id"`
		Tags           []string              `json:"tags"`
		Attributes     map[string]any        `json:"attributes"`
		Version        int64                 `json:"version"`
		ChangeReason   string                `json:"change_reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}

	expectedVersion := parseExpectedVersion(r.Header.Get("If-Match"), req.Version)
	principal, _ := auth.PrincipalFromContext(r.Context())

	updated, err := h.repo.UpdateComponent(r.Context(), domain.Component{
		ID:             id,
		Type:           req.Type,
		ElementTypeID:  req.ElementTypeID,
		ParentID:       req.ParentID,
		Name:           req.Name,
		Description:    req.Description,
		LifecyclePhase: req.LifecyclePhase,
		LifecycleDates: req.LifecycleDates,
		OwnerTeamID:    req.OwnerTeamID,
		OwnerUserID:    req.OwnerUserID,
		Tags:           req.Tags,
		Attributes:     req.Attributes,
	}, expectedVersion, principal.Email, req.ChangeReason)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(updated.Version, 10))
	writeJSON(r.Context(), h.logger, w, http.StatusOK, updated)
}

func (h *apiHandler) handleDeleteComponent(w http.ResponseWriter, r *http.Request) {
	id := domain.ComponentID(r.PathValue("id"))
	expectedVersion := parseExpectedVersion(r.Header.Get("If-Match"), 0)
	principal, _ := auth.PrincipalFromContext(r.Context())

	if err := h.repo.DeleteComponent(r.Context(), id, expectedVersion, principal.Email, r.URL.Query().Get("reason")); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandler) handleListComponentVersions(w http.ResponseWriter, r *http.Request) {
	id := domain.ComponentID(r.PathValue("id"))
	versions, err := h.repo.ListComponentVersions(r.Context(), id)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, map[string]any{"items": versions})
}

func (h *apiHandler) handleListRelations(w http.ResponseWriter, r *http.Request) {
	componentID := domain.ComponentID(r.URL.Query().Get("component_id"))
	rels, err := h.repo.ListRelations(r.Context(), componentID)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	limit, offset := parsePagination(r)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, paginateSlice(rels, limit, offset))
}

func (h *apiHandler) handleCreateRelation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SourceID     domain.ComponentID `json:"source_id"`
		TargetID     domain.ComponentID `json:"target_id"`
		RelationType string             `json:"relation_type"`
		Attributes   map[string]any     `json:"attributes"`
		ValidFrom    *time.Time         `json:"valid_from"`
		ValidTo      *time.Time         `json:"valid_to"`
		ChangeReason string             `json:"change_reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}

	principal, _ := auth.PrincipalFromContext(r.Context())
	created, err := h.repo.CreateRelation(r.Context(), domain.Relation{
		SourceID:     req.SourceID,
		TargetID:     req.TargetID,
		RelationType: req.RelationType,
		Attributes:   req.Attributes,
		ValidFrom:    req.ValidFrom,
		ValidTo:      req.ValidTo,
	}, principal.Email, req.ChangeReason)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusCreated, created)
}

func (h *apiHandler) handleDeleteRelation(w http.ResponseWriter, r *http.Request) {
	id := domain.RelationID(r.PathValue("id"))
	principal, _ := auth.PrincipalFromContext(r.Context())
	if err := h.repo.DeleteRelation(r.Context(), id, principal.Email, r.URL.Query().Get("reason")); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandler) handleGenerateARMDiagram(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	scope := domain.DiagramScope(q.Get("scope"))
	rootID := domain.ComponentID(q.Get("root_id"))
	if rootID == "" {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "root_id is required")
		return
	}
	depth, _ := strconv.Atoi(q.Get("depth"))
	parseBoolDefault := func(key string, def bool) bool {
		raw := q.Get(key)
		if raw == "" {
			return def
		}
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return def
		}
		return b
	}

	repo, ok := h.landscape(w, r)
	if !ok {
		return
	}
	diag, err := arm.GenerateDiagram(r.Context(), repo, arm.GenerateOptions{
		Scope:            scope,
		RootID:           rootID,
		Depth:            depth,
		ShowData:         parseBoolDefault("show_data", true),
		ShowCapabilities: parseBoolDefault("show_capabilities", true),
		ShowPlatforms:    parseBoolDefault("show_platforms", true),
		GroupBy:          q.Get("group_by"),
	})
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, diag)
}

func (h *apiHandler) handleListDiagrams(w http.ResponseWriter, r *http.Request) {
	items, err := h.repo.ListDiagrams(r.Context())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	limit, offset := parsePagination(r)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, paginateSlice(items, limit, offset))
}

func (h *apiHandler) handleGetDiagram(w http.ResponseWriter, r *http.Request) {
	diag, err := h.repo.GetDiagram(r.Context(), r.PathValue("id"))
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, diag)
}

func (h *apiHandler) handleSaveDiagram(w http.ResponseWriter, r *http.Request) {
	var req domain.PinnedDiagram
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	if strings.TrimSpace(req.Name) == "" || req.RootID == "" {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "name and root_id are required")
		return
	}
	principal, _ := auth.PrincipalFromContext(r.Context())
	req.CreatedBy = principal.Email
	saved, err := h.repo.SaveDiagram(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, saved)
}

func (h *apiHandler) handleDeleteDiagram(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.DeleteDiagram(r.Context(), r.PathValue("id")); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandler) handleGetImpact(w http.ResponseWriter, r *http.Request) {
	id := domain.ComponentID(r.PathValue("id"))
	depth, _ := strconv.Atoi(r.URL.Query().Get("depth"))
	repo, ok := h.landscape(w, r)
	if !ok {
		return
	}
	impact, err := arm.GetImpactAnalysis(r.Context(), repo, id, depth)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, impact)
}

func (h *apiHandler) handleGetCapabilityMap(w http.ResponseWriter, r *http.Request) {
	repo, ok := h.landscape(w, r)
	if !ok {
		return
	}
	capMap, err := arm.GetCapabilityMap(r.Context(), repo)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, map[string]any{"items": capMap})
}

func (h *apiHandler) handleGetCapabilityAnalytics(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rootID := domain.ComponentID(q.Get("root_id"))
	maxDepth, _ := strconv.Atoi(q.Get("max_depth"))
	metric := q.Get("metric")
	ownerUserID := domain.UserID(q.Get("owner_user_id"))
	if q.Get("mine") == "true" {
		if principal, ok := auth.PrincipalFromContext(r.Context()); ok {
			ownerUserID = principal.UserID
		}
	}

	repo, ok := h.landscape(w, r)
	if !ok {
		return
	}
	analytics, err := arm.GetCapabilityAnalytics(r.Context(), repo, rootID, maxDepth, metric, ownerUserID, nil)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, analytics)
}

func (h *apiHandler) handlePostCapabilityAnalytics(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RootID   domain.ComponentID    `json:"root_id"`
		MaxDepth int                   `json:"max_depth"`
		Metric   string                `json:"metric"`
		Mine     bool                  `json:"mine"`
		Filter   domain.AdvancedFilter `json:"filter"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	var ownerUserID domain.UserID
	if req.Mine {
		if principal, ok := auth.PrincipalFromContext(r.Context()); ok {
			ownerUserID = principal.UserID
		}
	}
	repo, ok := h.landscape(w, r)
	if !ok {
		return
	}
	analytics, err := arm.GetCapabilityAnalytics(r.Context(), repo, req.RootID, req.MaxDepth, req.Metric, ownerUserID, &req.Filter)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, analytics)
}

func (h *apiHandler) handleQueryComponents(w http.ResponseWriter, r *http.Request) {
	var req domain.ComponentQueryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	page, err := h.repo.QueryComponents(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, page)
}

func (h *apiHandler) handleQueryComponentTree(w http.ResponseWriter, r *http.Request) {
	var req domain.ComponentTreeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	page, err := h.repo.QueryComponentTree(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, page)
}

func (h *apiHandler) handleGetUserInventoryColumns(w http.ResponseWriter, r *http.Request) {
	principal, _ := auth.PrincipalFromContext(r.Context())
	cfg, err := h.repo.GetInventoryColumns(r.Context(), principal.UserID)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, cfg)
}

func (h *apiHandler) handleSaveUserInventoryColumns(w http.ResponseWriter, r *http.Request) {
	var req domain.InventoryColumnConfig
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	principal, _ := auth.PrincipalFromContext(r.Context())
	saved, err := h.repo.SaveInventoryColumns(r.Context(), principal.UserID, req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, saved)
}

func (h *apiHandler) handleResetUserInventoryColumns(w http.ResponseWriter, r *http.Request) {
	principal, _ := auth.PrincipalFromContext(r.Context())
	if err := h.repo.DeleteUserInventoryColumns(r.Context(), principal.UserID); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	cfg, err := h.repo.GetInventoryColumns(r.Context(), "")
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, cfg)
}

func (h *apiHandler) handleGetGlobalInventoryColumns(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.repo.GetInventoryColumns(r.Context(), "")
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, cfg)
}

func (h *apiHandler) handleSaveGlobalInventoryColumns(w http.ResponseWriter, r *http.Request) {
	var req domain.InventoryColumnConfig
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	saved, err := h.repo.SaveInventoryColumns(r.Context(), "", req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, saved)
}

func (h *apiHandler) handleListBOMEntries(w http.ResponseWriter, r *http.Request) {
	id := domain.ComponentID(r.PathValue("id"))
	includeChildren := r.URL.Query().Get("include_children") == "true"
	items, err := h.repo.ListBOMEntries(r.Context(), id, includeChildren)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, map[string]any{"items": items})
}

func (h *apiHandler) handleAddBOMEntry(w http.ResponseWriter, r *http.Request) {
	id := domain.ComponentID(r.PathValue("id"))
	var req domain.BOMEntry
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	req.ComponentID = id
	created, err := h.repo.AddBOMEntry(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusCreated, created)
}

func (h *apiHandler) handleDeleteBOMEntry(w http.ResponseWriter, r *http.Request) {
	id := domain.ComponentID(r.PathValue("id"))
	entryID := r.PathValue("entryId")
	if err := h.repo.DeleteBOMEntry(r.Context(), id, entryID); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandler) handleImportBOM(w http.ResponseWriter, r *http.Request) {
	id := domain.ComponentID(r.PathValue("id"))
	mode := r.URL.Query().Get("mode")
	if mode == "" {
		mode = "replace"
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 10<<20)) // 10 MB cap
	if err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "failed reading SBOM body")
		return
	}
	format, parsed, err := store.ParseSBOMImport(raw)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	saved, err := h.repo.ImportBOMEntries(r.Context(), id, parsed, mode)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, domain.BOMImportResult{
		Format:   format,
		Mode:     mode,
		Imported: len(parsed),
		Items:    saved,
	})
}

func (h *apiHandler) handleCSVParse(w http.ResponseWriter, r *http.Request) {
	filename := r.URL.Query().Get("filename")
	raw, err := io.ReadAll(io.LimitReader(r.Body, 20<<20)) // 20 MB cap
	if err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "failed reading CSV payload")
		return
	}
	res, err := h.csvEngine.ParseCSV(filename, raw)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, res)
}

func (h *apiHandler) handleCSVDistinctValues(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ColumnMapping map[string]string `json:"column_mapping"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	res, err := h.csvEngine.DistinctValues(r.PathValue("sessionId"), req.ColumnMapping)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, res)
}

func (h *apiHandler) handleCSVValidate(w http.ResponseWriter, r *http.Request) {
	var cfg domain.CSVMappingConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid mapping config")
		return
	}
	principal, _ := auth.PrincipalFromContext(r.Context())
	report, err := h.csvEngine.Run(r.Context(), h.repo, r.PathValue("sessionId"), cfg, principal.Email, true)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, report)
}

func (h *apiHandler) handleCSVExecute(w http.ResponseWriter, r *http.Request) {
	var cfg domain.CSVMappingConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid mapping config")
		return
	}
	principal, _ := auth.PrincipalFromContext(r.Context())
	report, err := h.csvEngine.Run(r.Context(), h.repo, r.PathValue("sessionId"), cfg, principal.Email, false)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, report)
}

func (h *apiHandler) handleListCSVTemplates(w http.ResponseWriter, r *http.Request) {
	items, err := h.repo.ListCSVTemplates(r.Context())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, map[string]any{"items": items})
}

func (h *apiHandler) handleSaveCSVTemplate(w http.ResponseWriter, r *http.Request) {
	var tpl domain.CSVImportTemplate
	if err := json.NewDecoder(r.Body).Decode(&tpl); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid template payload")
		return
	}
	principal, _ := auth.PrincipalFromContext(r.Context())
	tpl.CreatedBy = principal.Email
	saved, err := h.repo.SaveCSVTemplate(r.Context(), tpl)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, saved)
}

func (h *apiHandler) handleDeleteCSVTemplate(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.DeleteCSVTemplate(r.Context(), r.PathValue("id")); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandler) handleStartExportJob(w http.ResponseWriter, r *http.Request) {
	var req domain.ComponentQueryRequest
	_ = json.NewDecoder(r.Body).Decode(&req)
	principal, _ := auth.PrincipalFromContext(r.Context())

	job := h.jobs.create("export_csv", principal.Email)
	go func(j domain.AsyncJob, queryReq domain.ComponentQueryRequest) {
		j.Status = "running"
		h.jobs.update(j)

		queryReq.Limit = 200
		page, err := h.repo.QueryComponents(context.Background(), queryReq)
		if err != nil {
			j.Status = "failed"
			j.ErrorMessage = err.Error()
			h.jobs.update(j)
			return
		}
		j.TotalItems = page.Total
		j.ProcessedItems = len(page.Items)
		j.ProgressPct = 100
		j.Status = "completed"
		j.Result = map[string]any{
			"exported_count": len(page.Items),
			"total_matched":  page.Total,
		}
		h.jobs.update(j)
	}(job, req)

	writeJSON(r.Context(), h.logger, w, http.StatusAccepted, job)
}

func (h *apiHandler) handleGetJob(w http.ResponseWriter, r *http.Request) {
	job, ok := h.jobs.get(r.PathValue("id"))
	if !ok {
		writeError(r.Context(), h.logger, w, http.StatusNotFound, "job not found")
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, job)
}

func (h *apiHandler) handleListSavedFilters(w http.ResponseWriter, r *http.Request) {
	principal, _ := auth.PrincipalFromContext(r.Context())
	items, err := h.repo.ListSavedFilters(r.Context(), r.URL.Query().Get("scope"), principal.UserID)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	limit, offset := parsePagination(r)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, paginateSlice(items, limit, offset))
}

func (h *apiHandler) handleSaveFilter(w http.ResponseWriter, r *http.Request) {
	var req domain.SavedFilter
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	principal, _ := auth.PrincipalFromContext(r.Context())
	req.OwnerUserID = principal.UserID
	saved, err := h.repo.SaveFilter(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, saved)
}

func (h *apiHandler) handleDeleteSavedFilter(w http.ResponseWriter, r *http.Request) {
	principal, _ := auth.PrincipalFromContext(r.Context())
	if err := h.repo.DeleteSavedFilter(r.Context(), r.PathValue("id"), principal.UserID, principal.HasAnyRole(domain.RoleAdmin)); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandler) handleListUsers(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
	q := r.URL.Query().Get("q")
	users, total, err := h.repo.SearchUsers(r.Context(), q, limit, offset)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	items := make([]map[string]any, len(users))
	for i, u := range users {
		items[i] = map[string]any{
			"id":               u.ID,
			"email":            u.Email,
			"display_name":     u.DisplayName,
			"can_confirm_seal": u.Role().Rank() >= domain.RoleContributor.Rank(),
		}
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, map[string]any{
		"items":  items,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

func (h *apiHandler) handleListSubscriptions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lvl, _ := strconv.Atoi(q.Get("capability_level_number"))
	filter := domain.SubscriptionFilter{
		ComponentID:           domain.ComponentID(q.Get("component_id")),
		UserID:                domain.UserID(q.Get("user_id")),
		CapabilityLevelNumber: lvl,
	}
	if q.Get("mine") == "true" {
		if principal, ok := auth.PrincipalFromContext(r.Context()); ok {
			filter.UserID = principal.UserID
		}
	}
	subs, err := h.repo.ListSubscriptions(r.Context(), filter)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	limit, offset := parsePagination(r)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, paginateSlice(subs, limit, offset))
}

func (h *apiHandler) handleCreateSubscription(w http.ResponseWriter, r *http.Request) {
	var req domain.Subscription
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	created, err := h.repo.CreateSubscription(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusCreated, created)
}

func (h *apiHandler) handleDeleteSubscription(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.DeleteSubscription(r.Context(), r.PathValue("id")); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandler) handleListCapabilityLevels(w http.ResponseWriter, r *http.Request) {
	levels, err := h.repo.ListCapabilityLevels(r.Context())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	limit, offset := parsePagination(r)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, paginateSlice(levels, limit, offset))
}

func (h *apiHandler) handleUpsertCapabilityLevel(w http.ResponseWriter, r *http.Request) {
	lvlNum, err := strconv.Atoi(r.PathValue("level"))
	if err != nil || lvlNum < 1 {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid level number")
		return
	}
	var req domain.CapabilityLevel
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	req.LevelNumber = lvlNum
	saved, err := h.repo.UpsertCapabilityLevel(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, saved)
}

func (h *apiHandler) handleDeleteCapabilityLevel(w http.ResponseWriter, r *http.Request) {
	lvlNum, err := strconv.Atoi(r.PathValue("level"))
	if err != nil || lvlNum < 1 {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid level number")
		return
	}
	if err := h.repo.DeleteCapabilityLevel(r.Context(), lvlNum); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandler) handleReorderCapabilityLevels(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Order []int `json:"order"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	updated, err := h.repo.ReorderCapabilityLevels(r.Context(), req.Order)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, map[string]any{"items": updated})
}

func (h *apiHandler) handleListAttributes(w http.ResponseWriter, r *http.Request) {
	defs, err := h.repo.ListAttributes(r.Context())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	limit, offset := parsePagination(r)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, paginateSlice(defs, limit, offset))
}

func (h *apiHandler) handleCreateAttribute(w http.ResponseWriter, r *http.Request) {
	var req domain.AttributeDefinition
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	created, err := h.repo.CreateAttribute(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusCreated, created)
}

func (h *apiHandler) handleUpdateAttribute(w http.ResponseWriter, r *http.Request) {
	var req domain.AttributeDefinition
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	req.ID = r.PathValue("id")
	updated, err := h.repo.UpdateAttribute(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, updated)
}

func (h *apiHandler) handleDeleteAttribute(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.DeleteAttribute(r.Context(), r.PathValue("id")); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandler) handleListElementTypes(w http.ResponseWriter, r *http.Request) {
	items, err := h.repo.ListElementTypes(r.Context())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	limit, offset := parsePagination(r)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, paginateSlice(items, limit, offset))
}

func (h *apiHandler) handleCreateElementType(w http.ResponseWriter, r *http.Request) {
	var req domain.ElementType
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	created, err := h.repo.CreateElementType(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusCreated, created)
}

func (h *apiHandler) handleUpdateElementType(w http.ResponseWriter, r *http.Request) {
	var req domain.ElementType
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	req.ID = r.PathValue("id")
	updated, err := h.repo.UpdateElementType(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, updated)
}

func (h *apiHandler) handleDeleteElementType(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.DeleteElementType(r.Context(), r.PathValue("id")); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandler) handleListAttributeSets(w http.ResponseWriter, r *http.Request) {
	items, err := h.repo.ListAttributeSets(r.Context())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	limit, offset := parsePagination(r)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, paginateSlice(items, limit, offset))
}

func (h *apiHandler) handleCreateAttributeSet(w http.ResponseWriter, r *http.Request) {
	var req domain.AttributeSet
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	created, err := h.repo.CreateAttributeSet(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusCreated, created)
}

func (h *apiHandler) handleUpdateAttributeSet(w http.ResponseWriter, r *http.Request) {
	var req domain.AttributeSet
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	req.ID = r.PathValue("id")
	updated, err := h.repo.UpdateAttributeSet(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, updated)
}

func (h *apiHandler) handleDeleteAttributeSet(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.DeleteAttributeSet(r.Context(), r.PathValue("id")); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandler) handleDomainError(ctx context.Context, w http.ResponseWriter, err error) {
	var problem *domain.Problem
	if errors.As(err, &problem) {
		status := http.StatusBadGateway
		switch {
		case errors.Is(problem.Kind, domain.ErrValidation):
			status = http.StatusBadRequest
		case errors.Is(problem.Kind, domain.ErrVersionConflict):
			status = http.StatusConflict
		case errors.Is(problem.Kind, domain.ErrNotFound):
			status = http.StatusNotFound
		case errors.Is(problem.Kind, domain.ErrForbidden):
			status = http.StatusForbidden
		}
		writeProblem(ctx, h.logger, w, status, problem.Code, http.StatusText(status), problem.Message)
		return
	}
	switch {
	case errors.Is(err, domain.ErrValidation):
		writeProblem(ctx, h.logger, w, http.StatusBadRequest, "VALIDATION_ERROR", "Validation Failed", err.Error())
	case errors.Is(err, domain.ErrUnauthorized):
		writeProblem(ctx, h.logger, w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized", err.Error())
	case errors.Is(err, domain.ErrForbidden):
		writeProblem(ctx, h.logger, w, http.StatusForbidden, "FORBIDDEN", "Forbidden", err.Error())
	case errors.Is(err, domain.ErrNotFound):
		writeProblem(ctx, h.logger, w, http.StatusNotFound, "NOT_FOUND", "Not Found", err.Error())
	case errors.Is(err, domain.ErrEmailTaken):
		writeProblem(ctx, h.logger, w, http.StatusConflict, "EMAIL_TAKEN", "Conflict", err.Error())
	case errors.Is(err, domain.ErrNameTaken):
		writeProblem(ctx, h.logger, w, http.StatusConflict, "NAME_TAKEN", "Conflict", err.Error())
	case errors.Is(err, domain.ErrInUse):
		writeProblem(ctx, h.logger, w, http.StatusConflict, "IN_USE", "Conflict", err.Error())
	case errors.Is(err, domain.ErrReportingCycle):
		writeProblem(ctx, h.logger, w, http.StatusConflict, "REPORTING_CYCLE", "Conflict", err.Error())
	case errors.Is(err, domain.ErrLastAdmin):
		writeProblem(ctx, h.logger, w, http.StatusConflict, "LAST_ADMIN", "Conflict", err.Error())
	case errors.Is(err, domain.ErrSelfChange):
		writeProblem(ctx, h.logger, w, http.StatusConflict, "SELF_CHANGE_FORBIDDEN", "Conflict", err.Error())
	case errors.Is(err, domain.ErrVersionConflict):
		writeProblem(ctx, h.logger, w, http.StatusConflict, "VERSION_CONFLICT", "Conflict", err.Error())
	default:
		h.logger.ErrorContext(ctx, "unhandled server error", slog.String("error", err.Error()))
		writeProblem(ctx, h.logger, w, http.StatusInternalServerError, "INTERNAL_ERROR", "Internal Server Error", "internal server error")
	}
}

func parseExpectedVersion(ifMatch string, bodyVersion int64) int64 {
	if cleaned := strings.Trim(strings.TrimSpace(ifMatch), `"`); cleaned != "" {
		if v, err := strconv.ParseInt(cleaned, 10, 64); err == nil && v > 0 {
			return v
		}
	}
	return bodyVersion
}

func writeJSON(ctx context.Context, logger *slog.Logger, w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		logger.ErrorContext(ctx, "encoding json response", slog.String("error", err.Error()))
	}
}
