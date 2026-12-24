package survey

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/mail"
	"github.com/panopticore/panopticore/backend/internal/store"
	"github.com/panopticore/panopticore/backend/internal/tasks"
)

type nullMailer struct{}

func (nullMailer) Send(context.Context, mail.Message) error { return nil }

var (
	creator = tasks.Actor{ID: "carol", Email: "carol@example.org", Role: domain.RoleContributor}
	alice   = tasks.Actor{ID: "alice", Email: "alice@example.org", Role: domain.RoleContributor}
	viewer  = tasks.Actor{ID: "victor", Email: "victor@example.org", Role: domain.RoleViewer}
)

type fixture struct {
	*testing.T
	ctx  context.Context
	repo *store.MemoryStore
	svc  *Service
}

func setup(t *testing.T) fixture {
	t.Helper()
	f := fixture{T: t, ctx: context.Background(), repo: store.NewMemoryStore()}
	for _, a := range []tasks.Actor{creator, alice, viewer} {
		require.NoError(t, f.repo.EnsureUser(f.ctx, domain.User{ID: a.ID, Email: a.Email, DisplayName: string(a.ID), Roles: []domain.Role{a.Role}, IsActive: true}))
	}
	f.svc = NewService(f.repo, tasks.NewService(f.repo, slog.New(slog.DiscardHandler), nullMailer{}, "", 0))
	return f
}

func (f fixture) app(name string, owner domain.UserID) domain.Component {
	f.Helper()
	et := "et-app-standard"
	c := domain.Component{Type: "Application", ElementTypeID: &et, Name: name, Description: "old", LifecyclePhase: domain.LifecycleActive}
	if owner != "" {
		c.OwnerUserID = &owner
	}
	c, err := f.repo.CreateComponent(f.ctx, c, "test", "")
	require.NoError(f, err)
	return c
}

func (f fixture) start(rule domain.RecipientRule, qs ...domain.SurveyQuestion) Detail {
	f.Helper()
	title, due := "Yearly check", tasks.Day(time.Now().AddDate(0, 0, 14))
	selection := domain.SurveySelection{Filter: domain.AdvancedFilter{Combinator: "AND", Rules: []domain.FilterRule{{Field: "type", Operator: "eq", Value: "Application"}}}}
	d, err := f.svc.Create(f.ctx, creator, Input{Title: &title, DueOn: &due, Selection: &selection, RecipientRule: &rule, Questions: &qs})
	require.NoError(f, err)
	d, err = f.svc.Start(f.ctx, creator, d.ID, d.Version)
	require.NoError(f, err)
	return d
}

func (f fixture) form(actor tasks.Actor, id string) Form {
	f.Helper()
	form, err := f.svc.Form(f.ctx, actor, id, 200, 0)
	require.NoError(f, err)
	return form
}

func (f fixture) openTasks(user domain.UserID) int {
	f.Helper()
	rows, err := store.Rows[domain.Task](f.ctx, f.repo, store.Where{"assignee_user_id": user, "status": domain.TaskOpen, "source": domain.TaskSurvey})
	require.NoError(f, err)
	return len(rows)
}

func problemCode(err error) string {
	if p, ok := err.(*domain.Problem); ok {
		return p.Code
	}
	return fmt.Sprint(err)
}

var (
	descriptionQ = domain.SurveyQuestion{Kind: domain.QuestionField, FieldKey: "description", Required: true}
	hostingQ     = domain.SurveyQuestion{Kind: domain.QuestionField, FieldKey: "attr:hosting_model"}
	freeQ        = domain.SurveyQuestion{Kind: domain.QuestionFree, Label: "Is there a contract?", AnswerType: "yes_no"}
	owners       = domain.RecipientRule{Sources: []string{"owner"}}
)

