package domain

import "time"

// FilterRule represents one condition over a fixed Fact Sheet field or a custom attribute ("attr:<key>").
type FilterRule struct {
	Field    string `json:"field"`
	Operator string `json:"operator"` // eq | neq | in | not_in | contains | not_contains | gt | gte | lt | lte | is_empty | is_not_empty
	Value    any    `json:"value,omitempty"`
}

// AdvancedFilter combines flat FilterRules with AND or OR.
type AdvancedFilter struct {
	Combinator string       `json:"combinator"` // AND | OR
	Rules      []FilterRule `json:"rules"`
}

// ComponentQueryRequest is the payload for POST /api/v1/components/query.
type ComponentQueryRequest struct {
	Query   string         `json:"query"`
	Filter  AdvancedFilter `json:"filter"`
	SortBy  string         `json:"sort_by,omitempty"`
	SortDir string         `json:"sort_dir,omitempty"`
	Cursor  string         `json:"cursor,omitempty"`
	Limit   int            `json:"limit"`
	Offset  int            `json:"offset"`
}

// SavedFilter persists a named personal or team-shared AdvancedFilter.
type SavedFilter struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Scope       string         `json:"scope"` // inventory | capabilities
	OwnerUserID UserID         `json:"owner_user_id"`
	IsShared    bool           `json:"is_shared"`
	Filter      AdvancedFilter `json:"filter"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}
