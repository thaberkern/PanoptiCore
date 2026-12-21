package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/server"
	"github.com/panopticore/panopticore/backend/internal/store"
)

func TestQualitySealAndUserSearchEndpoints(t *testing.T) {
	ctx := context.Background()
	repo := store.NewMemoryStore()
	require.NoError(t, store.SeedDefaults(ctx, repo, "admin@test.local", "admin123"))

	ownerHash, err := auth.HashPassword("owner123")
	require.NoError(t, err)
	require.NoError(t, repo.EnsureUser(ctx, domain.User{
		ID:           "user-owner-api",
		Email:        "bob.owner@test.local",
		DisplayName:  "Bob Owner",
		PasswordHash: ownerHash,
		Roles:        []domain.Role{domain.RoleContributor},
	}))

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	authenticator := auth.NewLocalAuthenticator(repo, "test-secret")
	srv := server.New(logger, server.Config{
		Addr:          ":0",
		Version:       "test",
		Repo:          repo,
		Authenticator: authenticator,
	})

	adminPair, err := authenticator.Login(ctx, "admin@test.local", "admin123")
	require.NoError(t, err)
	ownerPair, err := authenticator.Login(ctx, "bob.owner@test.local", "owner123")
	require.NoError(t, err)

	// 1. User search (?q=bob)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users?q=bob", nil)
	req.Header.Set("Authorization", "Bearer "+ownerPair.AccessToken)
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var userRes struct {
		Items []domain.User `json:"items"`
		Total int           `json:"total"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &userRes))
	require.Equal(t, 1, userRes.Total)
	require.Equal(t, "bob.owner@test.local", userRes.Items[0].Email)

	// 2. Create an Application with owner_user_id
	createBody, _ := json.Marshal(map[string]any{
		"type":            "Application",
		"element_type_id": "et-app-standard",
		"name":            "Billing App",
		"owner_user_id":   "user-owner-api",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/components", bytes.NewReader(createBody))
	req.Header.Set("Authorization", "Bearer "+adminPair.AccessToken)
	rec = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)
	var comp domain.Component
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &comp))
	require.Equal(t, domain.QualitySealUnverified, comp.QualitySealStatus)
	require.NotNil(t, comp.OwnerUser)
	require.Equal(t, "Bob Owner", comp.OwnerUser.DisplayName)

	// 3. Admin sets per-asset interval to 90 days
	intBody, _ := json.Marshal(map[string]any{"interval_days": 90})
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/quality-seal/assets/"+string(comp.ID), bytes.NewReader(intBody))
	req.Header.Set("Authorization", "Bearer "+adminPair.AccessToken)
	rec = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &comp))
	require.Equal(t, 90, comp.QualitySealEffectiveIntervalDays)

	// 4. Owner confirms Quality Seal
	req = httptest.NewRequest(http.MethodPost, "/api/v1/components/"+string(comp.ID)+"/quality-seal/confirm", nil)
	req.Header.Set("Authorization", "Bearer "+ownerPair.AccessToken)
	rec = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &comp))
	require.Equal(t, domain.QualitySealValid, comp.QualitySealStatus)
	require.NotNil(t, comp.QualitySealExpiresAt)

	// 5. Filter components by quality_seal_status = valid
	queryBody, _ := json.Marshal(domain.ComponentQueryRequest{
		Filter: domain.AdvancedFilter{
			Combinator: "AND",
			Rules: []domain.FilterRule{
				{Field: "quality_seal_status", Operator: "eq", Value: "valid"},
				{Field: "owner_user_id", Operator: "eq", Value: "user-owner-api"},
			},
		},
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/components/query", bytes.NewReader(queryBody))
	req.Header.Set("Authorization", "Bearer "+ownerPair.AccessToken)
	rec = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var page domain.ComponentPage
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &page))
	require.Equal(t, 1, page.Total)
	require.Equal(t, comp.ID, page.Items[0].ID)

	// 6. Admin configures intervals per Asset Type & Capability Level (Capability L1 = 365d, SoftwareComponent = 60d)
	lvl1 := 1
	settingsBody, _ := json.Marshal(map[string]any{
		"default_interval_days": 180,
		"reminder_lead_days":    14,
		"type_intervals": []map[string]any{
			{"meta_type_key": "Capability", "capability_level_number": lvl1, "interval_days": 365},
			{"meta_type_key": "SoftwareComponent", "interval_days": 60},
		},
	})
	req = httptest.NewRequest(http.MethodPut, "/api/v1/admin/quality-seal/settings", bytes.NewReader(settingsBody))
	req.Header.Set("Authorization", "Bearer "+adminPair.AccessToken)
	rec = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	// Create Capability L1 and verify effective interval = 365
	capBody, _ := json.Marshal(map[string]any{
		"type":            "Capability",
		"element_type_id": "et-cap-core",
		"name":            "Core Capability L1",
		"attributes":      map[string]any{"level_number": 1},
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/components", bytes.NewReader(capBody))
	req.Header.Set("Authorization", "Bearer "+adminPair.AccessToken)
	rec = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)
	var capComp domain.Component
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &capComp))
	require.Equal(t, 365, capComp.QualitySealEffectiveIntervalDays)

	// Create SoftwareComponent and verify effective interval = 60
	swBody, _ := json.Marshal(map[string]any{
		"type":            "SoftwareComponent",
		"element_type_id": "et-sw-backend",
		"name":            "Payment Module",
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/components", bytes.NewReader(swBody))
	req.Header.Set("Authorization", "Bearer "+adminPair.AccessToken)
	rec = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)
	var swComp domain.Component
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &swComp))
	require.Equal(t, 60, swComp.QualitySealEffectiveIntervalDays)
}
