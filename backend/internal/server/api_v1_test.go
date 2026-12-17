package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/log"
	"github.com/panopticore/panopticore/backend/internal/server"
	"github.com/panopticore/panopticore/backend/internal/store"
)

func TestProblemDetailsAndRequestID(t *testing.T) {
	t.Parallel()

	handler, _ := newTestServer(t)

	// 401 from auth middleware returns RFC 9457 problem+json and echoes X-Request-Id
	req := httptest.NewRequest(http.MethodGet, "/api/v1/components", nil)
	req.Header.Set("X-Request-Id", "req-custom-trace-123")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, "req-custom-trace-123", rec.Header().Get("X-Request-Id"))
	assert.Contains(t, rec.Header().Get("Content-Type"), "application/problem+json")

	var problem server.ProblemDetail
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&problem))
	assert.Equal(t, http.StatusUnauthorized, problem.Status)
	assert.Equal(t, "UNAUTHORIZED", problem.Code)
	assert.Equal(t, "req-custom-trace-123", problem.RequestID)
}

func TestPersonalAccessTokenLifecycle(t *testing.T) {
	t.Parallel()

	handler, jwtToken := newTestServer(t)

	// 1. Create PAT
	createBody := `{"name":"ci-pipeline","roles":["Contributor"],"expires_in_days":30}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/tokens", bytes.NewBufferString(createBody))
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)

	var created domain.APITokenCreated
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&created))
	assert.True(t, strings.HasPrefix(created.Token, auth.PATPrefix))
	assert.NotEmpty(t, created.ID)

	// 2. Use PAT to call protected API
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/components", nil)
	req2.Header.Set("Authorization", "Bearer "+created.Token)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	assert.Equal(t, http.StatusOK, rec2.Code)

	// 3. List PATs (paginated)
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1/auth/tokens?limit=10&offset=0", nil)
	req3.Header.Set("Authorization", "Bearer "+jwtToken)
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, req3)
	require.Equal(t, http.StatusOK, rec3.Code)
	var listResp server.PageResponse[domain.APIToken]
	require.NoError(t, json.NewDecoder(rec3.Body).Decode(&listResp))
	assert.Equal(t, 1, listResp.Total)
	assert.Len(t, listResp.Items, 1)

	// 4. Revoke PAT
	req4 := httptest.NewRequest(http.MethodDelete, "/api/v1/auth/tokens/"+created.ID, nil)
	req4.Header.Set("Authorization", "Bearer "+jwtToken)
	rec4 := httptest.NewRecorder()
	handler.ServeHTTP(rec4, req4)
	assert.Equal(t, http.StatusNoContent, rec4.Code)

	// 5. Revoked PAT is rejected
	req5 := httptest.NewRequest(http.MethodGet, "/api/v1/components", nil)
	req5.Header.Set("Authorization", "Bearer "+created.Token)
	rec5 := httptest.NewRecorder()
	handler.ServeHTTP(rec5, req5)
	assert.Equal(t, http.StatusUnauthorized, rec5.Code)
}

func TestCanonicalComponentGetIncludeAndPatch(t *testing.T) {
	t.Parallel()

	handler, token := newTestServer(t)

	// Create component
	createPayload := `{
		"type":"Application",
		"element_type_id":"et-app-standard",
		"name":"Billing Service",
		"lifecycle_phase":"Active",
		"attributes":{"hosting_model":"Cloud","criticality":"High"}
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/components", bytes.NewBufferString(createPayload))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)

	var comp domain.Component
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&comp))

	// Canonical GET returns Component directly at root
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/components/"+string(comp.ID), nil)
	reqGet.Header.Set("Authorization", "Bearer "+token)
	recGet := httptest.NewRecorder()
	handler.ServeHTTP(recGet, reqGet)
	require.Equal(t, http.StatusOK, recGet.Code)
	var got domain.Component
	require.NoError(t, json.NewDecoder(recGet.Body).Decode(&got))
	assert.Equal(t, comp.ID, got.ID)
	assert.Equal(t, "Billing Service", got.Name)

	// Opt-in ?include=relations
	reqInc := httptest.NewRequest(http.MethodGet, "/api/v1/components/"+string(comp.ID)+"?include=relations", nil)
	reqInc.Header.Set("Authorization", "Bearer "+token)
	recInc := httptest.NewRecorder()
	handler.ServeHTTP(recInc, reqInc)
	require.Equal(t, http.StatusOK, recInc.Code)
	var gotInc struct {
		domain.Component
		Relations []any `json:"relations"`
	}
	require.NoError(t, json.NewDecoder(recInc.Body).Decode(&gotInc))
	assert.Equal(t, comp.ID, gotInc.ID)
	assert.NotNil(t, gotInc.Relations)

	// PATCH merges attributes and deletes null keys
	patchPayload := `{"lifecycle_phase":"PhaseOut","attributes":{"criticality":null,"owner_notes":"migrating"}}`
	reqPatch := httptest.NewRequest(http.MethodPatch, "/api/v1/components/"+string(comp.ID), bytes.NewBufferString(patchPayload))
	reqPatch.Header.Set("Authorization", "Bearer "+token)
	reqPatch.Header.Set("If-Match", "1")
	recPatch := httptest.NewRecorder()
	handler.ServeHTTP(recPatch, reqPatch)
	require.Equal(t, http.StatusOK, recPatch.Code)

	var patched domain.Component
	require.NoError(t, json.NewDecoder(recPatch.Body).Decode(&patched))
	assert.Equal(t, domain.LifecyclePhaseOut, patched.LifecyclePhase)
	assert.Equal(t, "Billing Service", patched.Name)
	assert.Equal(t, "Cloud", patched.Attributes["hosting_model"])
	assert.Equal(t, "migrating", patched.Attributes["owner_notes"])
	_, hasCriticality := patched.Attributes["criticality"]
	assert.False(t, hasCriticality)
	assert.Equal(t, int64(2), patched.Version)
}

