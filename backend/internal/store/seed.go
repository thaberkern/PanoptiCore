package store

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/domain"
)

// SeedDefaults ensures a default local admin user and initial Schwarz ARM sample Fact Sheets when empty.
func SeedDefaults(ctx context.Context, repo Repository, adminEmail, adminPassword string) error {
	if adminEmail == "" {
		adminEmail = "admin@panopticore.local"
	}
	if adminPassword == "" {
		adminPassword = "admin123"
	}

	adminExists, err := hasActiveAdmin(ctx, repo)
	if err != nil {
		return fmt.Errorf("checking for an active admin: %w", err)
	}
	if !adminExists {
		hash, err := auth.HashPassword(adminPassword)
		if err != nil {
			return fmt.Errorf("hashing seed admin password: %w", err)
		}
		if err := repo.EnsureUser(ctx, domain.User{
			Email:        adminEmail,
			DisplayName:  "PanoptiCore Admin",
			PasswordHash: hash,
			Roles:        []domain.Role{domain.RoleAdmin},
		}); err != nil {
			return fmt.Errorf("seeding admin user: %w", err)
		}
	}

	if err := seedDefaultKPIs(ctx, repo); err != nil {
		return fmt.Errorf("seeding default kpis: %w", err)
	}
	if err := seedDefaultADRTypes(ctx, repo); err != nil {
		return fmt.Errorf("seeding default adr types: %w", err)
	}

	page, err := repo.ListComponents(ctx, domain.ComponentFilter{Limit: 1})
	if err != nil || page.Total > 0 {
		return err
	}
	if strings.EqualFold(os.Getenv("APP_ENV"), "production") && os.Getenv("SEED_DEMO_DATA") != "true" {
		return nil
	}

	ets, err := repo.ListElementTypes(ctx)
	if err != nil {
		return err
	}
	findET := func(metaType, key string) *string {
		for _, et := range ets {
			if et.MetaTypeKey == metaType && et.Key == key {
				id := et.ID
				return &id
			}
		}
		return nil
	}

	// Seed a compact Schwarz ARM example landscape (Merchandising Domain -> Core Catalog Team -> Article Service).
	dom, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "Domain",
		Name:           "Merchandising",
		Description:    "Core retail merchandising domain",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"retail", "core"},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	team, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "Team",
		Name:           "Core Catalog",
		Description:    "Accountable team for article master data and catalog services",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"platform-team"},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	capL1, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "Capability",
		ElementTypeID:  findET("Capability", "core"),
		Name:           "Retail Operations",
		Description:    "End-to-end retail value stream",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"L1"},
		Attributes:     map[string]any{"level_number": 1},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	capL2, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "Capability",
		ElementTypeID:  findET("Capability", "core"),
		ParentID:       &capL1.ID,
		Name:           "Merchandising",
		Description:    "Assortment, article master data, and pricing capabilities",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"L2"},
		Attributes:     map[string]any{"level_number": 2},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	capItem, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "Capability",
		ElementTypeID:  findET("Capability", "core"),
		ParentID:       &capL2.ID,
		Name:           "Article Management",
		Description:    "Maintain and publish retail article master data",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"L3"},
		Attributes:     map[string]any{"level_number": 3},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	capPricing, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "Capability",
		ElementTypeID:  findET("Capability", "supporting"),
		ParentID:       &capL2.ID,
		Name:           "Pricing & Promotions",
		Description:    "Calculate store and online retail prices",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"L3"},
		Attributes:     map[string]any{"level_number": 3},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	productCatalog, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "Product",
		ElementTypeID:  findET("Product", "digital"),
		Name:           "Retail Catalog Suite",
		OwnerTeamID:    &team.ID,
		Description:    "Unified product covering article master data and catalog APIs",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"core-product"},
		Attributes:     map[string]any{"business_criticality": "MissionCritical"},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	app, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "Application",
		ElementTypeID:  findET("Application", "standard"),
		Name:           "Article Service",
		Description:    "Authoritative article catalog application (ARM Macro Architecture)",
		LifecyclePhase: domain.LifecycleActive,
		OwnerTeamID:    &team.ID,
		Tags:           []string{"arm-core", "make"},
		Attributes:     map[string]any{"sourcing": "MAKE", "kind": "STANDARD", "hosting_model": "Cloud", "business_criticality": "MissionCritical", "gdpr_relevant": false},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	legacyPricingApp, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "Application",
		ElementTypeID:  findET("Application", "standard"),
		Name:           "Legacy ERP Pricing",
		Description:    "On-premise ERP pricing engine scheduled for cloud migration",
		LifecyclePhase: domain.LifecyclePhaseOut,
		OwnerTeamID:    &team.ID,
		Tags:           []string{"erp", "onprem"},
		Attributes:     map[string]any{"sourcing": "BUY", "kind": "STANDARD", "hosting_model": "OnPrem", "business_criticality": "BusinessCritical"},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	swComp, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "SoftwareComponent",
		ElementTypeID:  findET("SoftwareComponent", "backend"),
		Name:           "Article Sync Module",
		Description:    "Logical synchronization module inside Article Service",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"module"},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	microComp, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "MicroComponent",
		ElementTypeID:  findET("MicroComponent", "worker"),
		Name:           "article-sync-worker",
		Description:    "Independently deployable Go worker container",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"worker", "cloud"},
		Attributes:     map[string]any{"hosting_model": "Cloud"},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	svc, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "Service",
		Name:           "Article REST API",
		Description:    "Public internal REST API exposing article details",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"rest", "v1"},
		Attributes:     map[string]any{"service_type": "API", "visibility": "EXTERNAL"},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	dataObj, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "DataObject",
		Name:           "Article",
		Description:    "Primary managed Article master data object",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"master-data"},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	platform, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "Application",
		ElementTypeID:  findET("Application", "platform"),
		Name:           "STACKIT Cloud Foundry",
		Description:    "Managed PaaS platform runtime",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"platform", "stackit"},
		Attributes:     map[string]any{"sourcing": "USE", "kind": "PLATFORM", "hosting_model": "Cloud", "tenant_model": "MultiTenant"},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	siam, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "Application",
		ElementTypeID:  findET("Application", "platform"),
		Name:           "SIAM Identity Platform",
		Description:    "Central identity & SSO provider (platform-level dependency)",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"security", "sso"},
		Attributes:     map[string]any{"sourcing": "USE", "kind": "PLATFORM", "tenant_model": "MultiTenant"},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	ecomDomain, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "Domain",
		Name:           "E-Commerce",
		Description:    "Customer-facing online shop domain",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"digital"},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	checkoutTeam, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "Team",
		Name:           "Checkout Experience",
		Description:    "Owns shopping basket and checkout services",
		LifecyclePhase: domain.LifecycleActive,
		Tags:           []string{"stream-aligned"},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	basketApp, err := repo.CreateComponent(ctx, domain.Component{
		Type:           "Application",
		ElementTypeID:  findET("Application", "standard"),
		Name:           "Shopping Basket",
		Description:    "Online shopping cart consuming Article REST API",
		LifecyclePhase: domain.LifecycleActive,
		OwnerTeamID:    &checkoutTeam.ID,
		Tags:           []string{"ecommerce", "make"},
		Attributes:     map[string]any{"sourcing": "MAKE", "kind": "STANDARD"},
	}, adminEmail, "initial ARM seed")
	if err != nil {
		return err
	}

	rels := []domain.Relation{
		{SourceID: team.ID, TargetID: dom.ID, RelationType: "BELONGS_TO_DOMAIN"},
		{SourceID: team.ID, TargetID: app.ID, RelationType: "OWNS_APP"},
		{SourceID: team.ID, TargetID: legacyPricingApp.ID, RelationType: "OWNS_APP"},
		{SourceID: productCatalog.ID, TargetID: capItem.ID, RelationType: "SUPPORTS_CAPABILITY"},
		{SourceID: productCatalog.ID, TargetID: app.ID, RelationType: "CONTAINS_APPLICATION"},
		{SourceID: legacyPricingApp.ID, TargetID: capPricing.ID, RelationType: "REALIZES_FUNCTION"},
		{SourceID: app.ID, TargetID: swComp.ID, RelationType: "CONTAINS_COMPONENT"},
		{SourceID: swComp.ID, TargetID: microComp.ID, RelationType: "CONTAINS_MICROCOMPONENT"},
		{SourceID: app.ID, TargetID: svc.ID, RelationType: "IMPLEMENTS_SERVICE"},
		{SourceID: app.ID, TargetID: dataObj.ID, RelationType: "OWNS_DATA"},
		{SourceID: svc.ID, TargetID: capItem.ID, RelationType: "REALIZES_FUNCTION"},
		{SourceID: app.ID, TargetID: platform.ID, RelationType: "RUNS_ON"},
		{SourceID: platform.ID, TargetID: siam.ID, RelationType: "DEPENDS_ON_APP"},
		{SourceID: checkoutTeam.ID, TargetID: ecomDomain.ID, RelationType: "BELONGS_TO_DOMAIN"},
		{SourceID: checkoutTeam.ID, TargetID: basketApp.ID, RelationType: "OWNS_APP"},
		{SourceID: basketApp.ID, TargetID: svc.ID, RelationType: "CONSUMES_SERVICE"},
	}
	for _, rel := range rels {
		if _, err := repo.CreateRelation(ctx, rel, adminEmail, "initial ARM seed"); err != nil {
			return err
		}
	}

	if err := seedOrganization(ctx, repo, team.ID, checkoutTeam.ID); err != nil {
		return fmt.Errorf("seeding organization: %w", err)
	}

	// Seed default admin as Accountable owner of Level 2 Capability "Merchandising"
	if adminUser, uErr := repo.GetUserByEmail(ctx, adminEmail); uErr == nil {
		_, _ = repo.CreateSubscription(ctx, domain.Subscription{
			ComponentID: &capL2.ID,
			UserID:      &adminUser.ID,
			Role:        domain.SubRoleAccountable,
		})
	}

	// Seed sample SBOM entries on Article Service & child MicroComponent article-sync-worker
	_, _ = repo.AddBOMEntry(ctx, domain.BOMEntry{
		ComponentID: app.ID,
		Name:        "vue",
		Version:     "3.5.13",
		Vendor:      "Vue.js",
		PackageType: "framework",
		License:     "MIT",
		PURL:        "pkg:npm/vue@3.5.13",
		Source:      "manual",
	})
	_, _ = repo.AddBOMEntry(ctx, domain.BOMEntry{
		ComponentID: microComp.ID,
		Name:        "pgx",
		Version:     "5.13.0",
		Vendor:      "JackC",
		PackageType: "library",
		License:     "MIT",
		PURL:        "pkg:golang/github.com/jackc/pgx/v5@5.13.0",
		Source:      "cyclonedx",
	})
	_, _ = repo.AddBOMEntry(ctx, domain.BOMEntry{
		ComponentID: legacyPricingApp.ID,
		Name:        "spring-boot",
		Version:     "1.5.19",
		Vendor:      "VMware",
		PackageType: "framework",
		License:     "Apache-2.0",
		PURL:        "pkg:maven/org.springframework.boot/spring-boot@1.5.19",
		Source:      "cyclonedx",
	})

	return nil
}

