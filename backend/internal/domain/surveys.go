package domain

import "time"

// Survey states, question kinds and answer states (SPEC-0027).
const (
	SurveyDraft   = "Draft"
	SurveyRunning = "Running"
	SurveyClosed  = "Closed"

	QuestionField = "field"
	QuestionFree  = "free"

	ItemOpen      = "Open"
	ItemAnswered  = "Answered"
	ItemCancelled = "Cancelled"

	AnswerConfirmed = "Confirmed"
	AnswerApplied   = "Applied"
	AnswerProposed  = "Proposed"
	AnswerAccepted  = "Accepted"
	AnswerRejected  = "Rejected"
)

// SurveySelection chooses the Fact Sheets of a survey like the inventory.
type SurveySelection struct {
	Query  string         `json:"query"`
	Filter AdvancedFilter `json:"filter"`
}

// RecipientRule determines who answers for a Fact Sheet.
type RecipientRule struct {
	// Sources are owner, responsible, accountable and team_lead in this order.
	Sources []string `json:"sources"`
	// All asks everybody found, otherwise the first available source counts.
	All bool `json:"all"`
	// Manual names people for Fact Sheets without a recipient. Others are left out.
	Manual map[ComponentID]UserID `json:"manual"`
}

// Survey asks the responsible people about Fact Sheets.
type Survey struct {
	ID            string          `json:"id"`
	Title         string          `json:"title"`
	Introduction  string          `json:"introduction"`
	Status        string          `json:"status"`
	DueOn         string          `json:"due_on"`
	Selection     SurveySelection `json:"filter"`
	RecipientRule RecipientRule   `json:"recipient_rule"`
	CreatedBy     *UserID         `json:"created_by"`
	RemindedOn    string          `json:"reminded_on"`
	StartedAt     *time.Time      `json:"started_at"`
	ClosedAt      *time.Time      `json:"closed_at"`
	Version       int64           `json:"version"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

func (Survey) Table() (string, []string) { return "surveys", []string{"id"} }

// SurveyQuestion refers to a field of the Fact Sheet or asks freely.
type SurveyQuestion struct {
	ID       string `json:"id"`
	SurveyID string `json:"survey_id"`
	Position int    `json:"position"`
	Kind     string `json:"kind"`
	// FieldKey is description, lifecycle_phase, owner_user_id, owner_team_id or attr:<key>.
	FieldKey string `json:"field_key"`
	Label    string `json:"label"`
	// AnswerType of a free question is yes_no, choice, number, date or text.
	AnswerType string   `json:"answer_type"`
	Options    []string `json:"options"`
	Required   bool     `json:"required"`
}

func (SurveyQuestion) Table() (string, []string) { return "survey_questions", []string{"id"} }

// SurveyItem is one Fact Sheet of a started survey.
type SurveyItem struct {
	ID          string      `json:"id"`
	SurveyID    string      `json:"survey_id"`
	ComponentID ComponentID `json:"component_id"`
	Status      string      `json:"status"`
	AnsweredBy  *UserID     `json:"answered_by"`
	AnsweredAt  *time.Time  `json:"answered_at"`
}

func (SurveyItem) Table() (string, []string) { return "survey_items", []string{"id"} }

type SurveyAssignee struct {
	ItemID      string  `json:"item_id"`
	UserID      UserID  `json:"user_id"`
	SurveyID    string  `json:"survey_id"`
	ForwardedBy *UserID `json:"forwarded_by"`
	Note        string  `json:"note"`
}

func (SurveyAssignee) Table() (string, []string) {
	return "survey_assignees", []string{"item_id", "user_id"}
}

type SurveyAnswer struct {
	ItemID        string  `json:"item_id"`
	QuestionID    string  `json:"question_id"`
	SurveyID      string  `json:"survey_id"`
	Value         any     `json:"value"`
	PreviousValue any     `json:"previous_value"`
	UnknownReason string  `json:"unknown_reason"`
	State         string  `json:"state"`
	DecidedBy     *UserID `json:"decided_by"`
}

func (SurveyAnswer) Table() (string, []string) {
	return "survey_answers", []string{"item_id", "question_id"}
}

type SurveyDraftRow struct {
	ItemID    string         `json:"item_id"`
	UserID    UserID         `json:"user_id"`
	SurveyID  string         `json:"survey_id"`
	Values    map[string]any `json:"values"`
	UpdatedAt time.Time      `json:"updated_at"`
}

func (SurveyDraftRow) Table() (string, []string) {
	return "survey_drafts", []string{"item_id", "user_id"}
}
