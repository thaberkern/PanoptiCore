package landscape

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

// today hides relations that are not valid today and those of initiatives.
type today struct{ store.Repository }

// Today returns the live landscape for diagrams, maps, impact analysis and KPIs.
func Today(repo store.Repository) store.Repository { return today{repo} }

func (v today) ListRelations(ctx context.Context, id domain.ComponentID) ([]domain.Relation, error) {
	list, err := v.Repository.ListRelations(ctx, id)
	now := time.Now().UTC()
	return slices.DeleteFunc(slices.Clone(list), func(r domain.Relation) bool {
		return ofInitiative(r.RelationType) || !r.ValidAt(now)
	}), err
}

// view answers reads of components and relations from a model. Everything else is live.
type view struct {
	store.Repository
	components []domain.Component
	byID       map[domain.ComponentID]domain.Component
	relations  []domain.Relation
}

// View returns the landscape of a day as a repository for reading.
func (m *Model) View(repo store.Repository, day string) store.Repository {
	v := &view{Repository: repo, components: m.ComponentsAt(day)}
	v.byID = make(map[domain.ComponentID]domain.Component, len(v.components))
	for _, c := range v.components {
		v.byID[c.ID] = c
	}
	for _, r := range m.RelationsAt(day) {
		_, source := v.byID[r.SourceID]
		_, target := v.byID[r.TargetID]
		if source && target {
			v.relations = append(v.relations, r)
		}
	}
	return v
}

func (v *view) ListComponents(_ context.Context, f domain.ComponentFilter) (domain.ComponentPage, error) {
	items := v.components
	if f.Type != "" {
		items = nil
		for _, c := range v.components {
			if c.Type == f.Type {
				items = append(items, c)
			}
		}
	}
	page := domain.ComponentPage{Total: len(items), Limit: f.Limit, Offset: f.Offset}
	from := min(f.Offset, len(items))
	to := len(items)
	if f.Limit > 0 {
		to = min(from+f.Limit, to)
	}
	page.Items, page.HasMore = slices.Clone(items[from:to]), to < len(items)
	return page, nil
}

func (v *view) GetComponent(ctx context.Context, id domain.ComponentID) (domain.Component, error) {
	if c, ok := v.byID[id]; ok {
		return c, nil
	}
	if strings.HasPrefix(string(id), "draft:") {
		return domain.Component{}, domain.ErrNotFound
	}
	if _, err := v.Repository.GetComponent(ctx, id); err != nil {
		return domain.Component{}, err
	}
	return domain.Component{}, &domain.Problem{Kind: domain.ErrNotFound, Code: "NOT_IN_LANDSCAPE", Message: "this asset is not part of the landscape at the chosen date"}
}

func (v *view) ListRelations(_ context.Context, id domain.ComponentID) ([]domain.Relation, error) {
	if id == "" {
		return slices.Clone(v.relations), nil
	}
	var out []domain.Relation
	for _, r := range v.relations {
		if r.SourceID == id || r.TargetID == id {
			out = append(out, r)
		}
	}
	return out, nil
}
