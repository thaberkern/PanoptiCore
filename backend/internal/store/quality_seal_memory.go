package store

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

func (m *MemoryStore) enrichComponentLocked(c domain.Component, now time.Time) domain.Component {
	if c.OwnerUserID != nil && *c.OwnerUserID != "" {
		if u, ok := m.usersByID[*c.OwnerUserID]; ok {
			c.OwnerUser = &domain.UserSummary{
				ID:          u.ID,
				DisplayName: u.DisplayName,
				Email:       u.Email,
			}
		}
	}
	if c.QualitySealConfirmedBy != nil && *c.QualitySealConfirmedBy != "" {
		if u, ok := m.usersByID[*c.QualitySealConfirmedBy]; ok {
			c.QualitySealConfirmedByUser = &domain.UserSummary{
				ID:          u.ID,
				DisplayName: u.DisplayName,
				Email:       u.Email,
			}
		}
	}
	if !domain.IsQualitySealEligible(c.Type) {
		c.QualitySealStatus = ""
		c.QualitySealExpiringSoon = false
		return c
	}
	if c.QualitySealStatus == "" {
		c.QualitySealStatus = domain.QualitySealUnverified
	}
	effectiveInterval := m.qualitySealSettings.DefaultIntervalDays
	if effectiveInterval <= 0 {
		effectiveInterval = 180
	}
	if c.QualitySealIntervalDays != nil && *c.QualitySealIntervalDays > 0 {
		effectiveInterval = *c.QualitySealIntervalDays
	}
	c.QualitySealEffectiveIntervalDays = effectiveInterval

	if c.QualitySealStatus == domain.QualitySealValid && c.QualitySealExpiresAt != nil {
		if !c.QualitySealExpiresAt.After(now) {
			c.QualitySealStatus = domain.QualitySealBroken
			c.QualitySealExpiringSoon = false
		} else {
			lead := time.Duration(m.qualitySealSettings.ReminderLeadDays) * 24 * time.Hour
			if lead >= 0 && !c.QualitySealExpiresAt.After(now.Add(lead)) {
				c.QualitySealExpiringSoon = true
			}
		}
	}
	return c
}

