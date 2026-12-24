package server_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
	"github.com/panopticore/panopticore/backend/internal/survey"
	"github.com/panopticore/panopticore/backend/internal/tasks"
)

func TestTasksAndSurveysAPI(t *testing.T) {
	t.Parallel()
	api, admin := newUserAPI(t)
	tokens := roleTokens(api, admin)
	for _, route := range []struct {
		method, path string
		role         domain.Role
	}{
		{http.MethodGet, "/api/v1/tasks?scope=mine", domain.RoleViewer},
		{http.MethodPatch, "/api/v1/tasks/x", domain.RoleViewer},
		{http.MethodGet, "/api/v1/me/notifications", domain.RoleViewer},
		{http.MethodPut, "/api/v1/me/notifications", domain.RoleViewer},
		{http.MethodGet, "/api/v1/survey-items?survey=x", domain.RoleViewer},
		{http.MethodPut, "/api/v1/survey-items/x/draft", domain.RoleViewer},
		{http.MethodPost, "/api/v1/survey-items/x/submit", domain.RoleViewer},
		{http.MethodPost, "/api/v1/survey-items/x/forward", domain.RoleViewer},
		{http.MethodPost, "/api/v1/tasks", domain.RoleContributor},
		{http.MethodGet, "/api/v1/surveys", domain.RoleContributor},
		{http.MethodPost, "/api/v1/surveys", domain.RoleContributor},
		{http.MethodGet, "/api/v1/surveys/x", domain.RoleContributor},
		{http.MethodPatch, "/api/v1/surveys/x", domain.RoleContributor},
		{http.MethodPost, "/api/v1/surveys/x/preview", domain.RoleContributor},
		{http.MethodPost, "/api/v1/surveys/x/start", domain.RoleContributor},
		{http.MethodPost, "/api/v1/surveys/x/remind", domain.RoleContributor},
		{http.MethodPost, "/api/v1/surveys/x/close", domain.RoleContributor},
		{http.MethodGet, "/api/v1/surveys/x/results", domain.RoleContributor},
		{http.MethodGet, "/api/v1/surveys/x/results.csv", domain.RoleContributor},
		{http.MethodPost, "/api/v1/surveys/x/proposals", domain.RoleContributor},
		{http.MethodGet, "/api/v1/tasks?scope=unassigned", domain.RoleArchitect},
		{http.MethodDelete, "/api/v1/surveys/x", domain.RoleAdmin},
		{http.MethodGet, "/api/v1/admin/emails", domain.RoleAdmin},
		{http.MethodPost, "/api/v1/admin/emails/retry", domain.RoleAdmin},
	} {
		requireRole(t, api, tokens, route.method, route.path, route.role)
	}

	ctx := context.Background()
	owner, err := api.repo.GetUserByEmail(ctx, "Contributor@example.org")
	require.NoError(t, err)
	apps, err := store.AllComponentsOfType(ctx, api.repo, "Application")
	require.NoError(t, err)
	app := apps[0]
	app.OwnerUserID = &owner.ID
	app, err = api.repo.UpdateComponent(ctx, app, app.Version, "test", "")
	require.NoError(t, err)

	// Confirming a Quality Seal closes the task at once.
	seal := tasks.New(domain.TaskQualitySeal, string(app.ID), "Confirm Quality Seal: "+app.Name, owner.ID, time.Now())
	seal.ComponentID = &app.ID
	require.NoError(t, store.PutRows(ctx, api.repo, seal))
	mine := func(token string) page[tasks.View] {
		var out page[tasks.View]
		api.decode(api.call(http.MethodGet, "/api/v1/tasks?scope=mine&status=open", token, ""), http.StatusOK, &out)
		return out
	}
	require.Equal(t, 1, mine(tokens[domain.RoleContributor]).Total)
	require.Equal(t, http.StatusOK, api.call(http.MethodPost, "/api/v1/components/"+string(app.ID)+"/quality-seal/confirm", tokens[domain.RoleContributor], "").Code)
	assert.Zero(t, mine(tokens[domain.RoleContributor]).Total)

	// Survey through the API, answered by the owner only.
	var created survey.Detail
	api.decode(api.call(http.MethodPost, "/api/v1/surveys", tokens[domain.RoleArchitect],
		`{"title":"Check","due_on":"2099-01-01","questions":[{"kind":"field","field_key":"description"}]}`), http.StatusCreated, &created)
	path := "/api/v1/surveys/" + created.ID
	assert.Equal(t, http.StatusNotFound, api.call(http.MethodGet, path, tokens[domain.RoleContributor], "").Code)
	require.Equal(t, http.StatusOK, api.call(http.MethodPost, path+"/start", tokens[domain.RoleArchitect], "").Code)
	var form survey.Form
	api.decode(api.call(http.MethodGet, "/api/v1/survey-items?survey="+created.ID, tokens[domain.RoleContributor], ""), http.StatusOK, &form)
	require.Len(t, form.Items, 1)
	submit := "/api/v1/survey-items/" + form.Items[0].ID + "/submit"
	assert.Equal(t, http.StatusNotFound, api.call(http.MethodPost, submit, tokens[domain.RoleViewer], "{}").Code)
	assert.Equal(t, http.StatusConflict, api.call(http.MethodPost, submit, tokens[domain.RoleContributor], `{}`).Code, "the shown value is missing")
	assert.Equal(t, http.StatusOK, api.call(http.MethodGet, path+"/results.csv", tokens[domain.RoleArchitect], "").Code)
}
