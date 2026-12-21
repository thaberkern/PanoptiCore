package csvimport_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/csvimport"
	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

func TestFourPhaseCapabilityMapCSVImport(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := store.NewMemoryStore()
	require.NoError(t, store.SeedDefaults(ctx, repo, "admin"+"@"+"panopticore.local", "admin123"))

	engine := csvimport.NewEngine()

	// Phase 1: Semicolon-separated CSV with UTF-8 BOM
	rawCSV := append([]byte{0xEF, 0xBB, 0xBF}, []byte(
		"Ebene 1;Ebene 2;Ebene 3;Status;Typ;Beschreibung\n"+
			"Supply Chain;Warehouse Management;Inbound Receiving;Aktiv;Kern;Goods receipt & scanning\n"+
			"Supply Chain;Warehouse Management;Outbound Shipping;Planung;Support;Order dispatch\n",
	)...)

	parsed, err := engine.ParseCSV("capabilities.csv", rawCSV)
	require.NoError(t, err)
	assert.Equal(t, ";", parsed.Delimiter)
	assert.Equal(t, 2, parsed.RowCount)
	assert.Len(t, parsed.Headers, 6)

	// Phase 2: Column mapping
	colMap := map[string]string{
		"Ebene 1":      "level_1",
		"Ebene 2":      "level_2",
		"Ebene 3":      "level_3",
		"Status":       "lifecycle_phase",
		"Typ":          "element_type_id",
		"Beschreibung": "description",
	}

	// Phase 3: Distinct values with occurrence counts
	distinct, err := engine.DistinctValues(parsed.SessionID, colMap)
	require.NoError(t, err)
	assert.Len(t, distinct.Fields["lifecycle_phase"], 2)
	assert.Len(t, distinct.Fields["element_type_id"], 2)
	assert.Equal(t, 1, distinct.Fields["lifecycle_phase"][0].Count)

	cfg := domain.CSVMappingConfig{
		MetaTypeKey:       "Capability",
		HierarchyMode:     "wide",
		DuplicateStrategy: "upsert",
		ColumnMapping:     colMap,
		ValueMapping: map[string]map[string]string{
			"lifecycle_phase": {"Aktiv": "Active", "Planung": "Plan"},
			"element_type_id": {"Kern": "et-cap-core", "Support": "et-cap-supporting"},
		},
	}

	// Phase 4a: Dry-run validation (creates L1 Supply Chain + L2 Warehouse Management + 2 L3 leaves = 4)
	dryReport, err := engine.Run(ctx, repo, parsed.SessionID, cfg, "admin@panopticore.local", true)
	require.NoError(t, err)
	assert.True(t, dryReport.DryRun)
	assert.Equal(t, 0, dryReport.Failed)
	assert.Equal(t, 4, dryReport.Created)

	// Phase 4b: Execute actual import
	execReport, err := engine.Run(ctx, repo, parsed.SessionID, cfg, "admin@panopticore.local", false)
	require.NoError(t, err)
	assert.False(t, execReport.DryRun)
	assert.Equal(t, 0, execReport.Failed)
	assert.Equal(t, 4, execReport.Created)

	// Re-run with Skip strategy -> 0 created, 2 skipped (leaves)
	cfg.DuplicateStrategy = "skip"
	skipReport, err := engine.Run(ctx, repo, parsed.SessionID, cfg, "admin@panopticore.local", false)
	require.NoError(t, err)
	assert.Equal(t, 0, skipReport.Created)
	assert.Equal(t, 2, skipReport.Skipped)
}
