package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/log"
	"github.com/panopticore/panopticore/backend/internal/server"
	"github.com/panopticore/panopticore/backend/internal/store"
)

func newTestServer(t *testing.T) (http.Handler, string) {
	t.Helper()

	repo := store.NewMemoryStore()
	err := store.SeedDefaults(context.Background(), repo, "admin"+"@"+"panopticore.local", "admin123")
	require.NoError(t, err)

	authenticator := auth.NewLocalAuthenticator(repo, "test-secret")
	handler := server.NewHandler(log.New(), "0.2.0-test", repo, authenticator)

	// Login to obtain bearer token
	loginPayload := `{"email":"admin@panopticore.local","password":"admin123"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(loginPayload))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var pair auth.TokenPair
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&pair))
	require.NotEmpty(t, pair.AccessToken)

	return handler, pair.AccessToken
}

func TestOpenAPIEndpoint(t *testing.T) {
	t.Parallel()

	handler, _ := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/openapi.yaml", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "application/yaml")
	body := rec.Body.String()
	assert.Contains(t, body, "openapi: 3.1.0")
	assert.Contains(t, body, "/components:")
}

func TestHealthEndpoints(t *testing.T) {
	t.Parallel()

	handler, _ := newTestServer(t)

	tests := []struct {
		name           string
		method         string
		path           string
		expectedStatus int
		checkBody      bool
	}{
		{
			name:           "api v1 health returns 200",
			method:         http.MethodGet,
			path:           "/api/v1/health",
			expectedStatus: http.StatusOK,
			checkBody:      true,
		},
		{
			name:           "ready probe returns 200",
			method:         http.MethodGet,
			path:           "/ready",
			expectedStatus: http.StatusOK,
			checkBody:      true,
		},
		{
			name:           "post to health returns 405",
			method:         http.MethodPost,
			path:           "/api/v1/health",
			expectedStatus: http.StatusMethodNotAllowed,
			checkBody:      false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(tc.method, tc.path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			assert.Equal(t, tc.expectedStatus, rec.Code)
			if tc.checkBody {
				var body server.HealthResponse
				require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
				assert.Equal(t, "ok", body.Status)
				assert.Equal(t, "panopticore-api", body.Service)
				assert.Equal(t, "0.2.0-test", body.Version)
			}
		})
	}
}

func TestAuthAndMetaModel(t *testing.T) {
	t.Parallel()

	handler, token := newTestServer(t)

	// Unauthenticated request rejected
	req := httptest.NewRequest(http.MethodGet, "/api/v1/metamodel", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// Authenticated metamodel returns Schwarz ARM types
	req = httptest.NewRequest(http.MethodGet, "/api/v1/metamodel", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var mm domain.MetaModel
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&mm))
	assert.GreaterOrEqual(t, len(mm.Types), 10)
	assert.GreaterOrEqual(t, len(mm.RelationTypes), 11)
}

func TestComponentVersioningAndOptimisticLocking(t *testing.T) {
	t.Parallel()

	handler, token := newTestServer(t)

	// 1. Create Application (with mandatory element_type_id)
	createBody := `{"type":"Application","element_type_id":"et-app-standard","name":"Checkout App","description":"Handles cart checkout","lifecycle_phase":"Plan","tags":["ecommerce"],"change_reason":"initial draft"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/components", bytes.NewBufferString(createBody))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)

	var created domain.Component
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&created))
	assert.Equal(t, int64(1), created.Version)
	assert.Equal(t, "Checkout App", created.Name)

	// 2. Update with matching If-Match succeeds and bumps version to 2
	updateBody := `{"name":"Checkout App v2","description":"Production checkout","lifecycle_phase":"Active","change_reason":"promoted to active"}`
	req = httptest.NewRequest(http.MethodPut, "/api/v1/components/"+string(created.ID), bytes.NewBufferString(updateBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("If-Match", "1")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var updated domain.Component
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&updated))
	assert.Equal(t, int64(2), updated.Version)
	assert.Equal(t, domain.LifecycleActive, updated.LifecyclePhase)

	// 3. Stale If-Match returns 409 Conflict
	req = httptest.NewRequest(http.MethodPut, "/api/v1/components/"+string(created.ID), bytes.NewBufferString(updateBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("If-Match", "1")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusConflict, rec.Code)

	// 4. Version history returns 2 snapshots (newest first)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/components/"+string(created.ID)+"/versions", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var history struct {
		Items []domain.ComponentVersion `json:"items"`
	}
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&history))
	require.Len(t, history.Items, 2)
	assert.Equal(t, int64(2), history.Items[0].Version)
	assert.Equal(t, "promoted to active", history.Items[0].ChangeReason)
	assert.Equal(t, int64(1), history.Items[1].Version)
}

