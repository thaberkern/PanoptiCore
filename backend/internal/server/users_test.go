package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/log"
	"github.com/panopticore/panopticore/backend/internal/server"
	"github.com/panopticore/panopticore/backend/internal/store"
)

const ownPassword = "correct horse battery"

type userAPI struct {
	t       *testing.T
	handler http.Handler
	repo    *store.MemoryStore
	logs    *bytes.Buffer
}

func newUserAPI(t *testing.T) (*userAPI, string) {
	t.Helper()
	repo := store.NewMemoryStore()
	require.NoError(t, store.SeedDefaults(context.Background(), repo, "admin@panopticore.local", "admin123"))
	logs := &bytes.Buffer{}
	handler := server.NewHandlerWithMiddleware(log.New(log.WithWriter(logs)), "test", repo,
		auth.NewLocalAuthenticator(repo, "test-secret"), server.MiddlewareConfig{RateLimitRPS: 1e6, RateLimitBurst: 1e6})
	api := &userAPI{t: t, handler: handler, repo: repo, logs: logs}
	return api, api.login("admin@panopticore.local", "admin123").AccessToken
}

func (a *userAPI) call(method, path, token, body string, headers ...string) *httptest.ResponseRecorder {
	a.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	a.handler.ServeHTTP(rec, req)
	return rec
}

func (a *userAPI) decode(rec *httptest.ResponseRecorder, status int, into any) {
	a.t.Helper()
	require.Equal(a.t, status, rec.Code, rec.Body.String())
	require.NoError(a.t, json.Unmarshal(rec.Body.Bytes(), into))
}

func (a *userAPI) login(email, password string) auth.TokenPair {
	a.t.Helper()
	body, _ := json.Marshal(map[string]string{"email": email, "password": password})
	var pair auth.TokenPair
	a.decode(a.call(http.MethodPost, "/api/v1/auth/login", "", string(body)), http.StatusOK, &pair)
	return pair
}

type oneTime struct {
	UserID          string `json:"user_id"`
	OneTimePassword string `json:"one_time_password"`
}

func (a *userAPI) create(admin, email string, role domain.Role) oneTime {
	a.t.Helper()
	var out oneTime
	a.decode(a.call(http.MethodPost, "/api/v1/admin/users", admin,
		`{"email":"`+email+`","display_name":"Test User","role":"`+string(role)+`"}`), http.StatusCreated, &out)
	return out
}

func (a *userAPI) changePassword(token, current, next string) *httptest.ResponseRecorder {
	a.t.Helper()
	body, _ := json.Marshal(map[string]string{"current_password": current, "new_password": next})
	return a.call(http.MethodPut, "/api/v1/auth/password", token, string(body))
}

// member creates a user who has already set an own password.
func (a *userAPI) member(admin, email string, role domain.Role) (string, auth.TokenPair) {
	a.t.Helper()
	created := a.create(admin, email, role)
	pair := a.login(email, created.OneTimePassword)
	a.decode(a.changePassword(pair.AccessToken, created.OneTimePassword, ownPassword), http.StatusOK, &pair)
	return created.UserID, pair
}

func problemCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var p server.ProblemDetail
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &p))
	return p.Code
}

