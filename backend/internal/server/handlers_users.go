package server

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/domain"
)

const maxDisplayNameLength = 200

// managedUserResponse is a user as shown in the user administration.
type managedUserResponse struct {
	ID              domain.UserID     `json:"id"`
	Email           string            `json:"email"`
	DisplayName     string            `json:"display_name"`
	Role            domain.Role       `json:"role"`
	Status          domain.UserStatus `json:"status"`
	LastLoginAt     *time.Time        `json:"last_login_at,omitempty"`
	OwnedComponents int               `json:"owned_components"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
}

// oneTimePasswordResponse carries a one-time password. It is the only place where it is visible.
type oneTimePasswordResponse struct {
	UserID          domain.UserID `json:"user_id"`
	OneTimePassword string        `json:"one_time_password"`
	ExpiresAt       time.Time     `json:"expires_at"`
}

func toManagedUserResponse(u domain.ManagedUser) managedUserResponse {
	return managedUserResponse{
		ID:              u.ID,
		Email:           u.Email,
		DisplayName:     u.DisplayName,
		Role:            u.Role(),
		Status:          u.Status(),
		LastLoginAt:     u.LastLoginAt,
		OwnedComponents: u.OwnedComponents,
		CreatedAt:       u.CreatedAt,
		UpdatedAt:       u.UpdatedAt,
	}
}

// localOnly hides endpoints that make no sense if an identity provider manages the users.
func (h *apiHandler) localOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.auth.ProviderName() != "local" {
			h.handleDomainError(r.Context(), w, domain.ErrNotFound)
			return
		}
		next(w, r)
	}
}

func (h *apiHandler) logUserChange(r *http.Request, action string, target domain.UserID, attrs ...any) {
	principal, _ := auth.PrincipalFromContext(r.Context())
	h.logger.InfoContext(r.Context(), "user management", append([]any{
		slog.String("action", action),
		slog.String("actor_id", string(principal.UserID)),
		slog.String("target_id", string(target)),
	}, attrs...)...)
}

func (h *apiHandler) writeOneTimePassword(w http.ResponseWriter, r *http.Request, status int, id domain.UserID, password string, upd domain.PasswordUpdate) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(r.Context(), h.logger, w, status, oneTimePasswordResponse{
		UserID:          id,
		OneTimePassword: password,
		ExpiresAt:       *upd.TempExpiresAt,
	})
}

func (h *apiHandler) handleListManagedUsers(w http.ResponseWriter, r *http.Request) {
	limit, offset := parsePagination(r)
	q := r.URL.Query()
	users, total, err := h.repo.ListManagedUsers(r.Context(), domain.UserFilter{
		Query:  q.Get("q"),
		Role:   domain.Role(q.Get("role")),
		Status: domain.UserStatus(q.Get("status")),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	items := make([]managedUserResponse, len(users))
	for i, u := range users {
		items[i] = toManagedUserResponse(u)
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, map[string]any{
		"items": items, "total": total, "limit": limit, "offset": offset,
	})
}

func (h *apiHandler) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email       string      `json:"email"`
		DisplayName string      `json:"display_name"`
		Role        domain.Role `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	name, err := validateProfile(req.DisplayName, req.Role)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	email := strings.TrimSpace(req.Email)
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email {
		h.handleDomainError(r.Context(), w, fmt.Errorf("%w: invalid email address", domain.ErrValidation))
		return
	}
	password, upd, err := auth.NewOneTimePassword(time.Now().UTC())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	created, err := h.repo.CreateUser(r.Context(), domain.User{
		Email:                 email,
		DisplayName:           name,
		PasswordHash:          upd.Hash,
		Roles:                 []domain.Role{req.Role},
		MustChangePassword:    true,
		TempPasswordExpiresAt: upd.TempExpiresAt,
	})
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	h.logUserChange(r, "create", created.ID, slog.String("role", string(req.Role)))
	h.writeOneTimePassword(w, r, http.StatusCreated, created.ID, password, upd)
}

func (h *apiHandler) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	user, ok := h.loadUser(w, r)
	if !ok {
		return
	}
	req := struct {
		DisplayName string      `json:"display_name"`
		Role        domain.Role `json:"role"`
	}{DisplayName: user.DisplayName, Role: user.Role()}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	name, err := validateProfile(req.DisplayName, req.Role)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	if req.Role != user.Role() && isSelf(r, user.ID) {
		h.handleDomainError(r.Context(), w, domain.ErrSelfChange)
		return
	}
	updated, err := h.repo.UpdateUserProfile(r.Context(), user.ID, name, req.Role)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	h.logUserChange(r, "update", user.ID, slog.String("old_role", string(user.Role())), slog.String("role", string(req.Role)))
	h.writeUserSummary(w, r, updated)
}

