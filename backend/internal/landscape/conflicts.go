package landscape

import (
	"cmp"
	"slices"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// Kinds of conflicts.
const (
	ConflictDependency = "dependency"
	ConflictCapability = "capability"
	ConflictSuccessor  = "successor"
	ConflictInitiative = "initiative"
)

// Conflict is a contradiction in the plan. Asset is affected by Other from Date on.
type Conflict struct {
	Kind  string
	Date  string
	Asset domain.ComponentID
	Other domain.ComponentID
}

// Conflicts checks the plan of the coming time.
func (m *Model) Conflicts() []Conflict {
	out := slices.Concat(m.dependencyConflicts(), m.capabilityConflicts(), m.successorConflicts(), m.initiativeConflicts())
	slices.SortFunc(out, func(a, b Conflict) int {
		return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Asset, b.Asset), cmp.Compare(a.Other, b.Other))
	})
	return slices.Compact(out)
}

func (m *Model) dependencyConflicts() []Conflict {
	var out []Conflict
	providers := map[domain.ComponentID]domain.ComponentID{}
	relations := m.allRelations()
	for _, r := range relations {
		if r.RelationType == "IMPLEMENTS_SERVICE" {
			providers[r.TargetID] = r.SourceID
		}
	}
	for _, r := range relations {
		if r.RelationType != "DEPENDS_ON_APP" && r.RelationType != "CONSUMES_SERVICE" && r.RelationType != "RUNS_ON" {
			continue
		}
		targets := []domain.ComponentID{r.TargetID}
		if provider, ok := providers[r.TargetID]; ok && r.RelationType == "CONSUMES_SERVICE" {
			targets = append(targets, provider)
		}
		for _, target := range targets {
			end := m.EndOf(target)
			gone := m.Assets[target].LifecyclePhase == domain.LifecycleEndOfLife
			if gone && (end == "" || end > m.Today) {
				end = m.Today
			}
			if end == "" || target == r.SourceID {
				continue
			}
			// A date that was missed matters from tomorrow on.
			day := max(end, m.Today)
			if day == m.Today && !gone {
				day = m.tomorrow()
			}
			if m.AliveAt(r.SourceID, day) && m.relationSpan(r).contains(day) {
				out = append(out, Conflict{Kind: ConflictDependency, Date: end, Asset: r.SourceID, Other: target})
				break
			}
		}
	}
	return out
}

func (m *Model) allRelations() []domain.Relation { return slices.Concat(m.Relations, m.added) }

// path is an application supporting a capability for a period.
type path struct {
	span
	capability, application domain.ComponentID
}

func (m *Model) paths() []path {
	if m.support != nil {
		return m.support
	}
	type link struct {
		span
		id domain.ComponentID
	}
	products, services := map[domain.ComponentID][]link{}, map[domain.ComponentID][]link{}
	relations := m.allRelations()
	for _, r := range relations {
		switch r.RelationType {
		case "CONTAINS_APPLICATION":
			products[r.SourceID] = append(products[r.SourceID], link{m.relationSpan(r).and(m.spanOf(r.TargetID)), r.TargetID})
		case "IMPLEMENTS_SERVICE":
			services[r.TargetID] = append(services[r.TargetID], link{m.relationSpan(r).and(m.spanOf(r.SourceID)), r.SourceID})
		}
	}
	m.support = []path{}
	for _, r := range relations {
		var links []link
		switch {
		case r.RelationType == "SUPPORTS_CAPABILITY":
			links = products[r.SourceID]
		case r.RelationType == "REALIZES_FUNCTION" && m.Assets[r.SourceID].Type == "Application":
			links = []link{{always, r.SourceID}}
		case r.RelationType == "REALIZES_FUNCTION":
			links = services[r.SourceID]
		}
		for _, l := range links {
			s := l.span.and(m.relationSpan(r)).and(m.spanOf(r.SourceID)).and(m.spanOf(r.TargetID))
			if s.to == "" || s.from < s.to {
				m.support = append(m.support, path{s, r.TargetID, l.id})
			}
		}
	}
	return m.support
}

