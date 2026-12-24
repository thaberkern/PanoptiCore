// Package survey asks the responsible people about Fact Sheets and writes their answers back (SPEC-0027).
package survey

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
	"github.com/panopticore/panopticore/backend/internal/tasks"
)

const (
	maxItems     = 5000
	maxQuestions = 50
)

// Service manages surveys.
type Service struct {
	repo  store.Repository
	tasks *tasks.Service
	now   func() time.Time
}

func NewService(repo store.Repository, work *tasks.Service) *Service {
	return &Service{repo: repo, tasks: work, now: func() time.Time { return time.Now().UTC() }}
}

// Detail is a survey with its questions.
type Detail struct {
	domain.Survey
	Questions []domain.SurveyQuestion `json:"questions"`
	Creator   *tasks.Person           `json:"creator"`
	Progress  Progress                `json:"progress"`
}

// Progress counts Fact Sheets by state.
type Progress struct {
	Total     int `json:"total"`
	Answered  int `json:"answered"`
	Open      int `json:"open"`
	Cancelled int `json:"cancelled"`
}

func (p *Progress) add(status string) {
	p.Total++
	switch status {
	case domain.ItemAnswered:
		p.Answered++
	case domain.ItemCancelled:
		p.Cancelled++
	default:
		p.Open++
	}
}

func canManage(s domain.Survey, actor tasks.Actor) bool {
	return actor.AtLeast(domain.RoleArchitect) ||
		s.CreatedBy != nil && *s.CreatedBy == actor.ID && actor.AtLeast(domain.RoleContributor)
}

// load returns a survey the actor may manage.
func load(ctx context.Context, repo store.Repository, actor tasks.Actor, id string) (domain.Survey, error) {
	s, err := store.FirstRow[domain.Survey](ctx, repo, store.Where{"id": id})
	if err == nil && !canManage(s, actor) {
		err = domain.ErrNotFound
	}
	return s, err
}

func questions(ctx context.Context, repo store.Repository, id string) ([]domain.SurveyQuestion, error) {
	qs, err := store.Rows[domain.SurveyQuestion](ctx, repo, store.Where{"survey_id": id})
	slices.SortFunc(qs, func(a, b domain.SurveyQuestion) int { return cmp.Compare(a.Position, b.Position) })
	return qs, err
}

// List returns the surveys the actor may manage, newest first.
func (s *Service) List(ctx context.Context, actor tasks.Actor) ([]Detail, error) {
	rows, err := store.Rows[domain.Survey](ctx, s.repo, nil)
	if err != nil {
		return nil, err
	}
	rows = slices.DeleteFunc(rows, func(row domain.Survey) bool { return !canManage(row, actor) })
	slices.SortFunc(rows, func(a, b domain.Survey) int { return b.CreatedAt.Compare(a.CreatedAt) })
	people, err := tasks.People(ctx, s.repo)
	if err != nil {
		return nil, err
	}
	out := make([]Detail, len(rows))
	index := map[string]int{}
	ids := make([]string, len(rows))
	for i, row := range rows {
		out[i] = Detail{Survey: row, Questions: []domain.SurveyQuestion{}, Creator: tasks.PersonOf(people, row.CreatedBy)}
		index[row.ID], ids[i] = i, row.ID
	}
	items, err := store.Rows[domain.SurveyItem](ctx, s.repo, store.Where{"survey_id": ids})
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		out[index[item.SurveyID]].Progress.add(item.Status)
	}
	return out, nil
}

// Get returns one survey for its editor or evaluation.
func (s *Service) Get(ctx context.Context, actor tasks.Actor, id string) (Detail, error) {
	row, err := load(ctx, s.repo, actor, id)
	if err != nil {
		return Detail{}, err
	}
	return s.detail(ctx, row)
}

func (s *Service) detail(ctx context.Context, row domain.Survey) (Detail, error) {
	d := Detail{Survey: row}
	var err error
	if d.Questions, err = questions(ctx, s.repo, row.ID); err != nil {
		return d, err
	}
	people, err := tasks.People(ctx, s.repo)
	if err != nil {
		return d, err
	}
	d.Creator = tasks.PersonOf(people, row.CreatedBy)
	items, err := store.Rows[domain.SurveyItem](ctx, s.repo, store.Where{"survey_id": row.ID})
	for _, item := range items {
		d.Progress.add(item.Status)
	}
	return d, err
}

