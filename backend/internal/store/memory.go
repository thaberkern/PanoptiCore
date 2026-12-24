package store

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// MemoryStore is an in-memory Repository implementation for unit tests and local dev without Postgres.
type MemoryStore struct {
	mu                sync.RWMutex
	txMu              sync.Mutex
	rows              map[string]memoryTable
	metaModel         domain.MetaModel
	validTypes        map[string]struct{}
	validRelations    map[string]struct{}
	usersByID         map[domain.UserID]domain.User
	usersByEmail      map[string]domain.UserID
	components        map[domain.ComponentID]domain.Component
	componentVersions map[domain.ComponentID][]domain.ComponentVersion
	relations         map[domain.RelationID]domain.Relation
	relationVersions  map[domain.RelationID][]domain.RelationVersion
	diagrams          map[string]domain.PinnedDiagram
	capabilityLevels  map[int]domain.CapabilityLevel
	elementTypes      map[string]domain.ElementType
	attributes        map[string]domain.AttributeDefinition
	attributeSets     map[string]domain.AttributeSet
	subscriptions     map[string]domain.Subscription
	savedFilters      map[string]domain.SavedFilter
	apiTokens         map[string]domain.APIToken
	kpis              map[string]domain.KPIDefinition
	kpiTargets        map[string][]domain.KPITarget
	kpiSnapshots      map[string][]domain.KPISnapshot
	adrTypes          map[string]domain.ADRType
	adrs              map[string]domain.ArchitectureDecision
	nextADRNumber     int
	globalColumns       domain.InventoryColumnConfig
	userColumns         map[domain.UserID]domain.InventoryColumnConfig
	bomEntries          map[domain.ComponentID][]domain.BOMEntry
	csvTemplates        map[string]domain.CSVImportTemplate
	qualitySealSettings domain.QualitySealSettings
	organization        *domain.Organization
}

// NewMemoryStore initializes a MemoryStore seeded with the Schwarz ARM meta-model.
func NewMemoryStore() *MemoryStore {
	mm := DefaultMetaModel()
	validTypes := make(map[string]struct{}, len(mm.Types))
	for _, t := range mm.Types {
		validTypes[t.Key] = struct{}{}
	}
	validRels := make(map[string]struct{}, len(mm.RelationTypes))
	for _, r := range mm.RelationTypes {
		validRels[r.Key] = struct{}{}
	}
	levels := make(map[int]domain.CapabilityLevel, len(mm.CapabilityLevels))
	for _, lvl := range mm.CapabilityLevels {
		levels[lvl.LevelNumber] = lvl
	}
	ets := make(map[string]domain.ElementType, len(mm.ElementTypes))
	for _, et := range mm.ElementTypes {
		ets[et.ID] = et
	}
	attrs := make(map[string]domain.AttributeDefinition, len(mm.Attributes))
	for _, a := range mm.Attributes {
		attrs[a.ID] = a
	}
	sets := make(map[string]domain.AttributeSet, len(mm.AttributeSets))
	for _, s := range mm.AttributeSets {
		sets[s.ID] = s
	}

	return &MemoryStore{
		metaModel:         mm,
		validTypes:        validTypes,
		validRelations:    validRels,
		usersByID:         make(map[domain.UserID]domain.User),
		usersByEmail:      make(map[string]domain.UserID),
		components:        make(map[domain.ComponentID]domain.Component),
		componentVersions: make(map[domain.ComponentID][]domain.ComponentVersion),
		relations:         make(map[domain.RelationID]domain.Relation),
		relationVersions:  make(map[domain.RelationID][]domain.RelationVersion),
		diagrams:          make(map[string]domain.PinnedDiagram),
		capabilityLevels:  levels,
		elementTypes:      ets,
		attributes:        attrs,
		attributeSets:     sets,
		subscriptions:     make(map[string]domain.Subscription),
		savedFilters:      make(map[string]domain.SavedFilter),
		apiTokens:         make(map[string]domain.APIToken),
		kpis:              make(map[string]domain.KPIDefinition),
		kpiTargets:        make(map[string][]domain.KPITarget),
		kpiSnapshots:      make(map[string][]domain.KPISnapshot),
		adrTypes:          make(map[string]domain.ADRType),
		adrs:              make(map[string]domain.ArchitectureDecision),
		nextADRNumber:     1,
		globalColumns:       DefaultInventoryColumnConfig(),
		userColumns:         make(map[domain.UserID]domain.InventoryColumnConfig),
		bomEntries:          make(map[domain.ComponentID][]domain.BOMEntry),
		csvTemplates:        make(map[string]domain.CSVImportTemplate),
		qualitySealSettings: domain.QualitySealSettings{DefaultIntervalDays: 180, ReminderLeadDays: 14, UpdatedAt: time.Now().UTC()},
		organization:        domain.NewOrganization(),
		rows:                make(map[string]memoryTable),
	}
}

func (m *MemoryStore) EnsureUser(_ context.Context, user domain.User) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	email := strings.ToLower(strings.TrimSpace(user.Email))
	if _, exists := m.usersByEmail[email]; exists {
		return nil
	}
	if user.ID == "" {
		user.ID = domain.UserID(uuid.NewString())
	}
	now := time.Now().UTC()
	user.Email = email
	user.IsActive = true
	user.CreatedAt = now
	user.UpdatedAt = now
	m.usersByID[user.ID] = user
	m.usersByEmail[email] = user.ID
	return nil
}

func (m *MemoryStore) GetUserByEmail(_ context.Context, email string) (domain.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	id, ok := m.usersByEmail[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return m.usersByID[id], nil
}

func (m *MemoryStore) GetUserByID(_ context.Context, id domain.UserID) (domain.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	u, ok := m.usersByID[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return u, nil
}

func (m *MemoryStore) ListUsers(_ context.Context) ([]domain.User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]domain.User, 0, len(m.usersByID))
	for _, u := range m.usersByID {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DisplayName < out[j].DisplayName })
	return out, nil
}

