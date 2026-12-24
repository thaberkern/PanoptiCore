// Package tasks keeps the work list of every user and sends the daily summary (SPEC-0027).
package tasks

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

// Lock serializes all changes of tasks.
const Lock = "tasks"

// Actor is the signed-in user.
type Actor struct {
	ID    domain.UserID
	Email string
	Role  domain.Role
}

// AtLeast reports whether the actor has a role or one above it.
func (a Actor) AtLeast(role domain.Role) bool {
	order := []domain.Role{domain.RoleViewer, domain.RoleContributor, domain.RoleArchitect, domain.RoleAdmin}
	return slices.Index(order, a.Role) >= slices.Index(order, role)
}

// Person is a user as shown next to tasks and answers.
type Person struct {
	ID       domain.UserID `json:"id"`
	Name     string        `json:"name"`
	Inactive bool          `json:"inactive,omitempty"`
}

// Asset names a Fact Sheet.
type Asset struct {
	ID   domain.ComponentID `json:"id"`
	Name string             `json:"name"`
	Type string             `json:"type"`
}

// View is a task with the names of people and Fact Sheet.
type View struct {
	domain.Task
	Assignee  *Person `json:"assignee"`
	Creator   *Person `json:"creator"`
	Component *Asset  `json:"component"`
	Overdue   bool    `json:"overdue"`
}

// People loads all users by ID.
func People(ctx context.Context, repo store.Repository) (map[domain.UserID]domain.User, error) {
	users, err := repo.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[domain.UserID]domain.User, len(users))
	for _, u := range users {
		out[u.ID] = u
	}
	return out, nil
}

// PersonOf returns the display data of a user or nil.
func PersonOf(people map[domain.UserID]domain.User, id *domain.UserID) *Person {
	if id == nil {
		return nil
	}
	u, ok := people[*id]
	if !ok {
		return nil
	}
	return &Person{ID: u.ID, Name: cmp.Or(u.DisplayName, u.Email), Inactive: !u.IsActive}
}

// Day formats a point in time as a day.
func Day(t time.Time) string { return t.UTC().Format(time.DateOnly) }

// ValidDay checks an optional day.
func ValidDay(day string) error {
	if day == "" {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return fmt.Errorf("%w: %q is not a date (YYYY-MM-DD)", domain.ErrValidation, day)
	}
	return nil
}

// Filter selects tasks.
type Filter struct {
	Scope       string // mine | created | unassigned, or empty with a component
	Status      string // open | overdue | done, or empty for all
	ComponentID domain.ComponentID
}

// List returns the tasks the actor may see, the most urgent first.
func List(ctx context.Context, repo store.Repository, actor Actor, f Filter, now time.Time) ([]View, error) {
	where := store.Where{}
	switch f.Status {
	case "open", "overdue":
		where["status"] = domain.TaskOpen
	case "done":
		where["status"] = []string{domain.TaskDone, domain.TaskCancelled}
	case "":
	default:
		return nil, fmt.Errorf("%w: unknown status %q", domain.ErrValidation, f.Status)
	}
	if f.ComponentID != "" {
		where["component_id"] = f.ComponentID
	}
	switch f.Scope {
	case "mine":
		where["assignee_user_id"] = actor.ID
	case "created":
		where["created_by"] = actor.ID
	case "unassigned":
		if !actor.AtLeast(domain.RoleArchitect) {
			return nil, domain.ErrForbidden
		}
		where["status"] = domain.TaskOpen
	case "":
		if f.ComponentID == "" {
			return nil, fmt.Errorf("%w: scope or component is required", domain.ErrValidation)
		}
		if !actor.AtLeast(domain.RoleContributor) {
			where["assignee_user_id"] = actor.ID
		}
	default:
		return nil, fmt.Errorf("%w: unknown scope %q", domain.ErrValidation, f.Scope)
	}
	rows, err := store.Rows[domain.Task](ctx, repo, where)
	if err != nil {
		return nil, err
	}
	people, err := People(ctx, repo)
	if err != nil {
		return nil, err
	}
	today := Day(now)
	rows = slices.DeleteFunc(rows, func(t domain.Task) bool {
		if f.Scope == "unassigned" && t.AssigneeUserID != nil && people[*t.AssigneeUserID].IsActive {
			return true
		}
		return f.Status == "overdue" && !overdue(t, today)
	})
	slices.SortFunc(rows, func(a, b domain.Task) int {
		if a.Status != domain.TaskOpen && b.Status != domain.TaskOpen {
			return b.UpdatedAt.Compare(a.UpdatedAt)
		}
		return cmp.Or(cmp.Compare(cmp.Or(a.DueOn, "9999"), cmp.Or(b.DueOn, "9999")), b.CreatedAt.Compare(a.CreatedAt))
	})
	return views(ctx, repo, people, rows, today)
}

