package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

func RunRepositoryContractSuite(t *testing.T, repo store.Repository) {
	t.Helper()
	ctx := context.Background()

	require.NoError(t, store.SeedDefaults(ctx, repo, "admin"+"@"+"panopticore.local", "StrongSeedPass!1"))

	// 1. Users
	users, err := repo.ListUsers(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, users)
	admin := users[0]
	for _, u := range users {
		if u.IsActive && u.Role() == domain.RoleAdmin {
			admin = u
		}
	}

	byID, err := repo.GetUserByID(ctx, admin.ID)
	require.NoError(t, err)
	assert.Equal(t, admin.Email, byID.Email)

	// 2. Meta-Model, Capability Levels, Element Types, Attributes, Attribute Sets
	mm, err := repo.GetMetaModel(ctx)
	require.NoError(t, err)
	assert.NotEmpty(t, mm.Types)
	assert.NotEmpty(t, mm.RelationTypes)
	assert.NotEmpty(t, mm.CapabilityLevels)
	assert.NotEmpty(t, mm.ElementTypes)
	assert.NotEmpty(t, mm.Attributes)

	lvl4, err := repo.UpsertCapabilityLevel(ctx, domain.CapabilityLevel{
		LevelNumber: 9,
		Name:        "Level 9 Test",
		Description: "Temp test level",
	})
	require.NoError(t, err)
	assert.Equal(t, 9, lvl4.LevelNumber)
	require.NoError(t, repo.DeleteCapabilityLevel(ctx, 9))

	// Reorder Capability Levels (swap L2 and L3, then swap back)
	beforeLevels, err := repo.ListCapabilityLevels(ctx)
	require.NoError(t, err)
	if len(beforeLevels) >= 3 {
		order := make([]int, len(beforeLevels))
		for i, l := range beforeLevels {
			order[i] = l.LevelNumber
		}
		order[1], order[2] = order[2], order[1]
		reordered, rErr := repo.ReorderCapabilityLevels(ctx, order)
		require.NoError(t, rErr)
		assert.Equal(t, beforeLevels[2].Name, reordered[1].Name)
		assert.Equal(t, beforeLevels[1].Name, reordered[2].Name)
		// Restore original order
		_, rErr = repo.ReorderCapabilityLevels(ctx, order)
		require.NoError(t, rErr)
	}

	etKey := "custom_" + uuid.NewString()[:8]
	createdET, err := repo.CreateElementType(ctx, domain.ElementType{
		MetaTypeKey: "Application",
		Key:         etKey,
		Label:       "Custom App Type",
	})
	require.NoError(t, err)
	createdET.Label = "Custom App Type v2"
	_, err = repo.UpdateElementType(ctx, createdET)
	require.NoError(t, err)
	require.NoError(t, repo.DeleteElementType(ctx, createdET.ID))

	attrKey := "attr_" + uuid.NewString()[:8]
	createdAttr, err := repo.CreateAttribute(ctx, domain.AttributeDefinition{
		Key:       attrKey,
		Label:     "Custom Text",
		FieldType: domain.FieldTypeText,
		Assignments: []domain.AttributeAssignment{
			{MetaTypeKey: "DataObject", IsRequired: false, Section: "Custom"},
		},
	})
	require.NoError(t, err)
	createdAttr.Label = "Custom Text Updated"
	_, err = repo.UpdateAttribute(ctx, createdAttr)
	require.NoError(t, err)

	setKey := "set_" + uuid.NewString()[:8]
	createdSet, err := repo.CreateAttributeSet(ctx, domain.AttributeSet{
		Key:   setKey,
		Label: "Custom Set",
		Items: []domain.AttributeSetItem{{AttributeID: createdAttr.ID, IsRequired: false, SortOrder: 10}},
	})
	require.NoError(t, err)
	createdSet.Label = "Custom Set v2"
	_, err = repo.UpdateAttributeSet(ctx, createdSet)
	require.NoError(t, err)
	require.NoError(t, repo.DeleteAttributeSet(ctx, createdSet.ID))
	require.NoError(t, repo.DeleteAttribute(ctx, createdAttr.ID))

	// 3. Components, Versions, Relations, Tree, BOM
	comp, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "DataObject",
		Name:           "Customer Order " + uuid.NewString()[:6],
		Description:    "Order entity",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"sales"},
	}, admin.Email, "contract test")
	require.NoError(t, err)

	comp.Description = "Order entity v2"
	comp, err = repo.UpdateComponent(ctx, comp, comp.Version, admin.Email, "updated in test")
	require.NoError(t, err)
	assert.Equal(t, int64(2), comp.Version)

	versions, err := repo.ListComponentVersions(ctx, comp.ID)
	require.NoError(t, err)
	assert.Len(t, versions, 2)

	// BOM CRUD & Import
	bomEntry, err := repo.AddBOMEntry(ctx, domain.BOMEntry{
		ComponentID: comp.ID,
		Name:        "jackson-databind",
		Version:     "2.17.0",
		Vendor:      "FasterXML",
	})
	require.NoError(t, err)
	boms, err := repo.ListBOMEntries(ctx, comp.ID, false)
	require.NoError(t, err)
	assert.Len(t, boms, 1)
	require.NoError(t, repo.DeleteBOMEntry(ctx, comp.ID, bomEntry.ID))

	_, err = repo.ImportBOMEntries(ctx, comp.ID, []domain.BOMEntry{
		{Name: "netty", Version: "4.1.100", Vendor: "Netty"},
	}, "replace")
	require.NoError(t, err)

	// Tree query
	treePage, err := repo.QueryComponentTree(ctx, domain.ComponentTreeRequest{Limit: 25})
	require.NoError(t, err)
	assert.NotEmpty(t, treePage.Items)

	// 4. Subscriptions, Saved Filters, Inventory Columns, Diagrams, CSV Templates
	sub, err := repo.CreateSubscription(ctx, domain.Subscription{
		ComponentID: &comp.ID,
		UserID:      &admin.ID,
		Role:        domain.SubRoleResponsible,
	})
	require.NoError(t, err)
	subs, err := repo.ListSubscriptions(ctx, domain.SubscriptionFilter{ComponentID: comp.ID})
	require.NoError(t, err)
	assert.Len(t, subs, 1)
	require.NoError(t, repo.DeleteSubscription(ctx, sub.ID))

	sf, err := repo.SaveFilter(ctx, domain.SavedFilter{
		Name:        "My Filter " + uuid.NewString()[:6],
		Scope:       "inventory",
		OwnerUserID: admin.ID,
		IsShared:    true,
		Filter:      domain.AdvancedFilter{Combinator: "AND", Rules: []domain.FilterRule{{Field: "type", Operator: "eq", Value: "Application"}}},
	})
	require.NoError(t, err)
	sfs, err := repo.ListSavedFilters(ctx, "inventory", admin.ID)
	require.NoError(t, err)
	assert.NotEmpty(t, sfs)
	require.NoError(t, repo.DeleteSavedFilter(ctx, sf.ID, admin.ID, true))

	_, err = repo.SaveInventoryColumns(ctx, admin.ID, domain.InventoryColumnConfig{
		Columns:        []domain.InventoryColumnDef{{Key: "name", Visible: true}},
		DefaultSortBy:  "name",
		DefaultSortDir: "asc",
	})
	require.NoError(t, err)
	userCols, err := repo.GetInventoryColumns(ctx, admin.ID)
	require.NoError(t, err)
	assert.True(t, userCols.IsCustom)
	require.NoError(t, repo.DeleteUserInventoryColumns(ctx, admin.ID))

	diag, err := repo.SaveDiagram(ctx, domain.PinnedDiagram{
		Name:      "Test Diagram",
		Scope:     domain.DiagramScopeProduct,
		RootID:    comp.ID,
		CreatedBy: admin.Email,
	})
	require.NoError(t, err)
	_, err = repo.GetDiagram(ctx, diag.ID)
	require.NoError(t, err)
	require.NoError(t, repo.DeleteDiagram(ctx, diag.ID))

	tpl, err := repo.SaveCSVTemplate(ctx, domain.CSVImportTemplate{
		Name:              "Tpl " + uuid.NewString()[:6],
		MetaTypeKey:       "Capability",
		HierarchyMode:     "wide",
		DuplicateStrategy: "upsert",
		CreatedBy:         admin.Email,
	})
	require.NoError(t, err)
	tpls, err := repo.ListCSVTemplates(ctx)
	require.NoError(t, err)
	assert.NotEmpty(t, tpls)
	require.NoError(t, repo.DeleteCSVTemplate(ctx, tpl.ID))

	// 5. KPIs, Targets, Snapshots & API Tokens
	kpis, err := repo.ListKPIs(ctx, true)
	require.NoError(t, err)
	assert.NotEmpty(t, kpis)

	createdKPI, err := repo.CreateKPI(ctx, domain.KPIDefinition{
		Key:             "kpi_" + uuid.NewString()[:8],
		Name:            "Test Coverage KPI",
		Category:        "governance",
		CalculationType: domain.KPICalcCount,
		Unit:            "count",
		Direction:       domain.KPIDirectionHigherIsBetter,
		BaseFilter:      domain.AdvancedFilter{Combinator: "AND"},
	})
	require.NoError(t, err)
	createdKPI.Name = "Test Coverage KPI v2"
	createdKPI, err = repo.UpdateKPI(ctx, createdKPI, createdKPI.Version)
	require.NoError(t, err)
	_, err = repo.GetKPI(ctx, createdKPI.ID, true)
	require.NoError(t, err)
	_, err = repo.GetKPIByKey(ctx, createdKPI.Key, true)
	require.NoError(t, err)

	crit := 2.0
	tgt, err := repo.UpsertKPITarget(ctx, domain.KPITarget{
		KPIID:             createdKPI.ID,
		ScopeType:         domain.KPIScopeGlobal,
		TargetValue:       10,
		WarningThreshold:  5,
		CriticalThreshold: &crit,
	})
	require.NoError(t, err)
	require.NoError(t, repo.DeleteKPITarget(ctx, createdKPI.ID, tgt.ID))

	val := 42.0
	snap, err := repo.RecordKPISnapshot(ctx, domain.KPISnapshot{
		KPIID:       createdKPI.ID,
		ScopeType:   domain.KPIScopeGlobal,
		ActualValue: &val,
		TargetValue: 10,
		Status:      domain.KPIStatusGreen,
	})
	require.NoError(t, err)
	snaps, err := repo.ListKPISnapshots(ctx, createdKPI.ID, domain.KPIScopeGlobal, nil)
	require.NoError(t, err)
	assert.NotEmpty(t, snaps)
	_ = snap
	require.NoError(t, repo.DeleteKPI(ctx, createdKPI.ID))

	tokHash := "hash_" + uuid.NewString()
	apiTok, err := repo.CreateAPIToken(ctx, domain.APIToken{
		Name:        "Contract PAT",
		Prefix:      "pc_pat_test...",
		TokenHash:   tokHash,
		OwnerUserID: admin.ID,
		Roles:       []domain.Role{domain.RoleViewer},
	})
	require.NoError(t, err)
	_, err = repo.GetAPITokenByHash(ctx, tokHash)
	require.NoError(t, err)
	require.NoError(t, repo.TouchAPITokenLastUsed(ctx, apiTok.ID))
	toks, err := repo.ListAPITokens(ctx, admin.ID, true)
	require.NoError(t, err)
	assert.NotEmpty(t, toks)
	require.NoError(t, repo.RevokeAPIToken(ctx, apiTok.ID, admin.ID, true))

	require.NoError(t, repo.DeleteComponent(ctx, comp.ID, comp.Version, admin.Email, "cleanup"))
}