func TestRelationStrictValidationAndDuplicates(t *testing.T) {
	t.Parallel()

	handler, token := newTestServer(t)

	// Create an Application and a DataObject
	create := func(payload string) domain.Component {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/components", bytes.NewBufferString(payload))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusCreated, rec.Code)
		var c domain.Component
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&c))
		return c
	}

	app := create(`{"type":"Application","element_type_id":"et-app-standard","name":"Billing App"}`)
	dataObj := create(`{"type":"DataObject","name":"Invoice"}`)

	postRel := func(src, tgt domain.ComponentID, relType string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]any{
			"source_id":     src,
			"target_id":     tgt,
			"relation_type": relType,
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/relations", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// 1. Valid relation: Application --OWNS_DATA--> DataObject -> 201
	rec := postRel(app.ID, dataObj.ID, "OWNS_DATA")
	require.Equal(t, http.StatusCreated, rec.Code)

	// 2. Duplicate relation -> 409 Conflict
	rec = postRel(app.ID, dataObj.ID, "OWNS_DATA")
	assert.Equal(t, http.StatusConflict, rec.Code)

	// 3. Self-reference -> 400 Bad Request
	rec = postRel(app.ID, app.ID, "DEPENDS_ON_APP")
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// 4. Meta-model mismatch: DataObject --OWNS_DATA--> Application -> 400 Bad Request
	rec = postRel(dataObj.ID, app.ID, "OWNS_DATA")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestAdvancedFilterQueryAndSavedFilters(t *testing.T) {
	t.Parallel()

	handler, token := newTestServer(t)

	// Query Applications with hosting_model == Cloud (AND)
	qBody := `{"filter":{"combinator":"AND","rules":[{"field":"type","operator":"eq","value":"Application"},{"field":"attr:hosting_model","operator":"eq","value":"Cloud"}]}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/components/query", bytes.NewBufferString(qBody))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var page domain.ComponentPage
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&page))
	assert.GreaterOrEqual(t, page.Total, 2) // Article Service + STACKIT Cloud Foundry
	for _, item := range page.Items {
		assert.Equal(t, "Application", item.Type)
		assert.Equal(t, "Cloud", item.Attributes["hosting_model"])
	}

	// Save filter preset & list it
	saveBody := `{"name":"Cloud Apps","scope":"inventory","is_shared":true,"filter":{"combinator":"AND","rules":[{"field":"attr:hosting_model","operator":"eq","value":"Cloud"}]}}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/filters", bytes.NewBufferString(saveBody))
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	req = httptest.NewRequest(http.MethodGet, "/api/v1/filters?scope=inventory", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Cloud Apps")
}

func TestInventorySortingTreeAndColumns(t *testing.T) {
	t.Parallel()

	handler, token := newTestServer(t)

	// 1. Server-side sorting by name ASC
	qBody := `{"sort_by":"name","sort_dir":"asc","limit":50,"offset":0}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/components/query", bytes.NewBufferString(qBody))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var page domain.ComponentPage
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&page))
	require.GreaterOrEqual(t, len(page.Items), 2)
	assert.LessOrEqual(t, page.Items[0].Name, page.Items[1].Name)

	// 2. Lazy hierarchy tree roots -> expand Retail Operations (L1) -> Merchandising (L2)
	treeReq := `{"sort_by":"name","sort_dir":"asc","limit":50,"offset":0}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/components/tree", bytes.NewBufferString(treeReq))
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var rootTree domain.ComponentTreePage
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&rootTree))
	var retailID domain.ComponentID
	for _, node := range rootTree.Items {
		if node.Component.Name == "Retail Operations" {
			retailID = node.Component.ID
			assert.True(t, node.HasChildren)
			assert.GreaterOrEqual(t, node.ChildCount, 1)
		}
	}
	require.NotEmpty(t, retailID)

	childReq := `{"parent_id":"` + string(retailID) + `","limit":50,"offset":0}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/components/tree", bytes.NewBufferString(childReq))
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var childTree domain.ComponentTreePage
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&childTree))
	require.Len(t, childTree.Items, 1)
	assert.Equal(t, "Merchandising", childTree.Items[0].Component.Name)

	// 3. Two-tier Inventory columns: Admin default -> User override -> Reset
	adminCols := `{"columns":[{"key":"name","visible":true},{"key":"type","visible":true},{"key":"attr:hosting_model","visible":true}],"default_sort_by":"name","default_sort_dir":"asc"}`
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/inventory-columns", bytes.NewBufferString(adminCols))
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	userCols := `{"columns":[{"key":"name","visible":true},{"key":"version","visible":true}],"default_sort_by":"version","default_sort_dir":"desc"}`
	req = httptest.NewRequest(http.MethodPut, "/api/v1/inventory/columns", bytes.NewBufferString(userCols))
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var savedUserCfg domain.InventoryColumnConfig
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&savedUserCfg))
	assert.True(t, savedUserCfg.IsCustom)
	assert.Len(t, savedUserCfg.Columns, 2)

	// Reset user override -> falls back to Admin default (3 columns, is_custom: false)
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/inventory/columns", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var resetCfg domain.InventoryColumnConfig
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resetCfg))
	assert.False(t, resetCfg.IsCustom)
	assert.Len(t, resetCfg.Columns, 3)
}

func TestComponentBOMImportSemVerAndHierarchyRollup(t *testing.T) {
	t.Parallel()

	handler, token := newTestServer(t)

	// 1. Filter Applications using spring-boot == 1.5.19 -> Legacy ERP Pricing
	qExact := `{"filter":{"combinator":"AND","rules":[{"field":"type","operator":"eq","value":"Application"},{"field":"bom:package","operator":"eq","value":{"name":"spring-boot","version_op":"eq","version":"1.5.19"}}]}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/components/query", bytes.NewBufferString(qExact))
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var page domain.ComponentPage
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&page))
	require.Len(t, page.Items, 1)
	assert.Equal(t, "Legacy ERP Pricing", page.Items[0].Name)

	// 2. Hierarchy rollup + SemVer range: Application using pgx >= 5.0.0 -> Article Service (inherited from child article-sync-worker!)
	qRollup := `{"filter":{"combinator":"AND","rules":[{"field":"type","operator":"eq","value":"Application"},{"field":"bom:package","operator":"eq","value":{"name":"pgx","version_op":"gte","version":"5.0.0"}}]}}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/components/query", bytes.NewBufferString(qRollup))
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var rollupPage domain.ComponentPage
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&rollupPage))
	require.Len(t, rollupPage.Items, 1)
	assert.Equal(t, "Article Service", rollupPage.Items[0].Name)
	articleID := rollupPage.Items[0].ID

	// 3. CycloneDX JSON import on Article Service (merge mode)
	cdx := `{"bomFormat":"CycloneDX","specVersion":"1.5","components":[{"name":"log4j-core","version":"2.14.1","publisher":"Apache","type":"library","purl":"pkg:maven/org.apache.logging.log4j/log4j-core@2.14.1","licenses":[{"license":{"id":"Apache-2.0"}}]}]}`
	req = httptest.NewRequest(http.MethodPut, "/api/v1/components/"+string(articleID)+"/bom/import?mode=merge", bytes.NewBufferString(cdx))
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var impRes domain.BOMImportResult
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&impRes))
	assert.Equal(t, "cyclonedx", impRes.Format)
	assert.Equal(t, 1, impRes.Imported)

	// 4. SemVer CVE check: log4j-core < 2.15.0 finds Article Service!
	qCVE := `{"filter":{"combinator":"AND","rules":[{"field":"bom:package","operator":"eq","value":{"name":"log4j-core","version_op":"lt","version":"2.15.0","vendor":"Apache"}}]}}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/components/query", bytes.NewBufferString(qCVE))
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var cvePage domain.ComponentPage
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&cvePage))
	assert.GreaterOrEqual(t, len(cvePage.Items), 1)

	// 5. Security headers present on responses (SPEC-0015)
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
	assert.Equal(t, "strict-origin-when-cross-origin", rec.Header().Get("Referrer-Policy"))
}