func TestAnswersOfContributors(t *testing.T) {
	t.Parallel()
	f := setup(t)
	for i := range 3 {
		f.app(fmt.Sprintf("App %d", i), alice.ID)
	}
	d := f.start(owners, descriptionQ, hostingQ, freeQ)
	assert.Equal(t, 3, d.Progress.Open)
	assert.Equal(t, 1, f.openTasks(alice.ID), "one task for all fact sheets")

	form := f.form(alice, d.ID)
	require.Len(t, form.Items, 3)
	description, hosting, free := form.Questions[0].ID, form.Questions[1].ID, form.Questions[2].ID
	item := form.Items[0]
	before, err := f.repo.GetComponent(f.ctx, item.Component.ID)
	require.NoError(t, err)

	submit := func(itemID string, answers map[string]Response) error {
		return f.svc.Submit(f.ctx, alice, itemID, Submission{Answers: answers})
	}
	assert.Equal(t, "ANSWER_MISSING", problemCode(submit(item.ID, nil)))
	assert.Equal(t, "VALUE_CHANGED", problemCode(submit(item.ID, map[string]Response{description: {Value: "new", Seen: "other"}})))
	require.ErrorIs(t, submit(item.ID, map[string]Response{description: {Value: "new", Seen: "old"}, hosting: {Value: "Mars"}}), domain.ErrValidation)

	require.NoError(t, submit(item.ID, map[string]Response{description: {Value: "new", Seen: "old"}, hosting: {Value: "Cloud"}, free: {Value: true}}))
	after, err := f.repo.GetComponent(f.ctx, item.Component.ID)
	require.NoError(t, err)
	assert.Equal(t, before.Version+1, after.Version, "one version for all values")
	assert.Equal(t, "Cloud", after.Attributes["hosting_model"])
	versions, err := f.repo.ListComponentVersions(f.ctx, after.ID)
	require.NoError(t, err)
	var reasons []string
	for _, v := range versions {
		reasons = append(reasons, v.ChangeReason)
	}
	assert.Contains(t, reasons, "Survey: Yearly check")

	// A correction creates a version only for what differs.
	require.NoError(t, submit(item.ID, map[string]Response{description: {Value: "new", Seen: "new"}, hosting: {Value: "Cloud", Seen: "Cloud"}}))
	again, err := f.repo.GetComponent(f.ctx, item.Component.ID)
	require.NoError(t, err)
	assert.Equal(t, after.Version, again.Version)

	// A confirmed value and an unknown one create no version.
	require.NoError(t, submit(form.Items[1].ID, map[string]Response{description: {Value: "old", Seen: "old"}}))
	require.NoError(t, submit(form.Items[2].ID, map[string]Response{description: {UnknownReason: "ask the vendor"}}))
	for _, i := range form.Items[1:] {
		c, err := f.repo.GetComponent(f.ctx, i.Component.ID)
		require.NoError(t, err)
		assert.EqualValues(t, 1, c.Version)
	}
	assert.Zero(t, f.openTasks(alice.ID))

	results, err := f.svc.Results(f.ctx, creator, d.ID, "", 50, 0)
	require.NoError(t, err)
	assert.Equal(t, 3, results.Survey.Progress.Answered)
	assert.Equal(t, 1, results.Questions[0].Unknown)
	assert.Equal(t, []Count{{Text: "Cloud", Count: 1}, {Text: "", Count: 2}}, []Count{results.Questions[1].Values[1], results.Questions[1].Values[0]})
	_, err = f.svc.Results(f.ctx, alice, d.ID, "", 50, 0)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestAnswersOfViewersAreProposals(t *testing.T) {
	t.Parallel()
	f := setup(t)
	app := f.app("Shop", viewer.ID)
	f.app("Other", alice.ID)
	d := f.start(owners, descriptionQ)
	form := f.form(viewer, d.ID)
	require.Len(t, form.Items, 1)
	assert.False(t, form.Items[0].CanConfirmSeal)
	q := form.Questions[0].ID
	require.ErrorIs(t, f.svc.Submit(f.ctx, viewer, f.form(alice, d.ID).Items[0].ID, Submission{}), domain.ErrNotFound)

	require.NoError(t, f.svc.Submit(f.ctx, viewer, form.Items[0].ID, Submission{Answers: map[string]Response{q: {Value: "better", Seen: "old"}}}))
	c, err := f.repo.GetComponent(f.ctx, app.ID)
	require.NoError(t, err)
	assert.Equal(t, "old", c.Description)

	results, err := f.svc.Results(f.ctx, creator, d.ID, "", 50, 0)
	require.NoError(t, err)
	require.Len(t, results.Proposals, 1)
	assert.Equal(t, "better", results.Proposals[0].Text)
	list := []Proposal{results.Proposals[0].Proposal}
	require.ErrorIs(t, f.svc.Decide(f.ctx, viewer, d.ID, list, true), domain.ErrNotFound)
	require.NoError(t, f.svc.Decide(f.ctx, creator, d.ID, list, true))
	assert.Equal(t, "PROPOSAL_DECIDED", problemCode(f.svc.Decide(f.ctx, creator, d.ID, list, false)))
	c, err = f.repo.GetComponent(f.ctx, app.ID)
	require.NoError(t, err)
	assert.Equal(t, "better", c.Description)
}

func TestSeveralRecipients(t *testing.T) {
	t.Parallel()
	f := setup(t)
	app := f.app("Shop", alice.ID)
	orphan := f.app("Orphan", "")
	_, err := f.repo.CreateSubscription(f.ctx, domain.Subscription{ComponentID: &app.ID, UserID: &viewer.ID, Role: domain.SubRoleResponsible})
	require.NoError(t, err)
	rule := domain.RecipientRule{Sources: []string{"owner", "responsible"}, All: true, Manual: map[domain.ComponentID]domain.UserID{orphan.ID: creator.ID}}
	d := f.start(rule, freeQ)
	q := d.Questions[0].ID
	assert.Equal(t, 2, d.Progress.Total)
	assert.Equal(t, 1, f.openTasks(viewer.ID))
	item := f.form(alice, d.ID).Items[0].ID
	require.NoError(t, f.svc.SaveDraft(f.ctx, viewer, item, map[string]any{q: "x"}))
	assert.Equal(t, "x", f.form(viewer, d.ID).Items[0].Draft[q])

	// Two answers at the same time: exactly one is saved.
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, actor := range []tasks.Actor{alice, viewer} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = f.svc.Submit(f.ctx, actor, item, Submission{Answers: map[string]Response{q: {Value: true}}})
		}()
	}
	wg.Wait()
	failed := errs[0]
	if failed == nil {
		failed = errs[1]
	}
	assert.True(t, errs[0] == nil || errs[1] == nil)
	assert.Equal(t, "ALREADY_ANSWERED", problemCode(failed))
	assert.Zero(t, f.openTasks(alice.ID)+f.openTasks(viewer.ID))

	// Forwarding moves entry and task.
	mine := f.form(creator, d.ID).Items[0].ID
	require.NoError(t, f.svc.Forward(f.ctx, creator, mine, viewer.ID, "you know more"))
	assert.Zero(t, f.openTasks(creator.ID))
	assert.Equal(t, 1, f.openTasks(viewer.ID))
	assert.Equal(t, 1, f.form(viewer, d.ID).Open)

	// A deleted fact sheet cancels its entry.
	require.NoError(t, f.repo.DeleteComponent(f.ctx, orphan.ID, orphan.Version, "test", ""))
	require.NoError(t, f.svc.Sync(f.ctx, time.Now(), orphan.ID))
	assert.Zero(t, f.openTasks(viewer.ID))
}

