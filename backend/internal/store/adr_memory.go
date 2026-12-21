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

func (m *MemoryStore) ListADRTypes(_ context.Context) ([]domain.ADRType, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]domain.ADRType, 0, len(m.adrTypes))
	for _, t := range m.adrTypes {
		out = append(out, cloneADRType(t))
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (m *MemoryStore) GetADRType(_ context.Context, id string) (domain.ADRType, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	t, ok := m.adrTypes[id]
	if !ok {
		return domain.ADRType{}, fmt.Errorf("%w: adr type %s", domain.ErrNotFound, id)
	}
	return cloneADRType(t), nil
}

func (m *MemoryStore) GetADRTypeByKey(_ context.Context, key string) (domain.ADRType, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, t := range m.adrTypes {
		if strings.EqualFold(t.Key, key) {
			return cloneADRType(t), nil
		}
	}
	return domain.ADRType{}, fmt.Errorf("%w: adr type key %s", domain.ErrNotFound, key)
}

func (m *MemoryStore) CreateADRType(_ context.Context, t domain.ADRType) (domain.ADRType, error) {
	if err := validateADRType(t); err != nil {
		return domain.ADRType{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, existing := range m.adrTypes {
		if strings.EqualFold(existing.Key, t.Key) {
			return domain.ADRType{}, fmt.Errorf("%w: adr type key %q already exists", domain.ErrVersionConflict, t.Key)
		}
	}
	now := time.Now().UTC()
	if t.ID == "" {
		t.ID = uuid.NewString()
	}
	if t.ColorToken == "" {
		t.ColorToken = "info"
	}
	t.CreatedAt = now
	t.UpdatedAt = now
	m.adrTypes[t.ID] = cloneADRType(t)
	return cloneADRType(t), nil
}

func (m *MemoryStore) UpdateADRType(_ context.Context, t domain.ADRType) (domain.ADRType, error) {
	if err := validateADRType(t); err != nil {
		return domain.ADRType{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.adrTypes[t.ID]
	if !ok {
		return domain.ADRType{}, fmt.Errorf("%w: adr type %s", domain.ErrNotFound, t.ID)
	}
	for id, other := range m.adrTypes {
		if id != t.ID && strings.EqualFold(other.Key, t.Key) {
			return domain.ADRType{}, fmt.Errorf("%w: adr type key %q already exists", domain.ErrVersionConflict, t.Key)
		}
	}
	t.CreatedAt = existing.CreatedAt
	t.UpdatedAt = time.Now().UTC()
	if t.ColorToken == "" {
		t.ColorToken = existing.ColorToken
	}
	m.adrTypes[t.ID] = cloneADRType(t)
	return cloneADRType(t), nil
}

func (m *MemoryStore) DeleteADRType(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.adrTypes[id]; !ok {
		return fmt.Errorf("%w: adr type %s", domain.ErrNotFound, id)
	}
	for _, adr := range m.adrs {
		if adr.ADRTypeID == id {
			return fmt.Errorf("%w: adr type is in use by existing ADRs", domain.ErrVersionConflict)
		}
	}
	delete(m.adrTypes, id)
	return nil
}

func (m *MemoryStore) ListADRs(_ context.Context, filter domain.ADRFilter) ([]domain.ArchitectureDecision, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var scopeIDs map[domain.ComponentID]bool
	if filter.ComponentID != "" {
		if filter.IncludeDescendants {
			scopeIDs = m.collectDescendantComponentIDsLocked(filter.ComponentID)
		} else {
			scopeIDs = map[domain.ComponentID]bool{filter.ComponentID: true}
		}
	}

	q := strings.ToLower(strings.TrimSpace(filter.Query))
	out := make([]domain.ArchitectureDecision, 0)
	for _, adr := range m.adrs {
		enriched := m.enrichADRLocked(adr)
		if scopeIDs != nil {
			matched := scopeIDs[enriched.ComponentID]
			if !matched {
				for _, rid := range enriched.RelatedComponentIDs {
					if scopeIDs[rid] {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
		}
		if filter.ADRTypeID != "" && enriched.ADRTypeID != filter.ADRTypeID {
			continue
		}
		if filter.ADRTypeKey != "" && !strings.EqualFold(enriched.ADRTypeKey, filter.ADRTypeKey) {
			continue
		}
		if filter.Status != "" && enriched.Status != filter.Status {
			continue
		}
		if q != "" && !adrMatchesQuery(enriched, q) {
			continue
		}
		out = append(out, enriched)
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].ADRNumber > out[j].ADRNumber
	})
	return out, nil
}

func (m *MemoryStore) GetADR(_ context.Context, idOrCode string) (domain.ArchitectureDecision, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if adr, ok := m.adrs[idOrCode]; ok {
		return m.enrichADRLocked(adr), nil
	}
	if num, ok := parseADRNumberFromCode(idOrCode); ok {
		for _, adr := range m.adrs {
			if adr.ADRNumber == num {
				return m.enrichADRLocked(adr), nil
			}
		}
	}
	return domain.ArchitectureDecision{}, fmt.Errorf("%w: adr %s", domain.ErrNotFound, idOrCode)
}

func (m *MemoryStore) CreateADR(_ context.Context, adr domain.ArchitectureDecision, actor string) (domain.ArchitectureDecision, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	adrType, ok := m.adrTypes[adr.ADRTypeID]
	if !ok && adr.ADRTypeKey != "" {
		for _, t := range m.adrTypes {
			if strings.EqualFold(t.Key, adr.ADRTypeKey) {
				adrType = t
				adr.ADRTypeID = t.ID
				ok = true
				break
			}
		}
	}
	if !ok {
		return domain.ArchitectureDecision{}, fmt.Errorf("%w: adr type not found", domain.ErrValidation)
	}
	primaryComp, ok := m.components[adr.ComponentID]
	if !ok || primaryComp.DeletedAt != nil {
		return domain.ArchitectureDecision{}, fmt.Errorf("%w: primary asset %s not found", domain.ErrValidation, adr.ComponentID)
	}

	if err := validateADR(&adr, adrType, primaryComp); err != nil {
		return domain.ArchitectureDecision{}, err
	}

	now := time.Now().UTC()
	if adr.ID == "" {
		adr.ID = uuid.NewString()
	}
	adr.ADRNumber = m.nextADRNumber
	m.nextADRNumber++
	adr.Code = domain.FormatADRCode(adr.ADRNumber)
	adr.CreatedBy = actor
	adr.UpdatedBy = actor
	adr.Version = 1
	adr.CreatedAt = now
	adr.UpdatedAt = now
	m.adrs[adr.ID] = cloneADR(adr)
	return m.enrichADRLocked(adr), nil
}

func (m *MemoryStore) UpdateADR(_ context.Context, adr domain.ArchitectureDecision, expectedVersion int64, actor string) (domain.ArchitectureDecision, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.adrs[adr.ID]
	if !ok {
		return domain.ArchitectureDecision{}, fmt.Errorf("%w: adr %s", domain.ErrNotFound, adr.ID)
	}
	if expectedVersion > 0 && existing.Version != expectedVersion {
		return domain.ArchitectureDecision{}, fmt.Errorf("%w: expected version %d, got %d", domain.ErrVersionConflict, expectedVersion, existing.Version)
	}
	if adr.ADRTypeID == "" {
		adr.ADRTypeID = existing.ADRTypeID
	}
	adrType, ok := m.adrTypes[adr.ADRTypeID]
	if !ok {
		return domain.ArchitectureDecision{}, fmt.Errorf("%w: adr type not found", domain.ErrValidation)
	}
	if adr.ComponentID == "" {
		adr.ComponentID = existing.ComponentID
	}
	primaryComp, ok := m.components[adr.ComponentID]
	if !ok || primaryComp.DeletedAt != nil {
		return domain.ArchitectureDecision{}, fmt.Errorf("%w: primary asset %s not found", domain.ErrValidation, adr.ComponentID)
	}

	if err := validateADR(&adr, adrType, primaryComp); err != nil {
		return domain.ArchitectureDecision{}, err
	}

	adr.ADRNumber = existing.ADRNumber
	adr.Code = existing.Code
	adr.CreatedBy = existing.CreatedBy
	adr.CreatedAt = existing.CreatedAt
	adr.UpdatedBy = actor
	adr.Version = existing.Version + 1
	adr.UpdatedAt = time.Now().UTC()
	m.adrs[adr.ID] = cloneADR(adr)
	return m.enrichADRLocked(adr), nil
}

func (m *MemoryStore) DeleteADR(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.adrs[id]; !ok {
		return fmt.Errorf("%w: adr %s", domain.ErrNotFound, id)
	}
	delete(m.adrs, id)
	return nil
}

func (m *MemoryStore) enrichADRLocked(adr domain.ArchitectureDecision) domain.ArchitectureDecision {
	cp := cloneADR(adr)
	cp.Code = domain.FormatADRCode(cp.ADRNumber)
	if t, ok := m.adrTypes[cp.ADRTypeID]; ok {
		cp.ADRTypeKey = t.Key
		cp.ADRTypeName = t.Name
		cp.ADRTypeColor = t.ColorToken
	}
	if c, ok := m.components[cp.ComponentID]; ok {
		cp.ComponentName = c.Name
		cp.ComponentType = c.Type
	}
	if len(cp.RelatedComponentIDs) > 0 {
		refs := make([]domain.ADRAssetRef, 0, len(cp.RelatedComponentIDs))
		for _, rid := range cp.RelatedComponentIDs {
			if c, ok := m.components[rid]; ok {
				refs = append(refs, domain.ADRAssetRef{ID: c.ID, Name: c.Name, Type: c.Type})
			}
		}
		cp.RelatedAssets = refs
	}
	return cp
}

func (m *MemoryStore) collectDescendantComponentIDsLocked(rootID domain.ComponentID) map[domain.ComponentID]bool {
	included := map[domain.ComponentID]bool{rootID: true}
	changed := true
	for changed {
		changed = false
		for _, c := range m.components {
			if c.DeletedAt != nil || included[c.ID] {
				continue
			}
			if c.ParentID != nil && included[*c.ParentID] {
				included[c.ID] = true
				changed = true
			}
		}
		for _, rel := range m.relations {
			if rel.DeletedAt != nil {
				continue
			}
			switch rel.RelationType {
			case "PART_OF_CAPABILITY", "SUPPORTS_CAPABILITY", "BELONGS_TO_DOMAIN", "REALIZES_FUNCTION", "REALIZES":
				if included[rel.TargetID] && !included[rel.SourceID] {
					included[rel.SourceID] = true
					changed = true
				}
			case "CONTAINS_APPLICATION", "OWNS_APP", "IMPLEMENTS_SERVICE", "CONTAINS_COMPONENT", "CONTAINS_MICROCOMPONENT":
				if included[rel.SourceID] && !included[rel.TargetID] {
					included[rel.TargetID] = true
					changed = true
				}
			}
		}
	}
	return included
}

func adrMatchesQuery(adr domain.ArchitectureDecision, q string) bool {
	if strings.Contains(strings.ToLower(adr.Code), q) ||
		strings.Contains(strings.ToLower(adr.Title), q) ||
		strings.Contains(strings.ToLower(adr.Context), q) ||
		strings.Contains(strings.ToLower(adr.Decision), q) ||
		strings.Contains(strings.ToLower(adr.ComponentName), q) ||
		strings.Contains(strings.ToLower(adr.Deciders), q) {
		return true
	}
	for _, v := range adr.ExtraSectionsData {
		if strings.Contains(strings.ToLower(v), q) {
			return true
		}
	}
	for _, tag := range adr.Tags {
		if strings.Contains(strings.ToLower(tag), q) {
			return true
		}
	}
	return false
}

func cloneADRType(t domain.ADRType) domain.ADRType {
	cp := t
	cp.AllowedMetaTypes = slices.Clone(t.AllowedMetaTypes)
	if cp.AllowedMetaTypes == nil {
		cp.AllowedMetaTypes = []string{}
	}
	cp.ExtraSections = slices.Clone(t.ExtraSections)
	if cp.ExtraSections == nil {
		cp.ExtraSections = []domain.ADRSectionDef{}
	}
	cp.CustomFields = slices.Clone(t.CustomFields)
	if cp.CustomFields == nil {
		cp.CustomFields = []domain.ADRFieldDef{}
	}
	return cp
}

func cloneADR(a domain.ArchitectureDecision) domain.ArchitectureDecision {
	cp := a
	cp.RelatedComponentIDs = slices.Clone(a.RelatedComponentIDs)
	if cp.RelatedComponentIDs == nil {
		cp.RelatedComponentIDs = []domain.ComponentID{}
	}
	cp.Tags = slices.Clone(a.Tags)
	if cp.Tags == nil {
		cp.Tags = []string{}
	}
	cp.ExtraSectionsData = make(map[string]string, len(a.ExtraSectionsData))
	for k, v := range a.ExtraSectionsData {
		cp.ExtraSectionsData[k] = v
	}
	cp.CustomFieldsData = make(map[string]any, len(a.CustomFieldsData))
	for k, v := range a.CustomFieldsData {
		cp.CustomFieldsData[k] = v
	}
	return cp
}