func TestMemoryStoreContract(t *testing.T) {
	t.Parallel()
	RunRepositoryContractSuite(t, store.NewMemoryStore())
}

func TestSemVerAndSBOMParsing(t *testing.T) {
	t.Parallel()

	// Numeric SemVer comparison: 1.10.0 > 1.5.19
	assert.Equal(t, 1, store.CompareSemVer("1.10.0", "1.5.19"))
	assert.Equal(t, -1, store.CompareSemVer("v1.5.19", "1.5.20"))
	assert.Equal(t, 0, store.CompareSemVer("v2.0.0", "2.0.0"))

	assert.True(t, store.MatchVersion("1.5.19", "eq", "v1.5.19"))
	assert.True(t, store.MatchVersion("1.5.19", "prefix", "1.5"))
	assert.True(t, store.MatchVersion("1.5.19", "lt", "1.10.0"))
	assert.True(t, store.MatchVersion("2.1.0", "gte", "2.0.0"))

	// SPDX JSON parsing
	spdxRaw := []byte(`{
		"spdxVersion": "SPDX-2.3",
		"packages": [
			{
				"name": "openssl",
				"versionInfo": "3.0.12",
				"supplier": "Organization: OpenSSL Project",
				"licenseConcluded": "Apache-2.0",
				"externalRefs": [{"referenceType": "purl", "referenceLocator": "pkg:generic/openssl@3.0.12"}]
			}
		]
	}`)
	format, entries, err := store.ParseSBOMImport(spdxRaw)
	require.NoError(t, err)
	assert.Equal(t, "spdx", format)
	require.Len(t, entries, 1)
	assert.Equal(t, "openssl", entries[0].Name)
	assert.Equal(t, "OpenSSL Project", entries[0].Vendor)
	assert.Equal(t, "pkg:generic/openssl@3.0.12", entries[0].PURL)

	// Simple JSON parsing
	simpleRaw := []byte(`{"entries":[{"name":"axios","version":"1.7.0","vendor":"Matt Zabriskie"}]}`)
	format, entries, err = store.ParseSBOMImport(simpleRaw)
	require.NoError(t, err)
	assert.Equal(t, "simple", format)
	require.Len(t, entries, 1)

	// Invalid JSON rejected
	_, _, err = store.ParseSBOMImport([]byte(`{invalid`))
	assert.ErrorIs(t, err, domain.ErrValidation)
}