func TestUserOnboarding(t *testing.T) {
	t.Parallel()
	api, admin := newUserAPI(t)

	rec := api.call(http.MethodPost, "/api/v1/admin/users", admin,
		`{"email":"New.User@example.org","display_name":" New User ","role":"Contributor"}`, "Idempotency-Key", "k1")
	var created oneTime
	api.decode(rec, http.StatusCreated, &created)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.NotContains(t, api.logs.String(), created.OneTimePassword)

	// The password is never replayed.
	rec = api.call(http.MethodPost, "/api/v1/admin/users", admin,
		`{"email":"new.user@example.org","display_name":"New User","role":"Contributor"}`, "Idempotency-Key", "k1")
	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, "EMAIL_TAKEN", problemCode(t, rec))

	first := api.login("new.user@example.org", created.OneTimePassword)
	assert.True(t, first.Principal.MustChangePassword)
	assert.Equal(t, http.StatusOK, api.call(http.MethodGet, "/api/v1/auth/me", first.AccessToken, "").Code)
	rec = api.call(http.MethodGet, "/api/v1/components", first.AccessToken, "")
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "PASSWORD_CHANGE_REQUIRED", problemCode(t, rec))
	assert.Equal(t, http.StatusForbidden, api.call(http.MethodPost, "/api/v1/auth/tokens", first.AccessToken, `{"name":"x"}`).Code)

	for name, next := range map[string]string{
		"too short": "short",
		"too long":  strings.Repeat("a", 73),
		"unchanged": created.OneTimePassword,
	} {
		assert.Equal(t, http.StatusBadRequest, api.changePassword(first.AccessToken, created.OneTimePassword, next).Code, name)
	}
	assert.Equal(t, http.StatusBadRequest, api.changePassword(first.AccessToken, "wrong", ownPassword).Code)

	var second auth.TokenPair
	api.decode(api.changePassword(first.AccessToken, created.OneTimePassword, ownPassword), http.StatusOK, &second)
	assert.False(t, second.Principal.MustChangePassword)
	assert.Equal(t, http.StatusOK, api.call(http.MethodGet, "/api/v1/components", second.AccessToken, "").Code)

	// Sessions from before the change are over.
	assert.Equal(t, http.StatusUnauthorized, api.call(http.MethodGet, "/api/v1/auth/me", first.AccessToken, "").Code)
	assert.Equal(t, http.StatusUnauthorized, api.call(http.MethodPost, "/api/v1/auth/refresh", "", `{"refresh_token":"`+first.RefreshToken+`"}`).Code)

	var list struct {
		Items []struct {
			Email, Role, Status string
			LastLoginAt         *time.Time `json:"last_login_at"`
		}
		Total int
	}
	api.decode(api.call(http.MethodGet, "/api/v1/admin/users?q=new.user&role=Contributor&status=active", admin, ""), http.StatusOK, &list)
	require.Equal(t, 1, list.Total)
	assert.NotNil(t, list.Items[0].LastLoginAt)
	assert.NotContains(t, api.logs.String(), ownPassword)
}

func TestUserValidation(t *testing.T) {
	t.Parallel()
	api, admin := newUserAPI(t)
	for _, body := range []string{
		`{"email":"nope","display_name":"A","role":"Viewer"}`,
		`{"email":"A <a@example.org>","display_name":"A","role":"Viewer"}`,
		`{"email":"a@example.org","display_name":" ","role":"Viewer"}`,
		`{"email":"a@example.org","display_name":"A","role":"Root"}`,
	} {
		assert.Equal(t, http.StatusBadRequest, api.call(http.MethodPost, "/api/v1/admin/users", admin, body).Code, body)
	}
}

func TestRoleChangeAndTokensTakeEffectImmediately(t *testing.T) {
	t.Parallel()
	api, admin := newUserAPI(t)
	id, pair := api.member(admin, "arch@example.org", domain.RoleArchitect)

	var pat domain.APITokenCreated
	api.decode(api.call(http.MethodPost, "/api/v1/auth/tokens", pair.AccessToken, `{"name":"ci","roles":["Contributor"]}`), http.StatusCreated, &pat)
	assert.Equal(t, http.StatusForbidden, api.call(http.MethodPost, "/api/v1/auth/tokens", pair.AccessToken, `{"name":"ci","roles":["Admin"]}`).Code)
	assert.Equal(t, http.StatusBadRequest, api.call(http.MethodPost, "/api/v1/auth/tokens", pair.AccessToken, `{"name":"ci","roles":["Root"]}`).Code)

	write := func(token string) int {
		return api.call(http.MethodPost, "/api/v1/components", token, `{"type":"Domain","name":"D"}`).Code
	}
	assert.Equal(t, http.StatusCreated, write(pair.AccessToken))
	assert.Equal(t, http.StatusCreated, write(pat.Token))

	require.Equal(t, http.StatusOK, api.call(http.MethodPatch, "/api/v1/admin/users/"+id, admin, `{"role":"Viewer"}`).Code)
	assert.Equal(t, http.StatusForbidden, write(pair.AccessToken))
	assert.Equal(t, http.StatusForbidden, write(pat.Token))
	assert.Equal(t, http.StatusOK, api.call(http.MethodGet, "/api/v1/components", pat.Token, "").Code)

	// Deactivation ends the session and the token, reactivation does not bring the token back.
	require.Equal(t, http.StatusOK, api.call(http.MethodPost, "/api/v1/admin/users/"+id+"/deactivate", admin, "").Code)
	assert.Equal(t, http.StatusUnauthorized, api.call(http.MethodGet, "/api/v1/auth/me", pair.AccessToken, "").Code)
	assert.Equal(t, http.StatusUnauthorized, api.call(http.MethodGet, "/api/v1/components", pat.Token, "").Code)
	login := api.call(http.MethodPost, "/api/v1/auth/login", "", `{"email":"arch@example.org","password":"`+ownPassword+`"}`)
	assert.Equal(t, http.StatusUnauthorized, login.Code)

	var again oneTime
	api.decode(api.call(http.MethodPost, "/api/v1/admin/users/"+id+"/reactivate", admin, ""), http.StatusOK, &again)
	assert.True(t, api.login("arch@example.org", again.OneTimePassword).Principal.MustChangePassword)
	assert.Equal(t, http.StatusUnauthorized, api.call(http.MethodGet, "/api/v1/components", pat.Token, "").Code)
}

