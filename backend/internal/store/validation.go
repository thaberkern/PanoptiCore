package store

import (
	"fmt"
	"slices"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

var allowedFieldTypes = []domain.AttributeFieldType{
	domain.FieldTypeText,
	domain.FieldTypeTextarea,
	domain.FieldTypeNumber,
	domain.FieldTypeCheckbox,
	domain.FieldTypeSelect,
	domain.FieldTypeMultiSelect,
	domain.FieldTypeRadio,
	domain.FieldTypeDate,
	domain.FieldTypeURL,
}

// ValidateAttributeDefinition checks key, label, field type, and options.
func ValidateAttributeDefinition(def domain.AttributeDefinition) error {
	if strings.TrimSpace(def.Key) == "" {
		return fmt.Errorf("%w: attribute key is required", domain.ErrValidation)
	}
	if strings.TrimSpace(def.Label) == "" {
		return fmt.Errorf("%w: attribute label is required", domain.ErrValidation)
	}
	if !slices.Contains(allowedFieldTypes, def.FieldType) {
		return fmt.Errorf("%w: unsupported field_type %q", domain.ErrValidation, def.FieldType)
	}
	if (def.FieldType == domain.FieldTypeSelect || def.FieldType == domain.FieldTypeMultiSelect || def.FieldType == domain.FieldTypeRadio) && len(def.Options) == 0 {
		return fmt.Errorf("%w: field_type %q requires at least one option", domain.ErrValidation, def.FieldType)
	}
	return nil
}

// IsHeatmapEligibleType returns true for discrete categorical / boolean types.
func IsHeatmapEligibleType(ft domain.AttributeFieldType) bool {
	return ft == domain.FieldTypeSelect || ft == domain.FieldTypeRadio || ft == domain.FieldTypeCheckbox
}

// ValidateElementType enforces mandatory element_type_id when element types exist for metaType.
func ValidateElementType(metaType string, elementTypeID *string, capLevel int, elementTypes []domain.ElementType) error {
	applicable := make([]domain.ElementType, 0)
	for _, et := range elementTypes {
		if et.MetaTypeKey != metaType {
			continue
		}
		if et.CapabilityLevelNumber != nil && capLevel > 0 && *et.CapabilityLevelNumber != capLevel {
			continue
		}
		applicable = append(applicable, et)
	}
	if len(applicable) == 0 {
		return nil
	}
	if elementTypeID == nil || strings.TrimSpace(*elementTypeID) == "" {
		return fmt.Errorf("%w: element_type_id is required for %s", domain.ErrValidation, metaType)
	}
	for _, et := range applicable {
		if et.ID == *elementTypeID {
			return nil
		}
	}
	return fmt.Errorf("%w: invalid element_type_id %q for %s", domain.ErrValidation, *elementTypeID, metaType)
}

// ValidateComponentAttributes enforces direct assignments + inherited/subtype attribute sets.
func ValidateComponentAttributes(
	metaType string,
	elementTypeID *string,
	attrs map[string]any,
	defs []domain.AttributeDefinition,
	sets []domain.AttributeSet,
) error {
	defByID := make(map[string]domain.AttributeDefinition, len(defs))
	for _, d := range defs {
		defByID[d.ID] = d
	}

	// Collect effective required map per attribute ID
	effective := map[string]bool{}
	for _, def := range defs {
		for _, a := range def.Assignments {
			if a.MetaTypeKey == metaType {
				effective[def.ID] = effective[def.ID] || a.IsRequired
			}
		}
	}
	for _, set := range sets {
		applies := false
		for _, b := range set.Bindings {
			if b.MetaTypeKey != nil && *b.MetaTypeKey == metaType {
				applies = true
			}
			if b.ElementTypeID != nil && elementTypeID != nil && *b.ElementTypeID == *elementTypeID {
				applies = true
			}
		}
		if !applies {
			continue
		}
		for _, item := range set.Items {
			effective[item.AttributeID] = effective[item.AttributeID] || item.IsRequired
		}
	}

	for attrID, isRequired := range effective {
		def, ok := defByID[attrID]
		if !ok {
			continue
		}

		val, exists := attrs[def.Key]
		isEmpty := !exists || val == nil
		if !isEmpty {
			switch typed := val.(type) {
			case string:
				isEmpty = strings.TrimSpace(typed) == ""
			case []any:
				isEmpty = len(typed) == 0
			case []string:
				isEmpty = len(typed) == 0
			}
		}

		if isRequired && isEmpty {
			return fmt.Errorf("%w: attribute %q (%s) is required for %s", domain.ErrValidation, def.Key, def.Label, metaType)
		}
		if isEmpty {
			continue
		}

		if def.FieldType == domain.FieldTypeSelect || def.FieldType == domain.FieldTypeRadio {
			s, ok := val.(string)
			if !ok {
				return fmt.Errorf("%w: attribute %q must be a string", domain.ErrValidation, def.Key)
			}
			if !hasOptionValue(def.Options, s) {
				return fmt.Errorf("%w: attribute %q has invalid option %q", domain.ErrValidation, def.Key, s)
			}
		}

		if def.FieldType == domain.FieldTypeMultiSelect {
			switch list := val.(type) {
			case []any:
				for _, item := range list {
					s, ok := item.(string)
					if !ok || !hasOptionValue(def.Options, s) {
						return fmt.Errorf("%w: attribute %q contains invalid option %v", domain.ErrValidation, def.Key, item)
					}
				}
			case []string:
				for _, s := range list {
					if !hasOptionValue(def.Options, s) {
						return fmt.Errorf("%w: attribute %q contains invalid option %q", domain.ErrValidation, def.Key, s)
					}
				}
			default:
				return fmt.Errorf("%w: attribute %q must be an array of option values", domain.ErrValidation, def.Key)
			}
		}
	}
	return nil
}

func hasOptionValue(options []domain.AttributeOption, value string) bool {
	for _, opt := range options {
		if opt.Value == value {
			return true
		}
	}
	return false
}

// ExtractLevelNumber reads level_number from a Capability's attributes (defaulting to 1 if parentless).
func ExtractLevelNumber(c domain.Component) int {
	if c.Attributes == nil {
		return 0
	}
	switch v := c.Attributes["level_number"].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}