func (m *MemoryStore) SearchUsers(_ context.Context, query string, limit, offset int) ([]domain.User, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	q := strings.ToLower(strings.TrimSpace(query))
	matched := make([]domain.User, 0, len(m.usersByID))
	for _, u := range m.usersByID {
		if q != "" {
			if !strings.Contains(strings.ToLower(u.DisplayName), q) && !strings.Contains(strings.ToLower(u.Email), q) {
				continue
			}
		}
		matched = append(matched, u)
	}
	sort.Slice(matched, func(i, j int) bool {
		return strings.ToLower(matched[i].DisplayName) < strings.ToLower(matched[j].DisplayName)
	})
	total := len(matched)
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	if offset >= total {
		return []domain.User{}, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return matched[offset:end], total, nil
}

func (m *MemoryStore) GetQualitySealSettings(_ context.Context) (domain.QualitySealSettings, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.qualitySealSettings, nil
}

func (m *MemoryStore) UpdateQualitySealSettings(_ context.Context, settings domain.QualitySealSettings) (domain.QualitySealSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if settings.DefaultIntervalDays <= 0 {
		return domain.QualitySealSettings{}, fmt.Errorf("%w: default_interval_days must be greater than 0", domain.ErrValidation)
	}
	if settings.ReminderLeadDays < 0 {
		return domain.QualitySealSettings{}, fmt.Errorf("%w: reminder_lead_days must be >= 0", domain.ErrValidation)
	}
	settings.UpdatedAt = time.Now().UTC()
	m.qualitySealSettings = settings
	return m.qualitySealSettings, nil
}

func (m *MemoryStore) ListQualitySealAssets(_ context.Context, filter domain.QualitySealAssetFilter) (domain.ComponentPage, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	now := time.Now().UTC()
	q := strings.ToLower(strings.TrimSpace(filter.Query))
	matched := make([]domain.Component, 0)
	for _, c := range m.components {
		if c.DeletedAt != nil || !domain.IsQualitySealEligible(c.Type) {
			continue
		}
		if filter.Type != "" && c.Type != filter.Type {
			continue
		}
		enriched := m.enrichComponentLocked(cloneComponent(c), now)
		if filter.Status != "" {
			switch filter.Status {
			case "expiring_soon":
				if !enriched.QualitySealExpiringSoon {
					continue
				}
			default:
				if string(enriched.QualitySealStatus) != filter.Status {
					continue
				}
			}
		}
		if q != "" {
			ownerStr := ""
			if enriched.OwnerUser != nil {
				ownerStr = enriched.OwnerUser.DisplayName + " " + enriched.OwnerUser.Email
			}
			haystack := strings.ToLower(enriched.Name + " " + enriched.Type + " " + ownerStr)
			if !strings.Contains(haystack, q) {
				continue
			}
		}
		matched = append(matched, enriched)
	}
	etLabels := m.elementTypeLabelsLocked()
	SortComponents(matched, etLabels, "name", "asc")
	return SliceComponentPage(matched, "", filter.Limit, filter.Offset), nil
}

func (m *MemoryStore) ConfirmQualitySeal(_ context.Context, id domain.ComponentID, actorID domain.UserID, isAdmin bool, changedBy string) (domain.Component, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.components[id]
	if !ok || existing.DeletedAt != nil {
		return domain.Component{}, domain.ErrNotFound
	}
	if !domain.IsQualitySealEligible(existing.Type) {
		return domain.Component{}, fmt.Errorf("%w: quality seal is only supported on Application and higher asset types", domain.ErrValidation)
	}
	if existing.OwnerUserID == nil || *existing.OwnerUserID == "" {
		return domain.Component{}, fmt.Errorf("%w: an owner must be assigned before confirming the quality seal", domain.ErrValidation)
	}
	if !isAdmin && *existing.OwnerUserID != actorID {
		return domain.Component{}, fmt.Errorf("%w: only the assigned owner or an admin can confirm the quality seal", domain.ErrForbidden)
	}

	now := time.Now().UTC()
	interval := m.qualitySealSettings.DefaultIntervalDays
	if interval <= 0 {
		interval = 180
	}
	if existing.QualitySealIntervalDays != nil && *existing.QualitySealIntervalDays > 0 {
		interval = *existing.QualitySealIntervalDays
	}
	expiresAt := now.Add(time.Duration(interval) * 24 * time.Hour)
	confirmer := actorID
	existing.QualitySealStatus = domain.QualitySealValid
	existing.QualitySealConfirmedAt = &now
	existing.QualitySealConfirmedBy = &confirmer
	existing.QualitySealExpiresAt = &expiresAt
	existing.QualitySealReminderSentAt = nil
	existing.Version++
	existing.UpdatedAt = now

	stored := cloneComponent(existing)
	m.components[stored.ID] = stored
	m.componentVersions[stored.ID] = append(m.componentVersions[stored.ID], domain.ComponentVersion{
		EntityID:     stored.ID,
		Version:      stored.Version,
		Snapshot:     cloneComponent(stored),
		ChangedBy:    changedBy,
		ChangedAt:    now,
		ChangeReason: "Quality seal confirmed",
	})
	return m.enrichComponentLocked(cloneComponent(stored), now), nil
}

func (m *MemoryStore) SetQualitySealInterval(_ context.Context, id domain.ComponentID, intervalDays *int, changedBy string) (domain.Component, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.components[id]
	if !ok || existing.DeletedAt != nil {
		return domain.Component{}, domain.ErrNotFound
	}
	if !domain.IsQualitySealEligible(existing.Type) {
		return domain.Component{}, fmt.Errorf("%w: quality seal is only supported on Application and higher asset types", domain.ErrValidation)
	}
	if intervalDays != nil && *intervalDays <= 0 {
		return domain.Component{}, fmt.Errorf("%w: interval_days must be greater than 0", domain.ErrValidation)
	}

	now := time.Now().UTC()
	if intervalDays != nil {
		v := *intervalDays
		existing.QualitySealIntervalDays = &v
	} else {
		existing.QualitySealIntervalDays = nil
	}

	effective := m.qualitySealSettings.DefaultIntervalDays
	if effective <= 0 {
		effective = 180
	}
	if existing.QualitySealIntervalDays != nil {
		effective = *existing.QualitySealIntervalDays
	}

	if existing.QualitySealConfirmedAt != nil {
		exp := existing.QualitySealConfirmedAt.Add(time.Duration(effective) * 24 * time.Hour)
		existing.QualitySealExpiresAt = &exp
		if existing.QualitySealStatus == domain.QualitySealValid && !exp.After(now) {
			existing.QualitySealStatus = domain.QualitySealBroken
		}
	}

	existing.Version++
	existing.UpdatedAt = now
	stored := cloneComponent(existing)
	m.components[stored.ID] = stored
	m.componentVersions[stored.ID] = append(m.componentVersions[stored.ID], domain.ComponentVersion{
		EntityID:     stored.ID,
		Version:      stored.Version,
		Snapshot:     cloneComponent(stored),
		ChangedBy:    changedBy,
		ChangedAt:    now,
		ChangeReason: "Quality seal interval updated",
	})
	return m.enrichComponentLocked(cloneComponent(stored), now), nil
}

func (m *MemoryStore) ProcessQualitySealExpirations(_ context.Context, now time.Time) ([]domain.Component, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	expired := make([]domain.Component, 0)
	for id, c := range m.components {
		if c.DeletedAt != nil || !domain.IsQualitySealEligible(c.Type) {
			continue
		}
		if c.QualitySealStatus == domain.QualitySealValid && c.QualitySealExpiresAt != nil && !c.QualitySealExpiresAt.After(now) {
			c.QualitySealStatus = domain.QualitySealBroken
			c.Version++
			c.UpdatedAt = now
			stored := cloneComponent(c)
			m.components[id] = stored
			m.componentVersions[id] = append(m.componentVersions[id], domain.ComponentVersion{
				EntityID:     id,
				Version:      stored.Version,
				Snapshot:     cloneComponent(stored),
				ChangedBy:    "system:quality-seal-scheduler",
				ChangedAt:    now,
				ChangeReason: "Quality seal expired",
			})
			expired = append(expired, m.enrichComponentLocked(cloneComponent(stored), now))
		}
	}
	return expired, nil
}

func (m *MemoryStore) ListQualitySealRemindersDue(_ context.Context, now time.Time) ([]domain.Component, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	lead := time.Duration(m.qualitySealSettings.ReminderLeadDays) * 24 * time.Hour
	cutoff := now.Add(lead)
	due := make([]domain.Component, 0)
	for _, c := range m.components {
		if c.DeletedAt != nil || !domain.IsQualitySealEligible(c.Type) {
			continue
		}
		if c.QualitySealStatus != domain.QualitySealValid || c.OwnerUserID == nil || *c.OwnerUserID == "" || c.QualitySealExpiresAt == nil {
			continue
		}
		if c.QualitySealReminderSentAt != nil {
			continue
		}
		if c.QualitySealExpiresAt.After(now) && !c.QualitySealExpiresAt.After(cutoff) {
			due = append(due, m.enrichComponentLocked(cloneComponent(c), now))
		}
	}
	return due, nil
}

func (m *MemoryStore) MarkQualitySealReminderSent(_ context.Context, id domain.ComponentID, sentAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	c, ok := m.components[id]
	if !ok || c.DeletedAt != nil {
		return domain.ErrNotFound
	}
	t := sentAt.UTC()
	c.QualitySealReminderSentAt = &t
	m.components[id] = c
	return nil
}