// Input holds the values of a survey. Missing values stay unchanged.
type Input struct {
	Title         *string                  `json:"title"`
	Introduction  *string                  `json:"introduction"`
	DueOn         *string                  `json:"due_on"`
	Selection     *domain.SurveySelection  `json:"filter"`
	RecipientRule *domain.RecipientRule    `json:"recipient_rule"`
	Questions     *[]domain.SurveyQuestion `json:"questions"`
	Version       int64                    `json:"version"`
}

func (in Input) apply(row *domain.Survey) error {
	if in.Title != nil {
		row.Title = strings.TrimSpace(*in.Title)
	}
	if row.Title == "" || len(row.Title) > 200 {
		return fmt.Errorf("%w: title is required (at most 200 characters)", domain.ErrValidation)
	}
	if in.Introduction != nil {
		row.Introduction = strings.TrimSpace(*in.Introduction)
	}
	if len(row.Introduction) > 5000 {
		return fmt.Errorf("%w: introduction is too long", domain.ErrValidation)
	}
	if in.DueOn != nil {
		if err := tasks.ValidDay(*in.DueOn); err != nil {
			return err
		}
		row.DueOn = *in.DueOn
	}
	if in.Selection != nil {
		row.Selection = *in.Selection
	}
	if in.RecipientRule != nil {
		for _, source := range in.RecipientRule.Sources {
			if !slices.Contains(recipientSources, source) {
				return fmt.Errorf("%w: unknown recipient source %q", domain.ErrValidation, source)
			}
		}
		row.RecipientRule = *in.RecipientRule
	}
	return nil
}

// cleanQuestions checks questions and numbers them.
func cleanQuestions(surveyID string, in []domain.SurveyQuestion) ([]domain.SurveyQuestion, error) {
	if len(in) > maxQuestions {
		return nil, fmt.Errorf("%w: at most %d questions are possible", domain.ErrValidation, maxQuestions)
	}
	fields := map[string]bool{}
	for i := range in {
		q := &in[i]
		q.ID, q.SurveyID, q.Position, q.Label = uuid.NewString(), surveyID, i+1, strings.TrimSpace(q.Label)
		if len(q.Label) > 500 {
			return nil, fmt.Errorf("%w: question %d is too long", domain.ErrValidation, i+1)
		}
		switch q.Kind {
		case domain.QuestionField:
			if !slices.Contains(coreFields, q.FieldKey) && !strings.HasPrefix(q.FieldKey, attrPrefix) {
				return nil, fmt.Errorf("%w: unknown field %q", domain.ErrValidation, q.FieldKey)
			}
			if fields[q.FieldKey] {
				return nil, fmt.Errorf("%w: field %q is used twice", domain.ErrValidation, q.FieldKey)
			}
			fields[q.FieldKey], q.AnswerType, q.Options = true, "", nil
		case domain.QuestionFree:
			q.FieldKey = ""
			if q.Label == "" {
				return nil, fmt.Errorf("%w: question %d has no text", domain.ErrValidation, i+1)
			}
			if !slices.Contains([]string{"yes_no", "choice", "number", "date", "text"}, q.AnswerType) {
				return nil, fmt.Errorf("%w: unknown answer type %q", domain.ErrValidation, q.AnswerType)
			}
			for j := range q.Options {
				q.Options[j] = strings.TrimSpace(q.Options[j])
			}
			q.Options = slices.DeleteFunc(q.Options, func(o string) bool { return o == "" })
			if q.AnswerType != "choice" {
				q.Options = nil
			} else if len(q.Options) < 2 {
				return nil, fmt.Errorf("%w: question %d needs at least two options", domain.ErrValidation, i+1)
			}
		default:
			return nil, fmt.Errorf("%w: unknown question kind %q", domain.ErrValidation, q.Kind)
		}
		if q.Options == nil {
			q.Options = []string{}
		}
	}
	return in, nil
}

