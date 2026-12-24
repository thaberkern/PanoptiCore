package store

import (
	"fmt"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

func validateKPIDefinition(def domain.KPIDefinition) error {
	if strings.TrimSpace(def.Key) == "" {
		return fmt.Errorf("%w: kpi key is required", domain.ErrValidation)
	}
	if strings.TrimSpace(def.Name) == "" {
		return fmt.Errorf("%w: kpi name is required", domain.ErrValidation)
	}
	switch def.CalculationType {
	case domain.KPICalcRatioPct, domain.KPICalcCount, domain.KPICalcNumberAgg:
	default:
		return fmt.Errorf("%w: invalid calculation_type %q", domain.ErrValidation, def.CalculationType)
	}
	if def.CalculationType == domain.KPICalcNumberAgg {
		switch strings.ToLower(strings.TrimSpace(def.AggOperator)) {
		case "sum", "avg", "min", "max":
		default:
			return fmt.Errorf("%w: agg_operator must be sum, avg, min, or max", domain.ErrValidation)
		}
		if strings.TrimSpace(def.AggField) == "" {
			return fmt.Errorf("%w: agg_field is required for number_agg", domain.ErrValidation)
		}
	}
	switch def.Direction {
	case domain.KPIDirectionHigherIsBetter, domain.KPIDirectionLowerIsBetter:
	default:
		return fmt.Errorf("%w: direction must be higher_is_better or lower_is_better", domain.ErrValidation)
	}
	return nil
}

func validateKPITarget(t domain.KPITarget) error {
	switch t.ScopeType {
	case domain.KPIScopeGlobal:
		if t.ScopeID != nil && *t.ScopeID != "" {
			return fmt.Errorf("%w: global target must not specify scope_id", domain.ErrValidation)
		}
	case domain.KPIScopeCapability, domain.KPIScopeDomain, domain.KPIScopeTeam:
		if t.ScopeID == nil || *t.ScopeID == "" {
			return fmt.Errorf("%w: scoped target requires scope_id", domain.ErrValidation)
		}
	default:
		return fmt.Errorf("%w: invalid scope_type %q", domain.ErrValidation, t.ScopeType)
	}
	return nil
}

// TechRiskKPI is the key of the KPI added with SPEC-0026.
const TechRiskKPI = "tech_risk_pct"

// DefaultKPIDefinitions returns the curated EAM KPIs specified in SPEC-0010 and SPEC-0026.
func DefaultKPIDefinitions() []domain.KPIDefinition {
	return []domain.KPIDefinition{
		{
			Key:             "cloud_readiness_pct",
			Name:            "Cloud & SaaS Readiness",
			Description:     "Percentage of active Applications hosted on Cloud or SaaS platforms.",
			Category:        "strategy",
			CalculationType: domain.KPICalcRatioPct,
			Unit:            "percent",
			Direction:       domain.KPIDirectionHigherIsBetter,
			BaseFilter: domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "type", Operator: "eq", Value: "Application"},
					{Field: "lifecycle_phase", Operator: "in", Value: []any{"PhaseIn", "Active", "PhaseOut"}},
				},
			},
			MatchingFilter: &domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "attr:hosting_model", Operator: "in", Value: []any{"Cloud", "SaaS"}},
				},
			},
			Targets: []domain.KPITarget{
				{ScopeType: domain.KPIScopeGlobal, TargetValue: 80, WarningThreshold: 65},
			},
		},
		{
			Key:             "eol_risk_pct",
			Name:            "Applications at End of Life",
			Description:     "Percentage of Applications and Software Components currently in EndOfLife phase.",
			Category:        "lifecycle",
			CalculationType: domain.KPICalcRatioPct,
			Unit:            "percent",
			Direction:       domain.KPIDirectionLowerIsBetter,
			BaseFilter: domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "type", Operator: "in", Value: []any{"Application", "SoftwareComponent"}},
				},
			},
			MatchingFilter: &domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "lifecycle_phase", Operator: "eq", Value: "EndOfLife"},
				},
			},
			Targets: []domain.KPITarget{
				{ScopeType: domain.KPIScopeGlobal, TargetValue: 0, WarningThreshold: 5},
			},
		},
		{
			Key:             TechRiskKPI,
			Name:            "Technology Risk",
			Description:     "Percentage of Applications using technology without security support, excluding accepted risks.",
			Category:        "lifecycle",
			CalculationType: domain.KPICalcRatioPct,
			Unit:            "percent",
			Direction:       domain.KPIDirectionLowerIsBetter,
			BaseFilter: domain.AdvancedFilter{
				Combinator: "AND",
				Rules:      []domain.FilterRule{{Field: "type", Operator: "eq", Value: "Application"}},
			},
			MatchingFilter: &domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "meta:tech_risk", Operator: "eq", Value: "high"},
					{Field: "tech:accepted", Operator: "eq", Value: false},
				},
			},
			Targets: []domain.KPITarget{
				{ScopeType: domain.KPIScopeGlobal, TargetValue: 0, WarningThreshold: 10},
			},
		},
		{
			Key:             "phase_out_ratio_pct",
			Name:            "Phase-Out Ratio",
			Description:     "Percentage of Applications in PhaseOut lifecycle stage.",
			Category:        "lifecycle",
			CalculationType: domain.KPICalcRatioPct,
			Unit:            "percent",
			Direction:       domain.KPIDirectionLowerIsBetter,
			BaseFilter: domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "type", Operator: "eq", Value: "Application"},
				},
			},
			MatchingFilter: &domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "lifecycle_phase", Operator: "eq", Value: "PhaseOut"},
				},
			},
			Targets: []domain.KPITarget{
				{ScopeType: domain.KPIScopeGlobal, TargetValue: 10, WarningThreshold: 20},
			},
		},
		{
			Key:             "ownership_coverage_pct",
			Name:            "Ownership Coverage",
			Description:     "Percentage of active Fact Sheets with an assigned Owner Team or Responsible/Accountable subscription.",
			Category:        "governance",
			CalculationType: domain.KPICalcRatioPct,
			Unit:            "percent",
			Direction:       domain.KPIDirectionHigherIsBetter,
			BaseFilter: domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "lifecycle_phase", Operator: "in", Value: []any{"Plan", "PhaseIn", "Active", "PhaseOut"}},
				},
			},
			MatchingFilter: &domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "meta:has_owner", Operator: "eq", Value: true},
				},
			},
			Targets: []domain.KPITarget{
				{ScopeType: domain.KPIScopeGlobal, TargetValue: 100, WarningThreshold: 85},
			},
		},
		{
			Key:             "required_attributes_pct",
			Name:            "Required Attributes Completeness",
			Description:     "Percentage of active Fact Sheets whose required custom attributes are completely populated.",
			Category:        "governance",
			CalculationType: domain.KPICalcRatioPct,
			Unit:            "percent",
			Direction:       domain.KPIDirectionHigherIsBetter,
			BaseFilter: domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "lifecycle_phase", Operator: "in", Value: []any{"PhaseIn", "Active", "PhaseOut"}},
				},
			},
			MatchingFilter: &domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "meta:attributes_complete", Operator: "eq", Value: true},
				},
			},
			Targets: []domain.KPITarget{
				{ScopeType: domain.KPIScopeGlobal, TargetValue: 95, WarningThreshold: 80},
			},
		},
		{
			Key:             "data_freshness_180d_pct",
			Name:            "Data Freshness (180d)",
			Description:     "Percentage of active Fact Sheets reviewed or updated within the last 180 days.",
			Category:        "governance",
			CalculationType: domain.KPICalcRatioPct,
			Unit:            "percent",
			Direction:       domain.KPIDirectionHigherIsBetter,
			BaseFilter: domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "lifecycle_phase", Operator: "in", Value: []any{"Plan", "PhaseIn", "Active", "PhaseOut"}},
				},
			},
			MatchingFilter: &domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "meta:updated_within_days", Operator: "lte", Value: 180},
				},
			},
			Targets: []domain.KPITarget{
				{ScopeType: domain.KPIScopeGlobal, TargetValue: 85, WarningThreshold: 70},
			},
		},
		{
			Key:             "orphan_applications_count",
			Name:            "Orphan Applications",
			Description:     "Count of Applications lacking a REALIZES or BELONGS_TO relation to a Capability or Product.",
			Category:        "portfolio",
			CalculationType: domain.KPICalcCount,
			Unit:            "count",
			Direction:       domain.KPIDirectionLowerIsBetter,
			BaseFilter: domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "type", Operator: "eq", Value: "Application"},
					{Field: "meta:has_relation", Operator: "neq", Value: "REALIZES"},
					{Field: "meta:has_relation", Operator: "neq", Value: "BELONGS_TO"},
				},
			},
			Targets: []domain.KPITarget{
				{ScopeType: domain.KPIScopeGlobal, TargetValue: 0, WarningThreshold: 3},
			},
		},
		{
			Key:             "capability_coverage_pct",
			Name:            "Capability Realization Coverage",
			Description:     "Percentage of Business Capabilities linked via REALIZES to at least one Product or Application.",
			Category:        "portfolio",
			CalculationType: domain.KPICalcRatioPct,
			Unit:            "percent",
			Direction:       domain.KPIDirectionHigherIsBetter,
			BaseFilter: domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "type", Operator: "eq", Value: "Capability"},
				},
			},
			MatchingFilter: &domain.AdvancedFilter{
				Combinator: "AND",
				Rules: []domain.FilterRule{
					{Field: "meta:has_relation", Operator: "eq", Value: "REALIZES"},
				},
			},
			Targets: []domain.KPITarget{
				{ScopeType: domain.KPIScopeGlobal, TargetValue: 95, WarningThreshold: 80},
			},
		},
	}
}
