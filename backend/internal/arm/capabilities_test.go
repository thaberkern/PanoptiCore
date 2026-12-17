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

func TestCapabilityAnalyticsRollupAndCustomAttributeValidation(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := store.NewMemoryStore()
	require.NoError(t, store.SeedDefaults(ctx, repo, "admin"+"@"+"panopticore.local", "admin123"))

	// 1. Analytics rollup on L1 -> L2 -> L3 with Cloud vs. OnPrem
	analytics, err := arm.GetCapabilityAnalytics(ctx, repo, "", 0, "hosting_model", "", nil)
	require.NoError(t, err)
	require.Len(t, analytics.Items, 1) // Retail Operations (L1)

	// 1b. Owner-scoped ("My Capabilities") analytics returns L2 Merchandising for seeded admin
	adminUser, err := repo.GetUserByEmail(ctx, "admin"+"@"+"panopticore.local")
	require.NoError(t, err)
	myAnalytics, err := arm.GetCapabilityAnalytics(ctx, repo, "", 0, "hosting_model", adminUser.ID, nil)
	require.NoError(t, err)
	require.Len(t, myAnalytics.Items, 1)
	assert.Equal(t, "Merchandising", myAnalytics.Items[0].Name)
	assert.Equal(t, 2, myAnalytics.Items[0].RolledUpAppCount)
	assert.Equal(t, 50, myAnalytics.Items[0].CloudReadinessPct)

	l1 := analytics.Items[0]
	assert.Equal(t, 1, l1.LevelNumber)
	assert.Equal(t, 2, l1.RolledUpAppCount) // Article Service (Cloud) + Legacy ERP Pricing (OnPrem)
	assert.Equal(t, 50, l1.CloudReadinessPct)
	assert.Equal(t, 1, l1.MetricBreakdown["Cloud"])
	assert.Equal(t, 1, l1.MetricBreakdown["OnPrem"])

	// 2. Strict N-1 capability level rule rejects L3 directly under L1
	_, err = repo.CreateComponent(ctx, domain.Component{
		Type:       "Capability",
		ParentID:   &l1.ID,
		Name:       "Invalid Skipped Level",
		Attributes: map[string]any{"level_number": 3},
	}, "admin", "test")
	assert.ErrorIs(t, err, domain.ErrValidation)

	// 3. Required custom attribute enforces validation on assigned meta_type only
	_, err = repo.CreateAttribute(ctx, domain.AttributeDefinition{
		Key:       "cost_center",
		Label:     "Cost Center",
		FieldType: domain.FieldTypeText,
		Assignments: []domain.AttributeAssignment{
			{MetaTypeKey: "Product", IsRequired: true, Section: "Finance"},
			{MetaTypeKey: "Capability", IsRequired: false, Section: "Finance"},
		},
	})
	require.NoError(t, err)

	// Missing required attribute on Product -> ErrValidation
	prodET := "et-prod-digital"
	_, err = repo.CreateComponent(ctx, domain.Component{
		Type:          "Product",
		ElementTypeID: &prodET,
		Name:          "Product Without Cost Center",
	}, "admin", "test")
	assert.ErrorIs(t, err, domain.ErrValidation)

	// Provided required attribute on Product -> succeeds
	createdProd, err := repo.CreateComponent(ctx, domain.Component{
		Type:          "Product",
		ElementTypeID: &prodET,
		Name:          "Product With Cost Center",
		Attributes:    map[string]any{"cost_center": "CC-4711"},
	}, "admin", "test")
	require.NoError(t, err)
	assert.Equal(t, "CC-4711", createdProd.Attributes["cost_center"])

	// 4. Mandatory element_type_id & subtype-specific Attribute Set (Application -> Platform requires tenant_model)
	_, err = repo.CreateComponent(ctx, domain.Component{
		Type: "Application",
		Name: "App Missing ElementType",
	}, "admin", "test")
	assert.ErrorIs(t, err, domain.ErrValidation)

	platformET := "et-app-platform"
	_, err = repo.CreateComponent(ctx, domain.Component{
		Type:          "Application",
		ElementTypeID: &platformET,
		Name:          "Platform Missing Tenant Model",
	}, "admin", "test")
	assert.ErrorIs(t, err, domain.ErrValidation)

	platCreated, err := repo.CreateComponent(ctx, domain.Component{
		Type:          "Application",
		ElementTypeID: &platformET,
		Name:          "ServiceNow Platform",
		Attributes:    map[string]any{"tenant_model": "MultiTenant"},
	}, "admin", "test")
	require.NoError(t, err)
	assert.Equal(t, "MultiTenant", platCreated.Attributes["tenant_model"])
}