// Create adds a draft.
func (s *Service) Create(ctx context.Context, actor tasks.Actor, in Input) (Detail, error) {
	now := s.now()
	row := domain.Survey{
		ID: uuid.NewString(), Status: domain.SurveyDraft, CreatedBy: &actor.ID, Version: 1, CreatedAt: now, UpdatedAt: now,
		RecipientRule: domain.RecipientRule{Sources: []string{"owner"}},
	}
	if err := in.apply(&row); err != nil {
		return Detail{}, err
	}
	var qs []domain.SurveyQuestion
	if in.Questions != nil {
		var err error
		if qs, err = cleanQuestions(row.ID, *in.Questions); err != nil {
			return Detail{}, err
		}
	}
	err := s.repo.InTx(ctx, tasks.Lock, func(tx store.Repository) error {
		if err := store.PutRows(ctx, tx, row); err != nil {
			return err
		}
		return store.PutRows(ctx, tx, qs...)
	})
	if err != nil {
		return Detail{}, err
	}
	return s.detail(ctx, row)
}

// change runs fn on a survey the actor may manage and saves it with a new version.
func (s *Service) change(ctx context.Context, actor tasks.Actor, id string, version int64, fn func(store.Repository, *domain.Survey) error) (Detail, error) {
	var row domain.Survey
	err := s.repo.InTx(ctx, tasks.Lock, func(tx store.Repository) error {
		var err error
		if row, err = load(ctx, tx, actor, id); err != nil {
			return err
		}
		if version != 0 && version != row.Version {
			return domain.ErrVersionConflict
		}
		if err := fn(tx, &row); err != nil {
			return err
		}
		row.Version++
		row.UpdatedAt = s.now()
		return store.PutRows(ctx, tx, row)
	})
	if err != nil {
		return Detail{}, err
	}
	return s.detail(ctx, row)
}

func stateProblem(message string) error {
	return &domain.Problem{Kind: domain.ErrVersionConflict, Code: "SURVEY_STATE", Message: message}
}

// Update edits a draft. A running survey can only get a later due date.
func (s *Service) Update(ctx context.Context, actor tasks.Actor, id string, in Input) (Detail, error) {
	return s.change(ctx, actor, id, in.Version, func(tx store.Repository, row *domain.Survey) error {
		switch row.Status {
		case domain.SurveyRunning:
			if in.Title != nil || in.Introduction != nil || in.Selection != nil || in.RecipientRule != nil || in.Questions != nil || in.DueOn == nil {
				return stateProblem("only the due date of a running survey can be changed")
			}
			if *in.DueOn < row.DueOn {
				return fmt.Errorf("%w: the due date can only be extended", domain.ErrValidation)
			}
			if err := in.apply(row); err != nil {
				return err
			}
			return updateTasks(ctx, tx, *row, s.now())
		case domain.SurveyClosed:
			return stateProblem("the survey has ended")
		}
		if err := in.apply(row); err != nil {
			return err
		}
		if in.Questions == nil {
			return nil
		}
		qs, err := cleanQuestions(row.ID, *in.Questions)
		if err != nil {
			return err
		}
		if _, err := store.RemoveRows[domain.SurveyQuestion](ctx, tx, store.Where{"survey_id": id}); err != nil {
			return err
		}
		return store.PutRows(ctx, tx, qs...)
	})
}

// Delete removes a survey with all answers and tasks.
func (s *Service) Delete(ctx context.Context, actor tasks.Actor, id string) error {
	return s.repo.InTx(ctx, tasks.Lock, func(tx store.Repository) error {
		if _, err := load(ctx, tx, actor, id); err != nil {
			return err
		}
		bySurvey := store.Where{"survey_id": id}
		if _, err := store.RemoveRows[domain.Task](ctx, tx, store.Where{"source": domain.TaskSurvey, "source_ref": id}); err != nil {
			return err
		}
		for _, remove := range []func(context.Context, store.RowStore, store.Where) (int, error){
			store.RemoveRows[domain.SurveyDraftRow], store.RemoveRows[domain.SurveyAnswer], store.RemoveRows[domain.SurveyAssignee],
			store.RemoveRows[domain.SurveyItem], store.RemoveRows[domain.SurveyQuestion],
		} {
			if _, err := remove(ctx, tx, bySurvey); err != nil {
				return err
			}
		}
		_, err := store.RemoveRows[domain.Survey](ctx, tx, store.Where{"id": id})
		return err
	})
}

var recipientSources = []string{"owner", "responsible", "accountable", "team_lead"}

// target is a Fact Sheet with the people who are asked about it.
type target struct {
	component domain.Component
	users     []domain.UserID
}