// Support returns the applications supporting each capability directly on a day.
func (m *Model) Support(day string) map[domain.ComponentID][]domain.ComponentID {
	out := map[domain.ComponentID][]domain.ComponentID{}
	for _, p := range m.paths() {
		if p.contains(day) {
			out[p.capability] = append(out[p.capability], p.application)
		}
	}
	return out
}

// Unsupported returns the capabilities without an application in themselves or below.
func (m *Model) Unsupported(day string) []domain.ComponentID {
	parents := map[domain.ComponentID]domain.ComponentID{}
	for _, r := range m.RelationsAt(day) {
		if r.RelationType == "PART_OF_CAPABILITY" {
			parents[r.SourceID] = r.TargetID
		}
	}
	supported := map[domain.ComponentID]bool{}
	for id, apps := range m.Support(day) {
		if len(apps) == 0 {
			continue
		}
		for id != "" && !supported[id] {
			supported[id] = true
			parent := parents[id]
			if p := m.Assets[id].ParentID; p != nil && *p != "" {
				parent = *p
			}
			id = parent
		}
	}
	var out []domain.ComponentID
	for _, id := range m.order {
		if m.Assets[id].Type == "Capability" && m.AliveAt(id, day) && !supported[id] {
			out = append(out, id)
		}
	}
	return out
}

func (m *Model) capabilityConflicts() []Conflict {
	byCapability := map[domain.ComponentID][]path{}
	for _, p := range m.paths() {
		byCapability[p.capability] = append(byCapability[p.capability], p)
	}
	var out []Conflict
	for id, list := range byCapability {
		// Follow the supporting applications until the first day without one.
		day, last := m.Today, domain.ComponentID("")
		for {
			next := day
			for _, p := range list {
				if p.contains(day) && (p.to == "" || p.to > next) {
					next, last = p.to, p.application
					if next == "" {
						break
					}
				}
			}
			if next == day || next == "" {
				day = next
				break
			}
			day = next
		}
		if day != "" && last != "" && m.AliveAt(id, day) {
			out = append(out, Conflict{Kind: ConflictCapability, Date: day, Asset: id, Other: last})
		}
	}
	return out
}

func (m *Model) successorConflicts() []Conflict {
	introduced := map[domain.ComponentID]string{}
	for _, ch := range m.Changes {
		if ch.Kind == domain.ChangeIntroduce {
			earliest(introduced, ch.Asset(), ch.EffectiveDate)
		}
	}
	var out []Conflict
	for _, ch := range m.Changes {
		if ch.Kind != domain.ChangeReplace {
			continue
		}
		for _, id := range ch.Successors {
			c := m.Assets[id]
			if c.LifecyclePhase != domain.LifecyclePlan {
				continue
			}
			start := introduced[id]
			for _, phase := range []domain.LifecyclePhase{domain.LifecyclePhaseIn, domain.LifecycleActive} {
				if day := c.PhaseDate(phase.Rank()); start == "" && day != "" {
					start = day
				}
			}
			if start > ch.EffectiveDate {
				out = append(out, Conflict{Kind: ConflictSuccessor, Date: ch.EffectiveDate, Asset: ch.Asset(), Other: id})
			}
		}
	}
	return out
}

func (m *Model) initiativeConflicts() []Conflict {
	var out []Conflict
	for _, r := range m.Relations {
		if r.RelationType != domain.RelDependsOnInitiative || !m.InEffect(r.SourceID) || !m.InEffect(r.TargetID) {
			continue
		}
		end, needed := m.Assets[r.SourceID].Text(domain.InitiativeEnd), m.Assets[r.TargetID].Text(domain.InitiativeEnd)
		if end != "" && needed > end {
			out = append(out, Conflict{Kind: ConflictInitiative, Date: end, Asset: r.SourceID, Other: r.TargetID})
		}
	}
	return out
}