func (m *MemoryStore) ListSubscriptions(_ context.Context, filter domain.SubscriptionFilter) ([]domain.Subscription, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]domain.Subscription, 0)
	for _, s := range m.subscriptions {
		if filter.ComponentID != "" && (s.ComponentID == nil || *s.ComponentID != filter.ComponentID) {
			continue
		}
		if filter.UserID != "" && (s.UserID == nil || *s.UserID != filter.UserID) {
			continue
		}
		if filter.CapabilityLevelNumber > 0 && (s.CapabilityLevelNumber == nil || *s.CapabilityLevelNumber != filter.CapabilityLevelNumber) {
			continue
		}
		if s.UserID != nil {
			u, ok := m.usersByID[*s.UserID]
			s.UserInactive = ok && !u.IsActive
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (m *MemoryStore) CreateSubscription(_ context.Context, sub domain.Subscription) (domain.Subscription, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if (sub.ComponentID == nil || *sub.ComponentID == "") && sub.CapabilityLevelNumber == nil {
		return domain.Subscription{}, fmt.Errorf("%w: component_id or capability_level_number is required", domain.ErrValidation)
	}
	if sub.Role != domain.SubRoleResponsible && sub.Role != domain.SubRoleAccountable && sub.Role != domain.SubRoleObserver {
		return domain.Subscription{}, fmt.Errorf("%w: invalid subscription role %q", domain.ErrValidation, sub.Role)
	}
	if sub.UserID != nil && *sub.UserID != "" {
		if err := m.checkAssignableLocked("user_id", *sub.UserID); err != nil {
			return domain.Subscription{}, err
		}
		if u, ok := m.usersByID[*sub.UserID]; ok {
			sub.UserEmail = u.Email
			sub.UserDisplayName = u.DisplayName
		}
	}
	if sub.ID == "" {
		sub.ID = uuid.NewString()
	}
	sub.CreatedAt = time.Now().UTC()
	m.subscriptions[sub.ID] = sub
	return sub, nil
}

func (m *MemoryStore) DeleteSubscription(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.subscriptions[id]; !ok {
		return domain.ErrNotFound
	}
	delete(m.subscriptions, id)
	return nil
}

func (m *MemoryStore) GetMetaModel(_ context.Context) (domain.MetaModel, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	mm := m.metaModel
	mm.CapabilityLevels = m.sortedLevelsLocked()
	mm.ElementTypes = m.sortedElementTypesLocked()
	mm.Attributes = m.sortedAttributesLocked()
	mm.AttributeSets = m.sortedAttributeSetsLocked()
	return mm, nil
}

func (m *MemoryStore) sortedElementTypesLocked() []domain.ElementType {
	out := make([]domain.ElementType, 0, len(m.elementTypes))
	for _, et := range m.elementTypes {
		out = append(out, et)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].MetaTypeKey == out[j].MetaTypeKey {
			return out[i].Label < out[j].Label
		}
		return out[i].MetaTypeKey < out[j].MetaTypeKey
	})
	return out
}

func (m *MemoryStore) sortedAttributeSetsLocked() []domain.AttributeSet {
	out := make([]domain.AttributeSet, 0, len(m.attributeSets))
	for _, s := range m.attributeSets {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out
}

func (m *MemoryStore) sortedLevelsLocked() []domain.CapabilityLevel {
	out := make([]domain.CapabilityLevel, 0, len(m.capabilityLevels))
	for _, l := range m.capabilityLevels {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LevelNumber < out[j].LevelNumber })
	return out
}

