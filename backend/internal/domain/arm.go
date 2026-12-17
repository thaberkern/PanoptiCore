package domain

import "time"

// DiagramScope matches Schwarz ARM flight levels (product = operational, domain = scaled).
type DiagramScope string

const (
	DiagramScopeProduct DiagramScope = "product"
	DiagramScopeDomain  DiagramScope = "domain"
)

// DiagramNode is a data-driven node in AutoDiagramDTO.
type DiagramNode struct {
	ID             string            `json:"id"`
	EntityID       ComponentID       `json:"entity_id"`
	EntityType     string            `json:"entity_type"`
	Label          string            `json:"label"`
	ParentNodeID   string            `json:"parent_node_id,omitempty"`
	Role           string            `json:"role"` // root | upstream | downstream | service | data | capability | platform | domain | team | external
	LifecyclePhase LifecyclePhase    `json:"lifecycle_phase"`
	Sourcing       string            `json:"sourcing,omitempty"`
	Metadata       map[string]any    `json:"metadata"`
}

// DiagramEdge is a directed relation in AutoDiagramDTO.
type DiagramEdge struct {
	ID            string     `json:"id"`
	RelationID    RelationID `json:"relation_id"`
	Source        string     `json:"source"`
	Target        string     `json:"target"`
	RelationType  string     `json:"relation_type"`
	Label         string     `json:"label"`
	IsCrossDomain bool       `json:"is_cross_domain"`
}

// AutoDiagramDTO is the response contract defined in spec/0001-arm-diagram-auto-generation.md.
type AutoDiagramDTO struct {
	Scope          DiagramScope      `json:"scope"`
	RootID         ComponentID       `json:"root_id"`
	RootName       string            `json:"root_name"`
	GeneratedAt    time.Time         `json:"generated_at"`
	Nodes          []DiagramNode     `json:"nodes"`
	Edges          []DiagramEdge     `json:"edges"`
	SourceVersions map[string]int64  `json:"source_versions"`
}

// NodePosition stores pinned Vue Flow coordinates for a saved diagram.
type NodePosition struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width,omitempty"`
	Height float64 `json:"height,omitempty"`
}

// PinnedDiagram represents a saved ARM diagram layout in the diagrams table.
type PinnedDiagram struct {
	ID        string                  `json:"id"`
	Name      string                  `json:"name"`
	Scope     DiagramScope            `json:"scope"`
	RootID    ComponentID             `json:"root_id"`
	Filters   map[string]any          `json:"filters"`
	Positions map[string]NodePosition `json:"positions"`
	Version   int64                   `json:"version"`
	CreatedBy string                  `json:"created_by"`
	CreatedAt time.Time               `json:"created_at"`
	UpdatedAt time.Time               `json:"updated_at"`
}

// ImpactItem represents one impacted component in an N-hop traversal.
type ImpactItem struct {
	ComponentID    ComponentID    `json:"component_id"`
	Name           string         `json:"name"`
	Type           string         `json:"type"`
	LifecyclePhase LifecyclePhase `json:"lifecycle_phase"`
	Direction      string         `json:"direction"` // upstream | downstream
	Hop            int            `json:"hop"`
	RelationType   string         `json:"relation_type"`
}

// ImpactAnalysisDTO bundles upstream and downstream N-hop impact results.
type ImpactAnalysisDTO struct {
	RootID     ComponentID  `json:"root_id"`
	RootName   string       `json:"root_name"`
	MaxDepth   int          `json:"max_depth"`
	Upstream   []ImpactItem `json:"upstream"`
	Downstream []ImpactItem `json:"downstream"`
}

// CapabilityMapNode represents a hierarchical capability with mapped apps for heatmap views.
type CapabilityMapNode struct {
	ID             ComponentID         `json:"id"`
	Name           string              `json:"name"`
	Type           string              `json:"type"`
	Description    string              `json:"description"`
	LifecyclePhase LifecyclePhase      `json:"lifecycle_phase"`
	Applications   []Component         `json:"applications"`
	Children       []CapabilityMapNode `json:"children"`
}
