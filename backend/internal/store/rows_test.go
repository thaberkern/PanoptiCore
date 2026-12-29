package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

func TestMemoryRowContract(t *testing.T) {
	t.Parallel()
	RunRowContractSuite(t, store.NewMemoryStore())
}

// RunRowContractSuite checks shared rows and transactions (ADR-0009).
func RunRowContractSuite(t *testing.T, repo store.Repository) {
	t.Helper()
	ctx := context.Background()
	id := "test-" + uuid.NewString()
	product := domain.TechProduct{ID: id, Name: "Test \"product\" é", Aliases: []string{"a"}, PURLs: []string{}, Source: domain.TechSourceCustom}
	byID := store.Where{"id": id}

	t.Run("rows", func(t *testing.T) {
		require.NoError(t, store.PutRows(ctx, repo, product))
		got, err := store.FirstRow[domain.TechProduct](ctx, repo, byID)
		require.NoError(t, err)
		assert.Equal(t, product, got)

		product.Name = "Renamed"
		require.NoError(t, store.PutRows(ctx, repo, product))
		rows, err := store.Rows[domain.TechProduct](ctx, repo, store.Where{"id": []string{id, "missing"}, "source": domain.TechSourceCustom})
		require.NoError(t, err)
		require.Len(t, rows, 1)
		assert.Equal(t, "Renamed", rows[0].Name)
		_, err = store.FirstRow[domain.TechProduct](ctx, repo, store.Where{"id": "missing"})
		require.ErrorIs(t, err, domain.ErrNotFound)

		now := time.Now().UTC().Truncate(time.Microsecond)
		ignored := domain.TechAssignment{Name: id, PackageType: "library", CreatedAt: now}
		require.NoError(t, store.PutRows(ctx, repo, ignored))
		found, err := store.Rows[domain.TechAssignment](ctx, repo, store.Where{"product_id": nil, "name": id})
		require.NoError(t, err)
		require.Len(t, found, 1)
		assert.Nil(t, found[0].ProductID)
		assert.True(t, now.Equal(found[0].CreatedAt))
		n, err := store.RemoveRows[domain.TechAssignment](ctx, repo, store.Where{"name": id})
		require.NoError(t, err)
		assert.Equal(t, 1, n)
	})

	t.Run("nil lists are stored as empty", func(t *testing.T) {
		p := domain.TechProduct{ID: id + "-nil", Name: "No aliases", Source: domain.TechSourceCustom}
		require.NoError(t, store.PutRows(ctx, repo, p))
		assert.Nil(t, p.Aliases, "the argument stays unchanged")
		got, err := store.FirstRow[domain.TechProduct](ctx, repo, store.Where{"id": p.ID})
		require.NoError(t, err)
		assert.Equal(t, []string{}, got.Aliases)
		_, err = store.RemoveRows[domain.TechProduct](ctx, repo, store.Where{"id": p.ID})
		require.NoError(t, err)
	})

	t.Run("a failed transaction leaves nothing behind", func(t *testing.T) {
		failure := errors.New("stop")
		var created domain.ComponentID
		err := repo.InTx(ctx, "test", func(tx store.Repository) error {
			c, err := tx.CreateComponent(ctx, domain.Component{Type: "Domain", Name: id, LifecyclePhase: domain.LifecycleActive}, "test", "")
			if err != nil {
				return err
			}
			created = c.ID
			c.Description = "changed"
			if _, err := tx.UpdateComponent(ctx, c, c.Version, "test", ""); err != nil {
				return err
			}
			if _, err := tx.QueryComponents(ctx, domain.ComponentQueryRequest{Limit: 1}); err != nil {
				return err
			}
			if err := store.PutRows(ctx, tx, domain.TechRisk{ComponentID: c.ID, Level: domain.TechHigh, Products: []string{}, CalculatedAt: time.Now()}); err != nil {
				return err
			}
			if _, err := store.RemoveRows[domain.TechProduct](ctx, tx, byID); err != nil {
				return err
			}
			return failure
		})
		require.ErrorIs(t, err, failure)
		_, err = repo.GetComponent(ctx, created)
		require.ErrorIs(t, err, domain.ErrNotFound)
		_, err = store.FirstRow[domain.TechProduct](ctx, repo, byID)
		require.NoError(t, err)
	})

	t.Run("one transaction at a time", func(t *testing.T) {
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				assert.NoError(t, repo.InTx(ctx, "test", func(tx store.Repository) error {
					p, err := store.FirstRow[domain.TechProduct](ctx, tx, byID)
					if err != nil {
						return err
					}
					p.Aliases = append(p.Aliases, "x")
					return store.PutRows(ctx, tx, p)
				}))
			})
		}
		wg.Wait()
		p, err := store.FirstRow[domain.TechProduct](ctx, repo, byID)
		require.NoError(t, err)
		assert.Len(t, p.Aliases, 9)
		_, err = store.RemoveRows[domain.TechProduct](ctx, repo, byID)
		require.NoError(t, err)
	})

	t.Run("filter by technology risk", func(t *testing.T) {
		c, err := repo.CreateComponent(ctx, domain.Component{Type: "Domain", Name: id, LifecyclePhase: domain.LifecycleActive}, "test", "")
		require.NoError(t, err)
		require.NoError(t, store.PutRows(ctx, repo, domain.TechRisk{ComponentID: c.ID, Level: domain.TechHigh, Products: []string{id}, SupportEnd: "2026-01-01", CalculatedAt: time.Now()}))
		page, err := repo.QueryComponents(ctx, domain.ComponentQueryRequest{Limit: 5, Filter: domain.AdvancedFilter{Rules: []domain.FilterRule{
			{Field: "tech:product", Operator: "eq", Value: id}, {Field: "tech:risk", Operator: "eq", Value: "high"}}}})
		require.NoError(t, err)
		require.Equal(t, 1, page.Total)
		assert.Equal(t, domain.SupportDate("2026-01-01"), page.Items[0].TechRisk.SupportEnd)
		got, err := repo.GetComponent(ctx, c.ID)
		require.NoError(t, err)
		require.NotNil(t, got.TechRisk)
	})
}
