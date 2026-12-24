package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// TypeInitiative is the Fact Sheet type of programs and projects (SPEC-0025).
const TypeInitiative = "Initiative"

// Attribute keys and states of an initiative.
const (
	InitiativeStatus = "initiative_status"
	InitiativeStart  = "initiative_start"
	InitiativeEnd    = "initiative_end"

	InitiativeStopped = "Stopped"
)

// Relation types of initiatives. They are not part of the landscape.
const (
	RelImprovesCapability  = "IMPROVES_CAPABILITY"
	RelDependsOnInitiative = "DEPENDS_ON_INITIATIVE"
)

// Kinds of planned changes.
const (
	ChangeIntroduce = "introduce"
	ChangeChange    = "change"
	ChangeReplace   = "replace"
	ChangeRetire    = "retire"
)

// Status of a scenario.
const (
	ScenarioDraft    = "Draft"
	ScenarioInReview = "InReview"
	ScenarioApproved = "Approved"
	ScenarioRejected = "Rejected"
)

// LifecycleKeys are the defined keys of lifecycle_dates in their order.
var LifecycleKeys = []string{"plan", "phase_in", "active", "phase_out", "end_of_life"}

var lifecyclePhases = []LifecyclePhase{LifecyclePlan, LifecyclePhaseIn, LifecycleActive, LifecyclePhaseOut, LifecycleEndOfLife}

// Rank orders the phases. Unknown phases count as active.
func (p LifecyclePhase) Rank() int {
	if i := slices.Index(lifecyclePhases, p); i >= 0 {
		return i
	}
	return 2
}

// Alive reports whether an asset in this phase is part of the landscape.
func (p LifecyclePhase) Alive() bool { return p != LifecyclePlan && p != LifecycleEndOfLife }

// PhaseOfRank is the inverse of Rank.
func PhaseOfRank(rank int) LifecyclePhase { return lifecyclePhases[rank] }

