package server_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/org"
)

type page[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
}

func TestEmployeeLifecycle(t *testing.T) {
	t.Parallel()
	api, admin := newUserAPI(t)
	_, contributor := api.member(admin, "contributor@example.org", domain.RoleContributor)

	var tag domain.EmployeeTag
	api.decode(api.call(http.MethodPost, "/api/v1/admin/organization/tags", admin, `{"name":"Tester"}`), http.StatusCreated, &tag)
	res := api.call(http.MethodPost, "/api/v1/admin/organization/tags", admin, `{"name":" tester "}`)
	assert.Equal(t, http.StatusConflict, res.Code)
	assert.Contains(t, res.Body.String(), "NAME_TAKEN")

	body := `{"name":"Paula Secretname","email":"Contributor@example.org","tag_ids":["` + tag.ID + `"]}`
	var created org.EmployeeView
	api.decode(api.call(http.MethodPost, "/api/v1/employees", contributor.AccessToken, body), http.StatusCreated, &created)
	assert.Equal(t, "contributor@example.org", created.Email)
	assert.Equal(t, int64(1), created.Version)
	res = api.call(http.MethodPost, "/api/v1/employees", admin, body)
	assert.Contains(t, res.Body.String(), "EMAIL_TAKEN")
	path := "/api/v1/employees/" + created.ID

	var detail struct {
		org.EmployeeView
		User *struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	api.decode(api.call(http.MethodGet, path, admin, ""), http.StatusOK, &detail)
	require.NotNil(t, detail.User, "the account with the same address is linked")

	var changed org.EmployeeView
	api.decode(api.call(http.MethodPatch, path, contributor.AccessToken, `{"name":"Paula New"}`, "If-Match", `"1"`), http.StatusOK, &changed)
	assert.Len(t, changed.Tags, 1, "missing fields stay unchanged")
	res = api.call(http.MethodPatch, path, contributor.AccessToken, `{"name":"Late"}`, "If-Match", `"1"`)
	assert.Contains(t, res.Body.String(), "VERSION_CONFLICT")

	res = api.call(http.MethodDelete, "/api/v1/admin/organization/tags/"+tag.ID, admin, "")
	assert.Equal(t, http.StatusConflict, res.Code)
	assert.Contains(t, res.Body.String(), "IN_USE")
	var renamed domain.Location
	var locations page[domain.Location]
	api.decode(api.call(http.MethodGet, "/api/v1/organization/locations", admin, ""), http.StatusOK, &locations)
	api.decode(api.call(http.MethodPatch, "/api/v1/admin/organization/locations/"+locations.Items[0].ID, admin, `{"name":"Renamed"}`), http.StatusOK, &renamed)
	assert.Equal(t, locations.Items[0].CountryCode, renamed.CountryCode)

	assert.Equal(t, http.StatusForbidden, api.call(http.MethodDelete, path, contributor.AccessToken, "").Code)
	assert.Equal(t, http.StatusNoContent, api.call(http.MethodDelete, path, admin, "").Code)
	assert.Equal(t, http.StatusNotFound, api.call(http.MethodGet, path, admin, "").Code)
	assert.NotContains(t, api.logs.String(), "Paula", "logs contain IDs only")
}

func TestTeamMembersAndCharts(t *testing.T) {
	t.Parallel()
	api, admin := newUserAPI(t)
	var teams page[org.TeamOverview]
	api.decode(api.call(http.MethodGet, "/api/v1/organization/teams", admin, ""), http.StatusOK, &teams)
	require.Len(t, teams.Items, 2)
	catalog := teams.Items[1]
	require.Equal(t, "Core Catalog", catalog.Name)
	path := "/api/v1/teams/" + string(catalog.ID) + "/members"

	var members struct {
		Revision string             `json:"revision"`
		Members  []org.EmployeeView `json:"members"`
	}
	api.decode(api.call(http.MethodGet, path, admin, ""), http.StatusOK, &members)
	require.Len(t, members.Members, 4)
	update, _ := json.Marshal(map[string]any{
		"lead_id": nil, "revision": members.Revision,
		"members": []org.TeamMember{{EmployeeID: members.Members[0].ID, IsHome: true}},
	})
	assert.Equal(t, http.StatusOK, api.call(http.MethodPut, path, admin, string(update)).Code)
	res := api.call(http.MethodPut, path, admin, string(update))
	assert.Contains(t, res.Body.String(), "VERSION_CONFLICT", "a second editor does not overwrite the change")
	assert.Equal(t, http.StatusBadRequest, api.call(http.MethodPut, path, admin, `{}`).Code)

	for _, query := range []string{"", "?view=line&country=ES", "?view=product", "?view=product&top=capability&q=celia"} {
		var chart org.Chart
		api.decode(api.call(http.MethodGet, "/api/v1/organization/chart"+query, admin, ""), http.StatusOK, &chart)
		assert.NotEmpty(t, chart.Nodes, query)
		seen := map[string]bool{"": true}
		for _, n := range chart.Nodes {
			assert.True(t, seen[n.ParentID], "parents come first")
			assert.False(t, seen[n.ID], "node IDs are unique")
			seen[n.ID] = true
		}
	}
	assert.Equal(t, http.StatusBadRequest, api.call(http.MethodGet, "/api/v1/organization/chart?view=x", admin, "").Code)
}

func TestEmployeeImport(t *testing.T) {
	t.Parallel()
	api, admin := newUserAPI(t)
	_, contributor := api.member(admin, "contributor@example.org", domain.RoleContributor)
	total := func() int {
		var p page[org.EmployeeView]
		api.decode(api.call(http.MethodGet, "/api/v1/employees", admin, ""), http.StatusOK, &p)
		return p.Total
	}
	before := total()
	send := func(token, content string, opts map[string]any) (int, map[string]any) {
		opts["content"] = content
		body, _ := json.Marshal(opts)
		rec := api.call(http.MethodPost, "/api/v1/employees/import/csv", token, string(body))
		out := map[string]any{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		return rec.Code, out
	}

	file := "email;name;tags;home_team;manager_email\n\nnew@example.org;New;SoftwareEngineer|Architect;core catalog;edda.winterfeld@example.org\n"
	code, report := send(contributor.AccessToken, file, map[string]any{"dry_run": true})
	assert.Equal(t, http.StatusOK, code, report)
	assert.InDelta(t, 1, report["created"], 0)
	assert.Equal(t, before, total(), "a dry run saves nothing")

	code, _ = send(contributor.AccessToken, file, map[string]any{})
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, before+1, total())
	_, report = send(contributor.AccessToken, file, map[string]any{})
	assert.InDelta(t, 1, report["unchanged"], 0)

	faulty := file + "bad@example.org;Bad;Typo;;\n"
	_, report = send(contributor.AccessToken, faulty, map[string]any{"dry_run": true})
	issue := report["errors"].([]any)[0].(map[string]any)
	assert.InDelta(t, 4, issue["row"], 0, "the line in the file")
	assert.Equal(t, "Typo", issue["value"])
	code, _ = send(contributor.AccessToken, faulty, map[string]any{})
	assert.Equal(t, http.StatusBadRequest, code)
	assert.Equal(t, before+1, total())

	_, report = send(contributor.AccessToken, "a;b\n1;2\n", map[string]any{"dry_run": true})
	assert.Equal(t, "COLUMN_MISSING", report["errors"].([]any)[0].(map[string]any)["code"])

	bulk := `{"remove_missing":true,"employees":[{"external_id":"1","email":"x@example.org","name":"X","location":null}]}`
	assert.Equal(t, http.StatusForbidden, api.call(http.MethodPost, "/api/v1/employees/bulk", contributor.AccessToken, bulk).Code)
	assert.Equal(t, http.StatusOK, api.call(http.MethodPost, "/api/v1/employees/bulk", admin, bulk).Code)
	assert.Equal(t, before+2, total(), "people without external ID stay")
	assert.Equal(t, http.StatusBadRequest, api.call(http.MethodPost, "/api/v1/employees/bulk", admin, `{"remove_missing":true,"employees":[]}`).Code)
}