func (h *apiHandler) handleResetUserPassword(w http.ResponseWriter, r *http.Request) {
	user, ok := h.loadUser(w, r)
	if !ok {
		return
	}
	var req struct {
		RevokeTokens bool `json:"revoke_tokens"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
			return
		}
	}
	if isSelf(r, user.ID) {
		h.handleDomainError(r.Context(), w, domain.ErrSelfChange)
		return
	}
	if !user.IsActive {
		h.handleDomainError(r.Context(), w, fmt.Errorf("%w: user is inactive", domain.ErrValidation))
		return
	}
	h.issueOneTimePassword(w, r, user.ID, "reset_password", func(upd *domain.PasswordUpdate) { upd.RevokeTokens = req.RevokeTokens })
}

func (h *apiHandler) handleReactivateUser(w http.ResponseWriter, r *http.Request) {
	user, ok := h.loadUser(w, r)
	if !ok {
		return
	}
	if user.IsActive {
		h.handleDomainError(r.Context(), w, fmt.Errorf("%w: user is already active", domain.ErrValidation))
		return
	}
	h.issueOneTimePassword(w, r, user.ID, "reactivate", func(upd *domain.PasswordUpdate) { upd.Activate = true })
}

func (h *apiHandler) issueOneTimePassword(w http.ResponseWriter, r *http.Request, id domain.UserID, action string, adjust func(*domain.PasswordUpdate)) {
	password, upd, err := auth.NewOneTimePassword(time.Now().UTC())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	adjust(&upd)
	if _, err := h.repo.SetUserPassword(r.Context(), id, upd); err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	h.logUserChange(r, action, id, slog.Bool("revoke_tokens", upd.RevokeTokens))
	h.writeOneTimePassword(w, r, http.StatusOK, id, password, upd)
}

func (h *apiHandler) handleDeactivateUser(w http.ResponseWriter, r *http.Request) {
	id := domain.UserID(r.PathValue("id"))
	if isSelf(r, id) {
		h.handleDomainError(r.Context(), w, domain.ErrSelfChange)
		return
	}
	user, err := h.repo.DeactivateUser(r.Context(), id)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	h.logUserChange(r, "deactivate", id)
	h.writeUserSummary(w, r, user)
}

func (h *apiHandler) handleChangeOwnPassword(w http.ResponseWriter, r *http.Request) {
	changer, ok := h.auth.(auth.PasswordChanger)
	principal, authenticated := auth.PrincipalFromContext(r.Context())
	if !ok || !authenticated {
		h.handleDomainError(r.Context(), w, domain.ErrNotFound)
		return
	}
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid request payload")
		return
	}
	pair, err := changer.ChangePassword(r.Context(), principal.UserID, req.CurrentPassword, req.NewPassword)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	h.logUserChange(r, "change_own_password", principal.UserID)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(r.Context(), h.logger, w, http.StatusOK, pair)
}

func (h *apiHandler) loadUser(w http.ResponseWriter, r *http.Request) (domain.User, bool) {
	user, err := h.repo.GetUserByID(r.Context(), domain.UserID(r.PathValue("id")))
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return domain.User{}, false
	}
	return user, true
}

// writeUserSummary returns the changed user without the number of owned Fact Sheets.
func (h *apiHandler) writeUserSummary(w http.ResponseWriter, r *http.Request, u domain.User) {
	writeJSON(r.Context(), h.logger, w, http.StatusOK, map[string]any{
		"id": u.ID, "email": u.Email, "display_name": u.DisplayName, "role": u.Role(), "status": u.Status(),
	})
}

func isSelf(r *http.Request, id domain.UserID) bool {
	principal, ok := auth.PrincipalFromContext(r.Context())
	return ok && principal.UserID == id
}

func validateProfile(displayName string, role domain.Role) (string, error) {
	name := strings.TrimSpace(displayName)
	if name == "" || utf8.RuneCountInString(name) > maxDisplayNameLength {
		return "", fmt.Errorf("%w: display_name must have 1 to %d characters", domain.ErrValidation, maxDisplayNameLength)
	}
	if role.Rank() == 0 {
		return "", fmt.Errorf("%w: unknown role %q", domain.ErrValidation, role)
	}
	return name, nil
}