func TestScalingCursorPaginationGzipMetricsAndAsyncJobs(t *testing.T) {
	t.Parallel()

	handler, token := newTestServer(t)

	// 1. Cursor pagination (limit=2 -> returns next_cursor + has_more=true)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/components/query", bytes.NewBufferString(`{"sort_by":"name","sort_dir":"asc","limit":2}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "gzip", rec.Header().Get("Content-Encoding"))

	// 2. Second request without gzip to inspect JSON cursor fields
	req = httptest.NewRequest(http.MethodPost, "/api/v1/components/query", bytes.NewBufferString(`{"sort_by":"name","sort_dir":"asc","limit":2}`))
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var page1 domain.ComponentPage
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&page1))
	require.Len(t, page1.Items, 2)
	assert.True(t, page1.HasMore)
	assert.NotEmpty(t, page1.NextCursor)

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/components/query", bytes.NewBufferString(`{"sort_by":"name","sort_dir":"asc","limit":2,"cursor":"`+page1.NextCursor+`"}`))
	req2.Header.Set("Authorization", "Bearer "+token)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	require.Equal(t, http.StatusOK, rec2.Code)

	var page2 domain.ComponentPage
	require.NoError(t, json.NewDecoder(rec2.Body).Decode(&page2))
	require.NotEmpty(t, page2.Items)
	assert.NotEqual(t, page1.Items[0].ID, page2.Items[0].ID)

	// 3. Cached metamodel (MISS then HIT) + Prometheus /metrics
	mmReq := httptest.NewRequest(http.MethodGet, "/api/v1/metamodel", nil)
	mmReq.Header.Set("Authorization", "Bearer "+token)
	mmRec := httptest.NewRecorder()
	handler.ServeHTTP(mmRec, mmReq)
	assert.Equal(t, "MISS", mmRec.Header().Get("X-Cache"))

	mmRec2 := httptest.NewRecorder()
	handler.ServeHTTP(mmRec2, mmReq)
	assert.Equal(t, "HIT", mmRec2.Header().Get("X-Cache"))

	metReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	metRec := httptest.NewRecorder()
	handler.ServeHTTP(metRec, metReq)
	require.Equal(t, http.StatusOK, metRec.Code)
	assert.Contains(t, metRec.Body.String(), "panopticore_http_requests_total")
	assert.Contains(t, metRec.Body.String(), "panopticore_cache_hits_total")

	// 4. Async export job creation & polling
	jobReq := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/export", bytes.NewBufferString(`{}`))
	jobReq.Header.Set("Authorization", "Bearer "+token)
	jobRec := httptest.NewRecorder()
	handler.ServeHTTP(jobRec, jobReq)
	require.Equal(t, http.StatusAccepted, jobRec.Code)

	var createdJob domain.AsyncJob
	require.NoError(t, json.NewDecoder(jobRec.Body).Decode(&createdJob))
	require.NotEmpty(t, createdJob.ID)

	pollReq := httptest.NewRequest(http.MethodGet, "/api/v1/jobs/"+createdJob.ID, nil)
	pollReq.Header.Set("Authorization", "Bearer "+token)
	pollRec := httptest.NewRecorder()
	handler.ServeHTTP(pollRec, pollReq)
	require.Equal(t, http.StatusOK, pollRec.Code)
}
