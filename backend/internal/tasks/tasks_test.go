package tasks

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/mail"
	"github.com/panopticore/panopticore/backend/internal/store"
)

type fakeMailer struct {
	sent []mail.Message
	fail bool
}

func (m *fakeMailer) Send(_ context.Context, msg mail.Message) error {
	if m.fail {
		return errors.New("connection refused")
	}
	m.sent = append(m.sent, msg)
	return nil
}

func setup(t *testing.T) (context.Context, *store.MemoryStore, *fakeMailer, *Service) {
	t.Helper()
	ctx, repo, mailer := context.Background(), store.NewMemoryStore(), &fakeMailer{}
	for _, u := range []domain.User{
		{ID: "alice", Email: "alice@example.org", DisplayName: "Alice", Roles: []domain.Role{domain.RoleContributor}, IsActive: true},
		{ID: "bob", Email: "bob@example.org", DisplayName: "Bob", Roles: []domain.Role{domain.RoleViewer}, IsActive: true},
	} {
		require.NoError(t, repo.EnsureUser(ctx, u))
	}
	return ctx, repo, mailer, NewService(repo, slog.New(slog.DiscardHandler), mailer, "https://eam.example.org/", time.Hour)
}

func sealed(ctx context.Context, t *testing.T, repo *store.MemoryStore, name string, days int) domain.Component {
	t.Helper()
	et, owner := "et-app-standard", domain.UserID("alice")
	c, err := repo.CreateComponent(ctx, domain.Component{Type: "Application", ElementTypeID: &et, Name: name, OwnerUserID: &owner}, "test", "")
	require.NoError(t, err)
	_, err = repo.SetQualitySealInterval(ctx, c.ID, &days, "test")
	require.NoError(t, err)
	c, err = repo.ConfirmQualitySeal(ctx, c.ID, "alice", false, "test")
	require.NoError(t, err)
	return c
}

func open(ctx context.Context, t *testing.T, repo store.Repository) []domain.Task {
	t.Helper()
	rows, err := store.Rows[domain.Task](ctx, repo, store.Where{"status": domain.TaskOpen})
	require.NoError(t, err)
	return rows
}

func TestQualitySealTasks(t *testing.T) {
	t.Parallel()
	ctx, repo, _, _ := setup(t)
	now := time.Now().UTC()
	sealed(ctx, t, repo, "Long", 90)
	c := sealed(ctx, t, repo, "Shop", 5)
	require.NoError(t, Sync(ctx, repo, now))
	require.NoError(t, Sync(ctx, repo, now))
	list := open(ctx, t, repo)
	require.Len(t, list, 1)
	assert.Equal(t, "Confirm Quality Seal: Shop", list[0].Title)
	assert.Equal(t, domain.UserID("alice"), *list[0].AssigneeUserID)

	// The task follows the owner.
	bob := domain.UserID("bob")
	c.OwnerUserID = &bob
	c, err := repo.UpdateComponent(ctx, c, c.Version, "test", "")
	require.NoError(t, err)
	require.NoError(t, Sync(ctx, repo, now, c.ID))
	list = open(ctx, t, repo)
	require.Len(t, list, 1)
	assert.Equal(t, bob, *list[0].AssigneeUserID)

	// Automatic tasks cannot be completed by hand, they close with their reason.
	done := domain.TaskDone
	_, err = Update(ctx, repo, Actor{ID: bob, Role: domain.RoleViewer}, list[0].ID, Input{Status: &done}, now)
	var problem *domain.Problem
	require.ErrorAs(t, err, &problem)
	assert.Equal(t, "TASK_AUTOMATIC", problem.Code)
	days := 365
	_, err = repo.SetQualitySealInterval(ctx, c.ID, &days, "test")
	require.NoError(t, err)
	require.NoError(t, Sync(ctx, repo, now, c.ID))
	assert.Empty(t, open(ctx, t, repo))
}

func TestCheckBreaksExpiredSeals(t *testing.T) {
	t.Parallel()
	ctx, repo, mailer, svc := setup(t)
	c := sealed(ctx, t, repo, "Shop", 30)
	require.NoError(t, svc.Check(ctx, time.Now().UTC().AddDate(0, 0, 31)))
	c, err := repo.GetComponent(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.QualitySealBroken, c.QualitySealStatus)
	assert.Len(t, open(ctx, t, repo), 1)
	assert.Empty(t, mailer.sent, "emails wait in the outbox")
}

