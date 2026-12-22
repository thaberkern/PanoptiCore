package store

import (
	"context"
	"reflect"
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// changes holds the entries of a map to write and the keys to remove.
type changes[K comparable, V any] struct {
	save map[K]V
	drop []K
}

func diffMaps[K comparable, V any](before, after map[K]V) changes[K, V] {
	c := changes[K, V]{save: map[K]V{}}
	for key, value := range after {
		if old, ok := before[key]; !ok || !reflect.DeepEqual(old, value) {
			c.save[key] = value
		}
	}
	for key := range before {
		if _, ok := after[key]; !ok {
			c.drop = append(c.drop, key)
		}
	}
	return c
}

// AllComponents loads all Fact Sheets page by page, as ListComponents limits the page size.
func AllComponents(ctx context.Context, repo Repository) ([]domain.Component, error) {
	return AllComponentsOfType(ctx, repo, "")
}

// AllComponentsOfType loads all Fact Sheets of a meta type. An empty type means every type.
func AllComponentsOfType(ctx context.Context, repo Repository, typeKey string) ([]domain.Component, error) {
	var out []domain.Component
	for {
		page, err := repo.ListComponents(ctx, domain.ComponentFilter{Type: typeKey, SortBy: "name", Limit: 200, Offset: len(out)})
		if err != nil {
			return nil, err
		}
		out = append(out, page.Items...)
		if len(page.Items) == 0 || len(out) >= page.Total {
			return out, nil
		}
	}
}

// touchEmployees raises the version of every changed employee. New employees keep theirs.
func touchEmployees(before, after *domain.Organization) {
	now := time.Now().UTC()
	for id, e := range after.Employees {
		old, ok := before.Employees[id]
		if ok && !old.Equal(e) {
			e.Version = old.Version + 1
			e.UpdatedAt = now
			after.Employees[id] = e
		}
	}
}
