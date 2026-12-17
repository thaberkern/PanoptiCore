package arm_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/arm"
	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

func TestGenerateProductAndDomainARMDiagrams(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := store.NewMemoryStore()
	require.NoError(t, store.SeedDefaults(ctx, repo, "admin"+"@"+"panopticore.local", "admin123"))

	// Locate Article Service and Merchandising Domain from seed
	apps, err := repo.ListComponents(ctx, domain.ComponentFilter{Type: "Application", Query: "Article Service"})
	require.NoError(t, err)
	require.NotEmpty(t, apps.Items)
	articleApp := apps.Items[0]

	domains, err := repo.ListComponents(ctx, domain.ComponentFilter{Type: "Domain", Query: "Merchandising"})
	require.NoError(t, err)
	require.NotEmpty(t, domains.Items)
	merchDomain := domains.Items[0]

	// 1. Product ARM Diagram
	prodDiag, err := arm.GenerateDiagram(ctx, repo, arm.GenerateOptions{
		Scope:            domain.DiagramScopeProduct,
		RootID:           articleApp.ID,
		Depth:            1,
		ShowData:         true,
		ShowCapabilities: true,
		ShowPlatforms:    true,
	})
	require.NoError(t, err)
	assert.Equal(t, domain.DiagramScopeProduct, prodDiag.Scope)
	assert.Equal(t, articleApp.ID, prodDiag.RootID)
	assert.GreaterOrEqual(t, len(prodDiag.Nodes), 4) // App + Service + Data + Capability (+ Platform/Upstream)
	assert.NotEmpty(t, prodDiag.Edges)

	// 2. Domain ARM Diagram
	domDiag, err := arm.GenerateDiagram(ctx, repo, arm.GenerateOptions{
		Scope:         domain.DiagramScopeDomain,
		RootID:        merchDomain.ID,
		ShowPlatforms: true,
	})
	require.NoError(t, err)
	assert.Equal(t, domain.DiagramScopeDomain, domDiag.Scope)
	assert.Equal(t, merchDomain.ID, domDiag.RootID)
	assert.GreaterOrEqual(t, len(domDiag.Nodes), 3) // Domain + Team + App

	// 3. Impact Analysis
	impact, err := arm.GetImpactAnalysis(ctx, repo, articleApp.ID, 2)
	require.NoError(t, err)
	assert.Equal(t, articleApp.ID, impact.RootID)
	assert.NotEmpty(t, impact.Downstream)

	// 4. Capability Map (L1 -> L2 -> L3)
	capMap, err := arm.GetCapabilityMap(ctx, repo)
	require.NoError(t, err)
	require.NotEmpty(t, capMap)
	assert.NotEmpty(t, capMap[0].Children)
}
