package store

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

var reservedADRCoreKeys = map[string]bool{
	"id": true, "adr_number": true, "code": true, "title": true, "status": true,
	"adr_type_id": true, "component_id": true, "related_component_ids": true,
	"decision_date": true, "deciders": true, "context": true, "decision": true, "tags": true,
}

func validateADRType(t domain.ADRType) error {
	if strings.TrimSpace(t.Key) == "" {
		return fmt.Errorf("%w: adr type key is required", domain.ErrValidation)
	}
	if strings.TrimSpace(t.Name) == "" {
		return fmt.Errorf("%w: adr type name is required", domain.ErrValidation)
	}
	seenSec := map[string]bool{}
	for _, s := range t.ExtraSections {
		k := strings.TrimSpace(s.Key)
		if k == "" || strings.TrimSpace(s.Label) == "" {
			return fmt.Errorf("%w: extra section key and label are required", domain.ErrValidation)
		}
		if reservedADRCoreKeys[strings.ToLower(k)] {
			return fmt.Errorf("%w: section key %q is a reserved core field", domain.ErrValidation, k)
		}
		if seenSec[k] {
			return fmt.Errorf("%w: duplicate extra section key %q", domain.ErrValidation, k)
		}
		seenSec[k] = true
	}
	seenFld := map[string]bool{}
	for _, f := range t.CustomFields {
		k := strings.TrimSpace(f.Key)
		if k == "" || strings.TrimSpace(f.Label) == "" {
			return fmt.Errorf("%w: custom field key and label are required", domain.ErrValidation)
		}
		if reservedADRCoreKeys[strings.ToLower(k)] {
			return fmt.Errorf("%w: custom field key %q is a reserved core field", domain.ErrValidation, k)
		}
		if seenFld[k] {
			return fmt.Errorf("%w: duplicate custom field key %q", domain.ErrValidation, k)
		}
		seenFld[k] = true
	}
	return nil
}

func validateADR(adr *domain.ArchitectureDecision, adrType domain.ADRType, primaryComp domain.Component) error {
	if strings.TrimSpace(adr.Title) == "" {
		return fmt.Errorf("%w: title is required", domain.ErrValidation)
	}
	if strings.TrimSpace(adr.Context) == "" {
		return fmt.Errorf("%w: context is required", domain.ErrValidation)
	}
	if strings.TrimSpace(adr.Decision) == "" {
		return fmt.Errorf("%w: decision is required", domain.ErrValidation)
	}
	if adr.Status == "" {
		adr.Status = domain.ADRStatusDraft
	}
	switch adr.Status {
	case domain.ADRStatusDraft, domain.ADRStatusProposed, domain.ADRStatusAccepted, domain.ADRStatusDeprecated, domain.ADRStatusRejected:
	default:
		return fmt.Errorf("%w: invalid status %q", domain.ErrValidation, adr.Status)
	}

	if adr.Status == domain.ADRStatusAccepted && (adr.DecisionDate == nil || strings.TrimSpace(*adr.DecisionDate) == "") {
		today := time.Now().UTC().Format("2006-01-02")
		adr.DecisionDate = &today
	}

	if len(adrType.AllowedMetaTypes) > 0 && !slices.Contains(adrType.AllowedMetaTypes, primaryComp.Type) {
		return fmt.Errorf("%w: adr type %q is not allowed for asset type %q", domain.ErrValidation, adrType.Name, primaryComp.Type)
	}

	if adr.ExtraSectionsData == nil {
		adr.ExtraSectionsData = map[string]string{}
	}
	for _, sec := range adrType.ExtraSections {
		if sec.IsRequired && strings.TrimSpace(adr.ExtraSectionsData[sec.Key]) == "" {
			return fmt.Errorf("%w: required section %q (%s) is empty", domain.ErrValidation, sec.Label, sec.Key)
		}
	}

	if adr.CustomFieldsData == nil {
		adr.CustomFieldsData = map[string]any{}
	}
	for _, fld := range adrType.CustomFields {
		val, exists := adr.CustomFieldsData[fld.Key]
		empty := !exists || val == nil
		if !empty {
			if s, ok := val.(string); ok && strings.TrimSpace(s) == "" {
				empty = true
			}
		}
		if fld.IsRequired && empty {
			return fmt.Errorf("%w: required field %q (%s) is missing", domain.ErrValidation, fld.Label, fld.Key)
		}
	}

	if adr.RelatedComponentIDs == nil {
		adr.RelatedComponentIDs = []domain.ComponentID{}
	}
	if adr.Tags == nil {
		adr.Tags = []string{}
	}
	return nil
}

