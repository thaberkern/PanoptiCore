package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/kpi"
	"github.com/panopticore/panopticore/backend/internal/landscape"
)

func (h *apiHandler) handleListKPIs(w http.ResponseWriter, r *http.Request) {
	includeTargets := hasIncludeParam(r.URL.Query().Get("include"), "targets")
	items, err := h.repo.ListKPIs(r.Context(), includeTargets)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	limit, offset := parsePagination(r)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, paginateSlice(items, limit, offset))
}

func (h *apiHandler) handleGetKPI(w http.ResponseWriter, r *http.Request) {
	includeTargets := hasIncludeParam(r.URL.Query().Get("include"), "targets")
	def, err := h.repo.GetKPI(r.Context(), r.PathValue("id"), includeTargets)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(def.Version, 10))
	writeJSON(r.Context(), h.logger, w, http.StatusOK, def)
}

func (h *apiHandler) handleCreateKPI(w http.ResponseWriter, r *http.Request) {
	var req domain.KPIDefinition
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	created, err := h.repo.CreateKPI(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(created.Version, 10))
	writeJSON(r.Context(), h.logger, w, http.StatusCreated, created)
}

func (h *apiHandler) handleUpdateKPI(w http.ResponseWriter, r *http.Request) {
	var req domain.KPIDefinition
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	req.ID = r.PathValue("id")
	expectedVersion := parseExpectedVersion(r.Header.Get("If-Match"), req.Version)
	updated, err := h.repo.UpdateKPI(r.Context(), req, expectedVersion)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(updated.Version, 10))
	writeJSON(r.Context(), h.logger, w, http.StatusOK, updated)
}

func (h *apiHandler) handlePatchKPI(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := h.repo.GetKPI(r.Context(), id, false)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}

	var patch map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}

	var bodyVersion int64
	if raw, ok := patch["version"]; ok {
		_ = json.Unmarshal(raw, &bodyVersion)
	}
	expectedVersion := parseExpectedVersion(r.Header.Get("If-Match"), bodyVersion)

	if raw, ok := patch["key"]; ok {
		_ = json.Unmarshal(raw, &existing.Key)
	}
	if raw, ok := patch["name"]; ok {
		_ = json.Unmarshal(raw, &existing.Name)
	}
	if raw, ok := patch["description"]; ok {
		_ = json.Unmarshal(raw, &existing.Description)
	}
	if raw, ok := patch["category"]; ok {
		_ = json.Unmarshal(raw, &existing.Category)
	}
	if raw, ok := patch["calculation_type"]; ok {
		_ = json.Unmarshal(raw, &existing.CalculationType)
	}
	if raw, ok := patch["agg_operator"]; ok {
		_ = json.Unmarshal(raw, &existing.AggOperator)
	}
	if raw, ok := patch["agg_field"]; ok {
		_ = json.Unmarshal(raw, &existing.AggField)
	}
	if raw, ok := patch["unit"]; ok {
		_ = json.Unmarshal(raw, &existing.Unit)
	}
	if raw, ok := patch["direction"]; ok {
		_ = json.Unmarshal(raw, &existing.Direction)
	}
	if raw, ok := patch["base_filter"]; ok {
		_ = json.Unmarshal(raw, &existing.BaseFilter)
	}
	if raw, ok := patch["matching_filter"]; ok {
		if string(raw) == "null" {
			existing.MatchingFilter = nil
		} else {
			var mf domain.AdvancedFilter
			if err := json.Unmarshal(raw, &mf); err == nil {
				existing.MatchingFilter = &mf
			}
		}
	}

	updated, err := h.repo.UpdateKPI(r.Context(), existing, expectedVersion)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(updated.Version, 10))
	writeJSON(r.Context(), h.logger, w, http.StatusOK, updated)
}

func (h *apiHandler) handleDeleteKPI(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.DeleteKPI(r.Context(), r.PathValue("id")); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandler) handleUpsertKPITarget(w http.ResponseWriter, r *http.Request) {
	var req domain.KPITarget
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	req.KPIID = r.PathValue("id")
	if req.ScopeType == "" {
		req.ScopeType = domain.KPIScopeGlobal
	}
	saved, err := h.repo.UpsertKPITarget(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, saved)
}

func (h *apiHandler) handleDeleteKPITarget(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.DeleteKPITarget(r.Context(), r.PathValue("id"), r.PathValue("targetId")); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandler) handleEvaluateKPIs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	scopeType := domain.KPIScopeType(strings.TrimSpace(q.Get("scope_type")))
	if scopeType == "" {
		scopeType = domain.KPIScopeGlobal
	}
	var scopeID *domain.ComponentID
	if rawID := strings.TrimSpace(q.Get("scope_id")); rawID != "" {
		cid := domain.ComponentID(rawID)
		scopeID = &cid
	}

	evals, err := kpi.EvaluateAll(r.Context(), landscape.Today(h.repo), kpi.EvaluateOptions{
		ScopeType:         scopeType,
		ScopeID:           scopeID,
		Category:          strings.TrimSpace(q.Get("category")),
		IncludeViolations: hasIncludeParam(q.Get("include"), "violating_components"),
	})
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	limit, offset := parsePagination(r)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, paginateSlice(evals, limit, offset))
}

func (h *apiHandler) handleRecordKPISnapshots(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ScopeType domain.KPIScopeType `json:"scope_type"`
		ScopeID   *domain.ComponentID `json:"scope_id"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.ScopeType == "" {
		req.ScopeType = domain.KPIScopeGlobal
	}
	snaps, err := kpi.RecordSnapshots(r.Context(), landscape.Today(h.repo), req.ScopeType, req.ScopeID)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusCreated, map[string]any{
		"items": snaps,
		"total": len(snaps),
	})
}

func (h *apiHandler) handleListKPISnapshots(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	scopeType := domain.KPIScopeType(strings.TrimSpace(q.Get("scope_type")))
	if scopeType == "" {
		scopeType = domain.KPIScopeGlobal
	}
	var scopeID *domain.ComponentID
	if rawID := strings.TrimSpace(q.Get("scope_id")); rawID != "" {
		cid := domain.ComponentID(rawID)
		scopeID = &cid
	}
	snaps, err := h.repo.ListKPISnapshots(r.Context(), r.PathValue("id"), scopeType, scopeID)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	limit, offset := parsePagination(r)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, paginateSlice(snaps, limit, offset))
}

func (h *apiHandler) handleKPILandscape(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	entryType := strings.TrimSpace(q.Get("entry_type"))
	var parentID *domain.ComponentID
	if raw := strings.TrimSpace(q.Get("parent_id")); raw != "" {
		cid := domain.ComponentID(raw)
		parentID = &cid
	}
	res, err := kpi.EvaluateLandscape(r.Context(), landscape.Today(h.repo), r.PathValue("id"), entryType, parentID)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, res)
}
