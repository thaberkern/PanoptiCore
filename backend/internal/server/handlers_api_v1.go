package server

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/domain"
)

func (h *apiHandler) handleListAPITokens(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		writeError(r.Context(), h.logger, w, http.StatusUnauthorized, "unauthorized")
		return
	}
	isAdmin := principal.HasAnyRole(domain.RoleAdmin)
	includeAll := isAdmin && r.URL.Query().Get("all") == "true"

	tokens, err := h.repo.ListAPITokens(r.Context(), principal.UserID, includeAll)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	limit, offset := parsePagination(r)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, paginateSlice(tokens, limit, offset))
}

func (h *apiHandler) handleCreateAPIToken(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		writeError(r.Context(), h.logger, w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req struct {
		Name          string        `json:"name"`
		Roles         []domain.Role `json:"roles"`
		ExpiresInDays *int          `json:"expires_in_days"`
		ExpiresAt     *time.Time    `json:"expires_at"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeProblem(r.Context(), h.logger, w, http.StatusBadRequest, "VALIDATION_ERROR", "Validation Failed", "token name is required", FieldError{
			Field:   "name",
			Message: "must not be empty",
		})
		return
	}

	roles := req.Roles
	if len(roles) == 0 {
		roles = slices.Clone(principal.Roles)
	} else {
		own := domain.HighestRole(principal.Roles).Rank()
		for _, requested := range roles {
			if requested.Rank() == 0 {
				writeError(r.Context(), h.logger, w, http.StatusBadRequest, "unknown role")
				return
			}
			if requested.Rank() > own {
				writeError(r.Context(), h.logger, w, http.StatusForbidden, "cannot grant roles exceeding your own permissions")
				return
			}
		}
	}

	var expiresAt *time.Time
	if req.ExpiresAt != nil {
		t := req.ExpiresAt.UTC()
		expiresAt = &t
	} else if req.ExpiresInDays != nil && *req.ExpiresInDays > 0 {
		t := time.Now().UTC().Add(time.Duration(*req.ExpiresInDays) * 24 * time.Hour)
		expiresAt = &t
	}

	plaintext, prefix, hash, err := auth.GeneratePAT()
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}

	created, err := h.repo.CreateAPIToken(r.Context(), domain.APIToken{
		Name:        strings.TrimSpace(req.Name),
		Prefix:      prefix,
		TokenHash:   hash,
		OwnerUserID: principal.UserID,
		Roles:       roles,
		ExpiresAt:   expiresAt,
	})
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}

	writeJSON(r.Context(), h.logger, w, http.StatusCreated, domain.APITokenCreated{
		APIToken: created,
		Token:    plaintext,
	})
}

func (h *apiHandler) handleRevokeAPIToken(w http.ResponseWriter, r *http.Request) {
	principal, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		writeError(r.Context(), h.logger, w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err := h.repo.RevokeAPIToken(r.Context(), r.PathValue("id"), principal.UserID, principal.HasAnyRole(domain.RoleAdmin)); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *apiHandler) handlePatchComponent(w http.ResponseWriter, r *http.Request) {
	id := domain.ComponentID(r.PathValue("id"))
	existing, err := h.repo.GetComponent(r.Context(), id)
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

	if raw, ok := patch["type"]; ok {
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid type field")
			return
		}
		existing.Type = v
	}
	if raw, ok := patch["element_type_id"]; ok {
		if string(raw) == "null" {
			existing.ElementTypeID = nil
		} else {
			var v string
			if err := json.Unmarshal(raw, &v); err != nil {
				writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid element_type_id field")
				return
			}
			existing.ElementTypeID = &v
		}
	}
	if raw, ok := patch["parent_id"]; ok {
		if string(raw) == "null" {
			existing.ParentID = nil
		} else {
			var v domain.ComponentID
			if err := json.Unmarshal(raw, &v); err != nil {
				writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid parent_id field")
				return
			}
			existing.ParentID = &v
		}
	}
	if raw, ok := patch["name"]; ok {
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid name field")
			return
		}
		existing.Name = v
	}
	if raw, ok := patch["description"]; ok {
		var v string
		if err := json.Unmarshal(raw, &v); err != nil {
			writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid description field")
			return
		}
		existing.Description = v
	}
	if raw, ok := patch["lifecycle_phase"]; ok {
		var v domain.LifecyclePhase
		if err := json.Unmarshal(raw, &v); err != nil {
			writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid lifecycle_phase field")
			return
		}
		existing.LifecyclePhase = v
	}
	if raw, ok := patch["lifecycle_dates"]; ok {
		if string(raw) == "null" {
			existing.LifecycleDates = map[string]string{}
		} else {
			var dates map[string]*string
			if err := json.Unmarshal(raw, &dates); err != nil {
				writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid lifecycle_dates field")
				return
			}
			if existing.LifecycleDates == nil {
				existing.LifecycleDates = map[string]string{}
			}
			for k, v := range dates {
				if v == nil {
					delete(existing.LifecycleDates, k)
				} else {
					existing.LifecycleDates[k] = *v
				}
			}
		}
	}
	if raw, ok := patch["owner_team_id"]; ok {
		if string(raw) == "null" {
			existing.OwnerTeamID = nil
		} else {
			var v domain.ComponentID
			if err := json.Unmarshal(raw, &v); err != nil {
				writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid owner_team_id field")
				return
			}
			existing.OwnerTeamID = &v
		}
	}
	if raw, ok := patch["owner_user_id"]; ok {
		if string(raw) == "null" {
			existing.OwnerUserID = nil
		} else {
			var v domain.UserID
			if err := json.Unmarshal(raw, &v); err != nil {
				writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid owner_user_id field")
				return
			}
			existing.OwnerUserID = &v
		}
	}
	if raw, ok := patch["tags"]; ok {
		if string(raw) == "null" {
			existing.Tags = []string{}
		} else {
			var v []string
			if err := json.Unmarshal(raw, &v); err != nil {
				writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid tags field")
				return
			}
			existing.Tags = v
		}
	}
	if raw, ok := patch["attributes"]; ok {
		if string(raw) == "null" {
			existing.Attributes = map[string]any{}
		} else {
			var attrs map[string]any
			if err := json.Unmarshal(raw, &attrs); err != nil {
				writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid attributes field")
				return
			}
			if existing.Attributes == nil {
				existing.Attributes = map[string]any{}
			}
			for k, v := range attrs {
				if v == nil {
					delete(existing.Attributes, k)
				} else {
					existing.Attributes[k] = v
				}
			}
		}
	}

	changeReason := "partial update"
	if raw, ok := patch["change_reason"]; ok {
		var reason string
		if err := json.Unmarshal(raw, &reason); err == nil && strings.TrimSpace(reason) != "" {
			changeReason = reason
		}
	}

	principal, _ := auth.PrincipalFromContext(r.Context())
	updated, err := h.repo.UpdateComponent(r.Context(), existing, expectedVersion, principal.Email, changeReason)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	w.Header().Set("ETag", strconv.FormatInt(updated.Version, 10))
	writeJSON(r.Context(), h.logger, w, http.StatusOK, updated)
}

type bulkComponentItem struct {
	ID             domain.ComponentID    `json:"id,omitempty"`
	Type           string                `json:"type"`
	ElementTypeID  *string               `json:"element_type_id"`
	ParentID       *domain.ComponentID   `json:"parent_id"`
	Name           string                `json:"name"`
	Description    string                `json:"description"`
	LifecyclePhase domain.LifecyclePhase `json:"lifecycle_phase"`
	LifecycleDates map[string]string     `json:"lifecycle_dates"`
	OwnerTeamID    *domain.ComponentID   `json:"owner_team_id"`
	Tags           []string              `json:"tags"`
	Attributes     map[string]any        `json:"attributes"`
	Version        int64                 `json:"version,omitempty"`
	ChangeReason   string                `json:"change_reason,omitempty"`
}

type bulkItemResult struct {
	Index     int                `json:"index"`
	ID        domain.ComponentID `json:"id,omitempty"`
	Status    string             `json:"status"` // created | updated | error
	Component *domain.Component  `json:"component,omitempty"`
	Error     string             `json:"error,omitempty"`
}

func (h *apiHandler) handleBulkComponents(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode  string              `json:"mode"` // atomic | partial
		Items []bulkComponentItem `json:"items"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	if len(req.Items) == 0 {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "items must not be empty")
		return
	}
	if len(req.Items) > 100 {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "bulk request exceeds maximum of 100 items")
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "partial"
	}
	if mode != "atomic" && mode != "partial" {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "mode must be 'atomic' or 'partial'")
		return
	}

	principal, _ := auth.PrincipalFromContext(r.Context())

	if mode == "atomic" {
		for idx, item := range req.Items {
			if strings.TrimSpace(item.Name) == "" || strings.TrimSpace(item.Type) == "" {
				writeProblem(r.Context(), h.logger, w, http.StatusBadRequest, "VALIDATION_ERROR", "Validation Failed", "invalid item in atomic bulk request", FieldError{
					Field:   "items[" + strconv.Itoa(idx) + "]",
					Message: "type and name are required",
				})
				return
			}
			if item.ID != "" {
				if _, err := h.repo.GetComponent(r.Context(), item.ID); err != nil {
					h.handleDomainError(r.Context(), w, err)
					return
				}
			}
		}
	}

	results := make([]bulkItemResult, 0, len(req.Items))
	hasErrors := false

	for idx, item := range req.Items {
		comp := domain.Component{
			ID:             item.ID,
			Type:           item.Type,
			ElementTypeID:  item.ElementTypeID,
			ParentID:       item.ParentID,
			Name:           item.Name,
			Description:    item.Description,
			LifecyclePhase: item.LifecyclePhase,
			LifecycleDates: item.LifecycleDates,
			OwnerTeamID:    item.OwnerTeamID,
			Tags:           item.Tags,
			Attributes:     item.Attributes,
		}
		if item.ID == "" {
			created, err := h.repo.CreateComponent(r.Context(), comp, principal.Email, item.ChangeReason)
			if err != nil {
				if mode == "atomic" {
					h.handleDomainError(r.Context(), w, err)
					return
				}
				hasErrors = true
				results = append(results, bulkItemResult{Index: idx, Status: "error", Error: err.Error()})
				continue
			}
			c := created
			results = append(results, bulkItemResult{Index: idx, ID: c.ID, Status: "created", Component: &c})
		} else {
			updated, err := h.repo.UpdateComponent(r.Context(), comp, item.Version, principal.Email, item.ChangeReason)
			if err != nil {
				if mode == "atomic" {
					h.handleDomainError(r.Context(), w, err)
					return
				}
				hasErrors = true
				results = append(results, bulkItemResult{Index: idx, ID: item.ID, Status: "error", Error: err.Error()})
				continue
			}
			u := updated
			results = append(results, bulkItemResult{Index: idx, ID: u.ID, Status: "updated", Component: &u})
		}
	}

	status := http.StatusOK
	if hasErrors {
		status = http.StatusMultiStatus
	}
	writeJSON(r.Context(), h.logger, w, status, map[string]any{
		"mode":    mode,
		"results": results,
	})
}
