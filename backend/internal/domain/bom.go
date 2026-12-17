package domain

import "time"

// BOMEntry represents a single framework, library, or runtime dependency attached to a Component.
type BOMEntry struct {
	ID                  string      `json:"id"`
	ComponentID         ComponentID `json:"component_id"`
	Name                string      `json:"name"`
	Version             string      `json:"version"`
	Vendor              string      `json:"vendor"`
	PackageType         string      `json:"package_type"` // framework | library | runtime | os | container
	PURL                string      `json:"purl"`
	License             string      `json:"license"`
	Source              string      `json:"source"` // manual | cyclonedx | spdx
	SourceComponentID   ComponentID `json:"source_component_id,omitempty"`
	SourceComponentName string      `json:"source_component_name,omitempty"`
	CreatedAt           time.Time   `json:"created_at"`
	UpdatedAt           time.Time   `json:"updated_at"`
}

// BOMImportResult summarizes an SBOM import operation.
type BOMImportResult struct {
	Format   string     `json:"format"`
	Mode     string     `json:"mode"`
	Imported int        `json:"imported"`
	Items    []BOMEntry `json:"items"`
}