func parseADRNumberFromCode(raw string) (int, bool) {
	cleaned := strings.ToUpper(strings.TrimSpace(raw))
	if strings.HasPrefix(cleaned, "ADR-") {
		n, err := strconv.Atoi(strings.TrimPrefix(cleaned, "ADR-"))
		if err == nil && n > 0 {
			return n, true
		}
	}
	return 0, false
}

// DefaultADRTypes returns the 3 seeded ADR templates specified in SPEC-0017.
func DefaultADRTypes() []domain.ADRType {
	return []domain.ADRType{
		{
			Key:         "nygard_adr",
			Name:        "Standard Architecture Decision (Nygard)",
			Description: "Classic lightweight ADR extending Context & Decision with Consequences and impact metadata.",
			ColorToken:  "info",
			ExtraSections: []domain.ADRSectionDef{
				{
					Key:         "consequences",
					Label:       "Consequences",
					Description: "Positive and negative consequences, trade-offs, and follow-up actions.",
					Placeholder: "List trade-offs, risks, and operational implications...",
					IsRequired:  true,
					SortOrder:   1,
				},
			},
			CustomFields: []domain.ADRFieldDef{
				{
					Key:       "decision_impact",
					Label:     "Decision Impact",
					FieldType: domain.FieldTypeSelect,
					Options: []domain.AttributeOption{
						{Value: "Low", Label: "Low"},
						{Value: "Medium", Label: "Medium"},
						{Value: "High", Label: "High"},
					},
					SortOrder: 1,
				},
				{
					Key:       "review_date",
					Label:     "Next Review Date",
					FieldType: domain.FieldTypeDate,
					SortOrder: 2,
				},
			},
		},
		{
			Key:         "madr",
			Name:        "MADR (Markdown Any Decision Record)",
			Description: "Structured MADR format capturing Decision Drivers, Considered Options, and Consequences.",
			ColorToken:  "primary",
			ExtraSections: []domain.ADRSectionDef{
				{
					Key:         "decision_drivers",
					Label:       "Decision Drivers",
					Description: "Key quality attributes, constraints, and business forces.",
					IsRequired:  false,
					SortOrder:   1,
				},
				{
					Key:         "considered_options",
					Label:       "Considered Options",
					Description: "Alternatives evaluated including pros and cons.",
					IsRequired:  true,
					SortOrder:   2,
				},
				{
					Key:         "consequences",
					Label:       "Consequences",
					Description: "Expected positive and negative outcomes.",
					IsRequired:  true,
					SortOrder:   3,
				},
			},
			CustomFields: []domain.ADRFieldDef{
				{
					Key:       "cost_impact",
					Label:     "Cost Impact",
					FieldType: domain.FieldTypeSelect,
					Options: []domain.AttributeOption{
						{Value: "Neutral", Label: "Neutral"},
						{Value: "Savings", Label: "Savings"},
						{Value: "Additional Cost", Label: "Additional Cost"},
					},
					SortOrder: 1,
				},
			},
		},
		{
			Key:         "architecture_waiver",
			Name:        "Architecture / Security Waiver",
			Description: "Time-boxed exception from an architecture or security standard with mandatory risk & remediation plan.",
			ColorToken:  "warning",
			ExtraSections: []domain.ADRSectionDef{
				{
					Key:         "risk_assessment",
					Label:       "Risk Assessment",
					Description: "Impact and likelihood of deviating from the target standard.",
					IsRequired:  true,
					SortOrder:   1,
				},
				{
					Key:         "compensating_controls",
					Label:       "Compensating Controls & Remediation Plan",
					Description: "Mitigating measures and concrete plan to return to compliance.",
					IsRequired:  true,
					SortOrder:   2,
				},
			},
			CustomFields: []domain.ADRFieldDef{
				{
					Key:        "risk_level",
					Label:      "Risk Level",
					FieldType:  domain.FieldTypeSelect,
					IsRequired: true,
					Options: []domain.AttributeOption{
						{Value: "Low", Label: "Low"},
						{Value: "Medium", Label: "Medium"},
						{Value: "High", Label: "High"},
						{Value: "Critical", Label: "Critical"},
					},
					SortOrder: 1,
				},
				{
					Key:        "valid_until",
					Label:      "Waiver Valid Until",
					FieldType:  domain.FieldTypeDate,
					IsRequired: true,
					SortOrder:  2,
				},
				{
					Key:       "approved_by",
					Label:     "Approved By",
					FieldType: domain.FieldTypeText,
					SortOrder: 3,
				},
			},
		},
	}
}