func (m *MemoryStore) sortedAttributesLocked() []domain.AttributeDefinition {
	out := make([]domain.AttributeDefinition, 0, len(m.attributes))
	for _, a := range m.attributes {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func (m *MemoryStore) ListCapabilityLevels(_ context.Context) ([]domain.CapabilityLevel, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.sortedLevelsLocked(), nil
}

func (m *MemoryStore) UpsertCapabilityLevel(_ context.Context, lvl domain.CapabilityLevel) (domain.CapabilityLevel, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if lvl.LevelNumber < 1 {
		return domain.CapabilityLevel{}, fmt.Errorf("%w: level_number must be >= 1", domain.ErrValidation)
	}
	if strings.TrimSpace(lvl.Name) == "" {
		lvl.Name = fmt.Sprintf("Level %d", lvl.LevelNumber)
	}
	if lvl.ColorToken == "" {
		lvl.ColorToken = "info"
	}
	now := time.Now().UTC()
	if existing, ok := m.capabilityLevels[lvl.LevelNumber]; ok {
		lvl.CreatedAt = existing.CreatedAt
	} else {
		lvl.CreatedAt = now
	}
	lvl.UpdatedAt = now
	m.capabilityLevels[lvl.LevelNumber] = lvl
	return lvl, nil
}

func (m *MemoryStore) DeleteCapabilityLevel(_ context.Context, levelNumber int) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.capabilityLevels[levelNumber]; !ok {
		return domain.ErrNotFound
	}
	for _, c := range m.components {
		if c.DeletedAt == nil && c.Type == "Capability" && ExtractLevelNumber(c) == levelNumber {
			return fmt.Errorf("%w: level %d is still assigned to capability %q", domain.ErrValidation, levelNumber, c.Name)
		}
	}
	delete(m.capabilityLevels, levelNumber)
	return nil
}

func (m *MemoryStore) ReorderCapabilityLevels(_ context.Context, order []int) ([]domain.CapabilityLevel, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	current := m.sortedLevelsLocked()
	if len(order) != len(current) {
		return nil, fmt.Errorf("%w: order must include all %d configured levels", domain.ErrValidation, len(current))
	}

	oldToNew := make(map[int]int, len(order))
	newLevels := make(map[int]domain.CapabilityLevel, len(order))
	seen := make(map[int]bool, len(order))
	now := time.Now().UTC()

	for idx, oldNum := range order {
		if seen[oldNum] {
			return nil, fmt.Errorf("%w: duplicate level %d in order", domain.ErrValidation, oldNum)
		}
		orig, ok := m.capabilityLevels[oldNum]
		if !ok {
			return nil, fmt.Errorf("%w: unknown capability level %d", domain.ErrValidation, oldNum)
		}
		seen[oldNum] = true
		newNum := current[idx].LevelNumber
		oldToNew[oldNum] = newNum
		orig.LevelNumber = newNum
		orig.UpdatedAt = now
		newLevels[newNum] = orig
	}

	m.capabilityLevels = newLevels

	// Remap attributes.level_number on existing Capability components consistently
	for id, c := range m.components {
		if c.DeletedAt == nil && c.Type == "Capability" {
			if oldLvl := ExtractLevelNumber(c); oldLvl > 0 {
				if mapped, ok := oldToNew[oldLvl]; ok && mapped != oldLvl {
					if c.Attributes == nil {
						c.Attributes = map[string]any{}
					}
					c.Attributes["level_number"] = mapped
					m.components[id] = c
				}
			}
		}
	}

	return m.sortedLevelsLocked(), nil
}

func (m *MemoryStore) ListAttributes(_ context.Context) ([]domain.AttributeDefinition, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.sortedAttributesLocked(), nil
}

func (m *MemoryStore) GetAttribute(_ context.Context, id string) (domain.AttributeDefinition, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a, ok := m.attributes[id]
	if !ok {
		return domain.AttributeDefinition{}, domain.ErrNotFound
	}
	return a, nil
}

func (m *MemoryStore) CreateAttribute(_ context.Context, def domain.AttributeDefinition) (domain.AttributeDefinition, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := ValidateAttributeDefinition(def); err != nil {
		return domain.AttributeDefinition{}, err
	}
	for _, existing := range m.attributes {
		if existing.Key == def.Key {
			return domain.AttributeDefinition{}, fmt.Errorf("%w: attribute key %q already exists", domain.ErrValidation, def.Key)
		}
	}
	now := time.Now().UTC()
	if def.ID == "" {
		def.ID = uuid.NewString()
	}
	def.IsHeatmapEligible = IsHeatmapEligibleType(def.FieldType)
	if def.Options == nil {
		def.Options = []domain.AttributeOption{}
	}
	for i := range def.Assignments {
		def.Assignments[i].AttributeID = def.ID
		if def.Assignments[i].Section == "" {
			def.Assignments[i].Section = "General"
		}
	}
	def.CreatedAt = now
	def.UpdatedAt = now
	m.attributes[def.ID] = def
	return def, nil
}

func (m *MemoryStore) UpdateAttribute(_ context.Context, def domain.AttributeDefinition) (domain.AttributeDefinition, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.attributes[def.ID]
	if !ok {
		return domain.AttributeDefinition{}, domain.ErrNotFound
	}
	if err := ValidateAttributeDefinition(def); err != nil {
		return domain.AttributeDefinition{}, err
	}
	def.IsHeatmapEligible = IsHeatmapEligibleType(def.FieldType)
	if def.Options == nil {
		def.Options = []domain.AttributeOption{}
	}
	for i := range def.Assignments {
		def.Assignments[i].AttributeID = def.ID
		if def.Assignments[i].Section == "" {
			def.Assignments[i].Section = "General"
		}
	}
	def.CreatedAt = existing.CreatedAt
	def.UpdatedAt = time.Now().UTC()
	m.attributes[def.ID] = def
	return def, nil
}

func (m *MemoryStore) DeleteAttribute(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.attributes[id]; !ok {
		return domain.ErrNotFound
	}
	delete(m.attributes, id)
	return nil
}

func (m *MemoryStore) ListElementTypes(_ context.Context) ([]domain.ElementType, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.sortedElementTypesLocked(), nil
}

func (m *MemoryStore) CreateElementType(_ context.Context, et domain.ElementType) (domain.ElementType, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.validTypes[et.MetaTypeKey]; !ok {
		return domain.ElementType{}, fmt.Errorf("%w: unknown meta_type_key %q", domain.ErrValidation, et.MetaTypeKey)
	}
	if strings.TrimSpace(et.Key) == "" || strings.TrimSpace(et.Label) == "" {
		return domain.ElementType{}, fmt.Errorf("%w: key and label are required", domain.ErrValidation)
	}
	for _, existing := range m.elementTypes {
		if existing.MetaTypeKey == et.MetaTypeKey && existing.Key == et.Key {
			return domain.ElementType{}, fmt.Errorf("%w: element type %q already exists for %s", domain.ErrValidation, et.Key, et.MetaTypeKey)
		}
	}
	if et.ID == "" {
		et.ID = uuid.NewString()
	}
	if et.ColorToken == "" {
		et.ColorToken = "info"
	}
	now := time.Now().UTC()
	et.CreatedAt = now
	et.UpdatedAt = now
	m.elementTypes[et.ID] = et
	return et, nil
}

func (m *MemoryStore) UpdateElementType(_ context.Context, et domain.ElementType) (domain.ElementType, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.elementTypes[et.ID]
	if !ok {
		return domain.ElementType{}, domain.ErrNotFound
	}
	if strings.TrimSpace(et.Key) == "" || strings.TrimSpace(et.Label) == "" {
		return domain.ElementType{}, fmt.Errorf("%w: key and label are required", domain.ErrValidation)
	}
	if et.ColorToken == "" {
		et.ColorToken = "info"
	}
	et.CreatedAt = existing.CreatedAt
	et.UpdatedAt = time.Now().UTC()
	m.elementTypes[et.ID] = et
	return et, nil
}

func (m *MemoryStore) DeleteElementType(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.elementTypes[id]; !ok {
		return domain.ErrNotFound
	}
	for _, c := range m.components {
		if c.DeletedAt == nil && c.ElementTypeID != nil && *c.ElementTypeID == id {
			return fmt.Errorf("%w: element type is still assigned to %q", domain.ErrValidation, c.Name)
		}
	}
	delete(m.elementTypes, id)
	return nil
}

func (m *MemoryStore) ListAttributeSets(_ context.Context) ([]domain.AttributeSet, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.sortedAttributeSetsLocked(), nil
}

func (m *MemoryStore) CreateAttributeSet(_ context.Context, set domain.AttributeSet) (domain.AttributeSet, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if strings.TrimSpace(set.Key) == "" || strings.TrimSpace(set.Label) == "" {
		return domain.AttributeSet{}, fmt.Errorf("%w: key and label are required", domain.ErrValidation)
	}
	for _, existing := range m.attributeSets {
		if existing.Key == set.Key {
			return domain.AttributeSet{}, fmt.Errorf("%w: attribute set %q already exists", domain.ErrValidation, set.Key)
		}
	}
	if set.ID == "" {
		set.ID = uuid.NewString()
	}
	if set.Items == nil {
		set.Items = []domain.AttributeSetItem{}
	}
	if set.Bindings == nil {
		set.Bindings = []domain.AttributeSetBinding{}
	}
	now := time.Now().UTC()
	set.CreatedAt = now
	set.UpdatedAt = now
	m.attributeSets[set.ID] = set
	return set, nil
}

func (m *MemoryStore) UpdateAttributeSet(_ context.Context, set domain.AttributeSet) (domain.AttributeSet, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.attributeSets[set.ID]
	if !ok {
		return domain.AttributeSet{}, domain.ErrNotFound
	}
	if strings.TrimSpace(set.Key) == "" || strings.TrimSpace(set.Label) == "" {
		return domain.AttributeSet{}, fmt.Errorf("%w: key and label are required", domain.ErrValidation)
	}
	if set.Items == nil {
		set.Items = []domain.AttributeSetItem{}
	}
	if set.Bindings == nil {
		set.Bindings = []domain.AttributeSetBinding{}
	}
	set.CreatedAt = existing.CreatedAt
	set.UpdatedAt = time.Now().UTC()
	m.attributeSets[set.ID] = set
	return set, nil
}

func (m *MemoryStore) DeleteAttributeSet(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.attributeSets[id]; !ok {
		return domain.ErrNotFound
	}
	delete(m.attributeSets, id)
	return nil
}

func (m *MemoryStore) ListComponents(_ context.Context, filter domain.ComponentFilter) (domain.ComponentPage, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	q := strings.ToLower(strings.TrimSpace(filter.Query))
	matched := make([]domain.Component, 0, len(m.components))
	for _, c := range m.components {
		if c.DeletedAt != nil {
			continue
		}
		if filter.Type != "" && c.Type != filter.Type {
			continue
		}
		if filter.LifecyclePhase != "" && string(c.LifecyclePhase) != filter.LifecyclePhase {
			continue
		}
		if filter.Tag != "" && !slices.Contains(c.Tags, filter.Tag) {
			continue
		}
		if q != "" {
			haystack := strings.ToLower(c.Name + " " + c.Description + " " + c.Type)
			if !strings.Contains(haystack, q) {
				continue
			}
		}
		matched = append(matched, m.enrichComponentLocked(cloneComponent(c), time.Now().UTC()))
	}

	etLabels := m.elementTypeLabelsLocked()
	SortComponents(matched, etLabels, filter.SortBy, filter.SortDir)

	return SliceComponentPage(matched, filter.Cursor, filter.Limit, filter.Offset), nil
}

func (m *MemoryStore) QueryComponents(_ context.Context, req domain.ComponentQueryRequest) (domain.ComponentPage, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var rolledBOMs map[domain.ComponentID][]domain.BOMEntry
	if HasBOMRules(req.Filter) {
		allComps, activeRels := m.activeGraphLocked()
		rolledBOMs = CollectRolledUpBOMs(allComps, activeRels, m.bomEntries)
	}

	now := time.Now().UTC()
	q := strings.ToLower(strings.TrimSpace(req.Query))
	matched := make([]domain.Component, 0, len(m.components))
	for _, c := range m.components {
		if c.DeletedAt != nil {
			continue
		}
		enriched := m.enrichComponentLocked(cloneComponent(c), now)
		if q != "" {
			haystack := strings.ToLower(enriched.Name + " " + enriched.Description + " " + enriched.Type)
			if !strings.Contains(haystack, q) {
				continue
			}
		}
		if HasBOMRules(req.Filter) {
			if !MatchesFilterWithBOM(enriched, req.Filter, rolledBOMs[enriched.ID]) {
				continue
			}
		} else if !MatchesFilter(enriched, req.Filter) {
			continue
		}
		matched = append(matched, enriched)
	}

	etLabels := m.elementTypeLabelsLocked()
	SortComponents(matched, etLabels, req.SortBy, req.SortDir)

	return SliceComponentPage(matched, req.Cursor, req.Limit, req.Offset), nil
}

func (m *MemoryStore) ListSavedFilters(_ context.Context, scope string, userID domain.UserID) ([]domain.SavedFilter, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]domain.SavedFilter, 0)
	for _, sf := range m.savedFilters {
		if scope != "" && sf.Scope != scope {
			continue
		}
		if !sf.IsShared && sf.OwnerUserID != userID {
			continue
		}
		out = append(out, sf)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

func (m *MemoryStore) SaveFilter(_ context.Context, sf domain.SavedFilter) (domain.SavedFilter, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if strings.TrimSpace(sf.Name) == "" {
		return domain.SavedFilter{}, fmt.Errorf("%w: filter name is required", domain.ErrValidation)
	}
	if sf.Scope != "inventory" && sf.Scope != "capabilities" {
		sf.Scope = "inventory"
	}
	now := time.Now().UTC()
	if sf.ID == "" {
		sf.ID = uuid.NewString()
		sf.CreatedAt = now
	} else if existing, ok := m.savedFilters[sf.ID]; ok {
		sf.CreatedAt = existing.CreatedAt
	} else {
		sf.CreatedAt = now
	}
	sf.UpdatedAt = now
	m.savedFilters[sf.ID] = sf
	return sf, nil
}

func (m *MemoryStore) DeleteSavedFilter(_ context.Context, id string, userID domain.UserID, isAdmin bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.savedFilters[id]
	if !ok {
		return domain.ErrNotFound
	}
	if !isAdmin && existing.OwnerUserID != userID {
		return domain.ErrForbidden
	}
	delete(m.savedFilters, id)
	return nil
}

func (m *MemoryStore) elementTypeLabelsLocked() map[string]string {
	out := make(map[string]string, len(m.elementTypes))
	for id, et := range m.elementTypes {
		out[id] = et.Label
	}
	return out
}

func (m *MemoryStore) QueryComponentTree(_ context.Context, req domain.ComponentTreeRequest) (domain.ComponentTreePage, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	allComps := make([]domain.Component, 0, len(m.components))
	compByID := make(map[domain.ComponentID]domain.Component, len(m.components))
	for _, c := range m.components {
		if c.DeletedAt == nil {
			cp := m.enrichComponentLocked(cloneComponent(c), time.Now().UTC())
			allComps = append(allComps, cp)
			compByID[cp.ID] = cp
		}
	}
	activeRels := make([]domain.Relation, 0, len(m.relations))
	for _, r := range m.relations {
		if r.DeletedAt == nil {
			activeRels = append(activeRels, r)
		}
	}

	var rolledBOMs map[domain.ComponentID][]domain.BOMEntry
	if HasBOMRules(req.Filter) {
		rolledBOMs = CollectRolledUpBOMs(allComps, activeRels, m.bomEntries)
	}

	return buildTreePage(allComps, compByID, activeRels, m.elementTypeLabelsLocked(), rolledBOMs, req), nil
}

func (m *MemoryStore) activeGraphLocked() ([]domain.Component, []domain.Relation) {
	allComps := make([]domain.Component, 0, len(m.components))
	for _, c := range m.components {
		if c.DeletedAt == nil {
			allComps = append(allComps, cloneComponent(c))
		}
	}
	activeRels := make([]domain.Relation, 0, len(m.relations))
	for _, r := range m.relations {
		if r.DeletedAt == nil {
			activeRels = append(activeRels, r)
		}
	}
	return allComps, activeRels
}

func (m *MemoryStore) ListBOMEntries(_ context.Context, componentID domain.ComponentID, includeChildren bool) ([]domain.BOMEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	c, ok := m.components[componentID]
	if !ok || c.DeletedAt != nil {
		return nil, domain.ErrNotFound
	}
	if includeChildren {
		allComps, activeRels := m.activeGraphLocked()
		rolled := CollectRolledUpBOMs(allComps, activeRels, m.bomEntries)
		out := rolled[componentID]
		if out == nil {
			return []domain.BOMEntry{}, nil
		}
		return out, nil
	}
	out := make([]domain.BOMEntry, 0, len(m.bomEntries[componentID]))
	for _, e := range m.bomEntries[componentID] {
		e.SourceComponentID = componentID
		e.SourceComponentName = c.Name
		out = append(out, e)
	}
	return out, nil
}

func (m *MemoryStore) AddBOMEntry(_ context.Context, entry domain.BOMEntry) (domain.BOMEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	c, ok := m.components[entry.ComponentID]
	if !ok || c.DeletedAt != nil {
		return domain.BOMEntry{}, domain.ErrNotFound
	}
	if strings.TrimSpace(entry.Name) == "" || strings.TrimSpace(entry.Version) == "" {
		return domain.BOMEntry{}, fmt.Errorf("%w: name and version are required", domain.ErrValidation)
	}
	if entry.ID == "" {
		entry.ID = uuid.NewString()
	}
	if entry.PackageType == "" {
		entry.PackageType = "library"
	}
	if entry.Source == "" {
		entry.Source = "manual"
	}
	now := time.Now().UTC()
	entry.CreatedAt = now
	entry.UpdatedAt = now
	entry.SourceComponentID = entry.ComponentID
	entry.SourceComponentName = c.Name
	m.bomEntries[entry.ComponentID] = append(m.bomEntries[entry.ComponentID], entry)
	return entry, nil
}

func (m *MemoryStore) DeleteBOMEntry(_ context.Context, componentID domain.ComponentID, entryID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	list := m.bomEntries[componentID]
	for i, e := range list {
		if e.ID == entryID {
			m.bomEntries[componentID] = append(list[:i], list[i+1:]...)
			return nil
		}
	}
	return domain.ErrNotFound
}

func (m *MemoryStore) ImportBOMEntries(_ context.Context, componentID domain.ComponentID, entries []domain.BOMEntry, mode string) ([]domain.BOMEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	c, ok := m.components[componentID]
	if !ok || c.DeletedAt != nil {
		return nil, domain.ErrNotFound
	}
	now := time.Now().UTC()
	prepared := make([]domain.BOMEntry, 0, len(entries))
	for _, e := range entries {
		if strings.TrimSpace(e.Name) == "" {
			continue
		}
		if e.ID == "" {
			e.ID = uuid.NewString()
		}
		e.ComponentID = componentID
		if e.PackageType == "" {
			e.PackageType = "library"
		}
		if e.Source == "" {
			e.Source = "manual"
		}
		e.CreatedAt = now
		e.UpdatedAt = now
		e.SourceComponentID = componentID
		e.SourceComponentName = c.Name
		prepared = append(prepared, e)
	}
	if strings.EqualFold(mode, "merge") {
		m.bomEntries[componentID] = append(m.bomEntries[componentID], prepared...)
	} else {
		m.bomEntries[componentID] = prepared
	}
	return m.bomEntries[componentID], nil
}

func (m *MemoryStore) ListCSVTemplates(_ context.Context) ([]domain.CSVImportTemplate, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]domain.CSVImportTemplate, 0, len(m.csvTemplates))
	for _, t := range m.csvTemplates {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (m *MemoryStore) SaveCSVTemplate(_ context.Context, tpl domain.CSVImportTemplate) (domain.CSVImportTemplate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if strings.TrimSpace(tpl.Name) == "" {
		return domain.CSVImportTemplate{}, fmt.Errorf("%w: template name is required", domain.ErrValidation)
	}
	now := time.Now().UTC()
	if tpl.ID == "" {
		tpl.ID = uuid.NewString()
		tpl.CreatedAt = now
	} else if ex, ok := m.csvTemplates[tpl.ID]; ok {
		tpl.CreatedAt = ex.CreatedAt
	} else {
		tpl.CreatedAt = now
	}
	tpl.UpdatedAt = now
	m.csvTemplates[tpl.ID] = tpl
	return tpl, nil
}

func (m *MemoryStore) DeleteCSVTemplate(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.csvTemplates[id]; !ok {
		return domain.ErrNotFound
	}
	delete(m.csvTemplates, id)
	return nil
}

func (m *MemoryStore) GetInventoryColumns(_ context.Context, userID domain.UserID) (domain.InventoryColumnConfig, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if userID != "" {
		if custom, ok := m.userColumns[userID]; ok {
			custom.IsCustom = true
			return custom, nil
		}
	}
	def := m.globalColumns
	def.IsCustom = false
	return def, nil
}

func (m *MemoryStore) SaveInventoryColumns(_ context.Context, userID domain.UserID, cfg domain.InventoryColumnConfig) (domain.InventoryColumnConfig, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(cfg.Columns) == 0 {
		return domain.InventoryColumnConfig{}, fmt.Errorf("%w: at least one column is required", domain.ErrValidation)
	}
	if cfg.DefaultSortBy == "" {
		cfg.DefaultSortBy = "updated_at"
	}
	if cfg.DefaultSortDir != "asc" && cfg.DefaultSortDir != "desc" {
		cfg.DefaultSortDir = "desc"
	}
	cfg.UpdatedAt = time.Now().UTC()
	if userID == "" {
		cfg.IsCustom = false
		m.globalColumns = cfg
	} else {
		cfg.IsCustom = true
		m.userColumns[userID] = cfg
	}
	return cfg, nil
}

func (m *MemoryStore) DeleteUserInventoryColumns(_ context.Context, userID domain.UserID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.userColumns, userID)
	return nil
}

