package domain

import "time"

// KPICalculationType enumerates declarative KPI computation strategies.
type KPICalculationType string

const (
	KPICalcRatioPct  KPICalculationType = "ratio_pct"
	KPICalcCount     KPICalculationType = "count"
	KPICalcNumberAgg KPICalculationType = "number_agg"
)

// KPIDirection specifies whether higher or lower values are better.
type KPIDirection string

const (
	KPIDirectionHigherIsBetter KPIDirection = "higher_is_better"
	KPIDirectionLowerIsBetter  KPIDirection = "lower_is_better"
)

// KPIScopeType specifies the organizational/architectural scope of a target or evaluation.
type KPIScopeType string

const (
	KPIScopeGlobal     KPIScopeType = "global"
	KPIScopeCapability KPIScopeType = "capability"
	KPIScopeDomain     KPIScopeType = "domain"
	KPIScopeTeam       KPIScopeType = "team"
)

// KPIStatus represents traffic-light compliance state.
type KPIStatus string

const (
	KPIStatusGreen  KPIStatus = "green"
	KPIStatusYellow KPIStatus = "yellow"
	KPIStatusRed    KPIStatus = "red"
	KPIStatusNoData KPIStatus = "no_data"
)

// KPITarget defines a target value and warning/critical thresholds for a KPI in a specific scope.
type KPITarget struct {
	ID                string       `json:"id"`
	KPIID             string       `json:"kpi_id"`
	ScopeType         KPIScopeType `json:"scope_type"`
	ScopeID           *ComponentID `json:"scope_id,omitempty"`
	TargetValue       float64      `json:"target_value"`
	WarningThreshold  float64      `json:"warning_threshold"`
	CriticalThreshold *float64     `json:"critical_threshold,omitempty"`
	TargetDate        *string      `json:"target_date,omitempty"` // YYYY-MM-DD
	CreatedAt         time.Time    `json:"created_at"`
	UpdatedAt         time.Time    `json:"updated_at"`
}

// KPIDefinition defines a declarative EAM KPI/metric.
type KPIDefinition struct {
	ID              string             `json:"id"`
	Key             string             `json:"key"`
	Name            string             `json:"name"`
	Description     string             `json:"description"`
	Category        string             `json:"category"` // strategy | lifecycle | portfolio | governance | arm | custom
	CalculationType KPICalculationType `json:"calculation_type"`
	AggOperator     string             `json:"agg_operator,omitempty"` // sum | avg | min | max
	AggField        string             `json:"agg_field,omitempty"`    // e.g. attr:annual_cost
	Unit            string             `json:"unit"`                   // percent | count | currency | score
	Direction       KPIDirection       `json:"direction"`
	BaseFilter      AdvancedFilter     `json:"base_filter"`
	MatchingFilter  *AdvancedFilter    `json:"matching_filter,omitempty"`
	Version         int64              `json:"version"`
	Targets         []KPITarget        `json:"targets,omitempty"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
}

// KPISnapshot records a historical point-in-time KPI evaluation for trend tracking.
type KPISnapshot struct {
	ID               string       `json:"id"`
	KPIID            string       `json:"kpi_id"`
	ScopeType        KPIScopeType `json:"scope_type"`
	ScopeID          *ComponentID `json:"scope_id,omitempty"`
	ActualValue      *float64     `json:"actual_value"`
	TargetValue      float64      `json:"target_value"`
	Status           KPIStatus    `json:"status"`
	NumeratorCount   int          `json:"numerator_count"`
	DenominatorCount int          `json:"denominator_count"`
	RecordedAt       time.Time    `json:"recorded_at"`
}

// KPIViolation identifies one component currently failing a KPI's target condition.
type KPIViolation struct {
	ComponentID    ComponentID    `json:"component_id"`
	Name           string         `json:"name"`
	Type           string         `json:"type"`
	LifecyclePhase LifecyclePhase `json:"lifecycle_phase"`
}

// KPIEvaluation is the live computed scorecard entry for one KPI in a requested scope.
type KPIEvaluation struct {
	KPIID               string         `json:"kpi_id"`
	Key                 string         `json:"key"`
	Name                string         `json:"name"`
	Description         string         `json:"description"`
	Category            string         `json:"category"`
	CalculationType     KPICalculationType `json:"calculation_type"`
	Unit                string         `json:"unit"`
	Direction           KPIDirection   `json:"direction"`
	ScopeType           KPIScopeType   `json:"scope_type"`
	ScopeID             *ComponentID   `json:"scope_id,omitempty"`
	ActualValue         *float64       `json:"actual_value"`
	TargetValue         float64        `json:"target_value"`
	WarningThreshold    float64        `json:"warning_threshold"`
	CriticalThreshold   *float64       `json:"critical_threshold,omitempty"`
	TargetDate          *string        `json:"target_date,omitempty"`
	Status              KPIStatus      `json:"status"`
	GapToTarget         *float64       `json:"gap_to_target,omitempty"`
	UnitsToTarget       int            `json:"units_to_target"`
	NumeratorCount      int            `json:"numerator_count"`
	DenominatorCount    int            `json:"denominator_count"`
	TrendDelta          *float64       `json:"trend_delta,omitempty"`
	BaseFilter          AdvancedFilter `json:"base_filter"`
	MatchingFilter      *AdvancedFilter `json:"matching_filter,omitempty"`
	ViolatingComponents []KPIViolation `json:"violating_components,omitempty"`
	EvaluatedAt         time.Time      `json:"evaluated_at"`
}

// KPILandscapeBreadcrumb represents one level in the drilldown/rollup navigation path.
type KPILandscapeBreadcrumb struct {
	ID         ComponentID `json:"id"`
	Name       string      `json:"name"`
	Type       string      `json:"type"`
	LevelLabel string      `json:"level_label"`
}

// KPILandscapeTile represents one system-landscape entity colored by KPI target compliance.
type KPILandscapeTile struct {
	ComponentID      ComponentID    `json:"component_id"`
	Name             string         `json:"name"`
	Type             string         `json:"type"`
	LevelLabel       string         `json:"level_label"`
	LifecyclePhase   LifecyclePhase `json:"lifecycle_phase"`
	ChildCount       int            `json:"child_count"`
	ChildTypeHint    string         `json:"child_type_hint,omitempty"`
	ActualValue      *float64       `json:"actual_value"`
	TargetValue      float64        `json:"target_value"`
	WarningThreshold float64        `json:"warning_threshold"`
	Status           KPIStatus      `json:"status"`
	NumeratorCount   int            `json:"numerator_count"`
	DenominatorCount int            `json:"denominator_count"`
	UnitsToTarget    int            `json:"units_to_target"`
}

// KPILandscapeResponse is returned by GET /api/v1/kpis/{id}/landscape.
type KPILandscapeResponse struct {
	KPI         KPIDefinition            `json:"kpi"`
	EntryType   string                   `json:"entry_type"` // capability | domain
	ParentID    *ComponentID             `json:"parent_id,omitempty"`
	Breadcrumbs []KPILandscapeBreadcrumb `json:"breadcrumbs"`
	Items       []KPILandscapeTile       `json:"items"`
	Total       int                      `json:"total"`
}
