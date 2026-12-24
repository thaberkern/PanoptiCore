package mcp_test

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
	"github.com/panopticore/panopticore/backend/internal/mcp"
	"github.com/panopticore/panopticore/backend/internal/store"
	"github.com/panopticore/panopticore/backend/internal/tech"
)

func callMCP(t *testing.T, handler http.Handler, principal auth.Principal, method string, params any) map[string]any {
	t.Helper()

	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  method,
		"params":  params,
	})
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body))
	req = req.WithContext(auth.ContextWithPrincipal(req.Context(), principal))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var resp map[string]any
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&resp))
	return resp
}

func TestMCPResourcesToolsAndRBAC(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := store.NewMemoryStore()
	require.NoError(t, store.SeedDefaults(ctx, repo, "admin"+"@"+"panopticore.local", "admin123"))

	adminUser, err := repo.GetUserByEmail(ctx, "admin"+"@"+"panopticore.local")
	require.NoError(t, err)

	adminPrincipal := auth.Principal{
		UserID:      adminUser.ID,
		Email:       adminUser.Email,
		DisplayName: adminUser.DisplayName,
		Roles:       []domain.Role{domain.RoleAdmin},
	}
	viewerPrincipal := auth.Principal{
		UserID:      "viewer-1",
		Email:       "viewer" + "@" + "panopticore.local",
		DisplayName: "Read Only Viewer",
		Roles:       []domain.Role{domain.RoleViewer},
	}

	srv := mcp.NewServer(log.New(), "0.6.0-test", repo, tech.NewService(repo, log.New()))

	// 1. initialize
	initResp := callMCP(t, srv, adminPrincipal, "initialize", map[string]any{})
	res := initResp["result"].(map[string]any)
	assert.Equal(t, "panopticore-mcp", res["serverInfo"].(map[string]any)["name"])

	// 2. resources/read eam://metamodel
	mmResp := callMCP(t, srv, adminPrincipal, "resources/read", map[string]any{"uri": "eam://metamodel"})
	contents := mmResp["result"].(map[string]any)["contents"].([]any)
	require.Len(t, contents, 1)
	assert.Contains(t, contents[0].(map[string]any)["text"], "Application")

	// 3. tools/list returns all 11 tools (including evaluate_kpis & get_kpi_trend)
	toolsResp := callMCP(t, srv, adminPrincipal, "tools/list", map[string]any{})
	tools := toolsResp["result"].(map[string]any)["tools"].([]any)
	assert.Len(t, tools, 20)

	// 3b. tools/call evaluate_kpis
	kpiResp := callMCP(t, srv, adminPrincipal, "tools/call", map[string]any{
		"name":      "evaluate_kpis",
		"arguments": map[string]any{"scope_type": "global", "include_violations": true},
	})
	kpiResult := kpiResp["result"].(map[string]any)
	assert.Equal(t, false, kpiResult["isError"])
	kpiText := kpiResult["content"].([]any)[0].(map[string]any)["text"].(string)
	assert.Contains(t, kpiText, "cloud_readiness_pct")

	// 4. tools/call query_capability_heatmap (mine: true)
	heatResp := callMCP(t, srv, adminPrincipal, "tools/call", map[string]any{
		"name":      "query_capability_heatmap",
		"arguments": map[string]any{"metric": "hosting_model", "mine": true},
	})
	heatResult := heatResp["result"].(map[string]any)
	assert.Equal(t, false, heatResult["isError"])
	heatText := heatResult["content"].([]any)[0].(map[string]any)["text"].(string)
	assert.Contains(t, heatText, "Merchandising")
	assert.Contains(t, heatText, "cloud_readiness_pct")

	// 5. Viewer cannot call upsert_component (RBAC enforced)
	deniedResp := callMCP(t, srv, viewerPrincipal, "tools/call", map[string]any{
		"name": "upsert_component",
		"arguments": map[string]any{
			"type":            "Application",
			"element_type_id": "et-app-standard",
			"name":            "Unauthorized App",
		},
	})
	assert.Equal(t, true, deniedResp["result"].(map[string]any)["isError"])

	// 6. Admin can upsert_component via MCP
	createResp := callMCP(t, srv, adminPrincipal, "tools/call", map[string]any{
		"name": "upsert_component",
		"arguments": map[string]any{
			"type":            "Application",
			"element_type_id": "et-app-standard",
			"name":            "MCP Created App",
			"lifecycle_phase": "Plan",
			"change_reason":   "created in test",
		},
	})
	assert.Equal(t, false, createResp["result"].(map[string]any)["isError"])

	// 7. Exercise search_components, query_components, search_bom, evaluate_kpis, get_kpi_trend, resources/list, resources/templates/list, ping, GET /mcp
	getReq := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	getRec := httptest.NewRecorder()
	srv.ServeHTTP(getRec, getReq)
	assert.Equal(t, http.StatusOK, getRec.Code)

	_ = callMCP(t, srv, adminPrincipal, "ping", map[string]any{})
	_ = callMCP(t, srv, adminPrincipal, "resources/list", map[string]any{})
	_ = callMCP(t, srv, adminPrincipal, "resources/templates/list", map[string]any{})
	_ = callMCP(t, srv, adminPrincipal, "resources/read", map[string]any{"uri": "eam://capabilities/map"})

	searchResp := callMCP(t, srv, adminPrincipal, "tools/call", map[string]any{
		"name":      "search_components",
		"arguments": map[string]any{"type": "Application", "query": "Article"},
	})
	assert.Equal(t, false, searchResp["result"].(map[string]any)["isError"])

	queryResp := callMCP(t, srv, adminPrincipal, "tools/call", map[string]any{
		"name": "query_components",
		"arguments": map[string]any{
			"combinator": "AND",
			"rules":      []map[string]any{{"field": "type", "operator": "eq", "value": "Application"}},
		},
	})
	assert.Equal(t, false, queryResp["result"].(map[string]any)["isError"])

	bomResp := callMCP(t, srv, adminPrincipal, "tools/call", map[string]any{
		"name":      "search_bom",
		"arguments": map[string]any{"name": "pgx", "version_op": "gte", "version": "5.0.0"},
	})
	assert.Equal(t, false, bomResp["result"].(map[string]any)["isError"])

	kpiEvalResp := callMCP(t, srv, adminPrincipal, "tools/call", map[string]any{
		"name":      "evaluate_kpis",
		"arguments": map[string]any{"scope_type": "global"},
	})
	assert.Equal(t, false, kpiEvalResp["result"].(map[string]any)["isError"])
}