func overdue(t domain.Task, today string) bool {
	return t.Status == domain.TaskOpen && t.DueOn != "" && t.DueOn < today
}

func views(ctx context.Context, repo store.Repository, people map[domain.UserID]domain.User, rows []domain.Task, today string) ([]View, error) {
	assets := map[domain.ComponentID]*Asset{}
	out := make([]View, len(rows))
	for i, t := range rows {
		out[i] = View{Task: t, Assignee: PersonOf(people, t.AssigneeUserID), Creator: PersonOf(people, t.CreatedBy), Overdue: overdue(t, today)}
		if t.ComponentID == nil {
			continue
		}
		asset, known := assets[*t.ComponentID]
		if !known {
			if c, err := repo.GetComponent(ctx, *t.ComponentID); err == nil {
				asset = &Asset{ID: c.ID, Name: c.Name, Type: c.Type}
			}
			assets[*t.ComponentID] = asset
		}
		out[i].Component = asset
	}
	return out, nil
}

// Input holds the values of a manual task. Missing values stay unchanged.
type Input struct {
	Title          *string             `json:"title"`
	Description    *string             `json:"description"`
	AssigneeUserID *domain.UserID      `json:"assignee_user_id"`
	ComponentID    *domain.ComponentID `json:"component_id"`
	DueOn          *string             `json:"due_on"`
	Status         *string             `json:"status"`
	Version        int64               `json:"version"`
}

// onlyStatus reports whether nothing but the status changes.
func (in Input) onlyStatus() bool {
	return in.Title == nil && in.Description == nil && in.AssigneeUserID == nil && in.ComponentID == nil && in.DueOn == nil
}

func (in Input) apply(ctx context.Context, repo store.Repository, t *domain.Task) error {
	if in.Title != nil {
		t.Title = strings.TrimSpace(*in.Title)
	}
	if t.Title == "" || len(t.Title) > 300 {
		return fmt.Errorf("%w: title is required (at most 300 characters)", domain.ErrValidation)
	}
	if in.Description != nil {
		t.Description = strings.TrimSpace(*in.Description)
	}
	if len(t.Description) > 5000 {
		return fmt.Errorf("%w: description is too long", domain.ErrValidation)
	}
	if in.DueOn != nil && *in.DueOn != t.DueOn {
		if err := ValidDay(*in.DueOn); err != nil {
			return err
		}
		t.DueOn = *in.DueOn
		t.NotifiedStage = min(t.NotifiedStage, 0)
	}
	if in.ComponentID != nil {
		t.ComponentID = nil
		if *in.ComponentID != "" {
			if _, err := repo.GetComponent(ctx, *in.ComponentID); err != nil {
				return fmt.Errorf("%w: fact sheet does not exist", domain.ErrValidation)
			}
			t.ComponentID = in.ComponentID
		}
	}
	if in.AssigneeUserID != nil && (t.AssigneeUserID == nil || *t.AssigneeUserID != *in.AssigneeUserID) {
		if err := CheckActive(ctx, repo, *in.AssigneeUserID); err != nil {
			return err
		}
		t.AssigneeUserID, t.NotifiedStage = in.AssigneeUserID, -1
	}
	if t.AssigneeUserID == nil {
		return fmt.Errorf("%w: assignee_user_id is required", domain.ErrValidation)
	}
	return nil
}

// CheckActive makes sure that a user can receive work.
func CheckActive(ctx context.Context, repo store.Repository, id domain.UserID) error {
	if u, err := repo.GetUserByID(ctx, id); err != nil || !u.IsActive {
		return fmt.Errorf("%w: user is not active", domain.ErrValidation)
	}
	return nil
}

