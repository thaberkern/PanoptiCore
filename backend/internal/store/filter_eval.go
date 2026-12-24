package store

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// MatchesFilter evaluates an AdvancedFilter (AND / OR over fixed fields & attr:<key>) against a Component.
func MatchesFilter(c domain.Component, f domain.AdvancedFilter) bool {
	if len(f.Rules) == 0 {
		return true
	}
	isOr := strings.EqualFold(f.Combinator, "OR")

	for _, rule := range f.Rules {
		matched := evalRule(c, rule)
		if isOr && matched {
			return true
		}
		if !isOr && !matched {
			return false
		}
	}
	return !isOr
}

func evalRule(c domain.Component, rule domain.FilterRule) bool {
	switch rule.Field {
	case "tech:product":
		return evalTechProduct(c, rule)
	case "tech:support_ends_before":
		if c.TechRisk == nil {
			return false
		}
		end, limit := string(c.TechRisk.SupportEnd), fmt.Sprint(rule.Value)
		return end == string(domain.SupportEnded) || (end != "" && end < limit)
	}
	val, exists := extractFieldValue(c, rule.Field)
	empty := !exists || isEmptyValue(val)

	switch strings.ToLower(rule.Operator) {
	case "is_empty":
		return empty
	case "is_not_empty":
		return !empty
	case "eq":
		if empty {
			return false
		}
		return equalsValue(val, rule.Value)
	case "neq":
		if empty {
			return true
		}
		return !equalsValue(val, rule.Value)
	case "in":
		if empty {
			return false
		}
		return inList(val, rule.Value)
	case "not_in":
		if empty {
			return true
		}
		return !inList(val, rule.Value)
	case "contains":
		if empty {
			return false
		}
		return containsValue(val, rule.Value)
	case "not_contains":
		if empty {
			return true
		}
		return !containsValue(val, rule.Value)
	case "gt":
		return compareValue(val, rule.Value) > 0
	case "gte":
		cmp := compareValue(val, rule.Value)
		return cmp >= 0 && !empty
	case "lt":
		return !empty && compareValue(val, rule.Value) < 0
	case "lte":
		return !empty && compareValue(val, rule.Value) <= 0
	default:
		return true
	}
}

func extractFieldValue(c domain.Component, field string) (any, bool) {
	if strings.HasPrefix(field, "attr:") {
		key := strings.TrimPrefix(field, "attr:")
		if c.Attributes == nil {
			return nil, false
		}
		v, ok := c.Attributes[key]
		return v, ok
	}

	switch field {
	case "type":
		return c.Type, c.Type != ""
	case "element_type_id":
		if c.ElementTypeID == nil {
			return nil, false
		}
		return *c.ElementTypeID, *c.ElementTypeID != ""
	case "name":
		return c.Name, c.Name != ""
	case "description":
		return c.Description, c.Description != ""
	case "lifecycle_phase":
		return string(c.LifecyclePhase), c.LifecyclePhase != ""
	case "owner_team_id":
		if c.OwnerTeamID == nil {
			return nil, false
		}
		return string(*c.OwnerTeamID), *c.OwnerTeamID != ""
	case "owner_user_id":
		if c.OwnerUserID == nil {
			return nil, false
		}
		return string(*c.OwnerUserID), *c.OwnerUserID != ""
	case "quality_seal_status":
		if !domain.IsQualitySealEligible(c.Type) {
			return nil, false
		}
		status := c.QualitySealStatus
		if status == "" {
			status = domain.QualitySealUnverified
		}
		return string(status), true
	case "quality_seal_expires_at":
		if c.QualitySealExpiresAt == nil {
			return nil, false
		}
		return c.QualitySealExpiresAt.UTC().Format("2006-01-02"), true
	case "tech:risk":
		if c.TechRisk == nil {
			return nil, false
		}
		return string(c.TechRisk.Level), true
	case "tech:accepted":
		return c.TechRisk != nil && c.TechRisk.Accepted, true
	case "tags":
		return c.Tags, len(c.Tags) > 0
	case "version":
		return float64(c.Version), true
	default:
		return nil, false
	}
}

func isEmptyValue(v any) bool {
	if v == nil {
		return true
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t) == ""
	case []string:
		return len(t) == 0
	case []any:
		return len(t) == 0
	}
	return false
}

// evalTechProduct compares whole product keys, so "java" does not match "javascript".
func evalTechProduct(c domain.Component, rule domain.FilterRule) bool {
	var products []string
	if c.TechRisk != nil {
		products = c.TechRisk.Products
	}
	used := false
	for _, p := range products {
		used = used || equalsValue(p, rule.Value) || inList(p, rule.Value)
	}
	switch strings.ToLower(rule.Operator) {
	case "is_empty":
		return len(products) == 0
	case "is_not_empty":
		return len(products) > 0
	case "neq", "not_in", "not_contains":
		return !used
	}
	return used
}

func equalsValue(actual, expected any) bool {
	if ab, ok := actual.(bool); ok {
		if eb, ok2 := expected.(bool); ok2 {
			return ab == eb
		}
		return strings.EqualFold(strconv.FormatBool(ab), fmt.Sprintf("%v", expected))
	}
	return strings.EqualFold(fmt.Sprintf("%v", actual), fmt.Sprintf("%v", expected))
}

func inList(actual, expected any) bool {
	actualStr := strings.ToLower(fmt.Sprintf("%v", actual))
	switch list := expected.(type) {
	case []any:
		for _, item := range list {
			if strings.ToLower(fmt.Sprintf("%v", item)) == actualStr {
				return true
			}
		}
	case []string:
		for _, item := range list {
			if strings.ToLower(item) == actualStr {
				return true
			}
		}
	case string:
		for _, part := range strings.Split(list, ",") {
			if strings.ToLower(strings.TrimSpace(part)) == actualStr {
				return true
			}
		}
	}
	return false
}

func containsValue(actual, expected any) bool {
	needle := strings.ToLower(strings.TrimSpace(fmt.Sprintf("%v", expected)))
	if needle == "" {
		return true
	}
	switch t := actual.(type) {
	case []string:
		for _, item := range t {
			if strings.Contains(strings.ToLower(item), needle) {
				return true
			}
		}
		return false
	case []any:
		for _, item := range t {
			if strings.Contains(strings.ToLower(fmt.Sprintf("%v", item)), needle) {
				return true
			}
		}
		return false
	default:
		return strings.Contains(strings.ToLower(fmt.Sprintf("%v", actual)), needle)
	}
}

func compareValue(actual, expected any) int {
	af, aOk := toFloat(actual)
	ef, eOk := toFloat(expected)
	if aOk && eOk {
		switch {
		case af < ef:
			return -1
		case af > ef:
			return 1
		default:
			return 0
		}
	}
	as := fmt.Sprintf("%v", actual)
	es := fmt.Sprintf("%v", expected)
	return strings.Compare(as, es)
}

func toFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case int64:
		return float64(t), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil
	}
	return 0, false
}