func (m *MemoryStore) GetComponent(_ context.Context, id domain.ComponentID) (domain.Component, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	c, ok := m.components[id]
	if !ok || c.DeletedAt != nil {
		return domain.Component{}, domain.ErrNotFound
	}
	return m.enrichComponentLocked(cloneComponent(c), time.Now().UTC()), nil
}

func (m *MemoryStore) CreateComponent(_ context.Context, comp domain.Component, changedBy, reason string) (domain.Component, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.validTypes[comp.Type]; !ok {
		return domain.Component{}, fmt.Errorf("%w: unknown component type %q", domain.ErrValidation, comp.Type)
	}
	if strings.TrimSpace(comp.Name) == "" {
		return domain.Component{}, fmt.Errorf("%w: name is required", domain.ErrValidation)
	}
	if err := m.validateCapabilityLevelLocked(comp); err != nil {
		return domain.Component{}, err
	}
	if err := ValidateElementType(comp.Type, comp.ElementTypeID, ExtractLevelNumber(comp), m.sortedElementTypesLocked()); err != nil {
		return domain.Component{}, err
	}
	if err := ValidateComponentAttributes(comp.Type, comp.ElementTypeID, comp.Attributes, m.sortedAttributesLocked(), m.sortedAttributeSetsLocked()); err != nil {
		return domain.Component{}, err
	}

	now := time.Now().UTC()
	if comp.ID == "" {
		comp.ID = domain.ComponentID(uuid.NewString())
	}
	if comp.LifecyclePhase == "" {
		comp.LifecyclePhase = domain.LifecycleActive
	}
	if err := domain.CheckLifecycleDates(nil, comp.LifecycleDates); err != nil {
		return domain.Component{}, err
	}
	if comp.LifecycleDates == nil {
		comp.LifecycleDates = map[string]string{}
	}
	if comp.Tags == nil {
		comp.Tags = []string{}
	}
	if comp.Attributes == nil {
		comp.Attributes = map[string]any{}
	}
	if comp.OwnerUserID != nil && *comp.OwnerUserID != "" {
		if err := m.checkAssignableLocked("owner_user_id", *comp.OwnerUserID); err != nil {
			return domain.Component{}, err
		}
	} else {
		comp.OwnerUserID = nil
	}
	if err := m.checkOwnerTeamLocked(comp.OwnerTeamID, nil); err != nil {
		return domain.Component{}, err
	}
	if domain.IsQualitySealEligible(comp.Type) {
		comp.QualitySealStatus = domain.QualitySealUnverified
	} else {
		comp.QualitySealStatus = ""
	}
	comp.QualitySealConfirmedAt = nil
	comp.QualitySealConfirmedBy = nil
	comp.QualitySealExpiresAt = nil
	comp.QualitySealReminderSentAt = nil
	comp.Version = 1
	comp.CreatedAt = now
	comp.UpdatedAt = now
	comp.DeletedAt = nil

	stored := cloneComponent(comp)
	m.components[stored.ID] = stored
	m.componentVersions[stored.ID] = append(m.componentVersions[stored.ID], domain.ComponentVersion{
		EntityID:     stored.ID,
		Version:      stored.Version,
		Snapshot:     cloneComponent(stored),
		ChangedBy:    changedBy,
		ChangedAt:    now,
		ChangeReason: defaultReason(reason, "created"),
	})

	return m.enrichComponentLocked(cloneComponent(stored), now), nil
}

