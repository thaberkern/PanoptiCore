package domain

import "time"

// QualitySealStatus represents the verification state of an eligible Fact Sheet (SPEC-0018).
type QualitySealStatus string

const (
	QualitySealUnverified QualitySealStatus = "unverified"
	QualitySealValid      QualitySealStatus = "valid"
	QualitySealBroken     QualitySealStatus = "broken"
)

// IsQualitySealEligible returns true for all PanoptiCore Asset Fact Sheet types:
// Capability (Level 1-x), Product, Application, SoftwareComponent, MicroComponent,
// Domain, Team, DataObject, Service, and BusinessFunction.
func IsQualitySealEligible(metaType string) bool {
	switch metaType {
	case "Capability", "Product", "Application", "SoftwareComponent", "MicroComponent",
		"Domain", "Team", "DataObject", "Service", "BusinessFunction":
		return true
	default:
		return false
	}
}

// UserSummary is a safe, read-only user projection attached to components (e.g. Owner).
type UserSummary struct {
	ID          UserID `json:"id"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
	Inactive    bool   `json:"inactive,omitempty"`
}

// QualitySealTypeInterval configures the default confirmation interval for an Asset Type or Capability Level.
type QualitySealTypeInterval struct {
	MetaTypeKey           string `json:"meta_type_key"`
	CapabilityLevelNumber *int   `json:"capability_level_number,omitempty"`
	IntervalDays          int    `json:"interval_days"`
}

// QualitySealSettings holds the global Admin configuration for Quality Seal intervals and reminders.
type QualitySealSettings struct {
	DefaultIntervalDays int                       `json:"default_interval_days"`
	ReminderLeadDays    int                       `json:"reminder_lead_days"`
	TypeIntervals       []QualitySealTypeInterval `json:"type_intervals"`
	UpdatedBy           string                    `json:"updated_by,omitempty"`
	UpdatedAt           time.Time                 `json:"updated_at"`
}

// QualitySealAssetFilter defines filters for listing Quality Seal eligible assets in Admin.
type QualitySealAssetFilter struct {
	Query  string
	Type   string
	Status string // unverified | valid | broken | expiring_soon
	Limit  int
	Offset int
}
