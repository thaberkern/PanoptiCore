package survey

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
	"github.com/panopticore/panopticore/backend/internal/tasks"
)

// FormQuestion is a question with everything needed to show its input.
type FormQuestion struct {
	domain.SurveyQuestion
	Attribute *domain.AttributeDefinition `json:"attribute"`
	// Missing means that the attribute was deleted. The question is skipped.
	Missing bool `json:"missing"`
}

// FormItem is one Fact Sheet to answer.
type FormItem struct {
	ID        string      `json:"id"`
	Component tasks.Asset `json:"component"`
	Status    string      `json:"status"`
	// Current holds the values of the Fact Sheet by question, only for questions that apply.
	Current        map[string]any      `json:"current"`
	CurrentText    map[string]string   `json:"current_text"`
	Answers        map[string]Response `json:"answers"`
	Draft          map[string]any      `json:"draft"`
	AnsweredBy     *tasks.Person       `json:"answered_by"`
	AnsweredByMe   bool                `json:"answered_by_me"`
	ForwardedBy    *tasks.Person       `json:"forwarded_by"`
	Note           string              `json:"note"`
	CanConfirmSeal bool                `json:"can_confirm_seal"`
	applies        []domain.SurveyQuestion
}

// Form is everything one person answers in a survey.
type Form struct {
	ID           string         `json:"id"`
	Title        string         `json:"title"`
	Introduction string         `json:"introduction"`
	DueOn        string         `json:"due_on"`
	Status       string         `json:"status"`
	Creator      *tasks.Person  `json:"creator"`
	Questions    []FormQuestion `json:"questions"`
	Items        []FormItem     `json:"items"`
	Total        int            `json:"total"`
	Open         int            `json:"open"`
}

// Response is the answer to one question.
type Response struct {
	Value         any    `json:"value"`
	UnknownReason string `json:"unknown_reason"`
	// Seen is the value of the Fact Sheet shown in the form.
	Seen any `json:"seen,omitempty"`
}

func formQuestions(fields *fieldSet, qs []domain.SurveyQuestion) []FormQuestion {
	out := make([]FormQuestion, len(qs))
	for i, q := range qs {
		out[i] = FormQuestion{SurveyQuestion: q}
		if attr, ok := strings.CutPrefix(q.FieldKey, attrPrefix); ok {
			if def, ok := fields.byKey[attr]; ok {
				out[i].Attribute = &def
			} else {
				out[i].Missing = true
			}
		}
	}
	return out
}

func mayConfirmSeal(c domain.Component, actor tasks.Actor) bool {
	return domain.IsQualitySealEligible(c.Type) && c.OwnerUserID != nil && actor.AtLeast(domain.RoleContributor) &&
		(*c.OwnerUserID == actor.ID || actor.Role == domain.RoleAdmin)
}

// item loads the form of one Fact Sheet.
func item(ctx context.Context, repo store.Repository, actor tasks.Actor, fields *fieldSet, qs []domain.SurveyQuestion, row domain.SurveyItem) (FormItem, domain.Component, error) {
	c, err := repo.GetComponent(ctx, row.ComponentID)
	if err != nil {
		return FormItem{}, c, err
	}
	out := FormItem{
		ID: row.ID, Component: tasks.Asset{ID: c.ID, Name: c.Name, Type: c.Type}, Status: row.Status,
		Current: map[string]any{}, CurrentText: map[string]string{}, Answers: map[string]Response{}, Draft: map[string]any{},
		AnsweredByMe: row.AnsweredBy != nil && *row.AnsweredBy == actor.ID, CanConfirmSeal: mayConfirmSeal(c, actor),
	}
	for _, q := range qs {
		if q.Kind == domain.QuestionField && !fields.has(c, q.FieldKey) {
			continue
		}
		out.applies = append(out.applies, q)
		out.Current[q.ID] = nil
		if q.Kind == domain.QuestionField {
			out.Current[q.ID] = valueOf(c, q.FieldKey)
			out.CurrentText[q.ID] = fields.text(q, out.Current[q.ID])
		}
	}
	return out, c, nil
}

