// Package landscape calculates the landscape for a date and an optional scenario (SPEC-0025, ADR-0010).
package landscape

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

// Change is a planned change with its successors.
type Change struct {
	domain.PlannedChange
	Successors []domain.ComponentID
}

// Base is the live data that several models share.
type Base struct {
	Today      string
	Components map[domain.ComponentID]domain.Component
	Relations  []domain.Relation
	// Changes are all planned changes that are not done, also without effect.
	Changes []Change
	order   []domain.ComponentID
	now     time.Time
	next    string
}

// LoadBase reads the live landscape and all open planned changes.
func LoadBase(ctx context.Context, repo store.Repository, now time.Time) (*Base, error) {
	components, err := store.AllComponents(ctx, repo)
	if err != nil {
		return nil, err
	}
	b := &Base{Today: now.UTC().Format(time.DateOnly), next: now.UTC().AddDate(0, 0, 1).Format(time.DateOnly), now: now, Components: make(map[domain.ComponentID]domain.Component, len(components))}
	for _, c := range components {
		b.Components[c.ID] = c
		b.order = append(b.order, c.ID)
	}
	if b.Relations, err = repo.ListRelations(ctx, ""); err != nil {
		return nil, err
	}
	b.Changes, err = LoadChanges(ctx, repo, store.Where{"done_at": nil})
	return b, err
}

