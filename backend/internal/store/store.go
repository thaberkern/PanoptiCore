package store

import (
	"context"
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// Repository defines persistence operations for PanoptiCore.
type Repository interface {
	// Users (Phase 1 local auth)
	EnsureUser(ctx context.Context, user domain.User) error
	ListUsers(ctx context.Context) ([]domain.User, error)
	GetUserByEmail(ctx context.Context, email string) (domain.User, error)
	GetUserByID(ctx context.Context, id domain.UserID) (domain.User, error)

	// Local user management (SPEC-0023)
	CreateUser(ctx context.Context, user domain.User) (domain.User, error)
	ListManagedUsers(ctx context.Context, filter domain.UserFilter) ([]domain.ManagedUser, int, error)
	UpdateUserProfile(ctx context.Context, id domain.UserID, displayName string, role domain.Role) (domain.User, error)
	SetUserPassword(ctx context.Context, id domain.UserID, upd domain.PasswordUpdate) (domain.User, error)
	DeactivateUser(ctx context.Context, id domain.UserID) (domain.User, error)
	RecordUserLogin(ctx context.Context, id domain.UserID, at time.Time) error

	// API Tokens (Personal Access Tokens / M2M)
	CreateAPIToken(ctx context.Context, tok domain.APIToken) (domain.APIToken, error)
	ListAPITokens(ctx context.Context, ownerUserID domain.UserID, includeAll bool) ([]domain.APIToken, error)
	GetAPITokenByHash(ctx context.Context, tokenHash string) (domain.APIToken, error)
	TouchAPITokenLastUsed(ctx context.Context, id string) error
	RevokeAPIToken(ctx context.Context, id string, ownerUserID domain.UserID, isAdmin bool) error

	// Subscriptions (Responsible / Accountable / Observer)
	ListSubscriptions(ctx context.Context, filter domain.SubscriptionFilter) ([]domain.Subscription, error)
	CreateSubscription(ctx context.Context, sub domain.Subscription) (domain.Subscription, error)
	DeleteSubscription(ctx context.Context, id string) error

	// Meta-Model
	GetMetaModel(ctx context.Context) (domain.MetaModel, error)

	// Capability Levels (Global Admin Config)
	ListCapabilityLevels(ctx context.Context) ([]domain.CapabilityLevel, error)
	UpsertCapabilityLevel(ctx context.Context, lvl domain.CapabilityLevel) (domain.CapabilityLevel, error)
	ReorderCapabilityLevels(ctx context.Context, order []int) ([]domain.CapabilityLevel, error)
	DeleteCapabilityLevel(ctx context.Context, levelNumber int) error

	// Custom Attributes (Global Admin Config + Per-Element Assignments)
	ListAttributes(ctx context.Context) ([]domain.AttributeDefinition, error)
	GetAttribute(ctx context.Context, id string) (domain.AttributeDefinition, error)
	CreateAttribute(ctx context.Context, def domain.AttributeDefinition) (domain.AttributeDefinition, error)
	UpdateAttribute(ctx context.Context, def domain.AttributeDefinition) (domain.AttributeDefinition, error)
	DeleteAttribute(ctx context.Context, id string) error

	// Element Types (Subtypes) & Attribute Sets
	ListElementTypes(ctx context.Context) ([]domain.ElementType, error)
	CreateElementType(ctx context.Context, et domain.ElementType) (domain.ElementType, error)
	UpdateElementType(ctx context.Context, et domain.ElementType) (domain.ElementType, error)
	DeleteElementType(ctx context.Context, id string) error

	ListAttributeSets(ctx context.Context) ([]domain.AttributeSet, error)
	CreateAttributeSet(ctx context.Context, set domain.AttributeSet) (domain.AttributeSet, error)
	UpdateAttributeSet(ctx context.Context, set domain.AttributeSet) (domain.AttributeSet, error)
	DeleteAttributeSet(ctx context.Context, id string) error

	// Components (Fact Sheets) + Versioning
	ListComponents(ctx context.Context, filter domain.ComponentFilter) (domain.ComponentPage, error)
	QueryComponents(ctx context.Context, req domain.ComponentQueryRequest) (domain.ComponentPage, error)
	QueryComponentTree(ctx context.Context, req domain.ComponentTreeRequest) (domain.ComponentTreePage, error)
	GetComponent(ctx context.Context, id domain.ComponentID) (domain.Component, error)

	// Inventory Column Configurations (Global Admin Default + Per-User Overrides)
	GetInventoryColumns(ctx context.Context, userID domain.UserID) (domain.InventoryColumnConfig, error)
	SaveInventoryColumns(ctx context.Context, userID domain.UserID, cfg domain.InventoryColumnConfig) (domain.InventoryColumnConfig, error)
	DeleteUserInventoryColumns(ctx context.Context, userID domain.UserID) error

	// Component Bill of Materials (SBOM)
	ListBOMEntries(ctx context.Context, componentID domain.ComponentID, includeChildren bool) ([]domain.BOMEntry, error)
	AddBOMEntry(ctx context.Context, entry domain.BOMEntry) (domain.BOMEntry, error)
	DeleteBOMEntry(ctx context.Context, componentID domain.ComponentID, entryID string) error
	ImportBOMEntries(ctx context.Context, componentID domain.ComponentID, entries []domain.BOMEntry, mode string) ([]domain.BOMEntry, error)
	AllBOMEntries(ctx context.Context) (map[domain.ComponentID][]domain.BOMEntry, error)

	// Admin CSV Import Templates
	ListCSVTemplates(ctx context.Context) ([]domain.CSVImportTemplate, error)
	SaveCSVTemplate(ctx context.Context, tpl domain.CSVImportTemplate) (domain.CSVImportTemplate, error)
	DeleteCSVTemplate(ctx context.Context, id string) error

	// Saved Filter Presets
	ListSavedFilters(ctx context.Context, scope string, userID domain.UserID) ([]domain.SavedFilter, error)
	SaveFilter(ctx context.Context, sf domain.SavedFilter) (domain.SavedFilter, error)
	DeleteSavedFilter(ctx context.Context, id string, userID domain.UserID, isAdmin bool) error
	CreateComponent(ctx context.Context, comp domain.Component, changedBy, reason string) (domain.Component, error)
	UpdateComponent(ctx context.Context, comp domain.Component, expectedVersion int64, changedBy, reason string) (domain.Component, error)
	DeleteComponent(ctx context.Context, id domain.ComponentID, expectedVersion int64, changedBy, reason string) error
	ListComponentVersions(ctx context.Context, id domain.ComponentID) ([]domain.ComponentVersion, error)

	// Relations + Versioning
	ListRelations(ctx context.Context, componentID domain.ComponentID) ([]domain.Relation, error)
	CreateRelation(ctx context.Context, rel domain.Relation, changedBy, reason string) (domain.Relation, error)
	DeleteRelation(ctx context.Context, id domain.RelationID, changedBy, reason string) error

	// Pinned ARM Diagrams
	ListDiagrams(ctx context.Context) ([]domain.PinnedDiagram, error)
	GetDiagram(ctx context.Context, id string) (domain.PinnedDiagram, error)
	SaveDiagram(ctx context.Context, diag domain.PinnedDiagram) (domain.PinnedDiagram, error)
	DeleteDiagram(ctx context.Context, id string) error

	// Data-Driven EAM KPIs & Target Management (SPEC-0010)
	ListKPIs(ctx context.Context, includeTargets bool) ([]domain.KPIDefinition, error)
	GetKPI(ctx context.Context, id string, includeTargets bool) (domain.KPIDefinition, error)
	GetKPIByKey(ctx context.Context, key string, includeTargets bool) (domain.KPIDefinition, error)
	CreateKPI(ctx context.Context, def domain.KPIDefinition) (domain.KPIDefinition, error)
	UpdateKPI(ctx context.Context, def domain.KPIDefinition, expectedVersion int64) (domain.KPIDefinition, error)
	DeleteKPI(ctx context.Context, id string) error
	UpsertKPITarget(ctx context.Context, target domain.KPITarget) (domain.KPITarget, error)
	DeleteKPITarget(ctx context.Context, kpiID, targetID string) error
	RecordKPISnapshot(ctx context.Context, snap domain.KPISnapshot) (domain.KPISnapshot, error)
	ListKPISnapshots(ctx context.Context, kpiID string, scopeType domain.KPIScopeType, scopeID *domain.ComponentID) ([]domain.KPISnapshot, error)

	// Architecture Decision Records & Configurable ADR Types (SPEC-0017)
	ListADRTypes(ctx context.Context) ([]domain.ADRType, error)
	GetADRType(ctx context.Context, id string) (domain.ADRType, error)
	GetADRTypeByKey(ctx context.Context, key string) (domain.ADRType, error)
	CreateADRType(ctx context.Context, t domain.ADRType) (domain.ADRType, error)
	UpdateADRType(ctx context.Context, t domain.ADRType) (domain.ADRType, error)
	DeleteADRType(ctx context.Context, id string) error

	ListADRs(ctx context.Context, filter domain.ADRFilter) ([]domain.ArchitectureDecision, error)
	GetADR(ctx context.Context, idOrCode string) (domain.ArchitectureDecision, error)
	CreateADR(ctx context.Context, adr domain.ArchitectureDecision, actor string) (domain.ArchitectureDecision, error)
	UpdateADR(ctx context.Context, adr domain.ArchitectureDecision, expectedVersion int64, actor string) (domain.ArchitectureDecision, error)
	DeleteADR(ctx context.Context, id string) error

	// Quality Seal & Asset Ownership (SPEC-0018); SearchUsers finds active users only
	SearchUsers(ctx context.Context, query string, limit, offset int) ([]domain.User, int, error)
	GetQualitySealSettings(ctx context.Context) (domain.QualitySealSettings, error)
	UpdateQualitySealSettings(ctx context.Context, settings domain.QualitySealSettings) (domain.QualitySealSettings, error)
	ListQualitySealAssets(ctx context.Context, filter domain.QualitySealAssetFilter) (domain.ComponentPage, error)
	ConfirmQualitySeal(ctx context.Context, id domain.ComponentID, actorID domain.UserID, isAdmin bool, changedBy string) (domain.Component, error)
	SetQualitySealInterval(ctx context.Context, id domain.ComponentID, intervalDays *int, changedBy string) (domain.Component, error)
	ProcessQualitySealExpirations(ctx context.Context, now time.Time) ([]domain.Component, error)

	// Organization (SPEC-0024); the rules live in internal/org
	LoadOrganization(ctx context.Context) (*domain.Organization, error)
	// ChangeOrganization runs change on a snapshot and saves the result, one change at a time.
	// Nothing is saved if change returns an error.
	ChangeOrganization(ctx context.Context, change func(*domain.Organization) error) error

	// RowStore holds technology, task, survey and roadmap data (ADR-0009)
	RowStore
	// InTx runs fn in one transaction. Changes with the same lock run one after the other.
	InTx(ctx context.Context, lock string, fn func(Repository) error) error
}

// DefaultCapabilityLevels returns the default global Level 1..3 hierarchy.
func DefaultCapabilityLevels() []domain.CapabilityLevel {
	now := time.Now().UTC()
	return []domain.CapabilityLevel{
		{LevelNumber: 1, Name: "Level 1", Description: "Top-level strategic capability group", ColorToken: "primary", CreatedAt: now, UpdatedAt: now},
		{LevelNumber: 2, Name: "Level 2", Description: "Core business capability domain", ColorToken: "info", CreatedAt: now, UpdatedAt: now},
		{LevelNumber: 3, Name: "Level 3", Description: "Operational business capability", ColorToken: "success", CreatedAt: now, UpdatedAt: now},
	}
}

// DefaultAttributeDefinitions returns seeded custom attributes matching migration 0002.
func DefaultAttributeDefinitions() []domain.AttributeDefinition {
	now := time.Now().UTC()
	return []domain.AttributeDefinition{
		{
			ID:                "attr-hosting-model",
			Key:               "hosting_model",
			Label:             "Hosting Model",
			Description:       "Deployment environment (Cloud, SaaS, Hybrid, or OnPrem)",
			FieldType:         domain.FieldTypeSelect,
			IsHeatmapEligible: true,
			Options: []domain.AttributeOption{
				{Value: "Cloud", Label: "Cloud", Color: "success"},
				{Value: "SaaS", Label: "SaaS", Color: "info"},
				{Value: "Hybrid", Label: "Hybrid", Color: "warning"},
				{Value: "OnPrem", Label: "OnPrem", Color: "danger"},
			},
			Assignments: []domain.AttributeAssignment{
				{AttributeID: "attr-hosting-model", MetaTypeKey: "Application", IsRequired: false, Section: "Cloud & Operations", SortOrder: 10},
				{AttributeID: "attr-hosting-model", MetaTypeKey: "MicroComponent", IsRequired: false, Section: "Cloud & Operations", SortOrder: 10},
				{AttributeID: "attr-hosting-model", MetaTypeKey: "ITComponent", IsRequired: false, Section: "Cloud & Operations", SortOrder: 10},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID:                "attr-sourcing",
			Key:               "sourcing",
			Label:             "Sourcing (Make / Buy / Use)",
			Description:       "ARM application sourcing strategy",
			FieldType:         domain.FieldTypeRadio,
			IsHeatmapEligible: true,
			Options: []domain.AttributeOption{
				{Value: "MAKE", Label: "Make", Color: "primary"},
				{Value: "BUY", Label: "Buy", Color: "info"},
				{Value: "USE", Label: "Use", Color: "neutral"},
			},
			Assignments: []domain.AttributeAssignment{
				{AttributeID: "attr-sourcing", MetaTypeKey: "Application", IsRequired: false, Section: "ARM Strategy", SortOrder: 20},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID:                "attr-business-criticality",
			Key:               "business_criticality",
			Label:             "Business Criticality",
			Description:       "Impact on core business operations",
			FieldType:         domain.FieldTypeSelect,
			IsHeatmapEligible: true,
			Options: []domain.AttributeOption{
				{Value: "MissionCritical", Label: "Mission Critical", Color: "danger"},
				{Value: "BusinessCritical", Label: "Business Critical", Color: "warning"},
				{Value: "Operational", Label: "Operational", Color: "info"},
				{Value: "Administrative", Label: "Administrative", Color: "neutral"},
			},
			Assignments: []domain.AttributeAssignment{
				{AttributeID: "attr-business-criticality", MetaTypeKey: "Product", IsRequired: false, Section: "Governance", SortOrder: 10},
				{AttributeID: "attr-business-criticality", MetaTypeKey: "Application", IsRequired: false, Section: "Governance", SortOrder: 30},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID:                "attr-gdpr-relevant",
			Key:               "gdpr_relevant",
			Label:             "GDPR / Personal Data Relevant",
			Description:       "Indicates whether personal data is processed",
			FieldType:         domain.FieldTypeCheckbox,
			IsHeatmapEligible: true,
			Options:           []domain.AttributeOption{},
			Assignments: []domain.AttributeAssignment{
				{AttributeID: "attr-gdpr-relevant", MetaTypeKey: "Application", IsRequired: false, Section: "Compliance", SortOrder: 40},
				{AttributeID: "attr-gdpr-relevant", MetaTypeKey: "DataObject", IsRequired: false, Section: "Compliance", SortOrder: 10},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID:                "attr-tenant-model",
			Key:               "tenant_model",
			Label:             "Tenant Model",
			Description:       "Isolation model of a shared platform",
			FieldType:         domain.FieldTypeSelect,
			IsHeatmapEligible: true,
			Options: []domain.AttributeOption{
				{Value: "MultiTenant", Label: "Multi-Tenant", Color: "success"},
				{Value: "SingleTenant", Label: "Single-Tenant", Color: "info"},
				{Value: "Dedicated", Label: "Dedicated Instance", Color: "warning"},
			},
			Assignments: []domain.AttributeAssignment{},
			CreatedAt:   now,
			UpdatedAt:   now,
		},
		{
			ID: "attr-initiative-status", Key: domain.InitiativeStatus, Label: "Status", Description: "Stopped initiatives have no effect on the roadmap", FieldType: domain.FieldTypeSelect,
			Options: []domain.AttributeOption{
				{Value: "Idea", Label: "Idea", Color: "neutral"},
				{Value: "Planned", Label: "Planned", Color: "info"},
				{Value: "Running", Label: "Running", Color: "primary"},
				{Value: "Completed", Label: "Completed", Color: "success"},
				{Value: "Stopped", Label: "Stopped", Color: "danger"},
			},
			Assignments: []domain.AttributeAssignment{
				{AttributeID: "attr-initiative-status", MetaTypeKey: domain.TypeInitiative, Section: "Planning", SortOrder: 10},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID: "attr-initiative-start", Key: domain.InitiativeStart, Label: "Start", Description: "First day of the initiative", FieldType: domain.FieldTypeDate,
			Options: []domain.AttributeOption{},
			Assignments: []domain.AttributeAssignment{
				{AttributeID: "attr-initiative-start", MetaTypeKey: domain.TypeInitiative, Section: "Planning", SortOrder: 20},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
		{
			ID: "attr-initiative-end", Key: domain.InitiativeEnd, Label: "End", Description: "Last day of the initiative", FieldType: domain.FieldTypeDate,
			Options: []domain.AttributeOption{},
			Assignments: []domain.AttributeAssignment{
				{AttributeID: "attr-initiative-end", MetaTypeKey: domain.TypeInitiative, Section: "Planning", SortOrder: 30},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
	}
}

// DefaultElementTypes returns seeded subtypes per architecture level matching migration 0003.
func DefaultElementTypes() []domain.ElementType {
	now := time.Now().UTC()
	return []domain.ElementType{
		{ID: "et-cap-core", MetaTypeKey: "Capability", Key: "core", Label: "Core Capability", Description: "Differentiating core business capability", ColorToken: "primary", CreatedAt: now, UpdatedAt: now},
		{ID: "et-cap-supporting", MetaTypeKey: "Capability", Key: "supporting", Label: "Supporting Capability", Description: "Essential operational support capability", ColorToken: "info", CreatedAt: now, UpdatedAt: now},
		{ID: "et-cap-enabling", MetaTypeKey: "Capability", Key: "enabling", Label: "Enabling Capability", Description: "Foundational enabling capability", ColorToken: "neutral", CreatedAt: now, UpdatedAt: now},
		{ID: "et-prod-digital", MetaTypeKey: "Product", Key: "digital", Label: "Digital Product", Description: "Customer- or business-facing digital product", ColorToken: "primary", CreatedAt: now, UpdatedAt: now},
		{ID: "et-prod-platform", MetaTypeKey: "Product", Key: "platform_product", Label: "Platform Product", Description: "Internal platform product serving multiple teams", ColorToken: "info", CreatedAt: now, UpdatedAt: now},
		{ID: "et-app-standard", MetaTypeKey: "Application", Key: "standard", Label: "Standard Application", Description: "Standalone ARM business application", ColorToken: "info", CreatedAt: now, UpdatedAt: now},
		{ID: "et-app-platform", MetaTypeKey: "Application", Key: "platform", Label: "Platform", Description: "Shared software/runtime platform (e.g. SAP, ServiceNow, STACKIT)", ColorToken: "warning", CreatedAt: now, UpdatedAt: now},
		{ID: "et-app-module", MetaTypeKey: "Application", Key: "module", Label: "Platform Module", Description: "Functional module running on a Platform", ColorToken: "success", CreatedAt: now, UpdatedAt: now},
		{ID: "et-sw-backend", MetaTypeKey: "SoftwareComponent", Key: "backend", Label: "Backend Module", Description: "Server-side logical software module", ColorToken: "info", CreatedAt: now, UpdatedAt: now},
		{ID: "et-sw-frontend", MetaTypeKey: "SoftwareComponent", Key: "frontend", Label: "Frontend Module", Description: "Client-side web/UI software module", ColorToken: "primary", CreatedAt: now, UpdatedAt: now},
		{ID: "et-micro-api", MetaTypeKey: "MicroComponent", Key: "api_service", Label: "API Service", Description: "Deployable HTTP/gRPC API container", ColorToken: "info", CreatedAt: now, UpdatedAt: now},
		{ID: "et-micro-worker", MetaTypeKey: "MicroComponent", Key: "worker", Label: "Background Worker", Description: "Async event/batch worker container", ColorToken: "success", CreatedAt: now, UpdatedAt: now},
		{ID: "et-micro-ui", MetaTypeKey: "MicroComponent", Key: "web_ui", Label: "Web UI", Description: "Deployable SPA/SSR frontend container", ColorToken: "primary", CreatedAt: now, UpdatedAt: now},
		{ID: "et-init-program", MetaTypeKey: domain.TypeInitiative, Key: "program", Label: "Program", Description: "Bundles several projects", ColorToken: "primary", CreatedAt: now, UpdatedAt: now},
		{ID: "et-init-project", MetaTypeKey: domain.TypeInitiative, Key: "project", Label: "Project", Description: "Single project with planned changes", ColorToken: "info", CreatedAt: now, UpdatedAt: now},
	}
}

// DefaultAttributeSets returns seeded reusable attribute sets matching migration 0003.
func DefaultAttributeSets() []domain.AttributeSet {
	now := time.Now().UTC()
	platformID := "et-app-platform"
	return []domain.AttributeSet{
		{
			ID:          "set-platform-governance",
			Key:         "platform_governance",
			Label:       "Platform Governance",
			Description: "Attributes specific to shared Platform applications",
			Items: []domain.AttributeSetItem{
				{AttributeID: "attr-tenant-model", IsRequired: true, SortOrder: 10},
			},
			Bindings: []domain.AttributeSetBinding{
				{ElementTypeID: &platformID, SortOrder: 10},
			},
			CreatedAt: now,
			UpdatedAt: now,
		},
	}
}

// DefaultMetaModel returns the canonical Schwarz ARM + EAM meta-model seed.
func DefaultMetaModel() domain.MetaModel {
	return domain.MetaModel{
		Types: []domain.MetaType{
			{Key: "Domain", Label: "Domain", Layer: "Organization", Description: "Organizational grouping of teams and applications", Schema: map[string]any{}},
			{Key: "Team", Label: "Team", Layer: "Organization", Description: "Accountable engineering team owning one or more applications", Schema: map[string]any{}},
			{Key: "Capability", Label: "Business Capability", Layer: "Business", Description: "Hierarchical building block defining what the business does", Schema: map[string]any{}},
			{Key: "BusinessFunction", Label: "Business Function", Layer: "Business", Description: "Actionable functional breakdown of a Capability", Schema: map[string]any{}},
			{Key: "Product", Label: "Product", Layer: "Business", Description: "Business/IT product realizing Capabilities and grouping Applications", Schema: map[string]any{}},
			{Key: "Application", Label: "Application", Layer: "Application", Description: "Independent ARM Macro Architecture unit (Make/Buy/Use, Standard/Platform/Module)", Schema: map[string]any{}},
			{Key: "Service", Label: "Service", Layer: "Application", Description: "Exposed application interface (UI, API, or Event)", Schema: map[string]any{}},
			{Key: "SoftwareComponent", Label: "Component", Layer: "Application", Description: "Logical software module inside an Application", Schema: map[string]any{}},
			{Key: "MicroComponent", Label: "Micro Component", Layer: "Application", Description: "Independently deployable ARM Micro Architecture unit", Schema: map[string]any{}},
			{Key: "DataObject", Label: "Data Object", Layer: "Data", Description: "Primary managed business data object owned by an Application", Schema: map[string]any{}},
			{Key: "ITComponent", Label: "IT Component", Layer: "Technology", Description: "Runtime, database, SaaS, or platform installation (e.g., SAP SID, STACKIT)", Schema: map[string]any{}},
			{Key: domain.TypeInitiative, Label: "Initiative", Layer: "Business", Description: "Project or program that bundles planned changes of the landscape", Schema: map[string]any{}},
			{Key: "Diagram", Label: "ARM Diagram", Layer: "Visual", Description: "Saved ARM diagram layout referencing live Fact Sheets", Schema: map[string]any{}},
		},
		RelationTypes: []domain.MetaRelationType{
			{Key: "OWNS_APP", Label: "Owns Application", SourceTypes: []string{"Team"}, TargetTypes: []string{"Application"}, Description: "1 Team accountable for an Application"},
			{Key: "BELONGS_TO_DOMAIN", Label: "Belongs to Domain", SourceTypes: []string{"Team", "Application", "Product"}, TargetTypes: []string{"Domain"}, Description: "Organizational domain membership"},
			{Key: "SUPPORTS_CAPABILITY", Label: "Supports Capability", SourceTypes: []string{"Product"}, TargetTypes: []string{"Capability", "BusinessFunction"}, Description: "Product realizing or supporting a Capability"},
			{Key: "CONTAINS_APPLICATION", Label: "Contains Application", SourceTypes: []string{"Product"}, TargetTypes: []string{"Application"}, Description: "Product grouping one or more Applications"},
			{Key: "IMPLEMENTS_SERVICE", Label: "Implements Service", SourceTypes: []string{"Application"}, TargetTypes: []string{"Service"}, Description: "Application exposes a UI, API, or Event Service"},
			{Key: "CONSUMES_SERVICE", Label: "Consumes Service", SourceTypes: []string{"Application"}, TargetTypes: []string{"Service"}, Description: "ARM Dependency via exposed Service"},
			{Key: "DEPENDS_ON_APP", Label: "Depends on Application", SourceTypes: []string{"Application"}, TargetTypes: []string{"Application"}, Description: "Simplified ARM Dependency between Applications"},
			{Key: "OWNS_DATA", Label: "Owns Data Object", SourceTypes: []string{"Application"}, TargetTypes: []string{"DataObject"}, Description: "Primary managed Data Object ownership"},
			{Key: "EXCHANGES_DATA", Label: "Exchanges Data Object", SourceTypes: []string{"Service"}, TargetTypes: []string{"DataObject"}, Description: "Data Object exchanged through a Service"},
			{Key: "REALIZES_FUNCTION", Label: "Realizes Capability / Function", SourceTypes: []string{"Service", "Application"}, TargetTypes: []string{"BusinessFunction", "Capability"}, Description: "Service or Application realizing a Business Function or Capability"},
			{Key: "PART_OF_CAPABILITY", Label: "Part of Capability", SourceTypes: []string{"BusinessFunction", "Capability"}, TargetTypes: []string{"Capability"}, Description: "Hierarchical Capability / Business Function parent"},
			{Key: "RUNS_ON", Label: "Runs On Platform / IT Component", SourceTypes: []string{"Application"}, TargetTypes: []string{"Application", "ITComponent"}, Description: "Module running on a Platform or IT Component"},
			{Key: "CONTAINS_COMPONENT", Label: "Contains Component", SourceTypes: []string{"Application"}, TargetTypes: []string{"SoftwareComponent", "MicroComponent"}, Description: "Application broken down into logical Components"},
			{Key: "CONTAINS_MICROCOMPONENT", Label: "Contains Micro Component", SourceTypes: []string{"SoftwareComponent", "Application"}, TargetTypes: []string{"MicroComponent"}, Description: "Component broken down into deployable Micro Components"},
			{Key: domain.RelImprovesCapability, Label: "Improves Capability", SourceTypes: []string{domain.TypeInitiative}, TargetTypes: []string{"Capability"}, Description: "Initiative improving a Capability"},
			{Key: domain.RelDependsOnInitiative, Label: "Depends on Initiative", SourceTypes: []string{domain.TypeInitiative}, TargetTypes: []string{domain.TypeInitiative}, Description: "Initiative that needs the result of another one"},
		},
		CapabilityLevels: DefaultCapabilityLevels(),
		ElementTypes:     DefaultElementTypes(),
		Attributes:       DefaultAttributeDefinitions(),
		AttributeSets:    DefaultAttributeSets(),
	}
}
