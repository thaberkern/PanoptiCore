package server

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/tech"
)

const maxCatalogUploadBytes = 32 << 20

// changesTechnology reports whether a request can change technology risks.
func changesTechnology(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return false
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/")
	return strings.HasPrefix(path, "components") || strings.HasPrefix(path, "relations") ||
		strings.HasPrefix(path, "planned-changes") || strings.HasPrefix(path, "scenarios") ||
		strings.HasPrefix(path, "admin/imports/") || path == "mcp" || r.URL.Path == "/mcp"
}

// withTechnologyUpdate asks for a recalculation after changes of Fact Sheets, relations and BOMs.
func withTechnologyUpdate(svc *tech.Service, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		if changesTechnology(r) {
			svc.Trigger()
		}
	})
}

func (h *apiHandler) registerTechnology(mux *http.ServeMux, route routeFunc) {
	route(mux, "GET /api/v1/technologies", domain.RoleViewer, h.handleListTechnologies)
	route(mux, "GET /api/v1/technologies/overview", domain.RoleViewer, h.handleTechnologyOverview)
	route(mux, "GET /api/v1/technologies/catalog", domain.RoleViewer, h.handleSearchTechnologyCatalog)
	route(mux, "GET /api/v1/technologies/unassigned", domain.RoleViewer, h.handleListUnassigned)
	route(mux, "PUT /api/v1/technologies/assignments", domain.RoleContributor, h.handleAssignTechnologies)
	route(mux, "GET /api/v1/technologies/{id}/usage", domain.RoleViewer, h.handleTechnologyUsage)
	route(mux, "POST /api/v1/technologies/custom", domain.RoleArchitect, h.handleSaveCustomTechnology)
	route(mux, "PATCH /api/v1/technologies/custom/{id}", domain.RoleArchitect, h.handleSaveCustomTechnology)
	route(mux, "DELETE /api/v1/technologies/custom/{id}", domain.RoleArchitect, h.handleDeleteCustomTechnology)
	route(mux, "GET /api/v1/technology-risks", domain.RoleViewer, h.handleListTechnologyRisks)
	route(mux, "GET /api/v1/components/{id}/technology", domain.RoleViewer, h.handleComponentTechnology)
	route(mux, "POST /api/v1/components/{id}/risk-acceptances", domain.RoleArchitect, h.handleAcceptRisk)
	route(mux, "DELETE /api/v1/components/{id}/risk-acceptances/{acceptanceId}", domain.RoleArchitect, h.handleWithdrawRisk)
	route(mux, "GET /api/v1/admin/technology-sources", domain.RoleAdmin, h.handleGetTechnologySources)
	route(mux, "PUT /api/v1/admin/technology-sources", domain.RoleAdmin, h.handleSaveTechnologySources)
	route(mux, "POST /api/v1/admin/technology-sources/refresh", domain.RoleAdmin, h.handleRefreshTechnologySource)
	route(mux, "POST /api/v1/admin/technology-sources/upload", domain.RoleAdmin, h.handleUploadTechnologyCatalog)
}

// respond writes the result of a use case or its error.
func (h *apiHandler) respond(w http.ResponseWriter, r *http.Request, status int, payload any, err error) {
	switch {
	case err != nil:
		h.handleDomainError(r.Context(), w, err)
	case status == http.StatusNoContent:
		w.WriteHeader(status)
	default:
		writeJSON(r.Context(), h.logger, w, status, payload)
	}
}

func respondPage[T any](h *apiHandler, w http.ResponseWriter, r *http.Request, items []T, err error) {
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	limit, offset := parsePagination(r)
	page := paginateSlice(items, limit, offset)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, map[string]any{
		"items": page.Items, "total": page.Total, "limit": page.Limit, "offset": page.Offset,
	})
}

func (h *apiHandler) handleListTechnologies(w http.ResponseWriter, r *http.Request) {
	engine, err := h.tech.Current(r.Context())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	q := r.URL.Query()
	levels, category, want := queryList(q, "level"), q.Get("category"), strings.ToLower(strings.TrimSpace(q.Get("q")))
	items := slices.DeleteFunc(engine.Products(), func(p tech.ProductUse) bool {
		return (len(levels) > 0 && !slices.Contains(levels, string(p.Level))) ||
			(category != "" && p.Product.Category != category) ||
			(want != "" && !strings.Contains(strings.ToLower(p.Product.Name+" "+p.Product.Vendor), want))
	})
	for i := range items {
		for j := range items[i].Cycles {
			items[i].Cycles[j].Assets = nil
		}
	}
	respondPage(h, w, r, items, nil)
}

func (h *apiHandler) handleTechnologyUsage(w http.ResponseWriter, r *http.Request) {
	engine, err := h.tech.Current(r.Context())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	for _, p := range engine.Products() {
		if p.Product.ID == r.PathValue("id") {
			writeJSON(r.Context(), h.logger, w, http.StatusOK, p)
			return
		}
	}
	h.handleDomainError(r.Context(), w, domain.ErrNotFound)
}

func (h *apiHandler) handleTechnologyOverview(w http.ResponseWriter, r *http.Request) {
	overview, err := h.tech.Overview(r.Context())
	h.respond(w, r, http.StatusOK, overview, err)
}

func (h *apiHandler) handleSearchTechnologyCatalog(w http.ResponseWriter, r *http.Request) {
	items, err := h.tech.SearchCatalog(r.Context(), r.URL.Query().Get("q"), r.URL.Query().Get("source"))
	respondPage(h, w, r, items, err)
}

