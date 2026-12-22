package store

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

func (m *MemoryStore) CreateUser(_ context.Context, user domain.User) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	user.Email = strings.ToLower(strings.TrimSpace(user.Email))
	if _, exists := m.usersByEmail[user.Email]; exists {
		return domain.User{}, domain.ErrEmailTaken
	}
	if user.ID == "" {
		user.ID = domain.UserID(uuid.NewString())
	}
	now := time.Now().UTC()
	user.IsActive = true
	user.CreatedAt = now
	user.UpdatedAt = now
	m.usersByID[user.ID] = user
	m.usersByEmail[user.Email] = user.ID
	return user, nil
}

func (m *MemoryStore) ListManagedUsers(_ context.Context, filter domain.UserFilter) ([]domain.ManagedUser, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	owned := make(map[domain.UserID]int)
	for _, c := range m.components {
		if c.OwnerUserID != nil {
			owned[*c.OwnerUserID]++
		}
	}
	q := strings.ToLower(strings.TrimSpace(filter.Query))
	matched := make([]domain.ManagedUser, 0, len(m.usersByID))
	for _, u := range m.usersByID {
		if q != "" && !strings.Contains(strings.ToLower(u.DisplayName), q) && !strings.Contains(u.Email, q) {
			continue
		}
		if filter.Role != "" && u.Role() != filter.Role {
			continue
		}
		if filter.Status != "" && u.Status() != filter.Status {
			continue
		}
		matched = append(matched, domain.ManagedUser{User: u, OwnedComponents: owned[u.ID]})
	}
	sort.Slice(matched, func(i, j int) bool {
		a, b := strings.ToLower(matched[i].DisplayName), strings.ToLower(matched[j].DisplayName)
		if a != b {
			return a < b
		}
		return matched[i].Email < matched[j].Email
	})
	limit, offset := normalizeUserPage(filter.Limit, filter.Offset)
	total := len(matched)
	start := min(offset, total)
	return matched[start:min(start+limit, total)], total, nil
}

// checkLastAdminLocked fails if no active admin besides id would remain.
func (m *MemoryStore) checkLastAdminLocked(id domain.UserID) error {
	for _, u := range m.usersByID {
		if u.ID != id && u.IsActive && u.Role() == domain.RoleAdmin {
			return nil
		}
	}
	return domain.ErrLastAdmin
}

func (m *MemoryStore) UpdateUserProfile(_ context.Context, id domain.UserID, displayName string, role domain.Role) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	u, ok := m.usersByID[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	if u.IsActive && u.Role() == domain.RoleAdmin && role != domain.RoleAdmin {
		if err := m.checkLastAdminLocked(id); err != nil {
			return domain.User{}, err
		}
	}
	u.DisplayName = displayName
	u.Roles = []domain.Role{role}
	u.UpdatedAt = time.Now().UTC()
	m.usersByID[id] = u
	return u, nil
}

func (m *MemoryStore) SetUserPassword(_ context.Context, id domain.UserID, upd domain.PasswordUpdate) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	u, ok := m.usersByID[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	now := time.Now().UTC()
	u.PasswordHash = upd.Hash
	u.MustChangePassword = upd.TempExpiresAt != nil
	u.TempPasswordExpiresAt = upd.TempExpiresAt
	u.IsActive = u.IsActive || upd.Activate
	u.SessionVersion++
	u.UpdatedAt = now
	m.usersByID[id] = u
	if upd.RevokeTokens {
		m.revokeUserTokensLocked(id, now)
	}
	return u, nil
}

func (m *MemoryStore) DeactivateUser(_ context.Context, id domain.UserID) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	u, ok := m.usersByID[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	if u.IsActive && u.Role() == domain.RoleAdmin {
		if err := m.checkLastAdminLocked(id); err != nil {
			return domain.User{}, err
		}
	}
	now := time.Now().UTC()
	u.IsActive = false
	u.SessionVersion++
	u.UpdatedAt = now
	m.usersByID[id] = u
	m.revokeUserTokensLocked(id, now)
	return u, nil
}

func (m *MemoryStore) RecordUserLogin(_ context.Context, id domain.UserID, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	u, ok := m.usersByID[id]
	if !ok {
		return domain.ErrNotFound
	}
	u.LastLoginAt = &at
	m.usersByID[id] = u
	return nil
}

func (m *MemoryStore) revokeUserTokensLocked(id domain.UserID, now time.Time) {
	for key, tok := range m.apiTokens {
		if tok.OwnerUserID == id && tok.RevokedAt == nil {
			tok.RevokedAt = &now
			m.apiTokens[key] = tok
		}
	}
}

// checkAssignableLocked rejects unknown and inactive users as new assignees.
func (m *MemoryStore) checkAssignableLocked(field string, id domain.UserID) error {
	u, ok := m.usersByID[id]
	if !ok {
		return fmt.Errorf("%w: %s not found", domain.ErrValidation, field)
	}
	if !u.IsActive {
		return fmt.Errorf("%w: %s refers to an inactive user", domain.ErrValidation, field)
	}
	return nil
}