func TestIdempotencyAndBulkComponents(t *testing.T) {
	t.Parallel()

	handler, token := newTestServer(t)

	// Idempotency-Key replays identical POST response
	payload := `{"type":"Application","element_type_id":"et-app-standard","name":"Idempotent App","lifecycle_phase":"Plan"}`
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/components", bytes.NewBufferString(payload))
	req1.Header.Set("Authorization", "Bearer "+token)
	req1.Header.Set("Idempotency-Key", "idem-key-1")
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)
	require.Equal(t, http.StatusCreated, rec1.Code)

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/components", bytes.NewBufferString(payload))
	req2.Header.Set("Authorization", "Bearer "+token)
	req2.Header.Set("Idempotency-Key", "idem-key-1")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	require.Equal(t, http.StatusCreated, rec2.Code)
	assert.Equal(t, "true", rec2.Header().Get("X-Idempotency-Replayed"))
	assert.Equal(t, rec1.Body.String(), rec2.Body.String())

	// Bulk partial mode
	bulkBody := `{
		"mode":"partial",
		"items":[
			{"type":"Application","element_type_id":"et-app-standard","name":"Bulk App 1","lifecycle_phase":"Active"},
			{"type":"InvalidType","name":"Bad App"}
		]
	}`
	reqBulk := httptest.NewRequest(http.MethodPost, "/api/v1/components/bulk", bytes.NewBufferString(bulkBody))
	reqBulk.Header.Set("Authorization", "Bearer "+token)
	recBulk := httptest.NewRecorder()
	handler.ServeHTTP(recBulk, reqBulk)
	assert.Equal(t, http.StatusMultiStatus, recBulk.Code)
}

func TestCORSAndRateLimitMiddleware(t *testing.T) {
	t.Parallel()

	repo := store.NewMemoryStore()
	require.NoError(t, store.SeedDefaults(context.Background(), repo, "admin@panopticore.local", "admin123"))
	authenticator := auth.NewLocalAuthenticator(repo, "test-secret")

	handler := server.NewHandlerWithMiddleware(
		log.New(),
		"0.8.0-test",
		repo,
		authenticator,
		server.MiddlewareConfig{
			CORSAllowedOrigins: []string{"https://portal.example.com"},
			RateLimitRPS:       1,
			RateLimitBurst:     2,
		},
	)

	// CORS preflight
	preflight := httptest.NewRequest(http.MethodOptions, "/api/v1/health", nil)
	preflight.Header.Set("Origin", "https://portal.example.com")
	recPre := httptest.NewRecorder()
	handler.ServeHTTP(recPre, preflight)
	assert.Equal(t, http.StatusNoContent, recPre.Code)
	assert.Equal(t, "https://portal.example.com", recPre.Header().Get("Access-Control-Allow-Origin"))

	// Rate limit burst=2 allows 2 requests, blocks 3rd with 429
	for i := 0; i < 2; i++ {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "2", rec.Header().Get("X-RateLimit-Limit"))
	}

	r3 := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, r3)
	assert.Equal(t, http.StatusTooManyRequests, rec3.Code)
	assert.Equal(t, "1", rec3.Header().Get("Retry-After"))
	assert.Contains(t, rec3.Header().Get("Content-Type"), "application/problem+json")
}
