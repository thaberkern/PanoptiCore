package store_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/arm"
	"github.com/panopticore/panopticore/backend/internal/csvimport"
	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/kpi"
	"github.com/panopticore/panopticore/backend/internal/store"
)

// RunLargeInventoryContractSuite checks that evaluations see every Fact Sheet, also beyond
// the maximum page size. It needs seeded data and uses unique names, so it can run repeatedly.
func RunLargeInventoryContractSuite(t *testing.T, repo store.Repository) {
	t.Helper()
	ctx := context.Background()
	suffix := uuid.NewString()[:8]

	mm, err := repo.GetMetaModel(ctx)
	require.NoError(t, err)
	elementTypes := map[string]string{}
	levels := map[string]int{}
	for _, et := range mm.ElementTypes {
		if _, ok := elementTypes[et.MetaTypeKey]; !ok {
			elementTypes[et.MetaTypeKey] = et.ID
			if et.CapabilityLevelNumber != nil {
				levels[et.MetaTypeKey] = *et.CapabilityLevelNumber
			}
		}
	}
	create := func(typeKey, name string, parent *domain.ComponentID) domain.Component {
		t.Helper()
		c := domain.Component{Type: typeKey, Name: name + " " + suffix, LifecyclePhase: "Active", ParentID: parent}
		if id, ok := elementTypes[typeKey]; ok {
			c.ElementTypeID = &id
		}
		switch typeKey {
		case "Capability":
			c.Attributes = map[string]any{"level_number": max(levels[typeKey], 1)}
		case "Application":
			c.Attributes = map[string]any{"sourcing": "USE", "kind": "PLATFORM", "hosting_model": "Cloud", "tenant_model": "MultiTenant"}
		}
		c, err := repo.CreateComponent(ctx, c, "test", "test")
		require.NoError(t, err)
		return c
	}
	relate := func(relationType string, source, target domain.Component) {
		t.Helper()
		_, err := repo.CreateRelation(ctx, domain.Relation{RelationType: relationType, SourceID: source.ID, TargetID: target.ID}, "test", "test")
		require.NoError(t, err)
	}
	population := func() int {
		evals, err := kpi.EvaluateAll(ctx, repo, kpi.EvaluateOptions{ScopeType: domain.KPIScopeGlobal})
		require.NoError(t, err)
		largest := 0
		for _, e := range evals {
			largest = max(largest, e.DenominatorCount)
		}
		return largest
	}
	before := population()

	// These are the oldest entries, so a truncated list ordered by change date misses them.
	product := create("Product", "Large product", nil)
	app := create("Application", "Oldest application", &product.ID)
	standalone := create("Application", "Oldest standalone", nil)
	capability := create("Capability", "Oldest capability", nil)
	relate("REALIZES_FUNCTION", app, capability)
	_, err = repo.AddBOMEntry(ctx, domain.BOMEntry{ComponentID: app.ID, Name: "lib-" + suffix, Version: "1.0.0"})
	require.NoError(t, err)

	// Names before and after the ones above, so ordering by name does not help either.
	const fillers = 420
	for i := range fillers {
		prefix := "AAA"
		if i%2 == 0 {
			prefix = "ZZZ"
		}
		create("Application", fmt.Sprintf("%s filler %d", prefix, i), nil)
	}

	assert.GreaterOrEqual(t, population()-before, fillers, "KPIs")

	entries, err := repo.ListBOMEntries(ctx, product.ID, true)
	require.NoError(t, err)
	if assert.Len(t, entries, 1, "BOM roll-up") {
		assert.Equal(t, app.ID, entries[0].SourceComponentID)
	}

	impact, err := arm.GetImpactAnalysis(ctx, repo, app.ID, 2)
	require.NoError(t, err)
	assert.NotEmpty(t, append(impact.Upstream, impact.Downstream...), "impact analysis")

	diagram, err := arm.GenerateDiagram(ctx, repo, arm.GenerateOptions{Scope: domain.DiagramScopeProduct, RootID: app.ID, ShowCapabilities: true})
	require.NoError(t, err)
	shown := false
	for _, n := range diagram.Nodes {
		shown = shown || n.ID == string(capability.ID)
	}
	assert.True(t, shown, "ARM diagram")

	nodes, err := arm.GetCapabilityMap(ctx, repo)
	require.NoError(t, err)
	mapped := false
	for _, n := range nodes {
		mapped = mapped || n.ID == capability.ID && len(n.Applications) == 1
	}
	assert.True(t, mapped, "capability map")

	// An existing Fact Sheet is recognized instead of created again.
	engine := csvimport.NewEngine()
	session, err := engine.ParseCSV("apps.csv", []byte("Name;Description\n"+standalone.Name+";Imported\n"))
	require.NoError(t, err)
	report, err := engine.Run(ctx, repo, session.SessionID, domain.CSVMappingConfig{
		MetaTypeKey:       "Application",
		HierarchyMode:     "flat",
		DuplicateStrategy: "upsert",
		ColumnMapping:     map[string]string{"Name": "name", "Description": "description"},
		DefaultValues: map[string]any{
			"element_type_id": elementTypes["Application"], "attr:sourcing": "USE", "attr:kind": "PLATFORM",
			"attr:hosting_model": "Cloud", "attr:tenant_model": "MultiTenant",
		},
	}, "test", true)
	require.NoError(t, err)
	assert.Zero(t, report.Created, "CSV import")
	assert.Equal(t, 1, report.Updated, "CSV import: %+v", report)

	// ADRs of children are listed for the parent.
	types, err := repo.ListADRTypes(ctx)
	require.NoError(t, err)
	var adr domain.ArchitectureDecision
	for _, typ := range types {
		adr, err = repo.CreateADR(ctx, domain.ArchitectureDecision{
			ADRTypeID: typ.ID, ComponentID: app.ID, Title: "Large " + suffix, Status: "Proposed",
			Deciders: "test", Context: "context", Decision: "decision", ExtraSectionsData: filledSections(typ),
		}, "test")
		if err == nil {
			break
		}
	}
	require.NoError(t, err)
	adrs, err := repo.ListADRs(ctx, domain.ADRFilter{ComponentID: product.ID, IncludeDescendants: true, Limit: 50})
	require.NoError(t, err)
	if assert.Len(t, adrs, 1, "ADRs of children") {
		assert.Equal(t, adr.ID, adrs[0].ID)
	}
}

func filledSections(typ domain.ADRType) map[string]string {
	sections := map[string]string{}
	for _, s := range typ.ExtraSections {
		sections[s.Key] = "text"
	}
	return sections
}

func TestMemoryStoreLargeInventory(t *testing.T) {
	t.Parallel()
	repo := store.NewMemoryStore()
	require.NoError(t, store.SeedDefaults(context.Background(), repo, "admin"+"@"+"panopticore.local", "StrongSeedPass!1"))
	RunLargeInventoryContractSuite(t, repo)
}