// targets evaluates selection and recipients of a survey.
func targets(ctx context.Context, repo store.Repository, row domain.Survey) ([]target, error) {
	var components []domain.Component
	for {
		page, err := repo.QueryComponents(ctx, domain.ComponentQueryRequest{
			Query: row.Selection.Query, Filter: row.Selection.Filter, SortBy: "name", Limit: 200, Offset: len(components),
		})
		if err != nil {
			return nil, err
		}
		if page.Total > maxItems {
			return nil, &domain.Problem{Kind: domain.ErrValidation, Code: "TOO_MANY_FACT_SHEETS", Message: fmt.Sprintf("the selection contains %d fact sheets, at most %d are possible", page.Total, maxItems)}
		}
		components = append(components, page.Items...)
		if len(page.Items) == 0 || len(components) >= page.Total {
			break
		}
	}
	people, err := tasks.People(ctx, repo)
	if err != nil {
		return nil, err
	}
	byEmail := map[string]domain.UserID{}
	for _, u := range people {
		byEmail[strings.ToLower(u.Email)] = u.ID
	}
	subscribed := map[string][]domain.UserID{}
	subs, err := repo.ListSubscriptions(ctx, domain.SubscriptionFilter{})
	if err != nil {
		return nil, err
	}
	for _, sub := range subs {
		if sub.ComponentID == nil {
			continue
		}
		id := byEmail[strings.ToLower(sub.UserEmail)]
		if sub.UserID != nil {
			id = *sub.UserID
		}
		key := strings.ToLower(string(sub.Role)) + string(*sub.ComponentID)
		subscribed[key] = append(subscribed[key], id)
	}
	org, err := repo.LoadOrganization(ctx)
	if err != nil {
		return nil, err
	}
	find := func(source string, c domain.Component) []domain.UserID {
		switch source {
		case "owner":
			if c.OwnerUserID != nil {
				return []domain.UserID{*c.OwnerUserID}
			}
		case "team_lead":
			if c.OwnerTeamID != nil {
				return []domain.UserID{byEmail[strings.ToLower(org.Employees[org.TeamLeads[*c.OwnerTeamID]].Email)]}
			}
		default:
			return subscribed[source+string(c.ID)]
		}
		return nil
	}
	out := make([]target, len(components))
	for i, c := range components {
		out[i].component = c
		add := func(ids ...domain.UserID) {
			for _, id := range ids {
				if people[id].IsActive && !slices.Contains(out[i].users, id) {
					out[i].users = append(out[i].users, id)
				}
			}
		}
		for _, source := range recipientSources {
			if slices.Contains(row.RecipientRule.Sources, source) && (row.RecipientRule.All || len(out[i].users) == 0) {
				add(find(source, c)...)
			}
		}
		if len(out[i].users) == 0 {
			add(row.RecipientRule.Manual[c.ID])
		}
	}
	return out, nil
}

// Preview shows what happens on start.
type Preview struct {
	FactSheets       int           `json:"fact_sheets"`
	Recipients       int           `json:"recipients"`
	WithoutRecipient []tasks.Asset `json:"without_recipient"`
	Types            []string      `json:"types"`
	Fields           []Field       `json:"fields"`
	MailEnabled      bool          `json:"mail_enabled"`
}

// Preview evaluates a draft without changing it.
func (s *Service) Preview(ctx context.Context, actor tasks.Actor, id string) (Preview, error) {
	p := Preview{WithoutRecipient: []tasks.Asset{}, Types: []string{}, MailEnabled: s.tasks.MailEnabled()}
	row, err := load(ctx, s.repo, actor, id)
	if err != nil {
		return p, err
	}
	list, err := targets(ctx, s.repo, row)
	if err != nil {
		return p, err
	}
	fields, err := loadFields(ctx, s.repo)
	if err != nil {
		return p, err
	}
	users := map[domain.UserID]bool{}
	p.FactSheets = len(list)
	byType := map[string]domain.Component{}
	for _, t := range list {
		if len(t.users) == 0 && row.RecipientRule.Manual[t.component.ID] == "" {
			p.WithoutRecipient = append(p.WithoutRecipient, tasks.Asset{ID: t.component.ID, Name: t.component.Name, Type: t.component.Type})
		}
		for _, id := range t.users {
			users[id] = true
		}
		byType[t.component.Type+"\x00"+deref(t.component.ElementTypeID)] = t.component
		if !slices.Contains(p.Types, t.component.Type) {
			p.Types = append(p.Types, t.component.Type)
		}
	}
	slices.Sort(p.Types)
	p.Recipients = len(users)
	p.Fields = fields.offered(byType)
	return p, nil
}

