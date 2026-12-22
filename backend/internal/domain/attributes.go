package domain

import "time"

// CapabilityLevel defines a global configurable hierarchy level (Level 1..N).
type CapabilityLevel struct {
	LevelNumber int       `json:"level_number"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	ColorToken  string    `json:"color_token"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// AttributeFieldType enumerates supported custom attribute UI/data types.
type AttributeFieldType string

const (
	FieldTypeText        AttributeFieldType = "text"
	FieldTypeTextarea    AttributeFieldType = "textarea"
	FieldTypeNumber      AttributeFieldType = "number"
	FieldTypeCheckbox    AttributeFieldType = "checkbox"
	FieldTypeSelect      AttributeFieldType = "select"
	FieldTypeMultiSelect AttributeFieldType = "multiselect"
	FieldTypeRadio       AttributeFieldType = "radio"
	FieldTypeDate        AttributeFieldType = "date"
	FieldTypeURL         AttributeFieldType = "url"
)

// AttributeOption defines a selectable value for select, multiselect, or radio attributes.
type AttributeOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Color string `json:"color,omitempty"`
}

// AttributeAssignment binds an AttributeDefinition to a meta_type with per-element required flag.
type AttributeAssignment struct {
	AttributeID string `json:"attribute_id,omitempty"`
	MetaTypeKey string `json:"meta_type_key"`
	IsRequired  bool   `json:"is_required"`
	Section     string `json:"section"`
	SortOrder   int    `json:"sort_order"`
}

// AttributeDefinition is an admin-configurable reusable custom attribute.
type AttributeDefinition struct {
	ID                string                `json:"id"`
	Key               string                `json:"key"`
	Label             string                `json:"label"`
	Description       string                `json:"description"`
	FieldType         AttributeFieldType    `json:"field_type"`
	Options           []AttributeOption     `json:"options"`
	DefaultValue      any                   `json:"default_value,omitempty"`
	IsHeatmapEligible bool                  `json:"is_heatmap_eligible"`
	Assignments       []AttributeAssignment `json:"assignments"`
	CreatedAt         time.Time             `json:"created_at"`
	UpdatedAt         time.Time             `json:"updated_at"`
}

// ElementType defines a configurable subtype for a meta_type (and optional capability level).
type ElementType struct {
	ID                    string    `json:"id"`
	MetaTypeKey           string    `json:"meta_type_key"`
	CapabilityLevelNumber *int      `json:"capability_level_number,omitempty"`
	Key                   string    `json:"key"`
	Label                 string    `json:"label"`
	Description           string    `json:"description"`
	ColorToken            string    `json:"color_token"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

// AttributeSetItem binds one AttributeDefinition into an AttributeSet with a required flag.
type AttributeSetItem struct {
	AttributeID string `json:"attribute_id"`
	IsRequired  bool   `json:"is_required"`
	SortOrder   int    `json:"sort_order"`
}

// AttributeSetBinding attaches an AttributeSet to a base meta_type or a specific ElementType.
type AttributeSetBinding struct {
	MetaTypeKey   *string `json:"meta_type_key,omitempty"`
	ElementTypeID *string `json:"element_type_id,omitempty"`
	SortOrder     int     `json:"sort_order"`
}

// AttributeSet is a reusable group of attributes attachable to base types or specific ElementTypes.
type AttributeSet struct {
	ID          string                `json:"id"`
	Key         string                `json:"key"`
	Label       string                `json:"label"`
	Description string                `json:"description"`
	Items       []AttributeSetItem    `json:"items"`
	Bindings    []AttributeSetBinding `json:"bindings"`
	CreatedAt   time.Time             `json:"created_at"`
	UpdatedAt   time.Time             `json:"updated_at"`
}

// SubscriptionRole represents RACI-style Fact Sheet ownership roles.
type SubscriptionRole string

const (
	SubRoleResponsible SubscriptionRole = "Responsible"
	SubRoleAccountable SubscriptionRole = "Accountable"
	SubRoleObserver    SubscriptionRole = "Observer"
)

// Subscription binds a user (or future OIDC subject) to a Fact Sheet or Capability Level.
type Subscription struct {
	ID                    string           `json:"id"`
	ComponentID           *ComponentID     `json:"component_id,omitempty"`
	CapabilityLevelNumber *int             `json:"capability_level_number,omitempty"`
	UserID                *UserID          `json:"user_id,omitempty"`
	ExternalSubject       string           `json:"external_subject,omitempty"`
	UserEmail             string           `json:"user_email"`
	UserDisplayName       string           `json:"user_display_name"`
	UserInactive          bool             `json:"user_inactive,omitempty"`
	Role                  SubscriptionRole `json:"role"`
	CreatedAt             time.Time        `json:"created_at"`
}

// SubscriptionFilter filters subscriptions by component, user, or capability level.
type SubscriptionFilter struct {
	ComponentID           ComponentID
	UserID                UserID
	CapabilityLevelNumber int
}

// CapabilityAnalyticsNode is one node in the hierarchical Capability Map + Heatmap rollup tree.
type CapabilityAnalyticsNode struct {
	ID                ComponentID               `json:"id"`
	Name              string                    `json:"name"`
	Type              string                    `json:"type"`
	Description       string                    `json:"description"`
	LevelNumber       int                       `json:"level_number"`
	LevelName         string                    `json:"level_name"`
	LifecyclePhase    LifecyclePhase            `json:"lifecycle_phase"`
	Subscriptions     []Subscription            `json:"subscriptions"`
	DirectProducts    []Component               `json:"direct_products"`
	DirectApps        []Component               `json:"direct_applications"`
	RolledUpAppCount  int                       `json:"rolled_up_app_count"`
	RolledUpApps      []Component               `json:"rolled_up_applications"`
	MetricBreakdown   map[string]int            `json:"metric_breakdown"`
	DominantValue     string                    `json:"dominant_value"`
	CloudReadinessPct int                       `json:"cloud_readiness_pct"`
	Children          []CapabilityAnalyticsNode `json:"children"`
}

// CapabilityAnalyticsDTO is the response of GET /api/v1/capabilities/analytics.
type CapabilityAnalyticsDTO struct {
	Metric          string                    `json:"metric"`
	RootID          ComponentID               `json:"root_id,omitempty"`
	Levels          []CapabilityLevel         `json:"levels"`
	AvailableMetrics []AttributeDefinition    `json:"available_metrics"`
	Items           []CapabilityAnalyticsNode `json:"items"`
}