func (h *apiHandler) handleListUnassigned(w http.ResponseWriter, r *http.Request) {
	engine, err := h.tech.Current(r.Context())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	respondPage(h, w, r, engine.Unassigned(), nil)
}

func (h *apiHandler) handleAssignTechnologies(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Items []tech.AssignmentInput `json:"items"`
	}
	if !h.decodeBody(w, r, &req) {
		return
	}
	principal, _ := auth.PrincipalFromContext(r.Context())
	h.respond(w, r, http.StatusNoContent, nil, h.tech.Assign(r.Context(), req.Items, principal.Email))
}

func (h *apiHandler) handleSaveCustomTechnology(w http.ResponseWriter, r *http.Request) {
	var req tech.CustomInput
	if !h.decodeBody(w, r, &req) {
		return
	}
	id, status := r.PathValue("id"), http.StatusOK
	if id == "" {
		status = http.StatusCreated
	}
	product, err := h.tech.SaveCustom(r.Context(), id, req)
	h.respond(w, r, status, product, err)
}

func (h *apiHandler) handleDeleteCustomTechnology(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r, http.StatusNoContent, nil, h.tech.DeleteCustom(r.Context(), r.PathValue("id")))
}

func (h *apiHandler) handleListTechnologyRisks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := tech.RiskFilter{Levels: queryList(q, "level"), Until: q.Get("until"), Type: q.Get("type")}
	for _, key := range []string{"domain", "capability", "team", "product"} {
		if id := q.Get(key); id != "" {
			filter.Within = append(filter.Within, domain.ComponentID(id))
		}
	}
	items, err := h.tech.Risks(r.Context(), filter)
	respondPage(h, w, r, items, err)
}

func (h *apiHandler) handleComponentTechnology(w http.ResponseWriter, r *http.Request) {
	view, err := h.tech.Component(r.Context(), domain.ComponentID(r.PathValue("id")))
	h.respond(w, r, http.StatusOK, view, err)
}

func (h *apiHandler) handleAcceptRisk(w http.ResponseWriter, r *http.Request) {
	var req domain.TechAcceptance
	if !h.decodeBody(w, r, &req) {
		return
	}
	principal, _ := auth.PrincipalFromContext(r.Context())
	saved, err := h.tech.Accept(r.Context(), domain.ComponentID(r.PathValue("id")), req, principal.Email)
	h.respond(w, r, http.StatusCreated, saved, err)
}

func (h *apiHandler) handleWithdrawRisk(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r, http.StatusNoContent, nil,
		h.tech.Withdraw(r.Context(), domain.ComponentID(r.PathValue("id")), r.PathValue("acceptanceId")))
}

func (h *apiHandler) handleGetTechnologySources(w http.ResponseWriter, r *http.Request) {
	h.writeTechnologySources(w, r)
}

func (h *apiHandler) writeTechnologySources(w http.ResponseWriter, r *http.Request) {
	sources, err := h.tech.Sources(r.Context())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	settings, err := tech.LoadSettings(r.Context(), h.repo)
	h.respond(w, r, http.StatusOK, map[string]any{"sources": sources, "medium_months": settings.MediumMonths}, err)
}

func (h *apiHandler) handleSaveTechnologySources(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled      map[string]bool `json:"enabled"`
		MediumMonths *int            `json:"medium_months"`
	}
	if !h.decodeBody(w, r, &req) {
		return
	}
	for key, enabled := range req.Enabled {
		if err := h.tech.SetEnabled(r.Context(), key, enabled); err != nil {
			h.handleDomainError(r.Context(), w, err)
			return
		}
		principal, _ := auth.PrincipalFromContext(r.Context())
		h.logger.InfoContext(r.Context(), "technology source switched", slog.String("actor_id", string(principal.UserID)),
			slog.String("source", key), slog.Bool("enabled", enabled))
	}
	if req.MediumMonths != nil {
		if err := h.tech.SetMediumMonths(r.Context(), *req.MediumMonths); err != nil {
			h.handleDomainError(r.Context(), w, err)
			return
		}
	} else {
		h.tech.Trigger()
	}
	h.writeTechnologySources(w, r)
}

func (h *apiHandler) handleRefreshTechnologySource(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key       string `json:"key"`
		Confirmed bool   `json:"confirmed"`
	}
	if !h.decodeBody(w, r, &req) {
		return
	}
	var err error
	switch req.Key {
	case domain.TechSourceEndOfLife:
		err = h.tech.RefreshCatalog(r.Context(), req.Confirmed)
	case domain.TechSourceOSV:
		// Many packages take longer than a request may last.
		err = h.tech.RequestVulnerabilities(r.Context())
	default:
		err = &domain.Problem{Kind: domain.ErrValidation, Code: "VALIDATION_ERROR", Message: "unknown source"}
	}
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	h.writeTechnologySources(w, r)
}

func (h *apiHandler) handleUploadTechnologyCatalog(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxCatalogUploadBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeProblem(r.Context(), h.logger, w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Payload Too Large", "the catalog is too large")
			return
		}
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "failed reading the catalog")
		return
	}
	if err := h.tech.ImportCatalog(r.Context(), raw, r.URL.Query().Get("confirmed") == "true"); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	h.writeTechnologySources(w, r)
}
