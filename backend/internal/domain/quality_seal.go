package domain

import "time"

// QualitySealStatus represents the verification state of an eligible Fact Sheet (SPEC-0018).
type QualitySealStatus string

const (
	QualitySealUnverified QualitySealStatus = "unverified"
	QualitySealValid      QualitySealStatus = "valid"
	QualitySealBroken     QualitySealStatus = "broken"
)

// IsQualitySealEligible returns true for Fact Sheet types from Application upwards.
func IsQualitySealEligible(metaType string) bool {
	switch metaType {
	case "Application", "Product", "Capability", "Domain":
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
}

// QualitySealSettings holds the global Admin configuration for Quality Seal intervals and reminders.
type QualitySealSettings struct {
	DefaultIntervalDays int       `json:"default_interval_days"`
	ReminderLeadDays    int       `json:"reminder_lead_days"`
	UpdatedBy           string    `json:"updated_by,omitempty"`
	UpdatedAt           time.Time `json:"updated_at"`
}

// QualitySealAssetFilter defines filters for listing Quality Seal eligible assets in Admin.
type QualitySealAssetFilter struct {
	Query  string
	Type   string
	Status string // unverified | valid | broken | expiring_soon
	Limit  int
	Offset int
}
