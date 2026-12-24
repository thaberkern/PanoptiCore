package server_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/roadmap"
	"github.com/panopticore/panopticore/backend/internal/store"
)

func TestRoadmapAPI(t *testing.T) {
	t.Parallel()
	api, admin := newUserAPI(t)
	tokens := roleTokens(api, admin)
	for _, route := range []struct {
		method, path string
		role         domain.Role
	}{
		{http.MethodGet, "/api/v1/roadmap", domain.RoleViewer},
		{http.MethodGet, "/api/v1/roadmap/summary", domain.RoleViewer},
		{http.MethodGet, "/api/v1/components/x/roadmap", domain.RoleViewer},
		{http.MethodGet, "/api/v1/landscape/changes", domain.RoleViewer},
		{http.MethodGet, "/api/v1/initiatives/x/changes", domain.RoleViewer},
		{http.MethodPost, "/api/v1/initiatives/x/changes", domain.RoleContributor},
		{http.MethodPatch, "/api/v1/planned-changes/x", domain.RoleContributor},
		{http.MethodDelete, "/api/v1/planned-changes/x", domain.RoleContributor},
		{http.MethodPost, "/api/v1/planned-changes/x/complete", domain.RoleContributor},
		{http.MethodGet, "/api/v1/scenarios", domain.RoleViewer},
		{http.MethodGet, "/api/v1/scenarios/compare?ids=today,initiatives", domain.RoleViewer},
		{http.MethodPost, "/api/v1/scenarios", domain.RoleContributor},
		{http.MethodGet, "/api/v1/scenarios/x", domain.RoleViewer},
		{http.MethodPatch, "/api/v1/scenarios/x", domain.RoleContributor},
		{http.MethodDelete, "/api/v1/scenarios/x", domain.RoleContributor},
		{http.MethodPost, "/api/v1/scenarios/x/changes", domain.RoleContributor},
		{http.MethodPost, "/api/v1/scenarios/x/approve", domain.RoleArchitect},
	} {
		requireRole(t, api, tokens, route.method, route.path, route.role)
	}

	apps, err := store.AllComponentsOfType(context.Background(), api.repo, "Application")
	require.NoError(t, err)
	app := apps[0]
	day := time.Now().UTC().AddDate(0, 6, 0).Format(time.DateOnly)
	contributor := tokens[domain.RoleContributor]
	var sc roadmap.ScenarioView
	api.decode(api.call(http.MethodPost, "/api/v1/scenarios", contributor, `{"name":"Less","target_date":"`+day+`"}`), http.StatusCreated, &sc)
	var change roadmap.ChangeView
	api.decode(api.call(http.MethodPost, "/api/v1/scenarios/"+sc.ID+"/changes", contributor,
		`{"kind":"retire","component_id":"`+string(app.ID)+`","effective_date":"`+day+`"}`), http.StatusCreated, &change)
	assert.Equal(t, app.Name, change.Target.Name)

	diagram := "/api/v1/arm/diagrams/generate?scope=product&root_id=" + string(app.ID)
	assert.Equal(t, http.StatusOK, api.call(http.MethodGet, diagram, contributor, "").Code)
	assert.Equal(t, http.StatusNotFound, api.call(http.MethodGet, diagram+"&scenario="+sc.ID, contributor, "").Code, "retired in the scenario")
	assert.Equal(t, http.StatusOK, api.call(http.MethodGet, diagram+"&at="+day, contributor, "").Code)
	assert.Equal(t, http.StatusNotFound, api.call(http.MethodGet, "/api/v1/capabilities/map?scenario="+sc.ID, tokens[domain.RoleViewer], "").Code, "drafts are private")
	assert.Equal(t, http.StatusOK, api.call(http.MethodGet, "/api/v1/capabilities/map?scenario="+sc.ID, tokens[domain.RoleArchitect], "").Code)
	assert.Equal(t, http.StatusBadRequest, api.call(http.MethodGet, "/api/v1/capabilities/map?at=2020-01-01", contributor, "").Code)
	var d roadmap.Differences
	api.decode(api.call(http.MethodGet, "/api/v1/landscape/changes?scenario="+sc.ID, contributor, ""), http.StatusOK, &d)
	assert.Len(t, d.Retired, 1)
}