// New returns an open task with its technical fields set.
func New(source, ref, title string, assignee domain.UserID, now time.Time) domain.Task {
	return domain.Task{
		ID: uuid.NewString(), Title: title, AssigneeUserID: &assignee, Status: domain.TaskOpen, Source: source, SourceRef: ref,
		NotifiedStage: -1, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
}

// Create adds a manual task.
func Create(ctx context.Context, repo store.Repository, actor Actor, in Input, now time.Time) (View, error) {
	t := New(domain.TaskManual, "", "", "", now)
	t.AssigneeUserID, t.CreatedBy = nil, &actor.ID
	if err := in.apply(ctx, repo, &t); err != nil {
		return View{}, err
	}
	if err := store.PutRows(ctx, repo, t); err != nil {
		return View{}, err
	}
	return view(ctx, repo, t, now)
}

func view(ctx context.Context, repo store.Repository, t domain.Task, now time.Time) (View, error) {
	people, err := People(ctx, repo)
	if err != nil {
		return View{}, err
	}
	out, err := views(ctx, repo, people, []domain.Task{t}, Day(now))
	if err != nil {
		return View{}, err
	}
	return out[0], nil
}

// Update edits or completes a manual task. The assigned person may only change its status.
func Update(ctx context.Context, repo store.Repository, actor Actor, id string, in Input, now time.Time) (View, error) {
	var t domain.Task
	err := repo.InTx(ctx, Lock, func(tx store.Repository) error {
		var err error
		if t, err = store.FirstRow[domain.Task](ctx, tx, store.Where{"id": id}); err != nil {
			return err
		}
		assigned := t.AssigneeUserID != nil && *t.AssigneeUserID == actor.ID
		manages := t.CreatedBy != nil && *t.CreatedBy == actor.ID || actor.AtLeast(domain.RoleArchitect)
		switch {
		case !assigned && !manages:
			return domain.ErrNotFound
		case !manages && (!in.onlyStatus() || in.Status != nil && *in.Status == domain.TaskCancelled):
			return domain.ErrForbidden
		case t.Source != domain.TaskManual:
			return &domain.Problem{Kind: domain.ErrValidation, Code: "TASK_AUTOMATIC", Message: "this task closes when its reason is resolved"}
		case in.Version != 0 && in.Version != t.Version:
			return domain.ErrVersionConflict
		}
		if in.Status != nil {
			if !slices.Contains([]string{domain.TaskOpen, domain.TaskDone, domain.TaskCancelled}, *in.Status) {
				return fmt.Errorf("%w: unknown status %q", domain.ErrValidation, *in.Status)
			}
			t.Status = *in.Status
		}
		if !in.onlyStatus() {
			if err := in.apply(ctx, tx, &t); err != nil {
				return err
			}
		}
		t.Version++
		t.UpdatedAt = now
		return store.PutRows(ctx, tx, t)
	})
	if err != nil {
		return View{}, err
	}
	return view(ctx, repo, t, now)
}

// wanted returns the due day per source for everything a Fact Sheet needs from its owner.
func wanted(c domain.Component, today string) map[string]string {
	out := map[string]string{}
	if c.DeletedAt != nil || c.OwnerUserID == nil || *c.OwnerUserID == "" {
		return out
	}
	if c.QualitySealExpiresAt != nil && (c.QualitySealStatus == domain.QualitySealBroken || c.QualitySealExpiringSoon) {
		out[domain.TaskQualitySeal] = Day(*c.QualitySealExpiresAt)
	}
	if deviation := c.Deviation(today); deviation != nil {
		out[domain.TaskRoadmap] = deviation.Since
	}
	return out
}

var titles = map[string]string{
	domain.TaskQualitySeal: "Confirm Quality Seal: ",
	domain.TaskRoadmap:     "Check lifecycle date: ",
}

// Sync creates, moves and closes the tasks that result from Fact Sheets. Without IDs it checks all of them.
func Sync(ctx context.Context, repo store.Repository, now time.Time, ids ...domain.ComponentID) error {
	return repo.InTx(ctx, Lock, func(tx store.Repository) error {
		where := store.Where{"status": domain.TaskOpen, "source": []string{domain.TaskQualitySeal, domain.TaskRoadmap}}
		var components []domain.Component
		if len(ids) == 0 {
			var err error
			if components, err = store.AllComponents(ctx, tx); err != nil {
				return err
			}
		} else {
			where["component_id"] = ids
			for _, id := range ids {
				if c, err := tx.GetComponent(ctx, id); err == nil {
					components = append(components, c)
				}
			}
		}
		open, err := store.Rows[domain.Task](ctx, tx, where)
		if err != nil {
			return err
		}
		bySource := make(map[string]domain.Task, len(open))
		for _, t := range open {
			bySource[t.Source+t.SourceRef] = t
		}
		var changed []domain.Task
		for _, c := range components {
			for source, due := range wanted(c, Day(now)) {
				key := source + string(c.ID)
				t, exists := bySource[key]
				delete(bySource, key)
				if !exists {
					t = New(source, string(c.ID), titles[source]+c.Name, *c.OwnerUserID, now)
					t.ComponentID, t.DueOn = &c.ID, due
					changed = append(changed, t)
					continue
				}
				if *t.AssigneeUserID == *c.OwnerUserID && t.DueOn == due {
					continue
				}
				if *t.AssigneeUserID != *c.OwnerUserID {
					t.AssigneeUserID, t.NotifiedStage = c.OwnerUserID, -1
				}
				if t.DueOn != due {
					t.DueOn, t.NotifiedStage = due, min(t.NotifiedStage, 0)
				}
				t.Version, t.UpdatedAt = t.Version+1, now
				changed = append(changed, t)
			}
		}
		for _, t := range bySource {
			t.Status, t.Version, t.UpdatedAt = domain.TaskDone, t.Version+1, now
			changed = append(changed, t)
		}
		return store.PutRows(ctx, tx, changed...)
	})
}