// Form returns the entries of the actor in a survey, open ones first.
func (s *Service) Form(ctx context.Context, actor tasks.Actor, surveyID string, limit, offset int) (Form, error) {
	row, err := store.FirstRow[domain.Survey](ctx, s.repo, store.Where{"id": surveyID})
	if err != nil {
		return Form{}, err
	}
	mine, err := store.Rows[domain.SurveyAssignee](ctx, s.repo, store.Where{"survey_id": surveyID, "user_id": actor.ID})
	if err != nil {
		return Form{}, err
	}
	if len(mine) == 0 {
		return Form{}, domain.ErrNotFound
	}
	byItem := map[string]domain.SurveyAssignee{}
	ids := make([]string, len(mine))
	for i, a := range mine {
		byItem[a.ItemID], ids[i] = a, a.ItemID
	}
	rows, err := store.Rows[domain.SurveyItem](ctx, s.repo, store.Where{"id": ids})
	if err != nil {
		return Form{}, err
	}
	qs, err := questions(ctx, s.repo, surveyID)
	if err != nil {
		return Form{}, err
	}
	fields, err := loadFields(ctx, s.repo)
	if err != nil {
		return Form{}, err
	}
	people, err := tasks.People(ctx, s.repo)
	if err != nil {
		return Form{}, err
	}
	out := Form{
		ID: row.ID, Title: row.Title, Introduction: row.Introduction, DueOn: row.DueOn, Status: row.Status,
		Creator: tasks.PersonOf(people, row.CreatedBy), Questions: formQuestions(fields, qs), Items: []FormItem{}, Total: len(rows),
	}
	for _, r := range rows {
		if r.Status == domain.ItemOpen {
			out.Open++
		}
	}
	// The order stays the same while answering, so that entries do not jump.
	slices.SortFunc(rows, func(a, b domain.SurveyItem) int { return cmp.Compare(a.ID, b.ID) })
	rows = rows[min(offset, len(rows)):]
	rows = rows[:min(limit, len(rows))]
	pageIDs := make([]string, len(rows))
	for i, r := range rows {
		pageIDs[i] = r.ID
	}
	answers, err := store.Rows[domain.SurveyAnswer](ctx, s.repo, store.Where{"item_id": pageIDs})
	if err != nil {
		return Form{}, err
	}
	drafts, err := store.Rows[domain.SurveyDraftRow](ctx, s.repo, store.Where{"survey_id": surveyID, "user_id": actor.ID})
	if err != nil {
		return Form{}, err
	}
	for _, r := range rows {
		form, _, err := item(ctx, s.repo, actor, fields, qs, r)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		}
		if err != nil {
			return Form{}, err
		}
		form.AnsweredBy = tasks.PersonOf(people, r.AnsweredBy)
		form.ForwardedBy, form.Note = tasks.PersonOf(people, byItem[r.ID].ForwardedBy), byItem[r.ID].Note
		if form.AnsweredByMe {
			for _, a := range answers {
				if a.ItemID == r.ID {
					form.Answers[a.QuestionID] = Response{Value: a.Value, UnknownReason: a.UnknownReason}
				}
			}
		}
		for _, d := range drafts {
			if d.ItemID == r.ID {
				form.Draft = d.Values
			}
		}
		out.Items = append(out.Items, form)
	}
	return out, nil
}

