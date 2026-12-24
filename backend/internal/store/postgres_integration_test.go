//go:build integration

package store_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/store"
)

func TestPostgresStoreIntegration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}

	ctx := context.Background()
	pgStore, err := store.NewPostgresStore(ctx, dbURL)
	require.NoError(t, err)
	defer pgStore.Close()

	RunRepositoryContractSuite(t, pgStore)
	RunUserContractSuite(t, pgStore)
	RunOrganizationContractSuite(t, pgStore)
	RunLargeInventoryContractSuite(t, pgStore)
	RunRowContractSuite(t, pgStore)
}