func (m *MemoryStore) UpdateComponent(_ context.Context, comp domain.Component, expectedVersion int64, changedBy, reason string) (domain.Component, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.components[comp.ID]
	if !ok || existing.DeletedAt != nil {
		return domain.Component{}, domain.ErrNotFound
	}
	if expectedVersion > 0 && existing.Version != expectedVersion {
		return domain.Component{}, fmt.Errorf("%w: expected version %d, current is %d", domain.ErrVersionConflict, expectedVersion, existing.Version)
	}
	if comp.Type != "" {
		if _, valid := m.validTypes[comp.Type]; !valid {
			return domain.Component{}, fmt.Errorf("%w: unknown component type %q", domain.ErrValidation, comp.Type)
		}
		existing.Type = comp.Type
	}
	if strings.TrimSpace(comp.Name) != "" {
		existing.Name = comp.Name
	}
	existing.Description = comp.Description
	existing.ParentID = comp.ParentID
	if err := m.checkOwnerTeamLocked(comp.OwnerTeamID, existing.OwnerTeamID); err != nil {
		return domain.Component{}, err
	}
	existing.OwnerTeamID = comp.OwnerTeamID
	if comp.OwnerUserID != nil && *comp.OwnerUserID != "" {
		// An inactive owner may stay, but cannot be newly assigned.
		if existing.OwnerUserID == nil || *existing.OwnerUserID != *comp.OwnerUserID {
			if err := m.checkAssignableLocked("owner_user_id", *comp.OwnerUserID); err != nil {
				return domain.Component{}, err
			}
		}
		uid := *comp.OwnerUserID
		existing.OwnerUserID = &uid
	} else {
		existing.OwnerUserID = nil
		if domain.IsQualitySealEligible(existing.Type) {
			existing.QualitySealStatus = domain.QualitySealUnverified
			existing.QualitySealConfirmedAt = nil
			existing.QualitySealConfirmedBy = nil
			existing.QualitySealExpiresAt = nil
			existing.QualitySealReminderSentAt = nil
		}
	}
	if comp.LifecyclePhase != "" {
		existing.LifecyclePhase = comp.LifecyclePhase
	}
	if comp.LifecycleDates != nil {
		if err := domain.CheckLifecycleDates(existing.LifecycleDates, comp.LifecycleDates); err != nil {
			return domain.Component{}, err
		}
		existing.LifecycleDates = comp.LifecycleDates
	}
	if comp.Tags != nil {
		existing.Tags = comp.Tags
	}
	if comp.ElementTypeID != nil {
		existing.ElementTypeID = comp.ElementTypeID
	}
	if comp.Attributes != nil {
		existing.Attributes = comp.Attributes
	}
	if err := m.validateCapabilityLevelLocked(existing); err != nil {
		return domain.Component{}, err
	}
	if err := ValidateElementType(existing.Type, existing.ElementTypeID, ExtractLevelNumber(existing), m.sortedElementTypesLocked()); err != nil {
		return domain.Component{}, err
	}
	if err := ValidateComponentAttributes(existing.Type, existing.ElementTypeID, existing.Attributes, m.sortedAttributesLocked(), m.sortedAttributeSetsLocked()); err != nil {
		return domain.Component{}, err
	}

	now := time.Now().UTC()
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
		ChangeReason: defaultReason(reason, "updated"),
	})

	return m.enrichComponentLocked(cloneComponent(stored), now), nil
}