func TestResetPassword(t *testing.T) {
	t.Parallel()
	api, admin := newUserAPI(t)
	id, pair := api.member(admin, "c@example.org", domain.RoleContributor)
	var pat domain.APITokenCreated
	api.decode(api.call(http.MethodPost, "/api/v1/auth/tokens", pair.AccessToken, `{"name":"ci"}`), http.StatusCreated, &pat)

	var reset oneTime
	api.decode(api.call(http.MethodPost, "/api/v1/admin/users/"+id+"/reset-password", admin, ""), http.StatusOK, &reset)
	assert.Equal(t, http.StatusUnauthorized, api.call(http.MethodGet, "/api/v1/auth/me", pair.AccessToken, "").Code)
	assert.Equal(t, http.StatusOK, api.call(http.MethodGet, "/api/v1/components", pat.Token, "").Code)

	api.decode(api.call(http.MethodPost, "/api/v1/admin/users/"+id+"/reset-password", admin, `{"revoke_tokens":true}`), http.StatusOK, &reset)
	assert.Equal(t, http.StatusUnauthorized, api.call(http.MethodGet, "/api/v1/components", pat.Token, "").Code)

	// An expired one-time password no longer works.
	past := time.Now().Add(-time.Minute)
	hash, err := auth.HashPassword("expired-password")
	require.NoError(t, err)
	_, err = api.repo.SetUserPassword(context.Background(), domain.UserID(id), domain.PasswordUpdate{Hash: hash, TempExpiresAt: &past})
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, api.call(http.MethodPost, "/api/v1/auth/login", "", `{"email":"c@example.org","password":"expired-password"}`).Code)
}

func TestAdminSafeguards(t *testing.T) {
	t.Parallel()
	api, admin := newUserAPI(t)
	me, err := api.repo.GetUserByEmail(context.Background(), "admin@panopticore.local")
	require.NoError(t, err)
	base := "/api/v1/admin/users/" + string(me.ID)

	for _, rec := range []*httptest.ResponseRecorder{
		api.call(http.MethodPost, base+"/deactivate", admin, ""),
		api.call(http.MethodPost, base+"/reset-password", admin, ""),
		api.call(http.MethodPatch, base, admin, `{"role":"Viewer"}`),
	} {
		assert.Equal(t, http.StatusConflict, rec.Code)
		assert.Equal(t, "SELF_CHANGE_FORBIDDEN", problemCode(t, rec))
	}
	assert.Equal(t, http.StatusOK, api.call(http.MethodPatch, base, admin, `{"display_name":"Renamed"}`).Code)

	// Two admins deactivate each other at the same time: exactly one may succeed.
	id, pair := api.member(admin, "second@example.org", domain.RoleAdmin)
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i, c := range []struct{ token, target string }{{admin, id}, {pair.AccessToken, string(me.ID)}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = api.call(http.MethodPost, "/api/v1/admin/users/"+c.target+"/deactivate", c.token, "").Code
		}()
	}
	wg.Wait()
	assert.Contains(t, codes, http.StatusOK)
	assert.NotEqual(t, codes[0], codes[1])
}

func TestIdempotencyIsBoundToCaller(t *testing.T) {
	t.Parallel()
	api, admin := newUserAPI(t)
	body := `{"type":"Domain","name":"Once"}`
	require.Equal(t, http.StatusCreated, api.call(http.MethodPost, "/api/v1/components", admin, body, "Idempotency-Key", "same").Code)
	assert.Equal(t, "true", api.call(http.MethodPost, "/api/v1/components", admin, body, "Idempotency-Key", "same").Header().Get("X-Idempotency-Replayed"))
	assert.Equal(t, http.StatusUnauthorized, api.call(http.MethodPost, "/api/v1/components", "", body, "Idempotency-Key", "same").Code)
}