func deref(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// Start fixes the Fact Sheets and recipients and creates one task per person.
func (s *Service) Start(ctx context.Context, actor tasks.Actor, id string, version int64) (Detail, error) {
	return s.change(ctx, actor, id, version, func(tx store.Repository, row *domain.Survey) error {
		now := s.now()
		if row.Status != domain.SurveyDraft {
			return stateProblem("the survey has already been started")
		}
		if row.DueOn == "" || row.DueOn < tasks.Day(now) {
			return fmt.Errorf("%w: a due date from today on is required", domain.ErrValidation)
		}
		qs, err := questions(ctx, tx, id)
		if err != nil {
			return err
		}
		if len(qs) == 0 {
			return fmt.Errorf("%w: at least one question is required", domain.ErrValidation)
		}
		list, err := targets(ctx, tx, *row)
		if err != nil {
			return err
		}
		var items []domain.SurveyItem
		var assignees []domain.SurveyAssignee
		var work []domain.Task
		seen := map[domain.UserID]bool{}
		for _, t := range list {
			if len(t.users) == 0 {
				continue
			}
			item := domain.SurveyItem{ID: uuid.NewString(), SurveyID: id, ComponentID: t.component.ID, Status: domain.ItemOpen}
			items = append(items, item)
			for _, user := range t.users {
				assignees = append(assignees, domain.SurveyAssignee{ItemID: item.ID, UserID: user, SurveyID: id})
				if !seen[user] {
					seen[user] = true
					work = append(work, surveyTask(*row, user, now))
				}
			}
		}
		if len(items) == 0 {
			return &domain.Problem{Kind: domain.ErrValidation, Code: "NO_RECIPIENTS", Message: "no fact sheet of the selection has a recipient"}
		}
		row.Status, row.StartedAt = domain.SurveyRunning, &now
		if err := store.PutRows(ctx, tx, items...); err != nil {
			return err
		}
		if err := store.PutRows(ctx, tx, assignees...); err != nil {
			return err
		}
		return store.PutRows(ctx, tx, work...)
	})
}

func surveyTask(row domain.Survey, user domain.UserID, now time.Time) domain.Task {
	t := tasks.New(domain.TaskSurvey, row.ID, "Survey: "+row.Title, user, now)
	t.DueOn, t.CreatedBy = row.DueOn, row.CreatedBy
	return t
}

// updateTasks keeps one open task per person with open Fact Sheets.
func updateTasks(ctx context.Context, tx store.Repository, row domain.Survey, now time.Time) error {
	open, err := openAssignees(ctx, tx, row)
	if err != nil {
		return err
	}
	list, err := store.Rows[domain.Task](ctx, tx, store.Where{"source": domain.TaskSurvey, "source_ref": row.ID, "status": domain.TaskOpen})
	if err != nil {
		return err
	}
	var changed []domain.Task
	for _, t := range list {
		if t.AssigneeUserID != nil && open[*t.AssigneeUserID] > 0 {
			delete(open, *t.AssigneeUserID)
			if t.DueOn == row.DueOn {
				continue
			}
			t.DueOn, t.NotifiedStage = row.DueOn, min(t.NotifiedStage, 0)
		} else {
			t.Status = domain.TaskDone
			if row.Status == domain.SurveyClosed {
				t.Status = domain.TaskCancelled
			}
		}
		t.Version, t.UpdatedAt = t.Version+1, now
		changed = append(changed, t)
	}
	for user := range open {
		changed = append(changed, surveyTask(row, user, now))
	}
	return store.PutRows(ctx, tx, changed...)
}

// openAssignees counts the open Fact Sheets per person of a running survey.
func openAssignees(ctx context.Context, tx store.Repository, row domain.Survey) (map[domain.UserID]int, error) {
	out := map[domain.UserID]int{}
	if row.Status != domain.SurveyRunning {
		return out, nil
	}
	items, err := store.Rows[domain.SurveyItem](ctx, tx, store.Where{"survey_id": row.ID, "status": domain.ItemOpen})
	if err != nil {
		return nil, err
	}
	open := map[string]bool{}
	for _, item := range items {
		open[item.ID] = true
	}
	assignees, err := store.Rows[domain.SurveyAssignee](ctx, tx, store.Where{"survey_id": row.ID})
	for _, a := range assignees {
		if open[a.ItemID] {
			out[a.UserID]++
		}
	}
	return out, err
}

// Remind sends an email to everybody with open entries, once per day.
func (s *Service) Remind(ctx context.Context, actor tasks.Actor, id string) (Detail, error) {
	return s.change(ctx, actor, id, 0, func(tx store.Repository, row *domain.Survey) error {
		now := s.now()
		switch {
		case row.Status != domain.SurveyRunning:
			return stateProblem("the survey is not running")
		case !s.tasks.MailEnabled():
			return &domain.Problem{Kind: domain.ErrValidation, Code: "MAIL_DISABLED", Message: "email delivery is not configured"}
		case row.RemindedOn == tasks.Day(now):
			return &domain.Problem{Kind: domain.ErrVersionConflict, Code: "ALREADY_REMINDED", Message: "a reminder was already sent today"}
		}
		open, err := openAssignees(ctx, tx, *row)
		if err != nil {
			return err
		}
		users := make([]domain.UserID, 0, len(open))
		for user := range open {
			users = append(users, user)
		}
		row.RemindedOn = tasks.Day(now)
		return s.tasks.Remind(ctx, tx, *row, users, now)
	})
}

// Close ends a survey. Open entries and tasks are cancelled, answers stay.
func (s *Service) Close(ctx context.Context, actor tasks.Actor, id string) (Detail, error) {
	return s.change(ctx, actor, id, 0, func(tx store.Repository, row *domain.Survey) error {
		if row.Status != domain.SurveyRunning {
			return stateProblem("the survey is not running")
		}
		now := s.now()
		row.Status, row.ClosedAt = domain.SurveyClosed, &now
		items, err := store.Rows[domain.SurveyItem](ctx, tx, store.Where{"survey_id": id, "status": domain.ItemOpen})
		if err != nil {
			return err
		}
		for i := range items {
			items[i].Status = domain.ItemCancelled
		}
		if err := store.PutRows(ctx, tx, items...); err != nil {
			return err
		}
		if _, err := store.RemoveRows[domain.SurveyDraftRow](ctx, tx, store.Where{"survey_id": id}); err != nil {
			return err
		}
		return updateTasks(ctx, tx, *row, now)
	})
}

// Sync cancels open entries of deleted Fact Sheets. Without IDs it checks all of them.
func (s *Service) Sync(ctx context.Context, now time.Time, ids ...domain.ComponentID) error {
	where := store.Where{"status": domain.ItemOpen}
	if len(ids) > 0 {
		where["component_id"] = ids
	}
	open, err := store.Rows[domain.SurveyItem](ctx, s.repo, where)
	if err != nil || len(open) == 0 {
		return err
	}
	exists := map[domain.ComponentID]bool{}
	if len(ids) > 0 {
		for _, id := range ids {
			_, err := s.repo.GetComponent(ctx, id)
			exists[id] = err == nil
		}
	} else {
		components, err := store.AllComponents(ctx, s.repo)
		if err != nil {
			return err
		}
		for _, c := range components {
			exists[c.ID] = true
		}
	}
	gone := slices.DeleteFunc(open, func(item domain.SurveyItem) bool { return exists[item.ComponentID] })
	if len(gone) == 0 {
		return nil
	}
	return s.repo.InTx(ctx, tasks.Lock, func(tx store.Repository) error {
		surveys := map[string]bool{}
		for _, item := range gone {
			surveys[item.SurveyID] = true
			current, err := store.FirstRow[domain.SurveyItem](ctx, tx, store.Where{"id": item.ID})
			if err != nil || current.Status != domain.ItemOpen {
				continue
			}
			current.Status = domain.ItemCancelled
			if err := store.PutRows(ctx, tx, current); err != nil {
				return err
			}
		}
		for id := range surveys {
			row, err := store.FirstRow[domain.Survey](ctx, tx, store.Where{"id": id})
			if err != nil {
				return err
			}
			if err := updateTasks(ctx, tx, row, now); err != nil {
				return err
			}
		}
		return nil
	})
}
