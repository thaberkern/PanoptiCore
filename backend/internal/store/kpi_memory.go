package store

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

func (m *MemoryStore) ListKPIs(_ context.Context, includeTargets bool) ([]domain.KPIDefinition, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]domain.KPIDefinition, 0, len(m.kpis))
	for _, k := range m.kpis {
		cp := k
		if includeTargets {
			cp.Targets = slices.Clone(m.kpiTargets[k.ID])
		} else {
			cp.Targets = nil
		}
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func (m *MemoryStore) GetKPI(_ context.Context, id string, includeTargets bool) (domain.KPIDefinition, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	k, ok := m.kpis[id]
	if !ok {
		return domain.KPIDefinition{}, fmt.Errorf("%w: kpi %s", domain.ErrNotFound, id)
	}
	cp := k
	if includeTargets {
		cp.Targets = slices.Clone(m.kpiTargets[k.ID])
	} else {
		cp.Targets = nil
	}
	return cp, nil
}

func (m *MemoryStore) GetKPIByKey(_ context.Context, key string, includeTargets bool) (domain.KPIDefinition, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, k := range m.kpis {
		if strings.EqualFold(k.Key, key) {
			cp := k
			if includeTargets {
				cp.Targets = slices.Clone(m.kpiTargets[k.ID])
			} else {
				cp.Targets = nil
			}
			return cp, nil
		}
	}
	return domain.KPIDefinition{}, fmt.Errorf("%w: kpi key %s", domain.ErrNotFound, key)
}

func (m *MemoryStore) CreateKPI(_ context.Context, def domain.KPIDefinition) (domain.KPIDefinition, error) {
	if err := validateKPIDefinition(def); err != nil {
		return domain.KPIDefinition{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, existing := range m.kpis {
		if strings.EqualFold(existing.Key, def.Key) {
			return domain.KPIDefinition{}, fmt.Errorf("%w: kpi key %q already exists", domain.ErrVersionConflict, def.Key)
		}
	}

	now := time.Now().UTC()
	if def.ID == "" {
		def.ID = uuid.NewString()
	}
	if def.Category == "" {
		def.Category = "governance"
	}
	if def.Unit == "" {
		def.Unit = "percent"
	}
	if def.BaseFilter.Combinator == "" {
		def.BaseFilter.Combinator = "AND"
	}
	def.Version = 1
	def.CreatedAt = now
	def.UpdatedAt = now

	targets := make([]domain.KPITarget, 0, len(def.Targets))
	for _, t := range def.Targets {
		if err := validateKPITarget(t); err != nil {
			return domain.KPIDefinition{}, err
		}
		if t.ID == "" {
			t.ID = uuid.NewString()
		}
		t.KPIID = def.ID
		t.CreatedAt = now
		t.UpdatedAt = now
		targets = append(targets, t)
	}
	def.Targets = nil
	m.kpis[def.ID] = def
	m.kpiTargets[def.ID] = targets

	cp := def
	cp.Targets = slices.Clone(targets)
	return cp, nil
}

func (m *MemoryStore) UpdateKPI(_ context.Context, def domain.KPIDefinition, expectedVersion int64) (domain.KPIDefinition, error) {
	if err := validateKPIDefinition(def); err != nil {
		return domain.KPIDefinition{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.kpis[def.ID]
	if !ok {
		return domain.KPIDefinition{}, fmt.Errorf("%w: kpi %s", domain.ErrNotFound, def.ID)
	}
	if expectedVersion > 0 && existing.Version != expectedVersion {
		return domain.KPIDefinition{}, fmt.Errorf("%w: expected version %d, got %d", domain.ErrVersionConflict, expectedVersion, existing.Version)
	}
	for id, other := range m.kpis {
		if id != def.ID && strings.EqualFold(other.Key, def.Key) {
			return domain.KPIDefinition{}, fmt.Errorf("%w: kpi key %q already exists", domain.ErrVersionConflict, def.Key)
		}
	}

	def.Version = existing.Version + 1
	def.CreatedAt = existing.CreatedAt
	def.UpdatedAt = time.Now().UTC()
	def.Targets = nil
	m.kpis[def.ID] = def

	cp := def
	cp.Targets = slices.Clone(m.kpiTargets[def.ID])
	return cp, nil
}

func (m *MemoryStore) DeleteKPI(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.kpis[id]; !ok {
		return fmt.Errorf("%w: kpi %s", domain.ErrNotFound, id)
	}
	delete(m.kpis, id)
	delete(m.kpiTargets, id)
	delete(m.kpiSnapshots, id)
	return nil
}

func (m *MemoryStore) UpsertKPITarget(_ context.Context, target domain.KPITarget) (domain.KPITarget, error) {
	if err := validateKPITarget(target); err != nil {
		return domain.KPITarget{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.kpis[target.KPIID]; !ok {
		return domain.KPITarget{}, fmt.Errorf("%w: kpi %s", domain.ErrNotFound, target.KPIID)
	}

	now := time.Now().UTC()
	list := m.kpiTargets[target.KPIID]
	for i, existing := range list {
		sameScope := existing.ScopeType == target.ScopeType && sameComponentIDPtr(existing.ScopeID, target.ScopeID)
		if sameScope {
			target.ID = existing.ID
			target.CreatedAt = existing.CreatedAt
			target.UpdatedAt = now
			list[i] = target
			m.kpiTargets[target.KPIID] = list
			return target, nil
		}
	}
	if target.ID == "" {
		target.ID = uuid.NewString()
	}
	target.CreatedAt = now
	target.UpdatedAt = now
	m.kpiTargets[target.KPIID] = append(list, target)
	return target, nil
}

func (m *MemoryStore) DeleteKPITarget(_ context.Context, kpiID, targetID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	list := m.kpiTargets[kpiID]
	for i, existing := range list {
		if existing.ID == targetID {
			m.kpiTargets[kpiID] = append(list[:i], list[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("%w: kpi target %s", domain.ErrNotFound, targetID)
}

func (m *MemoryStore) RecordKPISnapshot(_ context.Context, snap domain.KPISnapshot) (domain.KPISnapshot, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.kpis[snap.KPIID]; !ok {
		return domain.KPISnapshot{}, fmt.Errorf("%w: kpi %s", domain.ErrNotFound, snap.KPIID)
	}
	if snap.ID == "" {
		snap.ID = uuid.NewString()
	}
	if snap.RecordedAt.IsZero() {
		snap.RecordedAt = time.Now().UTC()
	}
	m.kpiSnapshots[snap.KPIID] = append(m.kpiSnapshots[snap.KPIID], snap)
	return snap, nil
}

func (m *MemoryStore) ListKPISnapshots(_ context.Context, kpiID string, scopeType domain.KPIScopeType, scopeID *domain.ComponentID) ([]domain.KPISnapshot, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if scopeType == "" {
		scopeType = domain.KPIScopeGlobal
	}
	out := make([]domain.KPISnapshot, 0)
	for _, s := range m.kpiSnapshots[kpiID] {
		if s.ScopeType == scopeType && sameComponentIDPtr(s.ScopeID, scopeID) {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].RecordedAt.After(out[j].RecordedAt)
	})
	return out, nil
}

func sameComponentIDPtr(a, b *domain.ComponentID) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