func seedDefaultKPIs(ctx context.Context, repo Repository) error {
	existing, err := repo.ListKPIs(ctx, false)
	if err != nil {
		return err
	}
	// The settings row marks installations that already have the KPI, so a deleted one stays deleted.
	settings, err := Rows[domain.TechSettings](ctx, repo, nil)
	if err != nil {
		return err
	}
	if len(settings) == 0 {
		if err := PutRows(ctx, repo, domain.TechSettings{ID: "default", MediumMonths: 12}); err != nil {
			return err
		}
	}
	hasTechKPI := slices.ContainsFunc(existing, func(d domain.KPIDefinition) bool { return d.Key == TechRiskKPI })
	for _, def := range DefaultKPIDefinitions() {
		if len(existing) > 0 && (def.Key != TechRiskKPI || hasTechKPI || len(settings) > 0) {
			continue
		}
		if _, err := repo.CreateKPI(ctx, def); err != nil {
			return err
		}
	}
	return nil
}

func seedDefaultADRTypes(ctx context.Context, repo Repository) error {
	existing, err := repo.ListADRTypes(ctx)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return nil
	}
	for _, t := range DefaultADRTypes() {
		if _, err := repo.CreateADRType(ctx, t); err != nil {
			return err
		}
	}
	return nil
}
