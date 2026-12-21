package domain

import "time"

// CSVImportTemplate stores reusable column & value mappings for recurring CSV imports.
type CSVImportTemplate struct {
	ID                string                       `json:"id"`
	Name              string                       `json:"name"`
	MetaTypeKey       string                       `json:"meta_type_key"`
	HierarchyMode     string                       `json:"hierarchy_mode"`     // wide | parent_ref | flat
	DuplicateStrategy string                       `json:"duplicate_strategy"` // upsert | skip
	ColumnMapping     map[string]string            `json:"column_mapping"`     // csvHeader -> targetField
	ValueMapping      map[string]map[string]string `json:"value_mapping"`      // targetField -> { rawCSVValue -> targetValue }
	DefaultValues     map[string]any               `json:"default_values"`     // targetField -> fallback value
	CreatedBy         string                       `json:"created_by"`
	CreatedAt         time.Time                    `json:"created_at"`
	UpdatedAt         time.Time                    `json:"updated_at"`
}

// CSVParseResponse is returned by Phase 1 (Upload & Parse).
type CSVParseResponse struct {
	SessionID string     `json:"session_id"`
	Filename  string     `json:"filename"`
	Delimiter string     `json:"delimiter"`
	Headers   []string   `json:"headers"`
	RowCount  int        `json:"row_count"`
	Preview   [][]string `json:"preview"`
}

// CSVMappingConfig carries Phase 2 + Phase 3 settings into validation & execution.
type CSVMappingConfig struct {
	MetaTypeKey       string                       `json:"meta_type_key"`
	HierarchyMode     string                       `json:"hierarchy_mode"`     // wide | parent_ref | flat
	DuplicateStrategy string                       `json:"duplicate_strategy"` // upsert | skip
	ColumnMapping     map[string]string            `json:"column_mapping"`     // csvHeader -> targetField
	ValueMapping      map[string]map[string]string `json:"value_mapping"`      // targetField -> { rawValue -> targetValue }
	DefaultValues     map[string]any               `json:"default_values"`     // targetField -> default value
}

// CSVDistinctValue represents one unique raw CSV value and how many rows contain it.
type CSVDistinctValue struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// CSVDistinctValuesResponse returns distinct raw values (with counts) per mapped field for Phase 3.
type CSVDistinctValuesResponse struct {
	Fields map[string][]CSVDistinctValue `json:"fields"`
}

// CSVRowIssue describes a validation or execution error on a specific 1-based CSV row.
type CSVRowIssue struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

// CSVImportReport summarizes Phase 4 dry-run validation or actual execution.
type CSVImportReport struct {
	DryRun    bool          `json:"dry_run"`
	TotalRows int           `json:"total_rows"`
	Created   int           `json:"created"`
	Updated   int           `json:"updated"`
	Skipped   int           `json:"skipped"`
	Failed    int           `json:"failed"`
	Issues    []CSVRowIssue `json:"issues"`
}