func TestSurveyLifecycle(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.app("=1+1", alice.ID)
	f.app("Without", "")
	d := f.start(owners, freeQ)
	assert.Equal(t, 1, d.Progress.Total, "fact sheets without recipient are left out")
	_, err := f.svc.Start(f.ctx, creator, d.ID, 0)
	assert.Equal(t, "SURVEY_STATE", problemCode(err))
	earlier, later := tasks.Day(time.Now()), tasks.Day(time.Now().AddDate(0, 1, 0))
	_, err = f.svc.Update(f.ctx, creator, d.ID, Input{DueOn: &earlier})
	require.ErrorIs(t, err, domain.ErrValidation)
	_, err = f.svc.Update(f.ctx, creator, d.ID, Input{DueOn: &later})
	require.NoError(t, err)
	work, err := store.Rows[domain.Task](f.ctx, f.repo, nil)
	require.NoError(t, err)
	assert.Equal(t, later, work[0].DueOn)

	_, err = f.svc.Remind(f.ctx, creator, d.ID)
	require.NoError(t, err)
	_, err = f.svc.Remind(f.ctx, creator, d.ID)
	assert.Equal(t, "ALREADY_REMINDED", problemCode(err))

	var csv bytes.Buffer
	require.NoError(t, f.svc.WriteCSV(f.ctx, creator, d.ID, &csv))
	assert.Contains(t, csv.String(), "'=1+1")

	d, err = f.svc.Close(f.ctx, creator, d.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, d.Progress.Cancelled)
	work, err = store.Rows[domain.Task](f.ctx, f.repo, nil)
	require.NoError(t, err)
	assert.Equal(t, domain.TaskCancelled, work[0].Status)
	require.NoError(t, f.svc.Delete(f.ctx, tasks.Actor{ID: "admin", Role: domain.RoleAdmin}, d.ID))
	work, err = store.Rows[domain.Task](f.ctx, f.repo, nil)
	require.NoError(t, err)
	assert.Empty(t, work)
}

func TestPreview(t *testing.T) {
	t.Parallel()
	f := setup(t)
	f.app("Shop", alice.ID)
	f.app("Orphan", "")
	title := "Draft"
	d, err := f.svc.Create(f.ctx, creator, Input{Title: &title})
	require.NoError(t, err)
	p, err := f.svc.Preview(f.ctx, creator, d.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, p.Recipients)
	assert.Len(t, p.WithoutRecipient, p.FactSheets-1)
	for _, field := range p.Fields {
		if field.Key == "attr:sourcing" {
			assert.Empty(t, field.Types, "all selected fact sheets are applications")
		}
	}
	_, err = f.svc.Get(f.ctx, alice, d.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestLargeSurveyStartsQuickly(t *testing.T) {
	t.Parallel()
	f := setup(t)
	for i := range maxItems {
		f.app(fmt.Sprintf("App %d", i), alice.ID)
	}
	began := time.Now()
	d := f.start(owners, freeQ)
	assert.Equal(t, maxItems, d.Progress.Open)
	assert.Less(t, time.Since(began), 10*time.Second)
	assert.Equal(t, 1, f.openTasks(alice.ID))
}
