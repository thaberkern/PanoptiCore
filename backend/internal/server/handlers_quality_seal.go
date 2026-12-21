package server

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/domain"
)

func (h *apiHandler) handleConfirmQualitySeal(w http.ResponseWriter, r *http.Request) {
	id := domain.ComponentID(r.PathValue("id"))
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		writeError(r.Context(), h.logger, w, http.StatusUnauthorized, "unauthorized")
		return
	}
	isAdmin := principal.HasAnyRole(domain.RoleAdmin)
	updated, err := h.repo.ConfirmQualitySeal(r.Context(), id, principal.UserID, isAdmin, principal.Email)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("ETag", fmt.Sprintf(`W/"v%d"`, updated.Version))
	writeJSON(r.Context(), h.logger, w, http.StatusOK, updated)
}

func (h *apiHandler) handleGetQualitySealSettings(w http.ResponseWriter, r *http.Request) {
	cfg, err := h.repo.GetQualitySealSettings(r.Context())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, cfg)
}

func (h *apiHandler) handleUpdateQualitySealSettings(w http.ResponseWriter, r *http.Request) {
	var req domain.QualitySealSettings
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	if principal, ok := auth.PrincipalFromContext(r.Context()); ok {
		req.UpdatedBy = principal.Email
	}
	updated, err := h.repo.UpdateQualitySealSettings(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, updated)
}

func (h *apiHandler) handleListQualitySealAssets(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, offset := parsePagination(r)
	page, err := h.repo.ListQualitySealAssets(r.Context(), domain.QualitySealAssetFilter{
		Query:  q.Get("q"),
		Type:   q.Get("type"),
		Status: q.Get("status"),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, page)
}

func (h *apiHandler) handleSetQualitySealAssetInterval(w http.ResponseWriter, r *http.Request) {
	id := domain.ComponentID(r.PathValue("id"))
	var req struct {
		IntervalDays *int `json:"interval_days"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	actor := ""
	if principal, ok := auth.PrincipalFromContext(r.Context()); ok {
		actor = principal.Email
	}
	updated, err := h.repo.SetQualitySealInterval(r.Context(), id, req.IntervalDays, actor)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("ETag", fmt.Sprintf(`W/"v%d"`, updated.Version))
	writeJSON(r.Context(), h.logger, w, http.StatusOK, updated)
}
