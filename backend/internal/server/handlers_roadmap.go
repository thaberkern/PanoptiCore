package server

import (
	"net/http"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/roadmap"
	"github.com/panopticore/panopticore/backend/internal/store"
)

func (h *apiHandler) registerRoadmap(mux *http.ServeMux, route routeFunc) {
	route(mux, "GET /api/v1/roadmap", domain.RoleViewer, h.handleRoadmap)
	route(mux, "GET /api/v1/roadmap/summary", domain.RoleViewer, h.handleRoadmapSummary)
	route(mux, "GET /api/v1/components/{id}/roadmap", domain.RoleViewer, h.handleComponentRoadmap)
	route(mux, "GET /api/v1/landscape/changes", domain.RoleViewer, h.handleLandscapeChanges)

	route(mux, "GET /api/v1/initiatives/{id}/changes", domain.RoleViewer, h.handleInitiativeChanges)
	route(mux, "POST /api/v1/initiatives/{id}/changes", domain.RoleContributor, h.handleCreateInitiativeChange)
	route(mux, "PATCH /api/v1/planned-changes/{id}", domain.RoleContributor, h.handleUpdatePlannedChange)
	route(mux, "DELETE /api/v1/planned-changes/{id}", domain.RoleContributor, h.handleDeletePlannedChange)
	route(mux, "POST /api/v1/planned-changes/{id}/complete", domain.RoleContributor, h.handleCompletePlannedChange)

	route(mux, "GET /api/v1/scenarios", domain.RoleViewer, h.handleListScenarios)
	route(mux, "GET /api/v1/scenarios/compare", domain.RoleViewer, h.handleCompareScenarios)
	route(mux, "POST /api/v1/scenarios", domain.RoleContributor, h.handleCreateScenario)
	route(mux, "GET /api/v1/scenarios/{id}", domain.RoleViewer, h.handleGetScenario)
	route(mux, "PATCH /api/v1/scenarios/{id}", domain.RoleContributor, h.handleUpdateScenario)
	route(mux, "DELETE /api/v1/scenarios/{id}", domain.RoleContributor, h.handleDeleteScenario)
	route(mux, "POST /api/v1/scenarios/{id}/changes", domain.RoleContributor, h.handleCreateScenarioChange)
	route(mux, "POST /api/v1/scenarios/{id}/approve", domain.RoleArchitect, h.handleApproveScenario)
}

func selectionOf(r *http.Request) roadmap.Selection {
	q := r.URL.Query()
	return roadmap.Selection{At: q.Get("at"), ScenarioID: q.Get("scenario")}
}

// landscape returns the landscape a request asks for with "at" and "scenario".
func (h *apiHandler) landscape(w http.ResponseWriter, r *http.Request) (store.Repository, bool) {
	repo, err := h.roadmap.Landscape(r.Context(), actorOf(r.Context()), selectionOf(r))
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return nil, false
	}
	return repo, true
}

func (h *apiHandler) handleRoadmap(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := h.roadmap.Roadmap(r.Context(), roadmap.Filter{
		From: q.Get("from"), To: q.Get("to"), Type: q.Get("type"), Query: q.Get("q"), Only: q.Get("only"),
		Domain: domain.ComponentID(q.Get("domain")), Capability: domain.ComponentID(q.Get("capability")), Initiative: domain.ComponentID(q.Get("initiative")),
	})
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *apiHandler) handleRoadmapSummary(w http.ResponseWriter, r *http.Request) {
	out, err := h.roadmap.Summary(r.Context())
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *apiHandler) handleComponentRoadmap(w http.ResponseWriter, r *http.Request) {
	out, err := h.roadmap.Asset(r.Context(), domain.ComponentID(r.PathValue("id")))
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *apiHandler) handleLandscapeChanges(w http.ResponseWriter, r *http.Request) {
	out, err := h.roadmap.Differences(r.Context(), actorOf(r.Context()), selectionOf(r))
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *apiHandler) handleInitiativeChanges(w http.ResponseWriter, r *http.Request) {
	items, err := h.roadmap.InitiativeChanges(r.Context(), domain.ComponentID(r.PathValue("id")))
	h.respond(w, r, http.StatusOK, map[string]any{"items": items, "total": len(items)}, err)
}

