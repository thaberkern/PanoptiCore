package survey

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

const attrPrefix = "attr:"

var (
	coreFields = []string{"description", "lifecycle_phase", "owner_user_id", "owner_team_id"}
	phases     = []string{"Plan", "PhaseIn", "Active", "PhaseOut", "EndOfLife"}
)

// Field can be used in a question. Types is empty if all selected types have it.
type Field struct {
	Key   string   `json:"key"`
	Label string   `json:"label"`
	Types []string `json:"types"`
}

// fieldSet knows which attributes a Fact Sheet has.
type fieldSet struct {
	byKey map[string]domain.AttributeDefinition
	sets  []domain.AttributeSet
	names map[string]string // users and teams by ID
}

func loadFields(ctx context.Context, repo store.Repository) (*fieldSet, error) {
	defs, err := repo.ListAttributes(ctx)
	if err != nil {
		return nil, err
	}
	f := &fieldSet{byKey: map[string]domain.AttributeDefinition{}, names: map[string]string{}}
	for _, def := range defs {
		f.byKey[def.Key] = def
	}
	if f.sets, err = repo.ListAttributeSets(ctx); err != nil {
		return nil, err
	}
	users, err := repo.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	for _, u := range users {
		f.names[string(u.ID)] = cmp.Or(u.DisplayName, u.Email)
	}
	org, err := repo.LoadOrganization(ctx)
	if err != nil {
		return nil, err
	}
	for id, name := range org.Teams {
		f.names[string(id)] = name
	}
	return f, nil
}

// has reports whether a Fact Sheet has the field.
func (f *fieldSet) has(c domain.Component, key string) bool {
	attr, isAttribute := strings.CutPrefix(key, attrPrefix)
	if !isAttribute {
		return key != "lifecycle_phase" || c.Type != "Team"
	}
	def, ok := f.byKey[attr]
	if !ok {
		return false
	}
	if slices.ContainsFunc(def.Assignments, func(a domain.AttributeAssignment) bool { return a.MetaTypeKey == c.Type }) {
		return true
	}
	for _, set := range f.sets {
		if !slices.ContainsFunc(set.Items, func(i domain.AttributeSetItem) bool { return i.AttributeID == def.ID }) {
			continue
		}
		for _, b := range set.Bindings {
			if b.ElementTypeID != nil && c.ElementTypeID != nil && *b.ElementTypeID == *c.ElementTypeID ||
				b.MetaTypeKey != nil && *b.MetaTypeKey == c.Type {
				return true
			}
		}
	}
	return false
}

// offered lists the fields of the selected kinds of Fact Sheets.
func (f *fieldSet) offered(kinds map[string]domain.Component) []Field {
	out := []Field{}
	add := func(key, label string) {
		types, all := map[string]bool{}, true
		for _, c := range kinds {
			if f.has(c, key) {
				types[c.Type] = true
			} else {
				all = false
			}
		}
		if len(types) == 0 {
			return
		}
		field := Field{Key: key, Label: label, Types: []string{}}
		if !all {
			field.Types = slices.Sorted(maps.Keys(types))
		}
		out = append(out, field)
	}
	for _, key := range coreFields {
		add(key, "")
	}
	attributes := slices.SortedFunc(maps.Values(f.byKey), func(a, b domain.AttributeDefinition) int { return cmp.Compare(a.Label, b.Label) })
	for _, def := range attributes {
		add(attrPrefix+def.Key, def.Label)
	}
	return out
}

// valueOf returns the current value of a field, nil if it is empty.
func valueOf(c domain.Component, key string) any {
	var v any
	switch key {
	case "description":
		v = c.Description
	case "lifecycle_phase":
		v = string(c.LifecyclePhase)
	case "owner_user_id":
		if c.OwnerUserID != nil {
			v = string(*c.OwnerUserID)
		}
	case "owner_team_id":
		if c.OwnerTeamID != nil {
			v = string(*c.OwnerTeamID)
		}
	default:
		v = c.Attributes[strings.TrimPrefix(key, attrPrefix)]
	}
	return normal(v)
}

// normal makes values comparable: like decoded JSON, with nil for empty.
func normal(v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out any
	_ = json.Unmarshal(raw, &out)
	switch value := out.(type) {
	case string:
		if strings.TrimSpace(value) == "" {
			return nil
		}
	case []any:
		if len(value) == 0 {
			return nil
		}
	}
	return out
}

func same(a, b any) bool {
	x, _ := json.Marshal(normal(a))
	y, _ := json.Marshal(normal(b))
	return string(x) == string(y)
}

// setValue changes a field of a Fact Sheet.
func setValue(c *domain.Component, key string, v any) error {
	text, isText := v.(string)
	if v != nil && !isText && !strings.HasPrefix(key, attrPrefix) {
		return fmt.Errorf("%w: %s must be text", domain.ErrValidation, key)
	}
	switch key {
	case "description":
		c.Description = text
	case "lifecycle_phase":
		if !slices.Contains(phases, text) {
			return fmt.Errorf("%w: unknown lifecycle phase %q", domain.ErrValidation, text)
		}
		c.LifecyclePhase = domain.LifecyclePhase(text)
	case "owner_user_id":
		c.OwnerUserID, c.OwnerUser = nil, nil
		if text != "" {
			id := domain.UserID(text)
			c.OwnerUserID = &id
		}
	case "owner_team_id":
		c.OwnerTeamID = nil
		if text != "" {
			id := domain.ComponentID(text)
			c.OwnerTeamID = &id
		}
	default:
		c.Attributes = maps.Clone(c.Attributes)
		if c.Attributes == nil {
			c.Attributes = map[string]any{}
		}
		if attr := strings.TrimPrefix(key, attrPrefix); v == nil {
			delete(c.Attributes, attr)
		} else {
			c.Attributes[attr] = v
		}
	}
	return nil
}

// checkFree validates the answer to a free question.
func checkFree(q domain.SurveyQuestion, v any) error {
	text, isText := v.(string)
	ok := v == nil
	switch q.AnswerType {
	case "yes_no":
		_, isBool := v.(bool)
		ok = ok || isBool
	case "number":
		_, isNumber := v.(float64)
		ok = ok || isNumber
	case "choice":
		ok = ok || isText && slices.Contains(q.Options, text)
	case "date":
		_, err := time.Parse(time.DateOnly, text)
		ok = ok || err == nil
	default:
		ok = ok || isText && len(text) <= 10000
	}
	if !ok {
		return fmt.Errorf("%w: invalid answer to %q", domain.ErrValidation, q.Label)
	}
	return nil
}

// text returns a value for people. Yes and no stay true and false.
func (f *fieldSet) text(q domain.SurveyQuestion, v any) string {
	switch value := v.(type) {
	case nil:
		return ""
	case bool:
		return strconv.FormatBool(value)
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	case []any:
		parts := make([]string, len(value))
		for i, part := range value {
			parts[i] = f.text(q, part)
		}
		return strings.Join(parts, ", ")
	case string:
		if q.FieldKey == "owner_user_id" || q.FieldKey == "owner_team_id" {
			return cmp.Or(f.names[value], value)
		}
		for _, o := range f.byKey[strings.TrimPrefix(q.FieldKey, attrPrefix)].Options {
			if o.Value == value {
				return cmp.Or(o.Label, value)
			}
		}
		return value
	}
	return fmt.Sprint(v)
}
