package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/domain"
)

func (h *apiHandler) handleListADRTypes(w http.ResponseWriter, r *http.Request) {
	items, err := h.repo.ListADRTypes(r.Context())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	limit, offset := parsePagination(r)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, paginateSlice(items, limit, offset))
}

func (h *apiHandler) handleCreateADRType(w http.ResponseWriter, r *http.Request) {
	var req domain.ADRType
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	created, err := h.repo.CreateADRType(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusCreated, created)
}

func (h *apiHandler) handleUpdateADRType(w http.ResponseWriter, r *http.Request) {
	var req domain.ADRType
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	req.ID = r.PathValue("id")
	updated, err := h.repo.UpdateADRType(r.Context(), req)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, updated)
}

func (h *apiHandler) handleDeleteADRType(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.DeleteADRType(r.Context(), r.PathValue("id")); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandler) handleListADRs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, offset := parsePagination(r)
	items, err := h.repo.ListADRs(r.Context(), domain.ADRFilter{
		Query:              strings.TrimSpace(q.Get("q")),
		ComponentID:        domain.ComponentID(strings.TrimSpace(q.Get("component_id"))),
		IncludeDescendants: strings.EqualFold(q.Get("include_descendants"), "true"),
		ADRTypeID:          strings.TrimSpace(q.Get("adr_type_id")),
		ADRTypeKey:         strings.TrimSpace(q.Get("adr_type_key")),
		Status:             domain.ADRStatus(strings.TrimSpace(q.Get("status"))),
		Limit:              limit,
		Offset:             offset,
	})
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, paginateSlice(items, limit, offset))
}

func (h *apiHandler) handleGetADR(w http.ResponseWriter, r *http.Request) {
	adr, err := h.repo.GetADR(r.Context(), r.PathValue("id"))
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(adr.Version, 10))
	writeJSON(r.Context(), h.logger, w, http.StatusOK, adr)
}

func (h *apiHandler) handleCreateADR(w http.ResponseWriter, r *http.Request) {
	var req domain.ArchitectureDecision
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	principal, _ := auth.PrincipalFromContext(r.Context())
	if strings.TrimSpace(req.Deciders) == "" {
		req.Deciders = principal.DisplayName
	}
	created, err := h.repo.CreateADR(r.Context(), req, principal.Email)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(created.Version, 10))
	writeJSON(r.Context(), h.logger, w, http.StatusCreated, created)
}

func (h *apiHandler) handleUpdateADR(w http.ResponseWriter, r *http.Request) {
	var req domain.ArchitectureDecision
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	req.ID = r.PathValue("id")
	expectedVersion := parseExpectedVersion(r.Header.Get("If-Match"), req.Version)
	principal, _ := auth.PrincipalFromContext(r.Context())
	updated, err := h.repo.UpdateADR(r.Context(), req, expectedVersion, principal.Email)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(updated.Version, 10))
	writeJSON(r.Context(), h.logger, w, http.StatusOK, updated)
}

func (h *apiHandler) handlePatchADR(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	existing, err := h.repo.GetADR(r.Context(), id)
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

	if raw, ok := patch["title"]; ok {
		_ = json.Unmarshal(raw, &existing.Title)
	}
	if raw, ok := patch["status"]; ok {
		_ = json.Unmarshal(raw, &existing.Status)
	}
	if raw, ok := patch["adr_type_id"]; ok {
		_ = json.Unmarshal(raw, &existing.ADRTypeID)
	}
	if raw, ok := patch["component_id"]; ok {
		_ = json.Unmarshal(raw, &existing.ComponentID)
	}
	if raw, ok := patch["related_component_ids"]; ok {
		_ = json.Unmarshal(raw, &existing.RelatedComponentIDs)
	}
	if raw, ok := patch["decision_date"]; ok {
		if string(raw) == "null" {
			existing.DecisionDate = nil
		} else {
			var d string
			if err := json.Unmarshal(raw, &d); err == nil {
				existing.DecisionDate = &d
			}
		}
	}
	if raw, ok := patch["deciders"]; ok {
		_ = json.Unmarshal(raw, &existing.Deciders)
	}
	if raw, ok := patch["context"]; ok {
		_ = json.Unmarshal(raw, &existing.Context)
	}
	if raw, ok := patch["decision"]; ok {
		_ = json.Unmarshal(raw, &existing.Decision)
	}
	if raw, ok := patch["tags"]; ok {
		_ = json.Unmarshal(raw, &existing.Tags)
	}
	if raw, ok := patch["extra_sections_data"]; ok {
		var m map[string]string
		if err := json.Unmarshal(raw, &m); err == nil {
			if existing.ExtraSectionsData == nil {
				existing.ExtraSectionsData = map[string]string{}
			}
			for k, v := range m {
				existing.ExtraSectionsData[k] = v
			}
		}
	}
	if raw, ok := patch["custom_fields_data"]; ok {
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err == nil {
			if existing.CustomFieldsData == nil {
				existing.CustomFieldsData = map[string]any{}
			}
			for k, v := range m {
				if v == nil {
					delete(existing.CustomFieldsData, k)
				} else {
					existing.CustomFieldsData[k] = v
				}
			}
		}
	}

	principal, _ := auth.PrincipalFromContext(r.Context())
	updated, err := h.repo.UpdateADR(r.Context(), existing, expectedVersion, principal.Email)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(updated.Version, 10))
	writeJSON(r.Context(), h.logger, w, http.StatusOK, updated)
}

func (h *apiHandler) handleDeleteADR(w http.ResponseWriter, r *http.Request) {
	if err := h.repo.DeleteADR(r.Context(), r.PathValue("id")); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
