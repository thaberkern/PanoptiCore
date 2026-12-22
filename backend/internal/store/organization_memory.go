package store

import (
	"context"
	"fmt"
	"slices"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

func (m *MemoryStore) LoadOrganization(_ context.Context) (*domain.Organization, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.loadOrganizationLocked(), nil
}

// loadOrganizationLocked returns a copy without assignments to deleted teams.
func (m *MemoryStore) loadOrganizationLocked() *domain.Organization {
	o := m.organization.Clone()
	o.Teams = map[domain.ComponentID]string{}
	for id, c := range m.components {
		if c.Type == "Team" && c.DeletedAt == nil {
			o.Teams[id] = c.Name
		}
	}
	gone := func(team domain.ComponentID) bool {
		_, ok := o.Teams[team]
		return !ok
	}
	for id, e := range o.Employees {
		e.TeamIDs = slices.DeleteFunc(e.TeamIDs, gone)
		if gone(e.HomeTeamID) {
			e.HomeTeamID = ""
		}
		o.Employees[id] = e
	}
	for team := range o.TeamLeads {
		if gone(team) {
			delete(o.TeamLeads, team)
		}
	}
	return o
}

// checkOwnerTeamLocked requires an existing team as a new owner team. A deleted team may stay.
func (m *MemoryStore) checkOwnerTeamLocked(id, current *domain.ComponentID) error {
	if id == nil || *id == "" || (current != nil && *current == *id) {
		return nil
	}
	if c, ok := m.components[*id]; !ok || c.Type != "Team" || c.DeletedAt != nil {
		return fmt.Errorf("%w: owner_team_id must refer to a team", domain.ErrValidation)
	}
	return nil
}

func (m *MemoryStore) ChangeOrganization(_ context.Context, change func(*domain.Organization) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	before := m.loadOrganizationLocked()
	after := before.Clone()
	if err := change(after); err != nil {
		return err
	}
	touchEmployees(before, after)
	m.organization = after.Clone()
	return nil
}
