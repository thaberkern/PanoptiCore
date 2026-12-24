package server_test

import (
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/tech"
)

// requireRole checks that a request needs at least the given role.
func requireRole(t *testing.T, api *userAPI, tokens map[domain.Role]string, method, path string, minimum domain.Role) {
	t.Helper()
	order := []domain.Role{domain.RoleViewer, domain.RoleContributor, domain.RoleArchitect, domain.RoleAdmin}
	assert.Equal(t, http.StatusUnauthorized, api.call(method, path, "", "{}").Code, path)
	allowed := false
	for _, role := range order {
		allowed = allowed || role == minimum
		code := api.call(method, path, tokens[role], "").Code
		if allowed {
			assert.NotEqual(t, http.StatusForbidden, code, "%s %s as %s", method, path, role)
		} else {
			assert.Equal(t, http.StatusForbidden, code, "%s %s as %s", method, path, role)
		}
	}
}

func roleTokens(api *userAPI, admin string) map[domain.Role]string {
	tokens := map[domain.Role]string{domain.RoleAdmin: admin}
	for _, role := range []domain.Role{domain.RoleViewer, domain.RoleContributor, domain.RoleArchitect} {
		_, pair := api.member(admin, string(role)+"@example.org", role)
		tokens[role] = pair.AccessToken
	}
	return tokens
}

func TestTechnologyAPI(t *testing.T) {
	t.Parallel()
	api, admin := newUserAPI(t)
	tokens := roleTokens(api, admin)
	for _, route := range []struct {
		method, path string
		role         domain.Role
	}{
		{http.MethodGet, "/api/v1/technologies", domain.RoleViewer},
		{http.MethodGet, "/api/v1/technologies/overview", domain.RoleViewer},
		{http.MethodGet, "/api/v1/technologies/catalog", domain.RoleViewer},
		{http.MethodGet, "/api/v1/technologies/unassigned", domain.RoleViewer},
		{http.MethodGet, "/api/v1/technologies/x/usage", domain.RoleViewer},
		{http.MethodGet, "/api/v1/technology-risks", domain.RoleViewer},
		{http.MethodGet, "/api/v1/components/x/technology", domain.RoleViewer},
		{http.MethodPut, "/api/v1/technologies/assignments", domain.RoleContributor},
		{http.MethodPost, "/api/v1/technologies/custom", domain.RoleArchitect},
		{http.MethodPatch, "/api/v1/technologies/custom/x", domain.RoleArchitect},
		{http.MethodDelete, "/api/v1/technologies/custom/x", domain.RoleArchitect},
		{http.MethodPost, "/api/v1/components/x/risk-acceptances", domain.RoleArchitect},
		{http.MethodDelete, "/api/v1/components/x/risk-acceptances/y", domain.RoleArchitect},
		{http.MethodGet, "/api/v1/admin/technology-sources", domain.RoleAdmin},
		{http.MethodPut, "/api/v1/admin/technology-sources", domain.RoleAdmin},
		{http.MethodPost, "/api/v1/admin/technology-sources/refresh", domain.RoleAdmin},
		{http.MethodPost, "/api/v1/admin/technology-sources/upload", domain.RoleAdmin},
	} {
		requireRole(t, api, tokens, route.method, route.path, route.role)
	}

	raw, err := os.ReadFile("../tech/testdata/catalog.json")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, api.call(http.MethodPost, "/api/v1/admin/technology-sources/upload", admin, string(raw)).Code)
	assert.Equal(t, http.StatusBadRequest, api.call(http.MethodPost, "/api/v1/admin/technology-sources/refresh", admin, `{"key":"endoflife"}`).Code)

	// The seeded application with Spring Boot 1.5 is outdated everywhere.
	var risks page[tech.AssetRisk]
	api.decode(api.call(http.MethodGet, "/api/v1/technology-risks?level=high&type=Application", admin, ""), http.StatusOK, &risks)
	require.Equal(t, 1, risks.Total)
	app := string(risks.Items[0].ID)
	var kpis page[domain.KPIEvaluation]
	api.decode(api.call(http.MethodGet, "/api/v1/kpis/evaluate", admin, ""), http.StatusOK, &kpis)
	for _, k := range kpis.Items {
		if k.Key == "tech_risk_pct" {
			assert.Equal(t, 1, k.NumeratorCount)
		}
	}
	var overview tech.Overview
	api.decode(api.call(http.MethodGet, "/api/v1/technologies/overview", admin, ""), http.StatusOK, &overview)
	assert.Equal(t, 1, overview.Levels.High)
	assert.NotEmpty(t, overview.Domains)
	assert.NotEmpty(t, overview.Capabilities)
	assert.Contains(t, api.call(http.MethodGet, "/api/v1/capabilities/analytics?metric=technology_risk", admin, "").Body.String(), `"high":1`)

	var view tech.ComponentView
	api.decode(api.call(http.MethodGet, "/api/v1/components/"+app+"/technology", admin, ""), http.StatusOK, &view)
	require.NotEmpty(t, view.Causes)
	var usage tech.ProductUse
	api.decode(api.call(http.MethodGet, "/api/v1/technologies/spring-boot/usage", admin, ""), http.StatusOK, &usage)
	assert.Equal(t, 1, usage.Count)
	mcp := api.call(http.MethodPost, "/mcp", tokens[domain.RoleViewer], `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_technology_risks","arguments":{"level":"high"}}}`)
	assert.Contains(t, mcp.Body.String(), "spring-boot")
}