// assigned loads an entry of a running survey that belongs to the actor.
func assigned(ctx context.Context, repo store.Repository, actor tasks.Actor, itemID string) (domain.SurveyItem, domain.Survey, error) {
	var row domain.Survey
	entry, err := store.FirstRow[domain.SurveyItem](ctx, repo, store.Where{"id": itemID})
	if err != nil {
		return entry, row, err
	}
	if _, err := store.FirstRow[domain.SurveyAssignee](ctx, repo, store.Where{"item_id": itemID, "user_id": actor.ID}); err != nil {
		return entry, row, err
	}
	if row, err = store.FirstRow[domain.Survey](ctx, repo, store.Where{"id": entry.SurveyID}); err != nil {
		return entry, row, err
	}
	if row.Status != domain.SurveyRunning || entry.Status == domain.ItemCancelled {
		return entry, row, stateProblem("the survey has ended")
	}
	if entry.Status == domain.ItemAnswered && (entry.AnsweredBy == nil || *entry.AnsweredBy != actor.ID) {
		name := "someone else"
		if entry.AnsweredBy != nil {
			if u, err := repo.GetUserByID(ctx, *entry.AnsweredBy); err == nil {
				name = cmp.Or(u.DisplayName, u.Email)
			}
		}
		return entry, row, &domain.Problem{Kind: domain.ErrVersionConflict, Code: "ALREADY_ANSWERED", Message: "already answered by " + name}
	}
	return entry, row, nil
}

// SaveDraft keeps unfinished answers of a person.
func (s *Service) SaveDraft(ctx context.Context, actor tasks.Actor, itemID string, values map[string]any) error {
	return s.repo.InTx(ctx, tasks.Lock, func(tx store.Repository) error {
		entry, row, err := assigned(ctx, tx, actor, itemID)
		if err != nil {
			return err
		}
		if values == nil {
			values = map[string]any{}
		}
		return store.PutRows(ctx, tx, domain.SurveyDraftRow{ItemID: entry.ID, UserID: actor.ID, SurveyID: row.ID, Values: values, UpdatedAt: s.now()})
	})
}

// Submission holds all answers for one Fact Sheet by question.
type Submission struct {
	Answers     map[string]Response `json:"answers"`
	ConfirmSeal bool                `json:"confirm_seal"`
}

// Submit saves answers and Fact Sheet together. Answers of viewers become proposals.
func (s *Service) Submit(ctx context.Context, actor tasks.Actor, itemID string, in Submission) error {
	now := s.now()
	var componentID domain.ComponentID
	err := s.repo.InTx(ctx, tasks.Lock, func(tx store.Repository) error {
		entry, row, err := assigned(ctx, tx, actor, itemID)
		if err != nil {
			return err
		}
		componentID = entry.ComponentID
		qs, err := questions(ctx, tx, row.ID)
		if err != nil {
			return err
		}
		fields, err := loadFields(ctx, tx)
		if err != nil {
			return err
		}
		form, c, err := item(ctx, tx, actor, fields, qs, entry)
		if err != nil {
			return err
		}
		stored, err := store.Rows[domain.SurveyAnswer](ctx, tx, store.Where{"item_id": itemID})
		if err != nil {
			return err
		}
		answers := make([]domain.SurveyAnswer, 0, len(form.applies))
		changed := c
		for _, q := range form.applies {
			answer, err := evaluate(q, in.Answers[q.ID], valueOf(c, q.FieldKey), stored)
			if err != nil {
				return err
			}
			answer.ItemID, answer.QuestionID, answer.SurveyID = itemID, q.ID, row.ID
			if answer.State == domain.AnswerApplied {
				if err := setValue(&changed, q.FieldKey, answer.Value); err != nil {
					return err
				}
				if !actor.AtLeast(domain.RoleContributor) {
					answer.State = domain.AnswerProposed
				}
			}
			answers = append(answers, answer)
		}
		if slices.ContainsFunc(answers, func(a domain.SurveyAnswer) bool { return a.State == domain.AnswerProposed }) {
			if err := validate(ctx, tx, changed); err != nil {
				return err
			}
		} else if err := updateComponent(ctx, tx, c, changed, qs, actor.Email, "Survey: "+row.Title); err != nil {
			return err
		}
		for i := range answers {
			answers[i].State = cmp.Or(strings.TrimPrefix(answers[i].State, "keep:"), domain.AnswerConfirmed)
		}
		if in.ConfirmSeal {
			if !mayConfirmSeal(changed, actor) {
				return domain.ErrForbidden
			}
			if _, err := tx.ConfirmQualitySeal(ctx, c.ID, actor.ID, actor.Role == domain.RoleAdmin, actor.Email); err != nil {
				return err
			}
		}
		entry.Status, entry.AnsweredBy, entry.AnsweredAt = domain.ItemAnswered, &actor.ID, &now
		if err := store.PutRows(ctx, tx, entry); err != nil {
			return err
		}
		if err := store.PutRows(ctx, tx, answers...); err != nil {
			return err
		}
		if _, err := store.RemoveRows[domain.SurveyDraftRow](ctx, tx, store.Where{"item_id": itemID}); err != nil {
			return err
		}
		return updateTasks(ctx, tx, row, now)
	})
	if err != nil {
		return err
	}
	return tasks.Sync(ctx, s.repo, now, componentID)
}

