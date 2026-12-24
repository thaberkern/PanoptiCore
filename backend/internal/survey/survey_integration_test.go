//go:build integration

package survey

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
	"github.com/panopticore/panopticore/backend/internal/tasks"
)

func TestPostgresSurveyIntegration(t *testing.T) {
	ctx := context.Background()
	repo, err := store.NewPostgresStore(ctx, os.Getenv("TEST_DATABASE_URL"))
	require.NoError(t, err)
	defer repo.Close()

	name := "survey-" + uuid.NewString()
	owner := tasks.Actor{ID: domain.UserID(uuid.NewString()), Email: name + "@example.org", Role: domain.RoleContributor}
	require.NoError(t, repo.EnsureUser(ctx, domain.User{ID: owner.ID, Email: owner.Email, DisplayName: "Owner", PasswordHash: "x", Roles: []domain.Role{owner.Role}, IsActive: true}))
	user, err := repo.GetUserByEmail(ctx, owner.Email)
	require.NoError(t, err)
	owner.ID = user.ID
	c, err := repo.CreateComponent(ctx, domain.Component{Type: "Domain", Name: name, Description: "old", LifecyclePhase: domain.LifecycleActive, OwnerUserID: &owner.ID}, "test", "")
	require.NoError(t, err)

	svc := NewService(repo, tasks.NewService(repo, slog.New(slog.DiscardHandler), nullMailer{}, "", 0))
	title, due := name, tasks.Day(time.Now())
	qs := []domain.SurveyQuestion{descriptionQ, freeQ}
	d, err := svc.Create(ctx, owner, Input{Title: &title, DueOn: &due, Selection: &domain.SurveySelection{Query: name}, Questions: &qs})
	require.NoError(t, err)
	preview, err := svc.Preview(ctx, owner, d.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, preview.FactSheets)
	d, err = svc.Start(ctx, owner, d.ID, d.Version)
	require.NoError(t, err)
	_, err = svc.Remind(ctx, owner, d.ID)
	require.NoError(t, err)
	require.NoError(t, tasks.NewService(repo, slog.New(slog.DiscardHandler), nullMailer{}, "", 0).Check(ctx, time.Now().UTC()))
	require.NoError(t, svc.tasks.Deliver(ctx, time.Now().UTC()))

	form, err := svc.Form(ctx, owner, d.ID, 50, 0)
	require.NoError(t, err)
	require.Len(t, form.Items, 1)
	item, q := form.Items[0].ID, form.Questions[0].ID
	require.NoError(t, svc.SaveDraft(ctx, owner, item, map[string]any{q: "draft"}))
	require.NoError(t, svc.Submit(ctx, owner, item, Submission{
		ConfirmSeal: true,
		Answers:     map[string]Response{q: {Value: "new", Seen: "old"}, form.Questions[1].ID: {Value: true}},
	}))
	c, err = repo.GetComponent(ctx, c.ID)
	require.NoError(t, err)
	assert.Equal(t, "new", c.Description)
	assert.Equal(t, domain.QualitySealValid, c.QualitySealStatus)
	assert.Zero(t, openTaskCount(ctx, t, repo, owner.ID))
	results, err := svc.Results(ctx, owner, d.ID, "", 50, 0)
	require.NoError(t, err)
	assert.Equal(t, "true", results.Entries[0].Answers[form.Questions[1].ID].Text)
	_, err = svc.Close(ctx, owner, d.ID)
	require.NoError(t, err)
	require.NoError(t, svc.Delete(ctx, tasks.Actor{ID: owner.ID, Role: domain.RoleAdmin}, d.ID))
	require.NoError(t, repo.DeleteComponent(ctx, c.ID, c.Version, "test", ""))
}

func openTaskCount(ctx context.Context, t *testing.T, repo store.Repository, user domain.UserID) int {
	t.Helper()
	rows, err := store.Rows[domain.Task](ctx, repo, store.Where{"assignee_user_id": user, "status": domain.TaskOpen})
	require.NoError(t, err)
	return len(rows)
}
