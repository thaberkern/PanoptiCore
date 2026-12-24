package domain

import (
	"errors"
	"time"
)

// Branded domain identifiers (Schwarz Go Principle 529).
type (
	ComponentID string
	RelationID  string
	UserID      string
)

// Role represents RBAC authorization levels.
type Role string

const (
	RoleViewer      Role = "Viewer"
	RoleContributor Role = "Contributor"
	RoleArchitect   Role = "Architect"
	RoleAdmin       Role = "Admin"
)

// LifecyclePhase represents LeanIX/ARM standard lifecycle phases.
type LifecyclePhase string

const (
	LifecyclePlan      LifecyclePhase = "Plan"
	LifecyclePhaseIn   LifecyclePhase = "PhaseIn"
	LifecycleActive    LifecyclePhase = "Active"
	LifecyclePhaseOut  LifecyclePhase = "PhaseOut"
	LifecycleEndOfLife LifecyclePhase = "EndOfLife"
)

// Sentinel errors checked with errors.Is.
var (
	ErrNotFound        = errors.New("resource not found")
	ErrVersionConflict = errors.New("version conflict")
	ErrValidation      = errors.New("validation failed")
	ErrUnauthorized    = errors.New("unauthorized")
	ErrForbidden       = errors.New("forbidden")
)

// MetaType defines a Fact Sheet node class in the meta-model.
type MetaType struct {
	Key         string         `json:"key"`
	Label       string         `json:"label"`
	Layer       string         `json:"layer"`
	Description string         `json:"description"`
	Schema      map[string]any `json:"schema"`
}

// MetaRelationType defines an allowed directed edge class.
type MetaRelationType struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	SourceTypes []string `json:"source_types"`
	TargetTypes []string `json:"target_types"`
	Description string   `json:"description"`
}

// MetaModel bundles all registered node types, relation types, capability levels, element types, attributes, and attribute sets.
type MetaModel struct {
	Types            []MetaType            `json:"types"`
	RelationTypes    []MetaRelationType    `json:"relation_types"`
	CapabilityLevels []CapabilityLevel     `json:"capability_levels"`
	ElementTypes     []ElementType         `json:"element_types"`
	Attributes       []AttributeDefinition `json:"attributes"`
	AttributeSets    []AttributeSet        `json:"attribute_sets"`
}

// Component is a versioned EAM / ARM Fact Sheet node.
type Component struct {
	ID                               ComponentID       `json:"id"`
	Type                             string            `json:"type"`
	ElementTypeID                    *string           `json:"element_type_id,omitempty"`
	ParentID                         *ComponentID      `json:"parent_id,omitempty"`
	Name                             string            `json:"name"`
	Description                      string            `json:"description"`
	LifecyclePhase                   LifecyclePhase    `json:"lifecycle_phase"`
	LifecycleDates                   map[string]string `json:"lifecycle_dates"`
	OwnerTeamID                      *ComponentID      `json:"owner_team_id,omitempty"`
	OwnerTeamName                    string            `json:"owner_team_name,omitempty"`
	OwnerUserID                      *UserID           `json:"owner_user_id,omitempty"`
	OwnerUser                        *UserSummary      `json:"owner_user,omitempty"`
	QualitySealStatus                QualitySealStatus `json:"quality_seal_status,omitempty"`
	QualitySealIntervalDays          *int              `json:"quality_seal_interval_days,omitempty"`
	QualitySealEffectiveIntervalDays int               `json:"quality_seal_effective_interval_days,omitempty"`
	QualitySealConfirmedAt           *time.Time        `json:"quality_seal_confirmed_at,omitempty"`
	QualitySealConfirmedBy           *UserID           `json:"quality_seal_confirmed_by,omitempty"`
	QualitySealConfirmedByUser       *UserSummary      `json:"quality_seal_confirmed_by_user,omitempty"`
	QualitySealExpiresAt             *time.Time        `json:"quality_seal_expires_at,omitempty"`
	QualitySealReminderSentAt        *time.Time        `json:"quality_seal_reminder_sent_at,omitempty"`
	QualitySealExpiringSoon          bool              `json:"quality_seal_expiring_soon,omitempty"`
	TechRisk                         *TechRisk         `json:"tech_risk,omitempty"`
	Tags                             []string          `json:"tags"`
	Attributes                       map[string]any    `json:"attributes"`
	Version                          int64             `json:"version"`
	DeletedAt                        *time.Time        `json:"deleted_at,omitempty"`
	CreatedAt                        time.Time         `json:"created_at"`
	UpdatedAt                        time.Time         `json:"updated_at"`
}

// ComponentVersion is an immutable snapshot in component_versions.
type ComponentVersion struct {
	EntityID     ComponentID `json:"entity_id"`
	Version      int64       `json:"version"`
	Snapshot     Component   `json:"snapshot"`
	ChangedBy    string      `json:"changed_by"`
	ChangedAt    time.Time   `json:"changed_at"`
	ChangeReason string      `json:"change_reason"`
}

// Relation is a versioned directed graph edge between two Components.
type Relation struct {
	ID           RelationID     `json:"id"`
	SourceID     ComponentID    `json:"source_id"`
	TargetID     ComponentID    `json:"target_id"`
	RelationType string         `json:"relation_type"`
	Attributes   map[string]any `json:"attributes"`
	ValidFrom    *time.Time     `json:"valid_from,omitempty"`
	ValidTo      *time.Time     `json:"valid_to,omitempty"`
	Version      int64          `json:"version"`
	DeletedAt    *time.Time     `json:"deleted_at,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
}

// RelationVersion is an immutable snapshot in relation_versions.
type RelationVersion struct {
	EntityID     RelationID `json:"entity_id"`
	Version      int64      `json:"version"`
	Snapshot     Relation   `json:"snapshot"`
	ChangedBy    string     `json:"changed_by"`
	ChangedAt    time.Time  `json:"changed_at"`
	ChangeReason string     `json:"change_reason"`
}

// ComponentFilter defines query filters and pagination for listing components.
type ComponentFilter struct {
	Query          string
	Type           string
	LifecyclePhase string
	Tag            string
	SortBy         string
	SortDir        string
	Cursor         string
	Limit          int
	Offset         int
}

// ComponentPage is a paginated list of Components supporting both offset and keyset cursor navigation.
type ComponentPage struct {
	Items      []Component `json:"items"`
	Total      int         `json:"total"`
	Limit      int         `json:"limit"`
	Offset     int         `json:"offset"`
	NextCursor string      `json:"next_cursor,omitempty"`
	HasMore    bool        `json:"has_more"`
}

// APIToken represents a Personal Access Token / M2M service token (secret hash never serialized).
type APIToken struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Prefix      string     `json:"prefix"`
	TokenHash   string     `json:"-"`
	OwnerUserID UserID     `json:"owner_user_id"`
	Roles       []Role     `json:"roles"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

// APITokenCreated is returned once upon PAT creation and includes the plaintext token.
type APITokenCreated struct {
	APIToken
	Token string `json:"token"`
}

// ValidAt reports whether the relation is valid at a point in time. The last day is included.
func (r Relation) ValidAt(at time.Time) bool {
	return (r.ValidFrom == nil || !r.ValidFrom.After(at)) && (r.ValidTo == nil || r.ValidTo.AddDate(0, 0, 1).After(at))
}