// evaluate turns a response into an answer. Applied means that the Fact Sheet must change.
func evaluate(q domain.SurveyQuestion, r Response, current any, stored []domain.SurveyAnswer) (domain.SurveyAnswer, error) {
	reason := strings.TrimSpace(r.UnknownReason)
	out := domain.SurveyAnswer{Value: normal(r.Value), UnknownReason: reason, State: domain.AnswerConfirmed}
	if len(reason) > 2000 {
		return out, fmt.Errorf("%w: reason is too long", domain.ErrValidation)
	}
	if reason != "" {
		out.Value = nil
		return out, nil
	}
	if q.Required && out.Value == nil {
		return out, &domain.Problem{Kind: domain.ErrValidation, Code: "ANSWER_MISSING", Message: "a mandatory question has no answer: " + cmp.Or(q.Label, q.FieldKey)}
	}
	if q.Kind == domain.QuestionFree {
		return out, checkFree(q, out.Value)
	}
	// An unchanged correction keeps what happened to the earlier answer.
	for _, old := range stored {
		if old.QuestionID == q.ID && old.UnknownReason == "" && same(old.Value, out.Value) &&
			(old.State == domain.AnswerProposed || old.State == domain.AnswerRejected || same(current, out.Value)) {
			old.State = "keep:" + old.State
			return old, nil
		}
	}
	if !same(r.Seen, current) {
		return out, &domain.Problem{Kind: domain.ErrVersionConflict, Code: "VALUE_CHANGED", Message: "a value of the fact sheet was changed in the meantime"}
	}
	out.PreviousValue = current
	if !same(out.Value, current) {
		out.State = domain.AnswerApplied
	}
	return out, nil
}

// updateComponent creates one version if a value of the questions differs.
func updateComponent(ctx context.Context, tx store.Repository, before, after domain.Component, qs []domain.SurveyQuestion, by, reason string) error {
	differs := slices.ContainsFunc(qs, func(q domain.SurveyQuestion) bool {
		return q.Kind == domain.QuestionField && !same(valueOf(before, q.FieldKey), valueOf(after, q.FieldKey))
	})
	if !differs {
		return nil
	}
	_, err := tx.UpdateComponent(ctx, after, before.Version, by, reason)
	return err
}

// validate checks proposed values without saving them.
func validate(ctx context.Context, repo store.Repository, c domain.Component) error {
	if c.OwnerUserID != nil {
		if err := tasks.CheckActive(ctx, repo, *c.OwnerUserID); err != nil {
			return err
		}
	}
	if c.OwnerTeamID != nil {
		if team, err := repo.GetComponent(ctx, *c.OwnerTeamID); err != nil || team.Type != "Team" {
			return fmt.Errorf("%w: team does not exist", domain.ErrValidation)
		}
	}
	model, err := repo.GetMetaModel(ctx)
	if err != nil {
		return err
	}
	return store.ValidateComponentAttributes(c.Type, c.ElementTypeID, c.Attributes, model.Attributes, model.AttributeSets)
}

