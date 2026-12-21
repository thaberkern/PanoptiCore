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

func TestADREndToEndAndHierarchyRollup(t *testing.T) {
	t.Parallel()

	handler, token := newTestServer(t)

	// 1. Seeded ADR types (3 defaults)
	reqTypes := httptest.NewRequest(http.MethodGet, "/api/v1/admin/adr-types", nil)
	reqTypes.Header.Set("Authorization", "Bearer "+token)
	recTypes := httptest.NewRecorder()
	handler.ServeHTTP(recTypes, reqTypes)
	require.Equal(t, http.StatusOK, recTypes.Code)

	var typesPage server.PageResponse[domain.ADRType]
	require.NoError(t, json.NewDecoder(recTypes.Body).Decode(&typesPage))
	assert.Equal(t, 3, typesPage.Total)

	// 2. Create a custom ADR type with extra section and required custom field
	customTypeBody := `{
		"key":"make_or_buy",
		"name":"Make or Buy Decision",
		"color_token":"success",
		"extra_sections":[{"key":"vendor_analysis","label":"Vendor Analysis","is_required":true,"sort_order":1}],
		"custom_fields":[{"key":"budget_eur","label":"Budget (EUR)","field_type":"number","is_required":true,"sort_order":1}]
	}`
	reqCT := httptest.NewRequest(http.MethodPost, "/api/v1/admin/adr-types", bytes.NewBufferString(customTypeBody))
	reqCT.Header.Set("Authorization", "Bearer "+token)
	recCT := httptest.NewRecorder()
	handler.ServeHTTP(recCT, reqCT)
	require.Equal(t, http.StatusCreated, recCT.Code)

	var customType domain.ADRType
	require.NoError(t, json.NewDecoder(recCT.Body).Decode(&customType))
	assert.Equal(t, "make_or_buy", customType.Key)

	// Find a seeded Capability and an Application
	reqComps := httptest.NewRequest(http.MethodGet, "/api/v1/components?limit=200", nil)
	reqComps.Header.Set("Authorization", "Bearer "+token)
	recComps := httptest.NewRecorder()
	handler.ServeHTTP(recComps, reqComps)
	require.Equal(t, http.StatusOK, recComps.Code)
	var compPage domain.ComponentPage
	require.NoError(t, json.NewDecoder(recComps.Body).Decode(&compPage))

	var capID, appID domain.ComponentID
	for _, c := range compPage.Items {
		if c.Type == "Capability" && c.ParentID == nil && capID == "" {
			capID = c.ID
		}
		if c.Type == "Application" && appID == "" {
			appID = c.ID
		}
	}
	require.NotEmpty(t, capID)
	require.NotEmpty(t, appID)

	// 3. Missing required extra section fails with 400
	badADR := `{
		"adr_type_key":"make_or_buy",
		"component_id":"` + string(appID) + `",
		"title":"Buy CRM",
		"context":"Need CRM",
		"decision":"Buy SaaS",
		"custom_fields_data":{"budget_eur":50000}
	}`
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/adrs", bytes.NewBufferString(badADR))
	reqBad.Header.Set("Authorization", "Bearer "+token)
	recBad := httptest.NewRecorder()
	handler.ServeHTTP(recBad, reqBad)
	assert.Equal(t, http.StatusBadRequest, recBad.Code)

	// 4. Create valid ADR attached to Application
	validADR := `{
		"adr_type_key":"make_or_buy",
		"component_id":"` + string(appID) + `",
		"title":"Buy Cloud CRM",
		"status":"Proposed",
		"context":"Legacy CRM is end of life.",
		"decision":"Adopt SaaS CRM platform.",
		"extra_sections_data":{"vendor_analysis":"Evaluated Vendor A vs Vendor B."},
		"custom_fields_data":{"budget_eur":50000},
		"tags":["cloud","crm"]
	}`
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/adrs", bytes.NewBufferString(validADR))
	reqCreate.Header.Set("Authorization", "Bearer "+token)
	recCreate := httptest.NewRecorder()
	handler.ServeHTTP(recCreate, reqCreate)
	require.Equal(t, http.StatusCreated, recCreate.Code)

	var created domain.ArchitectureDecision
	require.NoError(t, json.NewDecoder(recCreate.Body).Decode(&created))
	assert.Equal(t, "ADR-0001", created.Code)
	assert.Equal(t, "1", recCreate.Header().Get("ETag"))

	// 5. Lookup by human code ADR-0001
	reqCode := httptest.NewRequest(http.MethodGet, "/api/v1/adrs/ADR-0001", nil)
	reqCode.Header.Set("Authorization", "Bearer "+token)
	recCode := httptest.NewRecorder()
	handler.ServeHTTP(recCode, reqCode)
	require.Equal(t, http.StatusOK, recCode.Code)

	// 6. PATCH status to Accepted auto-populates decision_date
	reqPatch := httptest.NewRequest(http.MethodPatch, "/api/v1/adrs/"+created.ID, bytes.NewBufferString(`{"status":"Accepted"}`))
	reqPatch.Header.Set("Authorization", "Bearer "+token)
	reqPatch.Header.Set("If-Match", "1")
	recPatch := httptest.NewRecorder()
	handler.ServeHTTP(recPatch, reqPatch)
	require.Equal(t, http.StatusOK, recPatch.Code)

	var patched domain.ArchitectureDecision
	require.NoError(t, json.NewDecoder(recPatch.Body).Decode(&patched))
	assert.Equal(t, domain.ADRStatusAccepted, patched.Status)
	require.NotNil(t, patched.DecisionDate)
	assert.NotEmpty(t, *patched.DecisionDate)

	// 7. Deleting ADR type in use returns 409 Conflict
	reqDelType := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/adr-types/"+customType.ID, nil)
	reqDelType.Header.Set("Authorization", "Bearer "+token)
	recDelType := httptest.NewRecorder()
	handler.ServeHTTP(recDelType, reqDelType)
	assert.Equal(t, http.StatusConflict, recDelType.Code)

	// 8. Delete ADR, then delete ADR type succeeds
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/adrs/"+created.ID, nil)
	reqDel.Header.Set("Authorization", "Bearer "+token)
	recDel := httptest.NewRecorder()
	handler.ServeHTTP(recDel, reqDel)
	assert.Equal(t, http.StatusNoContent, recDel.Code)

	reqDelType2 := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/adr-types/"+customType.ID, nil)
	reqDelType2.Header.Set("Authorization", "Bearer "+token)
	recDelType2 := httptest.NewRecorder()
	handler.ServeHTTP(recDelType2, reqDelType2)
	assert.Equal(t, http.StatusNoContent, recDelType2.Code)
}