func (m *MemoryStore) DeleteComponent(_ context.Context, id domain.ComponentID, expectedVersion int64, changedBy, reason string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.components[id]
	if !ok || existing.DeletedAt != nil {
		return domain.ErrNotFound
	}
	if expectedVersion > 0 && existing.Version != expectedVersion {
		return fmt.Errorf("%w: expected version %d, current is %d", domain.ErrVersionConflict, expectedVersion, existing.Version)
	}

	now := time.Now().UTC()
	existing.Version++
	existing.DeletedAt = &now
	existing.UpdatedAt = now
	m.components[id] = existing
	m.componentVersions[id] = append(m.componentVersions[id], domain.ComponentVersion{
		EntityID:     id,
		Version:      existing.Version,
		Snapshot:     cloneComponent(existing),
		ChangedBy:    changedBy,
		ChangedAt:    now,
		ChangeReason: defaultReason(reason, "deleted"),
	})
	return nil
}

func (m *MemoryStore) ListComponentVersions(_ context.Context, id domain.ComponentID) ([]domain.ComponentVersion, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	versions, ok := m.componentVersions[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	out := make([]domain.ComponentVersion, len(versions))
	for i := range versions {
		out[len(versions)-1-i] = versions[i]
	}
	return out, nil
}

func (m *MemoryStore) ListRelations(_ context.Context, componentID domain.ComponentID) ([]domain.Relation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]domain.Relation, 0)
	for _, r := range m.relations {
		if r.DeletedAt != nil {
			continue
		}
		if componentID != "" && r.SourceID != componentID && r.TargetID != componentID {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (m *MemoryStore) CreateRelation(_ context.Context, rel domain.Relation, changedBy, reason string) (domain.Relation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if rel.SourceID == rel.TargetID {
		return domain.Relation{}, fmt.Errorf("%w: cannot link a component to itself", domain.ErrValidation)
	}

	var metaRel *domain.MetaRelationType
	for i := range m.metaModel.RelationTypes {
		if m.metaModel.RelationTypes[i].Key == rel.RelationType {
			metaRel = &m.metaModel.RelationTypes[i]
			break
		}
	}
	if metaRel == nil {
		return domain.Relation{}, fmt.Errorf("%w: unknown relation type %q", domain.ErrValidation, rel.RelationType)
	}

	src, ok := m.components[rel.SourceID]
	if !ok || src.DeletedAt != nil {
		return domain.Relation{}, fmt.Errorf("%w: source component not found", domain.ErrValidation)
	}
	tgt, ok := m.components[rel.TargetID]
	if !ok || tgt.DeletedAt != nil {
		return domain.Relation{}, fmt.Errorf("%w: target component not found", domain.ErrValidation)
	}

	if !slices.Contains(metaRel.SourceTypes, src.Type) {
		return domain.Relation{}, fmt.Errorf("%w: relation %s does not allow source type %s", domain.ErrValidation, rel.RelationType, src.Type)
	}
	if !slices.Contains(metaRel.TargetTypes, tgt.Type) {
		return domain.Relation{}, fmt.Errorf("%w: relation %s does not allow target type %s", domain.ErrValidation, rel.RelationType, tgt.Type)
	}

	for _, existing := range m.relations {
		if existing.DeletedAt == nil &&
			existing.SourceID == rel.SourceID &&
			existing.TargetID == rel.TargetID &&
			existing.RelationType == rel.RelationType {
			return domain.Relation{}, fmt.Errorf("%w: identical relation already exists", domain.ErrVersionConflict)
		}
	}

	now := time.Now().UTC()
	if rel.ID == "" {
		rel.ID = domain.RelationID(uuid.NewString())
	}
	if rel.Attributes == nil {
		rel.Attributes = map[string]any{}
	}
	rel.Version = 1
	rel.CreatedAt = now
	rel.UpdatedAt = now
	rel.DeletedAt = nil

	m.relations[rel.ID] = rel
	m.relationVersions[rel.ID] = append(m.relationVersions[rel.ID], domain.RelationVersion{
		EntityID:     rel.ID,
		Version:      rel.Version,
		Snapshot:     rel,
		ChangedBy:    changedBy,
		ChangedAt:    now,
		ChangeReason: defaultReason(reason, "created"),
	})
	return rel, nil
}

func (m *MemoryStore) DeleteRelation(_ context.Context, id domain.RelationID, changedBy, reason string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	existing, ok := m.relations[id]
	if !ok || existing.DeletedAt != nil {
		return domain.ErrNotFound
	}
	now := time.Now().UTC()
	existing.Version++
	existing.DeletedAt = &now
	existing.UpdatedAt = now
	m.relations[id] = existing
	m.relationVersions[id] = append(m.relationVersions[id], domain.RelationVersion{
		EntityID:     id,
		Version:      existing.Version,
		Snapshot:     existing,
		ChangedBy:    changedBy,
		ChangedAt:    now,
		ChangeReason: defaultReason(reason, "deleted"),
	})
	return nil
}

func (m *MemoryStore) ListDiagrams(_ context.Context) ([]domain.PinnedDiagram, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]domain.PinnedDiagram, 0, len(m.diagrams))
	for _, d := range m.diagrams {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

func (m *MemoryStore) GetDiagram(_ context.Context, id string) (domain.PinnedDiagram, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	d, ok := m.diagrams[id]
	if !ok {
		return domain.PinnedDiagram{}, domain.ErrNotFound
	}
	return d, nil
}

func (m *MemoryStore) SaveDiagram(_ context.Context, diag domain.PinnedDiagram) (domain.PinnedDiagram, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now().UTC()
	if diag.ID == "" {
		diag.ID = uuid.NewString()
		diag.Version = 1
		diag.CreatedAt = now
	} else if existing, ok := m.diagrams[diag.ID]; ok {
		diag.Version = existing.Version + 1
		diag.CreatedAt = existing.CreatedAt
	} else {
		diag.Version = 1
		diag.CreatedAt = now
	}
	if diag.Filters == nil {
		diag.Filters = map[string]any{}
	}
	if diag.Positions == nil {
		diag.Positions = map[string]domain.NodePosition{}
	}
	diag.UpdatedAt = now
	m.diagrams[diag.ID] = diag
	return diag, nil
}

func (m *MemoryStore) DeleteDiagram(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.diagrams[id]; !ok {
		return domain.ErrNotFound
	}
	delete(m.diagrams, id)
	return nil
}

func (m *MemoryStore) validateCapabilityLevelLocked(comp domain.Component) error {
	if comp.Type != "Capability" {
		return nil
	}
	lvl := ExtractLevelNumber(comp)
	if lvl == 0 {
		return nil
	}
	if _, ok := m.capabilityLevels[lvl]; !ok {
		return fmt.Errorf("%w: capability level %d is not configured", domain.ErrValidation, lvl)
	}
	if lvl == 1 && comp.ParentID != nil && *comp.ParentID != "" {
		return fmt.Errorf("%w: Level 1 capability cannot have a parent", domain.ErrValidation)
	}
	if lvl > 1 {
		if comp.ParentID == nil || *comp.ParentID == "" {
			return fmt.Errorf("%w: Level %d capability requires a Level %d parent", domain.ErrValidation, lvl, lvl-1)
		}
		parent, ok := m.components[*comp.ParentID]
		if !ok || parent.DeletedAt != nil {
			return fmt.Errorf("%w: parent capability not found", domain.ErrValidation)
		}
		parentLvl := ExtractLevelNumber(parent)
		if parentLvl != 0 && parentLvl != lvl-1 {
			return fmt.Errorf("%w: strict N-1 hierarchy violated: Level %d requires Level %d parent (got Level %d)", domain.ErrValidation, lvl, lvl-1, parentLvl)
		}
	}
	return nil
}

func cloneComponent(c domain.Component) domain.Component {
	cp := c
	if c.Tags != nil {
		cp.Tags = slices.Clone(c.Tags)
	}
	if c.LifecycleDates != nil {
		cp.LifecycleDates = make(map[string]string, len(c.LifecycleDates))
		for k, v := range c.LifecycleDates {
			cp.LifecycleDates[k] = v
		}
	}
	if c.Attributes != nil {
		cp.Attributes = make(map[string]any, len(c.Attributes))
		for k, v := range c.Attributes {
			cp.Attributes[k] = v
		}
	}
	return cp
}

func defaultReason(reason, fallback string) string {
	if strings.TrimSpace(reason) == "" {
		return fallback
	}
	return reason
}

func (m *MemoryStore) CreateAPIToken(_ context.Context, tok domain.APIToken) (domain.APIToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if strings.TrimSpace(tok.Name) == "" || strings.TrimSpace(tok.TokenHash) == "" {
		return domain.APIToken{}, fmt.Errorf("%w: token name and hash are required", domain.ErrValidation)
	}
	if tok.ID == "" {
		tok.ID = uuid.NewString()
	}
	if tok.CreatedAt.IsZero() {
		tok.CreatedAt = time.Now().UTC()
	}
	tok.Roles = slices.Clone(tok.Roles)
	m.apiTokens[tok.ID] = tok
	return tok, nil
}

func (m *MemoryStore) ListAPITokens(_ context.Context, ownerUserID domain.UserID, includeAll bool) ([]domain.APIToken, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]domain.APIToken, 0)
	for _, tok := range m.apiTokens {
		if !includeAll && tok.OwnerUserID != ownerUserID {
			continue
		}
		cp := tok
		cp.Roles = slices.Clone(tok.Roles)
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (m *MemoryStore) GetAPITokenByHash(_ context.Context, tokenHash string) (domain.APIToken, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, tok := range m.apiTokens {
		if tok.TokenHash == tokenHash {
			cp := tok
			cp.Roles = slices.Clone(tok.Roles)
			return cp, nil
		}
	}
	return domain.APIToken{}, fmt.Errorf("%w: api token not found", domain.ErrNotFound)
}

func (m *MemoryStore) TouchAPITokenLastUsed(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	tok, ok := m.apiTokens[id]
	if !ok {
		return nil
	}
	now := time.Now().UTC()
	tok.LastUsedAt = &now
	m.apiTokens[id] = tok
	return nil
}

func (m *MemoryStore) RevokeAPIToken(_ context.Context, id string, ownerUserID domain.UserID, isAdmin bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	tok, ok := m.apiTokens[id]
	if !ok {
		return fmt.Errorf("%w: api token not found", domain.ErrNotFound)
	}
	if !isAdmin && tok.OwnerUserID != ownerUserID {
		return fmt.Errorf("%w: cannot revoke another user's token", domain.ErrForbidden)
	}
	now := time.Now().UTC()
	tok.RevokedAt = &now
	m.apiTokens[id] = tok
	return nil
}