func TestPublicUserSearchHidesRolesAndInactiveUsers(t *testing.T) {
	t.Parallel()
	api, admin := newUserAPI(t)
	_, viewer := api.member(admin, "viewer@example.org", domain.RoleViewer)
	gone, _ := api.member(admin, "gone@example.org", domain.RoleContributor)

	var comp domain.Component
	api.decode(api.call(http.MethodPost, "/api/v1/components", admin, `{"type":"Domain","name":"Owned","owner_user_id":"`+gone+`"}`), http.StatusCreated, &comp)
	require.Equal(t, http.StatusOK, api.call(http.MethodPost, "/api/v1/admin/users/"+gone+"/deactivate", admin, "").Code)

	rec := api.call(http.MethodGet, "/api/v1/users", viewer.AccessToken, "")
	assert.NotContains(t, rec.Body.String(), "roles")
	assert.NotContains(t, rec.Body.String(), "gone@example.org")
	assert.Contains(t, rec.Body.String(), `"can_confirm_seal":false`)

	// The assignment stays and is marked, but the user cannot be assigned again.
	api.decode(api.call(http.MethodGet, "/api/v1/components/"+string(comp.ID), admin, ""), http.StatusOK, &comp)
	require.NotNil(t, comp.OwnerUser)
	assert.True(t, comp.OwnerUser.Inactive)
	assert.Equal(t, http.StatusOK, api.call(http.MethodPatch, "/api/v1/components/"+string(comp.ID), admin, `{"name":"Renamed"}`).Code)
	assert.Equal(t, http.StatusBadRequest, api.call(http.MethodPost, "/api/v1/components", admin, `{"type":"Domain","name":"New","owner_user_id":"`+gone+`"}`).Code)
}