// LoadChanges reads planned changes with their successors, the earliest first.
func LoadChanges(ctx context.Context, repo store.RowStore, where store.Where) ([]Change, error) {
	rows, err := store.Rows[domain.PlannedChange](ctx, repo, where)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	successors, err := store.Rows[domain.ChangeSuccessor](ctx, repo, store.Where{"change_id": ids})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(successors, func(a, b domain.ChangeSuccessor) int { return cmp.Compare(a.Position, b.Position) })
	byChange := map[string][]domain.ComponentID{}
	for _, s := range successors {
		byChange[s.ChangeID] = append(byChange[s.ChangeID], s.Asset())
	}
	out := make([]Change, len(rows))
	for i, row := range rows {
		out[i] = Change{PlannedChange: row, Successors: byChange[row.ID]}
	}
	slices.SortFunc(out, func(a, b Change) int {
		return cmp.Or(cmp.Compare(a.EffectiveDate, b.EffectiveDate), a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// Options select the changes that take effect.
type Options struct {
	Initiatives bool
	ScenarioID  string
}

// Model is the live landscape with the planned changes in effect.
type Model struct {
	*Base
	// Assets include new ones of the scenario.
	Assets  map[domain.ComponentID]domain.Component
	Changes []Change
	order   []domain.ComponentID
	added   []domain.Relation
	removed map[domain.RelationID]string
	starts  map[domain.ComponentID]string
	ends    map[domain.ComponentID]string
	edits   map[domain.ComponentID][]Change
	spans   map[domain.ComponentID]span
	support []path
}

// InEffect reports whether an initiative exists and is not stopped.
func (b *Base) InEffect(id domain.ComponentID) bool {
	c, ok := b.Components[id]
	return ok && c.Type == domain.TypeInitiative && c.Text(domain.InitiativeStatus) != domain.InitiativeStopped
}

// Model applies planned changes to the live landscape.
func (b *Base) Model(opts Options) *Model {
	m := &Model{
		Base: b, Assets: b.Components, order: b.order,
		removed: map[domain.RelationID]string{}, starts: map[domain.ComponentID]string{},
		ends: map[domain.ComponentID]string{}, edits: map[domain.ComponentID][]Change{}, spans: map[domain.ComponentID]span{},
	}
	for _, ch := range b.Changes {
		live := opts.Initiatives && ch.InitiativeID != nil && b.InEffect(*ch.InitiativeID)
		own := opts.ScenarioID != "" && ch.ScenarioID != nil && *ch.ScenarioID == opts.ScenarioID
		if live || own {
			m.Changes = append(m.Changes, ch)
		}
	}
	for _, ch := range m.Changes {
		if ch.DraftKey == "" || ch.Kind != domain.ChangeIntroduce {
			continue
		}
		if len(m.Assets) == len(b.Components) {
			m.Assets, m.order = maps.Clone(b.Components), slices.Clone(b.order)
		}
		id := ch.Asset()
		m.Assets[id] = domain.Component{
			ID: id, Type: ch.Payload.Type, ElementTypeID: ch.Payload.ElementTypeID, ParentID: ch.Payload.ParentID,
			Name: ch.Payload.Name, Description: ch.Description, LifecyclePhase: domain.LifecyclePlan,
			LifecycleDates: map[string]string{}, Tags: []string{}, Attributes: withValues(nil, ch.Payload.Attributes),
			CreatedAt: ch.CreatedAt, UpdatedAt: ch.UpdatedAt,
		}
		m.order = append(m.order, id)
	}
	for _, ch := range m.Changes {
		m.apply(ch)
	}
	return m
}

func earliest(days map[domain.ComponentID]string, id domain.ComponentID, day string) {
	if old, ok := days[id]; !ok || day < old {
		days[id] = day
	}
}

func (m *Model) apply(ch Change) {
	id, day := ch.Asset(), ch.EffectiveDate
	switch ch.Kind {
	case domain.ChangeIntroduce:
		earliest(m.starts, id, day)
	case domain.ChangeReplace:
		earliest(m.ends, id, day)
		for _, s := range ch.Successors {
			earliest(m.starts, s, day)
		}
	case domain.ChangeRetire:
		earliest(m.ends, id, day)
	case domain.ChangeChange:
		m.edits[id] = append(m.edits[id], ch)
	}
	from, _ := time.Parse(time.DateOnly, max(day, m.tomorrow()))
	for i, r := range ch.Payload.AddRelations {
		m.added = append(m.added, domain.Relation{
			ID: domain.RelationID(ch.ID + ":" + strconv.Itoa(i)), SourceID: r.SourceID, TargetID: r.TargetID,
			RelationType: r.RelationType, Attributes: map[string]any{}, ValidFrom: &from, Version: 1,
		})
	}
	for _, r := range ch.Payload.RemoveRelations {
		if old, ok := m.removed[r]; !ok || day < old {
			m.removed[r] = day
		}
	}
}

func withValues(values, changes map[string]any) map[string]any {
	out := maps.Clone(values)
	if out == nil {
		out = map[string]any{}
	}
	for key, value := range changes {
		if value == nil {
			delete(out, key)
		} else {
			out[key] = value
		}
	}
	return out
}

// PhaseAt returns the effective phase of an asset. Until today it is the confirmed one.
func (m *Model) PhaseAt(id domain.ComponentID, day string) domain.LifecyclePhase {
	c := m.Assets[id]
	if day <= m.Today {
		return c.LifecyclePhase
	}
	rank := c.LifecyclePhase.Rank()
	for i := len(domain.LifecycleKeys) - 1; i > rank; i-- {
		if d := c.PhaseDate(i); d != "" && d <= day {
			rank = i
			break
		}
	}
	if start, ok := m.starts[id]; ok && start <= day {
		rank = max(rank, domain.LifecycleActive.Rank())
	}
	if end, ok := m.ends[id]; ok && end <= day {
		rank = domain.LifecycleEndOfLife.Rank()
	}
	return domain.PhaseOfRank(rank)
}

// AliveAt reports whether an asset is part of the landscape on a day.
func (m *Model) AliveAt(id domain.ComponentID, day string) bool {
	return m.spanOf(id).contains(max(day, m.Today))
}

// EndOf returns the day an asset is retired, or an empty string.
func (m *Model) EndOf(id domain.ComponentID) string {
	day := m.Assets[id].PhaseDate(domain.LifecycleEndOfLife.Rank())
	if end, ok := m.ends[id]; ok && (day == "" || end < day) {
		day = end
	}
	return day
}

// ComponentAt returns an asset as it is planned for a day.
func (m *Model) ComponentAt(id domain.ComponentID, day string) domain.Component {
	c := m.Assets[id]
	c.LifecyclePhase = m.PhaseAt(id, day)
	if day > m.Today {
		for _, ch := range m.edits[id] {
			if ch.EffectiveDate <= day && len(ch.Payload.Attributes) > 0 {
				c.Attributes = withValues(c.Attributes, ch.Payload.Attributes)
			}
		}
	}
	return c
}

// ComponentsAt returns all assets of the landscape on a day.
func (m *Model) ComponentsAt(day string) []domain.Component {
	out := make([]domain.Component, 0, len(m.order))
	for _, id := range m.order {
		if m.AliveAt(id, day) {
			out = append(out, m.ComponentAt(id, day))
		}
	}
	return out
}

func ofInitiative(relationType string) bool {
	return relationType == domain.RelImprovesCapability || relationType == domain.RelDependsOnInitiative
}

// RelationsAt returns the relations valid on a day. Their ends may be outside the landscape.
func (m *Model) RelationsAt(day string) []domain.Relation {
	at, _ := time.Parse(time.DateOnly, day)
	if day == m.Today {
		at = m.now
	}
	out := make([]domain.Relation, 0, len(m.Relations))
	for _, r := range m.Relations {
		if ofInitiative(r.RelationType) || !r.ValidAt(at) {
			continue
		}
		if end, ok := m.removed[r.ID]; ok && day > m.Today && end <= day {
			continue
		}
		out = append(out, r)
	}
	if day > m.Today {
		for _, r := range m.added {
			if r.ValidAt(at) {
				out = append(out, r)
			}
		}
	}
	return out
}

// Diff names the assets that differ from today.
type Diff struct {
	Added   []domain.ComponentID
	Changed []domain.ComponentID
	Retired []domain.ComponentID
}

// DiffAt compares the landscape of a day with today.
func (m *Model) DiffAt(day string) Diff {
	var d Diff
	for _, id := range m.order {
		if m.Assets[id].Type == domain.TypeInitiative {
			continue
		}
		before, after := m.AliveAt(id, m.Today), m.AliveAt(id, day)
		switch {
		case !before && after:
			d.Added = append(d.Added, id)
		case before && !after:
			d.Retired = append(d.Retired, id)
		case after:
			edited := slices.ContainsFunc(m.edits[id], func(ch Change) bool { return ch.EffectiveDate <= day })
			if edited || m.PhaseAt(id, day) != m.PhaseAt(id, m.Today) {
				d.Changed = append(d.Changed, id)
			}
		}
	}
	return d
}

// Segment is a period in one phase. An empty start or end is unknown or open.
type Segment struct {
	Phase domain.LifecyclePhase `json:"phase"`
	From  string                `json:"from"`
	To    string                `json:"to"`
}

// Segments returns the phases of an asset over time. The past follows from its dates only.
func (m *Model) Segments(id domain.ComponentID) []Segment {
	c := m.Assets[id]
	days := map[string]bool{m.Today: true}
	pastRank := -1
	for i := range domain.LifecycleKeys {
		if d := c.PhaseDate(i); d != "" {
			days[d] = true
		}
	}
	for _, day := range []string{m.starts[id], m.ends[id]} {
		if day > m.Today {
			days[day] = true
		}
	}
	if next := m.tomorrow(); m.PhaseAt(id, next) != c.LifecyclePhase {
		days[next] = true
	}
	var out []Segment
	add := func(phase domain.LifecyclePhase, from string) {
		if n := len(out); n > 0 {
			if out[n-1].Phase == phase {
				return
			}
			out[n-1].To = from
		}
		out = append(out, Segment{Phase: phase, From: from})
	}
	for _, day := range slices.Sorted(maps.Keys(days)) {
		if day >= m.Today {
			phase := m.PhaseAt(id, day)
			from := day
			if day == m.Today && len(out) == 0 {
				from = ""
			}
			add(phase, from)
			continue
		}
		for i := range domain.LifecycleKeys {
			if c.PhaseDate(i) == day && i <= c.LifecyclePhase.Rank() {
				pastRank = max(pastRank, i)
			}
		}
		if pastRank >= 0 {
			add(domain.PhaseOfRank(pastRank), day)
		}
	}
	return out
}

func (m *Model) tomorrow() string { return m.next }

// Order returns the IDs of all assets sorted by name, new ones of a scenario last.
func (m *Model) Order() []domain.ComponentID { return m.order }

// Now returns the point in time the model was loaded for.
func (b *Base) Now() time.Time { return b.now }