func isDay(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

// PhaseDate returns the valid date of a phase by its rank, or an empty string.
func (c Component) PhaseDate(rank int) string {
	if day := c.LifecycleDates[LifecycleKeys[rank]]; isDay(day) {
		return day
	}
	return ""
}

// InvalidLifecycleDates lists entries without a defined key or with an invalid date.
func (c Component) InvalidLifecycleDates() []string {
	var out []string
	for key, day := range c.LifecycleDates {
		if !slices.Contains(LifecycleKeys, key) || !isDay(day) {
			out = append(out, key)
		}
	}
	slices.Sort(out)
	return out
}

// CheckLifecycleDates validates changed dates. Older entries that are not usable may stay.
func CheckLifecycleDates(before, after map[string]string) error {
	previous := ""
	for _, key := range LifecycleKeys {
		day, ok := after[key]
		if !ok || day == "" {
			continue
		}
		if !isDay(day) {
			if before[key] == day {
				continue
			}
			return fmt.Errorf("%w: lifecycle date %s must have the format YYYY-MM-DD", ErrValidation, key)
		}
		if day < previous {
			return fmt.Errorf("%w: lifecycle dates must be in ascending order (%s)", ErrValidation, key)
		}
		previous = day
	}
	for key, day := range after {
		if !slices.Contains(LifecycleKeys, key) && before[key] != day {
			return fmt.Errorf("%w: unknown lifecycle date %q", ErrValidation, key)
		}
	}
	return nil
}

// WithPhase returns the asset in a phase reached on a day. Dates that contradict it are dropped.
func (c Component) WithPhase(phase LifecyclePhase, day string) Component {
	rank, dates := phase.Rank(), map[string]string{}
	for key, value := range c.LifecycleDates {
		i := slices.Index(LifecycleKeys, key)
		if i >= 0 && (i < rank && value > day || i > rank && value < day) {
			continue
		}
		dates[key] = value
	}
	dates[LifecycleKeys[rank]] = day
	c.LifecyclePhase, c.LifecycleDates = phase, dates
	return c
}

// Deviation is a phase that should have been reached already.
type Deviation struct {
	Phase LifecyclePhase `json:"phase"`
	Since string         `json:"since"`
}

// Deviation compares the confirmed phase with the lifecycle dates before today.
func (c Component) Deviation(today string) *Deviation {
	if c.Type == TypeInitiative {
		return nil
	}
	for rank := len(lifecyclePhases) - 1; rank > c.LifecyclePhase.Rank(); rank-- {
		if day := c.PhaseDate(rank); day != "" && day < today {
			return &Deviation{Phase: lifecyclePhases[rank], Since: day}
		}
	}
	return nil
}

// Text returns a text attribute or an empty string.
func (c Component) Text(key string) string {
	s, _ := c.Attributes[key].(string)
	return s
}

const draftPrefix = "draft:"

// DraftID identifies an asset that exists only in a scenario.
func DraftID(key string) ComponentID { return ComponentID(draftPrefix + key) }

// DraftKey returns the key of a scenario asset or an empty string.
func (id ComponentID) DraftKey() string {
	key, ok := strings.CutPrefix(string(id), draftPrefix)
	if !ok {
		return ""
	}
	return key
}

// PlannedRelation is a relation that a scenario adds. Both ends may be scenario assets.
type PlannedRelation struct {
	SourceID     ComponentID `json:"source_id"`
	TargetID     ComponentID `json:"target_id"`
	RelationType string      `json:"relation_type"`
}

// ChangePayload holds the values of a planned change.
type ChangePayload struct {
	// Values of an asset that exists only in the scenario
	Name          string       `json:"name,omitempty"`
	Type          string       `json:"type,omitempty"`
	ElementTypeID *string      `json:"element_type_id,omitempty"`
	ParentID      *ComponentID `json:"parent_id,omitempty"`
	// Attributes are initial values of a new asset or changed values. Null removes a value.
	Attributes      map[string]any    `json:"attributes,omitempty"`
	AddRelations    []PlannedRelation `json:"add_relations,omitempty"`
	RemoveRelations []RelationID      `json:"remove_relations,omitempty"`
}

// PlannedChange is the introduction, change, replacement or retirement of one asset.
type PlannedChange struct {
	ID            string        `json:"id"`
	InitiativeID  *ComponentID  `json:"initiative_id"`
	ScenarioID    *string       `json:"scenario_id"`
	Kind          string        `json:"kind"`
	ComponentID   *ComponentID  `json:"component_id"`
	DraftKey      string        `json:"draft_key"`
	EffectiveDate string        `json:"effective_date"`
	Description   string        `json:"description"`
	Payload       ChangePayload `json:"payload"`
	// BaseVersion is the version of the asset the change was planned for.
	BaseVersion int64      `json:"base_version"`
	DoneAt      *time.Time `json:"done_at"`
	DoneBy      *UserID    `json:"done_by"`
	Version     int64      `json:"version"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// Table implements store.Row.
func (PlannedChange) Table() (string, []string) { return "planned_changes", []string{"id"} }

// Asset returns the ID of the changed asset.
func (c PlannedChange) Asset() ComponentID {
	if c.ComponentID != nil {
		return *c.ComponentID
	}
	return DraftID(c.DraftKey)
}

// ChangeSuccessor is an asset that takes over from a replaced one.
type ChangeSuccessor struct {
	ChangeID    string       `json:"change_id"`
	Position    int          `json:"position"`
	ComponentID *ComponentID `json:"component_id"`
	DraftKey    string       `json:"draft_key"`
	BaseVersion int64        `json:"base_version"`
}

// Table implements store.Row.
func (ChangeSuccessor) Table() (string, []string) {
	return "planned_change_successors", []string{"change_id", "position"}
}

// Asset returns the ID of the successor.
func (s ChangeSuccessor) Asset() ComponentID {
	if s.ComponentID != nil {
		return *s.ComponentID
	}
	return DraftID(s.DraftKey)
}

// Scenario is a named set of differences to the live landscape.
type Scenario struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Description  string       `json:"description"`
	TargetDate   string       `json:"target_date"`
	OwnerUserID  *UserID      `json:"owner_user_id"`
	Status       string       `json:"status"`
	InitiativeID *ComponentID `json:"initiative_id"`
	Version      int64        `json:"version"`
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

// Table implements store.Row.
func (Scenario) Table() (string, []string) { return "scenarios", []string{"id"} }

// ScenarioEditor may edit a scenario of someone else.
type ScenarioEditor struct {
	ScenarioID string `json:"scenario_id"`
	UserID     UserID `json:"user_id"`
}

// Table implements store.Row.
func (ScenarioEditor) Table() (string, []string) {
	return "scenario_editors", []string{"scenario_id", "user_id"}
}