func TestFilterEvaluationAndSorting(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	etA := "et-app-standard"
	etB := "et-app-platform"

	c1 := domain.Component{
		ID:             "c-1",
		Type:           "Application",
		ElementTypeID:  &etA,
		Name:           "Alpha Service",
		Description:    "First app",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"core", "cloud"},
		Attributes:     map[string]any{"hosting_model": "Cloud", "score": 85, "gdpr": true},
		Version:        2,
		CreatedAt:      now.Add(-2 * time.Hour),
		UpdatedAt:      now.Add(-1 * time.Hour),
	}
	c2 := domain.Component{
		ID:             "c-2",
		Type:           "Application",
		ElementTypeID:  &etB,
		Name:           "Beta Legacy",
		Description:    "",
		LifecyclePhase: domain.LifecyclePhaseOut,
		Tags:           []string{"legacy"},
		Attributes:     map[string]any{"hosting_model": "OnPrem", "score": 30, "gdpr": false},
		Version:        1,
		CreatedAt:      now.Add(-1 * time.Hour),
		UpdatedAt:      now,
	}

	assert.True(t, store.MatchesFilter(c1, domain.AdvancedFilter{
		Combinator: "AND",
		Rules: []domain.FilterRule{
			{Field: "type", Operator: "eq", Value: "Application"},
			{Field: "attr:hosting_model", Operator: "in", Value: []string{"Cloud", "SaaS"}},
			{Field: "attr:score", Operator: "gte", Value: 80},
			{Field: "attr:gdpr", Operator: "eq", Value: true},
			{Field: "tags", Operator: "contains", Value: "core"},
			{Field: "description", Operator: "is_not_empty"},
		},
	}))

	assert.True(t, store.MatchesFilter(c2, domain.AdvancedFilter{
		Combinator: "OR",
		Rules: []domain.FilterRule{
			{Field: "attr:hosting_model", Operator: "eq", Value: "Cloud"},
			{Field: "description", Operator: "is_empty"},
		},
	}))

	list := []domain.Component{c2, c1}
	etLabels := map[string]string{etA: "Standard", etB: "Platform"}

	store.SortComponents(list, etLabels, "name", "asc")
	assert.Equal(t, "Alpha Service", list[0].Name)

	store.SortComponents(list, etLabels, "version", "desc")
	assert.Equal(t, int64(2), list[0].Version)

	store.SortComponents(list, etLabels, "attr:score", "asc")
	assert.Equal(t, "Beta Legacy", list[0].Name)

	store.SortComponents(list, etLabels, "element_type", "asc")
	assert.Equal(t, "Beta Legacy", list[0].Name)
}