// Forward passes an entry to another user.
func (s *Service) Forward(ctx context.Context, actor tasks.Actor, itemID string, to domain.UserID, note string) error {
	if note = strings.TrimSpace(note); len(note) > 2000 {
		return fmt.Errorf("%w: note is too long", domain.ErrValidation)
	}
	return s.repo.InTx(ctx, tasks.Lock, func(tx store.Repository) error {
		entry, row, err := assigned(ctx, tx, actor, itemID)
		if err != nil {
			return err
		}
		if entry.Status != domain.ItemOpen {
			return stateProblem("the entry is already answered")
		}
		if to == actor.ID {
			return fmt.Errorf("%w: choose another user", domain.ErrValidation)
		}
		if err := tasks.CheckActive(ctx, tx, to); err != nil {
			return err
		}
		mine := store.Where{"item_id": itemID, "user_id": actor.ID}
		if _, err := store.RemoveRows[domain.SurveyAssignee](ctx, tx, mine); err != nil {
			return err
		}
		if _, err := store.RemoveRows[domain.SurveyDraftRow](ctx, tx, mine); err != nil {
			return err
		}
		if err := store.PutRows(ctx, tx, domain.SurveyAssignee{ItemID: itemID, UserID: to, SurveyID: row.ID, ForwardedBy: &actor.ID, Note: note}); err != nil {
			return err
		}
		return updateTasks(ctx, tx, row, s.now())
	})
}

// Proposal identifies an answer of a viewer.
type Proposal struct {
	ItemID     string `json:"item_id"`
	QuestionID string `json:"question_id"`
}

// Decide accepts or rejects proposals together.
func (s *Service) Decide(ctx context.Context, actor tasks.Actor, id string, list []Proposal, accept bool) error {
	now := s.now()
	var touched []domain.ComponentID
	err := s.repo.InTx(ctx, tasks.Lock, func(tx store.Repository) error {
		row, err := load(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		qs, err := questions(ctx, tx, id)
		if err != nil {
			return err
		}
		pending, err := store.Rows[domain.SurveyAnswer](ctx, tx, store.Where{"survey_id": id, "state": domain.AnswerProposed})
		if err != nil {
			return err
		}
		byItem := map[string][]domain.SurveyAnswer{}
		for _, p := range list {
			i := slices.IndexFunc(pending, func(a domain.SurveyAnswer) bool { return a.ItemID == p.ItemID && a.QuestionID == p.QuestionID })
			if i < 0 {
				return &domain.Problem{Kind: domain.ErrVersionConflict, Code: "PROPOSAL_DECIDED", Message: "a proposal was already decided or withdrawn"}
			}
			byItem[p.ItemID] = append(byItem[p.ItemID], pending[i])
		}
		for itemID, answers := range byItem {
			if accept {
				entry, err := store.FirstRow[domain.SurveyItem](ctx, tx, store.Where{"id": itemID})
				if err != nil {
					return err
				}
				c, err := tx.GetComponent(ctx, entry.ComponentID)
				if err != nil {
					return err
				}
				changed := c
				for _, a := range answers {
					i := slices.IndexFunc(qs, func(q domain.SurveyQuestion) bool { return q.ID == a.QuestionID })
					if err := setValue(&changed, qs[i].FieldKey, a.Value); err != nil {
						return err
					}
				}
				if err := updateComponent(ctx, tx, c, changed, qs, actor.Email, "Survey: "+row.Title); err != nil {
					return err
				}
				touched = append(touched, c.ID)
			}
			for i := range answers {
				answers[i].State, answers[i].DecidedBy = domain.AnswerRejected, &actor.ID
				if accept {
					answers[i].State = domain.AnswerAccepted
				}
			}
			if err := store.PutRows(ctx, tx, answers...); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil || len(touched) == 0 {
		return err
	}
	return tasks.Sync(ctx, s.repo, now, touched...)
}

func isoTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}