func (h *apiHandler) handleCreateInitiativeChange(w http.ResponseWriter, r *http.Request) {
	var in roadmap.ChangeInput
	if !h.decodeBody(w, r, &in) {
		return
	}
	out, err := h.roadmap.AddToInitiative(r.Context(), domain.ComponentID(r.PathValue("id")), in)
	h.respond(w, r, http.StatusCreated, out, err)
}

func (h *apiHandler) handleCreateScenarioChange(w http.ResponseWriter, r *http.Request) {
	var in roadmap.ChangeInput
	if !h.decodeBody(w, r, &in) {
		return
	}
	out, err := h.roadmap.AddToScenario(r.Context(), actorOf(r.Context()), r.PathValue("id"), in)
	h.respond(w, r, http.StatusCreated, out, err)
}

func (h *apiHandler) handleUpdatePlannedChange(w http.ResponseWriter, r *http.Request) {
	var in roadmap.ChangeInput
	if !h.decodeBody(w, r, &in) {
		return
	}
	in.Version = parseExpectedVersion(r.Header.Get("If-Match"), in.Version)
	out, err := h.roadmap.UpdateChange(r.Context(), actorOf(r.Context()), r.PathValue("id"), in)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *apiHandler) handleDeletePlannedChange(w http.ResponseWriter, r *http.Request) {
	version := parseExpectedVersion(r.Header.Get("If-Match"), 0)
	h.respond(w, r, http.StatusNoContent, nil, h.roadmap.DeleteChange(r.Context(), actorOf(r.Context()), r.PathValue("id"), version))
}

func (h *apiHandler) handleCompletePlannedChange(w http.ResponseWriter, r *http.Request) {
	var in roadmap.Completion
	if r.ContentLength != 0 && !h.decodeBody(w, r, &in) {
		return
	}
	in.Version = parseExpectedVersion(r.Header.Get("If-Match"), in.Version)
	out, err := h.roadmap.Complete(r.Context(), actorOf(r.Context()), r.PathValue("id"), in)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *apiHandler) handleListScenarios(w http.ResponseWriter, r *http.Request) {
	items, err := h.roadmap.Scenarios(r.Context(), actorOf(r.Context()))
	respondPage(h, w, r, items, err)
}

func (h *apiHandler) handleCompareScenarios(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := h.roadmap.Compare(r.Context(), actorOf(r.Context()), strings.Split(q.Get("ids"), ","), q.Get("date"))
	h.respond(w, r, http.StatusOK, map[string]any{"columns": out}, err)
}

func (h *apiHandler) handleCreateScenario(w http.ResponseWriter, r *http.Request) {
	var in roadmap.ScenarioInput
	if !h.decodeBody(w, r, &in) {
		return
	}
	out, err := h.roadmap.CreateScenario(r.Context(), actorOf(r.Context()), in)
	h.respond(w, r, http.StatusCreated, out, err)
}

func (h *apiHandler) handleGetScenario(w http.ResponseWriter, r *http.Request) {
	out, err := h.roadmap.Scenario(r.Context(), actorOf(r.Context()), r.PathValue("id"))
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *apiHandler) handleUpdateScenario(w http.ResponseWriter, r *http.Request) {
	var in roadmap.ScenarioInput
	if !h.decodeBody(w, r, &in) {
		return
	}
	in.Version = parseExpectedVersion(r.Header.Get("If-Match"), in.Version)
	out, err := h.roadmap.UpdateScenario(r.Context(), actorOf(r.Context()), r.PathValue("id"), in)
	h.respond(w, r, http.StatusOK, out, err)
}

func (h *apiHandler) handleDeleteScenario(w http.ResponseWriter, r *http.Request) {
	h.respond(w, r, http.StatusNoContent, nil, h.roadmap.DeleteScenario(r.Context(), actorOf(r.Context()), r.PathValue("id")))
}

func (h *apiHandler) handleApproveScenario(w http.ResponseWriter, r *http.Request) {
	version := parseExpectedVersion(r.Header.Get("If-Match"), 0)
	out, err := h.roadmap.Approve(r.Context(), actorOf(r.Context()), r.PathValue("id"), version)
	h.respond(w, r, http.StatusOK, out, err)
}
