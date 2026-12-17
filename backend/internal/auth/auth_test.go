package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

func TestValidateProductionConfig(t *testing.T) {
	t.Parallel()

	// Non-production allows defaults
	require.NoError(t, auth.ValidateProductionConfig("development", "", "admin123"))

	// Production rejects default/short JWT_SECRET
	assert.ErrorIs(t, auth.ValidateProductionConfig("production", "", "StrongPass!12345"), domain.ErrValidation)
	assert.ErrorIs(t, auth.ValidateProductionConfig("production", auth.DefaultDevSecret, "StrongPass!12345"), domain.ErrValidation)
	assert.ErrorIs(t, auth.ValidateProductionConfig("production", "short-secret", "StrongPass!12345"), domain.ErrValidation)

	// Production rejects default/empty ADMIN_PASSWORD
	assert.ErrorIs(t, auth.ValidateProductionConfig("production", "0123456789abcdef0123456789abcdef", "admin123"), domain.ErrValidation)
	assert.ErrorIs(t, auth.ValidateProductionConfig("production", "0123456789abcdef0123456789abcdef", ""), domain.ErrValidation)

	// Production accepts strong secret + non-default admin password
	require.NoError(t, auth.ValidateProductionConfig("production", "0123456789abcdef0123456789abcdef", "StrongAdminPassword!2026"))
}

func TestLocalAuthenticatorPATAndMiddlewares(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := store.NewMemoryStore()

	hash, err := auth.HashPassword("secret-pass")
	require.NoError(t, err)
	require.NoError(t, repo.EnsureUser(ctx, domain.User{
		ID:           "u-1",
		Email:        "architect" + "@" + "panopticore.local",
		DisplayName:  "Architect User",
		PasswordHash: hash,
		Roles:        []domain.Role{domain.RoleArchitect},
	}))

	authn := auth.NewLocalAuthenticator(repo, "test-jwt-secret-key-32-bytes-long")
	assert.Equal(t, "local", authn.ProviderName())

	// 1. Wrong password rejected
	_, err = authn.Login(ctx, "architect"+"@"+"panopticore.local", "wrong")
	assert.ErrorIs(t, err, domain.ErrUnauthorized)

	// 2. Valid login issues access & refresh tokens
	pair, err := authn.Login(ctx, "architect"+"@"+"panopticore.local", "secret-pass")
	require.NoError(t, err)
	assert.NotEmpty(t, pair.AccessToken)
	assert.NotEmpty(t, pair.RefreshToken)

	// 3. AuthenticateToken with access token succeeds
	p, err := authn.AuthenticateToken(ctx, pair.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, domain.UserID("u-1"), p.UserID)
	assert.True(t, p.HasAnyRole(domain.RoleArchitect))
	assert.False(t, p.HasAnyRole(domain.RoleAdmin))

	// 4. Refresh token cannot be used directly as access token
	_, err = authn.AuthenticateToken(ctx, pair.RefreshToken)
	assert.ErrorIs(t, err, domain.ErrUnauthorized)

	// 5. Refresh exchanges refresh token for new pair
	refreshed, err := authn.Refresh(ctx, pair.RefreshToken)
	require.NoError(t, err)
	assert.NotEmpty(t, refreshed.AccessToken)

	// 6. Personal Access Token (PAT) generation & validation
	plainPAT, prefix, patHash, err := auth.GeneratePAT()
	require.NoError(t, err)
	assert.Contains(t, plainPAT, auth.PATPrefix)
	assert.NotEmpty(t, prefix)
	assert.Equal(t, patHash, auth.HashPAT(plainPAT))

	createdTok, err := repo.CreateAPIToken(ctx, domain.APIToken{
		Name:        "CI Pipeline",
		Prefix:      prefix,
		TokenHash:   patHash,
		OwnerUserID: "u-1",
		Roles:       []domain.Role{domain.RoleContributor},
	})
	require.NoError(t, err)

	patPrincipal, err := authn.AuthenticateToken(ctx, plainPAT)
	require.NoError(t, err)
	assert.Equal(t, domain.UserID("u-1"), patPrincipal.UserID)
	assert.True(t, patPrincipal.HasAnyRole(domain.RoleContributor))

	// Revoke PAT -> rejected
	require.NoError(t, repo.RevokeAPIToken(ctx, createdTok.ID, "u-1", false))
	_, err = authn.AuthenticateToken(ctx, plainPAT)
	assert.ErrorIs(t, err, domain.ErrUnauthorized)

	// 7. RequireAuth & RequireRole HTTP middleware
	protected := auth.RequireAuth(authn, auth.RequireRole([]domain.Role{domain.RoleAdmin}, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})))

	// Missing header -> 401
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	protected.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// Architect token on Admin-only route -> 403
	req = httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
	rec = httptest.NewRecorder()
	protected.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}
