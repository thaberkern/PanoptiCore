package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/server"
)

func TestKPIEndToEndAPI(t *testing.T) {
	t.Parallel()

	handler, token := newTestServer(t)

	// 1. List seeded KPIs (8 defaults)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/kpis?include=targets", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var listPage server.PageResponse[domain.KPIDefinition]
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&listPage))
	assert.Equal(t, 9, listPage.Total)

	// 2. Create custom KPI
	createBody := `{
		"key":"active_apps_count",
		"name":"Active Applications",
		"category":"portfolio",
		"calculation_type":"count",
		"unit":"count",
		"direction":"higher_is_better",
		"base_filter":{"combinator":"AND","rules":[{"field":"type","operator":"eq","value":"Application"}]},
		"targets":[{"scope_type":"global","target_value":1,"warning_threshold":0}]
	}`
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/kpis", bytes.NewBufferString(createBody))
	reqCreate.Header.Set("Authorization", "Bearer "+token)
	recCreate := httptest.NewRecorder()
	handler.ServeHTTP(recCreate, reqCreate)
	require.Equal(t, http.StatusCreated, recCreate.Code)

	var created domain.KPIDefinition
	require.NoError(t, json.NewDecoder(recCreate.Body).Decode(&created))
	assert.Equal(t, "active_apps_count", created.Key)
	assert.Equal(t, "1", recCreate.Header().Get("ETag"))

	// 3. PATCH KPI name with If-Match
	reqPatch := httptest.NewRequest(http.MethodPatch, "/api/v1/kpis/"+created.ID, bytes.NewBufferString(`{"name":"Active Apps Total"}`))
	reqPatch.Header.Set("Authorization", "Bearer "+token)
	reqPatch.Header.Set("If-Match", "1")
	recPatch := httptest.NewRecorder()
	handler.ServeHTTP(recPatch, reqPatch)
	require.Equal(t, http.StatusOK, recPatch.Code)
	assert.Equal(t, "2", recPatch.Header().Get("ETag"))

	// 4. Upsert global target with target_date
	reqTarget := httptest.NewRequest(http.MethodPut, "/api/v1/kpis/"+created.ID+"/targets", bytes.NewBufferString(`{"scope_type":"global","target_value":5,"warning_threshold":2,"target_date":"2027-12-31"}`))
	reqTarget.Header.Set("Authorization", "Bearer "+token)
	recTarget := httptest.NewRecorder()
	handler.ServeHTTP(recTarget, reqTarget)
	require.Equal(t, http.StatusOK, recTarget.Code)

	// 5. Evaluate KPIs live with violating_components
	reqEval := httptest.NewRequest(http.MethodGet, "/api/v1/kpis/evaluate?include=violating_components", nil)
	reqEval.Header.Set("Authorization", "Bearer "+token)
	recEval := httptest.NewRecorder()
	handler.ServeHTTP(recEval, reqEval)
	require.Equal(t, http.StatusOK, recEval.Code)

	var evalPage server.PageResponse[domain.KPIEvaluation]
	require.NoError(t, json.NewDecoder(recEval.Body).Decode(&evalPage))
	assert.Equal(t, 10, evalPage.Total)

	// 6. Record snapshots & fetch history
	reqSnap := httptest.NewRequest(http.MethodPost, "/api/v1/kpis/snapshots", bytes.NewBufferString(`{"scope_type":"global"}`))
	reqSnap.Header.Set("Authorization", "Bearer "+token)
	recSnap := httptest.NewRecorder()
	handler.ServeHTTP(recSnap, reqSnap)
	require.Equal(t, http.StatusCreated, recSnap.Code)

	reqHist := httptest.NewRequest(http.MethodGet, "/api/v1/kpis/"+created.ID+"/snapshots", nil)
	reqHist.Header.Set("Authorization", "Bearer "+token)
	recHist := httptest.NewRecorder()
	handler.ServeHTTP(recHist, reqHist)
	require.Equal(t, http.StatusOK, recHist.Code)

	var histPage server.PageResponse[domain.KPISnapshot]
	require.NoError(t, json.NewDecoder(recHist.Body).Decode(&histPage))
	assert.Equal(t, 1, histPage.Total)

	// 7. Delete custom KPI
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/kpis/"+created.ID, nil)
	reqDel.Header.Set("Authorization", "Bearer "+token)
	recDel := httptest.NewRecorder()
	handler.ServeHTTP(recDel, reqDel)
	assert.Equal(t, http.StatusNoContent, recDel.Code)
}

func TestKPILandscapeDrilldown(t *testing.T) {
	t.Parallel()

	handler, token := newTestServer(t)

	// Find cloud_readiness_pct KPI ID
	reqList := httptest.NewRequest(http.MethodGet, "/api/v1/kpis", nil)
	reqList.Header.Set("Authorization", "Bearer "+token)
	recList := httptest.NewRecorder()
	handler.ServeHTTP(recList, reqList)
	require.Equal(t, http.StatusOK, recList.Code)

	var listPage server.PageResponse[domain.KPIDefinition]
	require.NoError(t, json.NewDecoder(recList.Body).Decode(&listPage))
	var cloudKPIID string
	for _, k := range listPage.Items {
		if k.Key == "cloud_readiness_pct" {
			cloudKPIID = k.ID
			break
		}
	}
	require.NotEmpty(t, cloudKPIID)

	// 1. Root Capability L1 landscape
	reqCapRoot := httptest.NewRequest(http.MethodGet, "/api/v1/kpis/"+cloudKPIID+"/landscape?entry_type=capability", nil)
	reqCapRoot.Header.Set("Authorization", "Bearer "+token)
	recCapRoot := httptest.NewRecorder()
	handler.ServeHTTP(recCapRoot, reqCapRoot)
	require.Equal(t, http.StatusOK, recCapRoot.Code)

	var rootResp domain.KPILandscapeResponse
	require.NoError(t, json.NewDecoder(recCapRoot.Body).Decode(&rootResp))
	require.NotEmpty(t, rootResp.Items)
	assert.Equal(t, "Capability L1", rootResp.Items[0].LevelLabel)

	// 2. Drill down into L1 capability -> returns L2 children & breadcrumbs
	l1ID := rootResp.Items[0].ComponentID
	reqL2 := httptest.NewRequest(http.MethodGet, "/api/v1/kpis/"+cloudKPIID+"/landscape?entry_type=capability&parent_id="+string(l1ID), nil)
	reqL2.Header.Set("Authorization", "Bearer "+token)
	recL2 := httptest.NewRecorder()
	handler.ServeHTTP(recL2, reqL2)
	require.Equal(t, http.StatusOK, recL2.Code)

	var l2Resp domain.KPILandscapeResponse
	require.NoError(t, json.NewDecoder(recL2.Body).Decode(&l2Resp))
	require.Len(t, l2Resp.Breadcrumbs, 1)
	assert.Equal(t, l1ID, l2Resp.Breadcrumbs[0].ID)

	// 3. Root Domain landscape
	reqDom := httptest.NewRequest(http.MethodGet, "/api/v1/kpis/"+cloudKPIID+"/landscape?entry_type=domain", nil)
	reqDom.Header.Set("Authorization", "Bearer "+token)
	recDom := httptest.NewRecorder()
	handler.ServeHTTP(recDom, reqDom)
	require.Equal(t, http.StatusOK, recDom.Code)

	var domResp domain.KPILandscapeResponse
	require.NoError(t, json.NewDecoder(recDom.Body).Decode(&domResp))
	require.NotEmpty(t, domResp.Items)
	assert.Equal(t, "Domain", domResp.Items[0].Type)
}