// routeRoles lists the lowest role for every protected endpoint (SPEC-0023, section 2).
var routeRoles = []struct {
	route string
	min   domain.Role
}{
	{"GET /api/v1/users", domain.RoleViewer},
	{"GET /api/v1/admin/users", domain.RoleAdmin},
	{"POST /api/v1/admin/users", domain.RoleAdmin},
	{"PATCH /api/v1/admin/users/{id}", domain.RoleAdmin},
	{"POST /api/v1/admin/users/{id}/reset-password", domain.RoleAdmin},
	{"POST /api/v1/admin/users/{id}/deactivate", domain.RoleAdmin},
	{"POST /api/v1/admin/users/{id}/reactivate", domain.RoleAdmin},
	{"GET /api/v1/metamodel", domain.RoleViewer},
	{"GET /api/v1/subscriptions", domain.RoleViewer},
	{"POST /api/v1/subscriptions", domain.RoleContributor},
	{"DELETE /api/v1/subscriptions/{id}", domain.RoleContributor},
	{"GET /api/v1/components", domain.RoleViewer},
	{"POST /api/v1/components/query", domain.RoleViewer},
	{"POST /api/v1/components/tree", domain.RoleViewer},
	{"POST /api/v1/components/bulk", domain.RoleContributor},
	{"POST /api/v1/components", domain.RoleContributor},
	{"GET /api/v1/inventory/columns", domain.RoleViewer},
	{"PUT /api/v1/inventory/columns", domain.RoleViewer},
	{"DELETE /api/v1/inventory/columns", domain.RoleViewer},
	{"GET /api/v1/admin/inventory-columns", domain.RoleViewer},
	{"PUT /api/v1/admin/inventory-columns", domain.RoleAdmin},
	{"POST /api/v1/admin/imports/csv/parse", domain.RoleAdmin},
	{"POST /api/v1/admin/imports/csv/{sessionId}/distinct-values", domain.RoleAdmin},
	{"POST /api/v1/admin/imports/csv/{sessionId}/validate", domain.RoleAdmin},
	{"POST /api/v1/admin/imports/csv/{sessionId}/execute", domain.RoleAdmin},
	{"GET /api/v1/admin/imports/templates", domain.RoleAdmin},
	{"POST /api/v1/admin/imports/templates", domain.RoleAdmin},
	{"DELETE /api/v1/admin/imports/templates/{id}", domain.RoleAdmin},
	{"GET /api/v1/filters", domain.RoleViewer},
	{"POST /api/v1/filters", domain.RoleViewer},
	{"DELETE /api/v1/filters/{id}", domain.RoleViewer},
	{"GET /api/v1/components/{id}", domain.RoleViewer},
	{"PUT /api/v1/components/{id}", domain.RoleContributor},
	{"PATCH /api/v1/components/{id}", domain.RoleContributor},
	{"DELETE /api/v1/components/{id}", domain.RoleArchitect},
	{"POST /api/v1/components/{id}/quality-seal/confirm", domain.RoleContributor},
	{"GET /api/v1/admin/quality-seal/settings", domain.RoleViewer},
	{"PUT /api/v1/admin/quality-seal/settings", domain.RoleAdmin},
	{"GET /api/v1/admin/quality-seal/assets", domain.RoleAdmin},
	{"PUT /api/v1/admin/quality-seal/assets/{id}", domain.RoleAdmin},
	{"GET /api/v1/components/{id}/versions", domain.RoleViewer},
	{"GET /api/v1/components/{id}/bom", domain.RoleViewer},
	{"POST /api/v1/components/{id}/bom", domain.RoleContributor},
	{"DELETE /api/v1/components/{id}/bom/{entryId}", domain.RoleContributor},
	{"PUT /api/v1/components/{id}/bom/import", domain.RoleContributor},
	{"GET /api/v1/relations", domain.RoleViewer},
	{"POST /api/v1/relations", domain.RoleContributor},
	{"DELETE /api/v1/relations/{id}", domain.RoleArchitect},
	{"GET /api/v1/arm/diagrams/generate", domain.RoleViewer},
	{"GET /api/v1/arm/diagrams", domain.RoleViewer},
	{"POST /api/v1/arm/diagrams", domain.RoleContributor},
	{"GET /api/v1/arm/diagrams/{id}", domain.RoleViewer},
	{"DELETE /api/v1/arm/diagrams/{id}", domain.RoleArchitect},
	{"GET /api/v1/arm/impact/{id}", domain.RoleViewer},
	{"GET /api/v1/capabilities/map", domain.RoleViewer},
	{"GET /api/v1/capabilities/analytics", domain.RoleViewer},
	{"POST /api/v1/capabilities/analytics", domain.RoleViewer},
	{"GET /api/v1/kpis", domain.RoleViewer},
	{"POST /api/v1/kpis", domain.RoleArchitect},
	{"GET /api/v1/kpis/evaluate", domain.RoleViewer},
	{"POST /api/v1/kpis/snapshots", domain.RoleArchitect},
	{"GET /api/v1/kpis/{id}", domain.RoleViewer},
	{"PUT /api/v1/kpis/{id}", domain.RoleArchitect},
	{"PATCH /api/v1/kpis/{id}", domain.RoleArchitect},
	{"DELETE /api/v1/kpis/{id}", domain.RoleAdmin},
	{"PUT /api/v1/kpis/{id}/targets", domain.RoleArchitect},
	{"DELETE /api/v1/kpis/{id}/targets/{targetId}", domain.RoleArchitect},
	{"GET /api/v1/kpis/{id}/snapshots", domain.RoleViewer},
	{"GET /api/v1/kpis/{id}/landscape", domain.RoleViewer},
	{"GET /api/v1/admin/adr-types", domain.RoleViewer},
	{"POST /api/v1/admin/adr-types", domain.RoleAdmin},
	{"PUT /api/v1/admin/adr-types/{id}", domain.RoleAdmin},
	{"DELETE /api/v1/admin/adr-types/{id}", domain.RoleAdmin},
	{"GET /api/v1/adrs", domain.RoleViewer},
	{"POST /api/v1/adrs", domain.RoleContributor},
	{"GET /api/v1/adrs/{id}", domain.RoleViewer},
	{"PUT /api/v1/adrs/{id}", domain.RoleContributor},
	{"PATCH /api/v1/adrs/{id}", domain.RoleContributor},
	{"DELETE /api/v1/adrs/{id}", domain.RoleArchitect},
	{"GET /api/v1/admin/capability-levels", domain.RoleViewer},
	{"PUT /api/v1/admin/capability-levels/reorder", domain.RoleAdmin},
	{"PUT /api/v1/admin/capability-levels/{level}", domain.RoleAdmin},
	{"DELETE /api/v1/admin/capability-levels/{level}", domain.RoleAdmin},
	{"GET /api/v1/admin/attributes", domain.RoleViewer},
	{"POST /api/v1/admin/attributes", domain.RoleAdmin},
	{"PUT /api/v1/admin/attributes/{id}", domain.RoleAdmin},
	{"DELETE /api/v1/admin/attributes/{id}", domain.RoleAdmin},
	{"GET /api/v1/admin/element-types", domain.RoleViewer},
	{"POST /api/v1/admin/element-types", domain.RoleAdmin},
	{"PUT /api/v1/admin/element-types/{id}", domain.RoleAdmin},
	{"DELETE /api/v1/admin/element-types/{id}", domain.RoleAdmin},
	{"GET /api/v1/admin/attribute-sets", domain.RoleViewer},
	{"POST /api/v1/admin/attribute-sets", domain.RoleAdmin},
	{"PUT /api/v1/admin/attribute-sets/{id}", domain.RoleAdmin},
	{"DELETE /api/v1/admin/attribute-sets/{id}", domain.RoleAdmin},
	{"GET /api/v1/employees", domain.RoleViewer},
	{"POST /api/v1/employees", domain.RoleContributor},
	{"GET /api/v1/employees/{id}", domain.RoleViewer},
	{"PATCH /api/v1/employees/{id}", domain.RoleContributor},
	{"DELETE /api/v1/employees/{id}", domain.RoleArchitect},
	{"POST /api/v1/employees/bulk", domain.RoleContributor},
	{"POST /api/v1/employees/import/csv", domain.RoleContributor},
	{"GET /api/v1/teams/{id}/members", domain.RoleViewer},
	{"PUT /api/v1/teams/{id}/members", domain.RoleContributor},
	{"GET /api/v1/organization/teams", domain.RoleViewer},
	{"GET /api/v1/organization/chart", domain.RoleViewer},
	{"GET /api/v1/organization/tags", domain.RoleViewer},
	{"GET /api/v1/organization/locations", domain.RoleViewer},
	{"GET /api/v1/organization/roles", domain.RoleViewer},
	{"POST /api/v1/admin/organization/tags", domain.RoleAdmin},
	{"PATCH /api/v1/admin/organization/tags/{id}", domain.RoleAdmin},
	{"DELETE /api/v1/admin/organization/tags/{id}", domain.RoleAdmin},
	{"POST /api/v1/admin/organization/locations", domain.RoleAdmin},
	{"PATCH /api/v1/admin/organization/locations/{id}", domain.RoleAdmin},
	{"DELETE /api/v1/admin/organization/locations/{id}", domain.RoleAdmin},
	{"POST /api/v1/admin/organization/roles", domain.RoleAdmin},
	{"PATCH /api/v1/admin/organization/roles/{id}", domain.RoleAdmin},
	{"DELETE /api/v1/admin/organization/roles/{id}", domain.RoleAdmin},
	{"GET /mcp", domain.RoleViewer},
	{"POST /mcp", domain.RoleViewer},
	{"POST /api/v1/jobs/export", domain.RoleViewer},
	{"GET /api/v1/jobs/{id}", domain.RoleViewer},
}

