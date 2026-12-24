package landscape

import (
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// span is a period from today on. The end is not included, an empty end is open.
type span struct{ from, to string }

var always = span{}

func (s span) contains(day string) bool { return s.from <= day && (s.to == "" || day < s.to) }

func (s span) and(o span) span {
	s.from = max(s.from, o.from)
	if s.to == "" || o.to != "" && o.to < s.to {
		s.to = o.to
	}
	return s
}

const never = "9999-12-31"

// spanOf returns the period an asset is part of the landscape. Phases only move forward.
func (m *Model) spanOf(id domain.ComponentID) span {
	if s, ok := m.spans[id]; ok {
		return s
	}
	c, ok := m.Assets[id]
	s := span{from: never}
	if ok && c.Type != domain.TypeInitiative && c.LifecyclePhase != domain.LifecycleEndOfLife {
		if c.LifecyclePhase == domain.LifecyclePlan {
			for rank := domain.LifecyclePhaseIn.Rank(); rank < domain.LifecycleEndOfLife.Rank(); rank++ {
				if day := c.PhaseDate(rank); day != "" {
					s.from = min(s.from, day)
				}
			}
			if day, ok := m.starts[id]; ok {
				s.from = min(s.from, day)
			}
			s.from = max(s.from, m.tomorrow())
		} else {
			s.from = ""
		}
		if end := m.EndOf(id); end != "" {
			s.to = max(end, m.tomorrow())
		}
	}
	m.spans[id] = s
	return s
}

// relationSpan returns the period a relation is valid.
func (m *Model) relationSpan(r domain.Relation) span {
	var s span
	if r.ValidFrom != nil && r.ValidFrom.After(m.now) {
		s.from = r.ValidFrom.Format(time.DateOnly)
	}
	if r.ValidTo != nil {
		s.to = r.ValidTo.AddDate(0, 0, 1).Format(time.DateOnly)
	}
	if day, ok := m.removed[r.ID]; ok {
		s = s.and(span{to: max(day, m.tomorrow())})
	}
	return s
}
