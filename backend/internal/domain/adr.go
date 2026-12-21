package domain

import (
	"fmt"
	"time"
)

// ADRStatus enumerates the simple ADR lifecycle states (SPEC-0017).
type ADRStatus string

const (
	ADRStatusDraft      ADRStatus = "Draft"
	ADRStatusProposed   ADRStatus = "Proposed"
	ADRStatusAccepted   ADRStatus = "Accepted"
	ADRStatusDeprecated ADRStatus = "Deprecated"
	ADRStatusRejected   ADRStatus = "Rejected"
)

// ADRSectionDef defines an additional Markdown section configured on an ADRType.
type ADRSectionDef struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
	IsRequired  bool   `json:"is_required"`
	SortOrder   int    `json:"sort_order"`
}

// ADRFieldDef defines an additional structured field configured on an ADRType.
type ADRFieldDef struct {
	Key        string            `json:"key"`
	Label      string            `json:"label"`
	FieldType  AttributeFieldType `json:"field_type"` // text | number | select | multiselect | date | checkbox | url
	Options    []AttributeOption `json:"options,omitempty"`
	IsRequired bool              `json:"is_required"`
	SortOrder  int               `json:"sort_order"`
}

// ADRType defines an admin-configurable ADR template extending the mandatory core fields.
type ADRType struct {
	ID               string          `json:"id"`
	Key              string          `json:"key"`
	Name             string          `json:"name"`
	Description      string          `json:"description"`
	ColorToken       string          `json:"color_token"`
	AllowedMetaTypes []string        `json:"allowed_meta_types"`
	ExtraSections    []ADRSectionDef `json:"extra_sections"`
	CustomFields     []ADRFieldDef   `json:"custom_fields"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

// ADRAssetRef provides display metadata for linked components.
type ADRAssetRef struct {
	ID   ComponentID `json:"id"`
	Name string      `json:"name"`
	Type string      `json:"type"`
}

// ArchitectureDecision is an ADR attached to a primary architecture asset (SPEC-0017).
type ArchitectureDecision struct {
	ID                  string            `json:"id"`
	ADRNumber           int               `json:"adr_number"`
	Code                string            `json:"code"` // e.g. "ADR-0001"
	ADRTypeID           string            `json:"adr_type_id"`
	ADRTypeKey          string            `json:"adr_type_key,omitempty"`
	ADRTypeName         string            `json:"adr_type_name,omitempty"`
	ADRTypeColor        string            `json:"adr_type_color,omitempty"`
	ComponentID         ComponentID       `json:"component_id"`
	ComponentName       string            `json:"component_name,omitempty"`
	ComponentType       string            `json:"component_type,omitempty"`
	RelatedComponentIDs []ComponentID     `json:"related_component_ids"`
	RelatedAssets       []ADRAssetRef     `json:"related_assets,omitempty"`
	Title               string            `json:"title"`
	Status              ADRStatus         `json:"status"`
	DecisionDate        *string           `json:"decision_date,omitempty"` // YYYY-MM-DD
	Deciders            string            `json:"deciders"`
	Context             string            `json:"context"`  // Mandatory core Markdown section
	Decision            string            `json:"decision"` // Mandatory core Markdown section
	ExtraSectionsData   map[string]string `json:"extra_sections_data"`
	CustomFieldsData    map[string]any    `json:"custom_fields_data"`
	Tags                []string          `json:"tags"`
	CreatedBy           string            `json:"created_by"`
	UpdatedBy           string            `json:"updated_by"`
	Version             int64             `json:"version"`
	CreatedAt           time.Time         `json:"created_at"`
	UpdatedAt           time.Time         `json:"updated_at"`
}

// FormatADRCode formats an integer ADR number as "ADR-0001".
func FormatADRCode(num int) string {
	return fmt.Sprintf("ADR-%04d", num)
}

// ADRFilter configures listing/filtering of Architecture Decision Records.
type ADRFilter struct {
	Query              string
	ComponentID        ComponentID
	IncludeDescendants bool
	ADRTypeID          string
	ADRTypeKey         string
	Status             ADRStatus
	Limit              int
	Offset             int
}
