package kpi_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/kpi"
	"github.com/panopticore/panopticore/backend/internal/store"
)

func TestEvaluateDefaultKPIsAndTargets(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := store.NewMemoryStore()
	require.NoError(t, store.SeedDefaults(ctx, repo, "[EMAIL_REDACTED]", "admin123"))

	evals, err := kpi.EvaluateAll(ctx, repo, kpi.EvaluateOptions{
		ScopeType:         domain.KPIScopeGlobal,
		IncludeViolations: true,
	})
	require.NoError(t, err)
	assert.Len(t, evals, 8)

	byKey := make(map[string]domain.KPIEvaluation, len(evals))
	for _, e := range evals {
		byKey[e.Key] = e
	}

	// Cloud readiness should have a numeric value and target 80%
	cloud, ok := byKey["cloud_readiness_pct"]
	require.True(t, ok)
	require.NotNil(t, cloud.ActualValue)
	assert.Equal(t, 80.0, cloud.TargetValue)
	assert.Greater(t, cloud.DenominatorCount, 0)

	// Record snapshot and check trend delta
	snaps, err := kpi.RecordSnapshots(ctx, repo, domain.KPIScopeGlobal, nil)
	require.NoError(t, err)
	assert.Len(t, snaps, 8)

	evals2, err := kpi.EvaluateAll(ctx, repo, kpi.EvaluateOptions{ScopeType: domain.KPIScopeGlobal})
	require.NoError(t, err)
	for _, e := range evals2 {
		if e.ActualValue != nil {
			require.NotNil(t, e.TrendDelta)
			assert.Equal(t, 0.0, *e.TrendDelta)
		}
	}
}

func TestEmptyPopulationReturnsNoData(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := store.NewMemoryStore()

	_, err := repo.CreateKPI(ctx, domain.KPIDefinition{
		Key:             "empty_ratio",
		Name:            "Empty Ratio",
		Category:        "custom",
		CalculationType: domain.KPICalcRatioPct,
		Unit:            "percent",
		Direction:       domain.KPIDirectionHigherIsBetter,
		BaseFilter: domain.AdvancedFilter{
			Combinator: "AND",
			Rules:      []domain.FilterRule{{Field: "type", Operator: "eq", Value: "Application"}},
		},
		Targets: []domain.KPITarget{
			{ScopeType: domain.KPIScopeGlobal, TargetValue: 90, WarningThreshold: 70},
		},
	})
	require.NoError(t, err)

	evals, err := kpi.EvaluateAll(ctx, repo, kpi.EvaluateOptions{ScopeType: domain.KPIScopeGlobal})
	require.NoError(t, err)
	require.Len(t, evals, 1)
	assert.Nil(t, evals[0].ActualValue)
	assert.Equal(t, domain.KPIStatusNoData, evals[0].Status)
}
