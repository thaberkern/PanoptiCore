package domain

import "time"

// Task status, sources and limits (SPEC-0027).
const (
	TaskOpen      = "Open"
	TaskDone      = "Done"
	TaskCancelled = "Cancelled"

	TaskManual      = "manual"
	TaskSurvey      = "survey"
	TaskQualitySeal = "quality_seal"
	TaskRoadmap     = "roadmap"
)

// Task is work that needs the attention of one user.
type Task struct {
	ID             string       `json:"id"`
	Title          string       `json:"title"`
	Description    string       `json:"description"`
	AssigneeUserID *UserID      `json:"assignee_user_id"`
	CreatedBy      *UserID      `json:"created_by"`
	ComponentID    *ComponentID `json:"component_id"`
	// DueOn is a day or empty.
	DueOn     string `json:"due_on"`
	Status    string `json:"status"`
	Source    string `json:"source"`
	SourceRef string `json:"source_ref"`
	// NotifiedStage is the last reminder that was part of an email, -1 for none.
	NotifiedStage int       `json:"notified_stage"`
	Version       int64     `json:"version"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (Task) Table() (string, []string) { return "tasks", []string{"id"} }

// NotificationSettings are the email settings of a user.
type NotificationSettings struct {
	UserID        UserID `json:"user_id"`
	DigestEnabled bool   `json:"digest_enabled"`
	Locale        string `json:"locale"`
}

func (NotificationSettings) Table() (string, []string) {
	return "notification_settings", []string{"user_id"}
}

// Email is a message waiting for delivery. The dedupe key prevents duplicates.
type Email struct {
	ID            string     `json:"id"`
	UserID        UserID     `json:"user_id"`
	Kind          string     `json:"kind"`
	DedupeKey     string     `json:"dedupe_key"`
	Subject       string     `json:"subject"`
	Body          string     `json:"body"`
	Attempts      int        `json:"attempts"`
	NextAttemptAt time.Time  `json:"next_attempt_at"`
	SentAt        *time.Time `json:"sent_at"`
	LastError     string     `json:"last_error"`
	CreatedAt     time.Time  `json:"created_at"`
}

func (Email) Table() (string, []string) { return "email_outbox", []string{"id"} }