func TestDailySummary(t *testing.T) {
	t.Parallel()
	ctx, repo, mailer, svc := setup(t)
	morning := time.Date(2027, 3, 1, 7, 0, 0, 0, time.UTC)
	for i, name := range []string{"First", "Second", "Third"} {
		task := New(domain.TaskManual, "", name, "alice", morning)
		task.DueOn = Day(morning.AddDate(0, 0, 10+i))
		require.NoError(t, store.PutRows(ctx, repo, task))
	}
	id := domain.ComponentID("c1")
	seal := New(domain.TaskQualitySeal, "c1", "Confirm Quality Seal: Shop", "bob", morning)
	seal.ComponentID, seal.DueOn = &id, Day(morning)
	require.NoError(t, store.PutRows(ctx, repo, seal))
	require.NoError(t, store.PutRows(ctx, repo, domain.NotificationSettings{UserID: "bob", DigestEnabled: true, Locale: "de-DE"}))

	run := func(at time.Time) []mail.Message {
		mailer.sent = nil
		require.NoError(t, svc.digest(ctx, at))
		require.NoError(t, svc.Deliver(ctx, at))
		// A second instance or a restart sends nothing again.
		require.NoError(t, svc.digest(ctx, at))
		require.NoError(t, NewService(repo, svc.logger, mailer, "", 0).Deliver(ctx, at))
		return mailer.sent
	}
	sent := run(morning)
	require.Len(t, sent, 2, "one email per person")
	for _, m := range sent {
		if m.To == "alice@example.org" {
			assert.Equal(t, "PanoptiCore: 3 tasks need your attention", m.Subject)
			assert.Contains(t, m.Body, "https://eam.example.org/tasks")
			continue
		}
		assert.Contains(t, m.Body, "Qualitätssiegel bestätigen: Shop")
		assert.Contains(t, m.Body, "https://eam.example.org/inventory/c1\n")
	}
	assert.Empty(t, run(morning.AddDate(0, 0, 1)), "nothing new or due")
	assert.Len(t, run(morning.AddDate(0, 0, 7)), 2, "three days before the due date, one week overdue")

	require.NoError(t, store.PutRows(ctx, repo, domain.NotificationSettings{UserID: "alice", Locale: "en-US"}))
	for _, m := range run(morning.AddDate(0, 0, 14)) {
		assert.Equal(t, "bob@example.org", m.To)
	}
}

func TestStage(t *testing.T) {
	t.Parallel()
	day := func(d string) time.Time { v, _ := time.Parse(time.DateOnly, d); return v }
	for today, want := range map[string]int{
		"2027-05-01": 0, "2027-05-07": 1, "2027-05-10": 2, "2027-05-16": 2, "2027-05-17": 3, "2027-05-24": 4, "2027-05-31": 5, "2028-01-01": 5,
	} {
		assert.Equal(t, want, stage("2027-05-10", day(today)), today)
	}
	assert.Zero(t, stage("", day("2027-05-10")))
}

func TestFailedDeliveryIsRepeated(t *testing.T) {
	t.Parallel()
	ctx, repo, mailer, svc := setup(t)
	now := time.Now().UTC()
	_, err := svc.queue(ctx, repo, "alice", "digest", "k", "Subject", "Body", now)
	require.NoError(t, err)
	mailer.fail = true
	require.NoError(t, svc.Deliver(ctx, now))
	failed, err := svc.Undelivered(ctx)
	require.NoError(t, err)
	require.Len(t, failed, 1)
	assert.Equal(t, "Alice", failed[0].User.Name)
	mailer.fail = false
	require.NoError(t, svc.Deliver(ctx, now))
	assert.Empty(t, mailer.sent, "waits before the next attempt")
	require.NoError(t, svc.Deliver(ctx, now.Add(time.Hour)))
	assert.Len(t, mailer.sent, 1)
	require.NoError(t, svc.Deliver(ctx, now.Add(40*24*time.Hour)))
	rows, err := store.Rows[domain.Email](ctx, repo, nil)
	require.NoError(t, err)
	assert.Empty(t, rows, "sent emails are deleted after 30 days")
}

func TestManualTasks(t *testing.T) {
	t.Parallel()
	ctx, repo, _, _ := setup(t)
	now := time.Now().UTC()
	alice, bob := Actor{ID: "alice", Role: domain.RoleContributor}, Actor{ID: "bob", Role: domain.RoleViewer}
	title, done, late := "Check contract", domain.TaskDone, Day(now.AddDate(0, 0, -1))
	task, err := Create(ctx, repo, alice, Input{Title: &title, AssigneeUserID: &bob.ID, DueOn: &late}, now)
	require.NoError(t, err)
	assert.True(t, task.Overdue)

	list, err := List(ctx, repo, bob, Filter{Scope: "mine", Status: "overdue"}, now)
	require.NoError(t, err)
	assert.Len(t, list, 1)
	_, err = List(ctx, repo, bob, Filter{Scope: "unassigned"}, now)
	require.ErrorIs(t, err, domain.ErrForbidden)

	_, err = Update(ctx, repo, bob, task.ID, Input{Title: &title}, now)
	require.ErrorIs(t, err, domain.ErrForbidden)
	_, err = Update(ctx, repo, Actor{ID: "x", Role: domain.RoleContributor}, task.ID, Input{Status: &done}, now)
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = Update(ctx, repo, bob, task.ID, Input{Status: &done, Version: 9}, now)
	require.ErrorIs(t, err, domain.ErrVersionConflict)
	task, err = Update(ctx, repo, bob, task.ID, Input{Status: &done, Version: 1}, now)
	require.NoError(t, err)
	assert.Equal(t, domain.TaskDone, task.Status)

	open := domain.TaskOpen
	_, err = Update(ctx, repo, alice, task.ID, Input{Status: &open}, now)
	require.NoError(t, err)
	_, err = repo.DeactivateUser(ctx, "bob")
	require.NoError(t, err)
	list, err = List(ctx, repo, Actor{ID: "arch", Role: domain.RoleArchitect}, Filter{Scope: "unassigned"}, now)
	require.NoError(t, err)
	assert.Len(t, list, 1)
	assert.True(t, strings.EqualFold(list[0].Assignee.Name, "bob"))
}
