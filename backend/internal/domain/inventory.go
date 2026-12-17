package domain

import "time"

// InventoryColumnDef describes one column in the Inventory table configuration.
type InventoryColumnDef struct {
	Key     string `json:"key"`
	Visible bool   `json:"visible"`
}

// InventoryColumnConfig stores the global Admin default or a per-user override.
type InventoryColumnConfig struct {
	Columns        []InventoryColumnDef `json:"columns"`
	DefaultSortBy  string               `json:"default_sort_by"`
	DefaultSortDir string               `json:"default_sort_dir"`
	IsCustom       bool                 `json:"is_custom"`
	UpdatedAt      time.Time            `json:"updated_at"`
}

// ComponentTreeRequest queries one level of the lazy-loaded Inventory hierarchy tree.
type ComponentTreeRequest struct {
	ParentID ComponentID    `json:"parent_id,omitempty"`
	Query    string         `json:"query,omitempty"`
	Filter   AdvancedFilter `json:"filter"`
	SortBy   string         `json:"sort_by,omitempty"`
	SortDir  string         `json:"sort_dir,omitempty"`
	Cursor   string         `json:"cursor,omitempty"`
	Limit    int            `json:"limit"`
	Offset   int            `json:"offset"`
}

// ComponentTreeNode represents one row in the hierarchical Inventory tree list.
type ComponentTreeNode struct {
	Component        Component `json:"component"`
	ElementTypeLabel string    `json:"element_type_label,omitempty"`
	HasChildren      bool      `json:"has_children"`
	ChildCount       int       `json:"child_count"`
}

// ComponentTreePage is a paginated level of tree nodes.
type ComponentTreePage struct {
	ParentID   ComponentID         `json:"parent_id,omitempty"`
	Items      []ComponentTreeNode `json:"items"`
	Total      int                 `json:"total"`
	Limit      int                 `json:"limit"`
	Offset     int                 `json:"offset"`
	NextCursor string              `json:"next_cursor,omitempty"`
	HasMore    bool                `json:"has_more"`
}

// AsyncJob represents a background bulk import/export/scale-seed task (SPEC-0013).
type AsyncJob struct {
	ID             string         `json:"id"`
	JobType        string         `json:"job_type"`
	Status         string         `json:"status"` // pending | running | completed | failed
	ProgressPct    int            `json:"progress_pct"`
	TotalItems     int            `json:"total_items"`
	ProcessedItems int            `json:"processed_items"`
	Result         map[string]any `json:"result"`
	ErrorMessage   string         `json:"error_message,omitempty"`
	CreatedBy      string         `json:"created_by"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}