func TestRoutePermissions(t *testing.T) {
	t.Parallel()

	source, err := os.ReadFile("server.go")
	require.NoError(t, err)
	protected := regexp.MustCompile(`mux\.Handle\("([^"]+)", protect\([a-z]+Roles`).FindAllStringSubmatch(string(source), -1)
	known := make(map[string]bool, len(routeRoles))
	for _, r := range routeRoles {
		known[r.route] = true
	}
	for _, m := range protected {
		assert.True(t, known[m[1]], "add %s to routeRoles", m[1])
	}
	assert.Len(t, routeRoles, len(protected))

	api, admin := newUserAPI(t)
	roles := []domain.Role{domain.RoleViewer, domain.RoleContributor, domain.RoleArchitect, domain.RoleAdmin}
	tokens := make(map[domain.Role]string, len(roles))
	for _, role := range roles {
		_, pair := api.member(admin, strings.ToLower(string(role))+"@example.org", role)
		tokens[role] = pair.AccessToken
	}
	const unknownID = "00000000-0000-0000-0000-000000000000"
	param := regexp.MustCompile(`\{[^}]+\}`)
	for _, r := range routeRoles {
		method, path, _ := strings.Cut(r.route, " ")
		path = param.ReplaceAllString(path, unknownID)
		assert.Equal(t, http.StatusUnauthorized, api.call(method, path, "", "{}").Code, r.route)
		for _, role := range roles {
			code := api.call(method, path, tokens[role], "{}").Code
			if role.Rank() < r.min.Rank() {
				assert.Equal(t, http.StatusForbidden, code, "%s as %s", r.route, role)
			} else {
				assert.NotContains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, code, "%s as %s", r.route, role)
			}
		}
	}
}
