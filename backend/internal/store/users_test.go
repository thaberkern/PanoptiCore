package store_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

// RunUserContractSuite expects a store without other active admins than the seeded one.
func RunUserContractSuite(t *testing.T, repo store.Repository) {
	t.Helper()
	ctx := context.Background()
	const bootstrap = "bootstrap@example.org"
	require.NoError(t, store.SeedDefaults(ctx, repo, bootstrap, "StrongSeedPass!1"))

	suffix := uuid.NewString()[:8]
	newUser := func(name string, role domain.Role) domain.User {
		u, err := repo.CreateUser(ctx, domain.User{
			Email: name + "-" + suffix + "@Example.org", DisplayName: name + " " + suffix, PasswordHash: "h", Roles: []domain.Role{role},
		})
		require.NoError(t, err)
		return u
	}

	user := newUser("anna", domain.RoleContributor)
	assert.True(t, user.IsActive)
	assert.Equal(t, "anna-"+suffix+"@example.org", user.Email)
	_, err := repo.CreateUser(ctx, domain.User{Email: user.Email, DisplayName: "x", PasswordHash: "h", Roles: []domain.Role{domain.RoleViewer}})
	require.ErrorIs(t, err, domain.ErrEmailTaken)

	comp, err := repo.CreateComponent(ctx, domain.Component{Type: "Domain", Name: "Owned " + suffix, OwnerUserID: &user.ID}, "test", "")
	require.NoError(t, err)
	sub, err := repo.CreateSubscription(ctx, domain.Subscription{ComponentID: &comp.ID, UserID: &user.ID, Role: domain.SubRoleResponsible})
	require.NoError(t, err)
	assert.False(t, sub.UserInactive)

	list := func(f domain.UserFilter) []domain.ManagedUser {
		f.Query = suffix
		users, total, err := repo.ListManagedUsers(ctx, f)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, total, len(users))
		return users
	}
	require.Len(t, list(domain.UserFilter{Role: domain.RoleContributor, Status: domain.UserStatusActive}), 1)
	assert.Equal(t, 1, list(domain.UserFilter{})[0].OwnedComponents)
	assert.Empty(t, list(domain.UserFilter{Role: domain.RoleAdmin}))
	assert.Empty(t, list(domain.UserFilter{Offset: 5}))

	// One-time password, tokens, login time
	tok, err := repo.CreateAPIToken(ctx, domain.APIToken{Name: "t", Prefix: "p", TokenHash: uuid.NewString(), OwnerUserID: user.ID, Roles: user.Roles})
	require.NoError(t, err)
	expires := time.Now().Add(time.Hour)
	pending, err := repo.SetUserPassword(ctx, user.ID, domain.PasswordUpdate{Hash: "h2", TempExpiresAt: &expires})
	require.NoError(t, err)
	assert.Equal(t, domain.UserStatusPasswordPending, pending.Status())
	assert.Equal(t, user.SessionVersion+1, pending.SessionVersion)
	assert.NotNil(t, pending.TempPasswordExpiresAt)
	assert.Len(t, list(domain.UserFilter{Status: domain.UserStatusPasswordPending}), 1)
	require.NoError(t, repo.RecordUserLogin(ctx, user.ID, time.Now()))

	// Deactivation
	inactive, err := repo.DeactivateUser(ctx, user.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.UserStatusInactive, inactive.Status())
	assert.NotNil(t, inactive.LastLoginAt)
	revoked, err := repo.GetAPITokenByHash(ctx, tok.TokenHash)
	require.NoError(t, err)
	assert.NotNil(t, revoked.RevokedAt)
	found, _, err := repo.SearchUsers(ctx, suffix, 10, 0)
	require.NoError(t, err)
	assert.Empty(t, found)
	subs, err := repo.ListSubscriptions(ctx, domain.SubscriptionFilter{ComponentID: comp.ID})
	require.NoError(t, err)
	require.Len(t, subs, 1)
	assert.True(t, subs[0].UserInactive)

	comp, err = repo.GetComponent(ctx, comp.ID)
	require.NoError(t, err)
	assert.True(t, comp.OwnerUser.Inactive)
	_, err = repo.UpdateComponent(ctx, comp, 0, "test", "keeps the inactive owner")
	require.NoError(t, err)
	_, err = repo.CreateComponent(ctx, domain.Component{Type: "Domain", Name: "N", OwnerUserID: &user.ID}, "test", "")
	require.ErrorIs(t, err, domain.ErrValidation)
	_, err = repo.CreateSubscription(ctx, domain.Subscription{ComponentID: &comp.ID, UserID: &user.ID, Role: domain.SubRoleObserver})
	require.ErrorIs(t, err, domain.ErrValidation)

	active, err := repo.SetUserPassword(ctx, user.ID, domain.PasswordUpdate{Hash: "h3", Activate: true})
	require.NoError(t, err)
	assert.Equal(t, domain.UserStatusActive, active.Status())

	missing := domain.UserID(uuid.NewString())
	_, err = repo.DeactivateUser(ctx, missing)
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = repo.UpdateUserProfile(ctx, missing, "x", domain.RoleViewer)
	require.ErrorIs(t, err, domain.ErrNotFound)

	// Last admin: with several parallel removals, one admin always remains.
	var admins []domain.User
	all, err := repo.ListUsers(ctx)
	require.NoError(t, err)
	for _, u := range all {
		if u.IsActive && u.Role() == domain.RoleAdmin {
			admins = append(admins, u)
		}
	}
	admins = append(admins, newUser("adm1", domain.RoleAdmin), newUser("adm2", domain.RoleAdmin))
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		denied []domain.User
	)
	for i, a := range admins {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			if i%2 == 0 {
				_, err = repo.DeactivateUser(ctx, a.ID)
			} else {
				_, err = repo.UpdateUserProfile(ctx, a.ID, a.DisplayName, domain.RoleViewer)
			}
			if err != nil {
				assert.ErrorIs(t, err, domain.ErrLastAdmin)
				mu.Lock()
				denied = append(denied, a)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	require.Len(t, denied, 1)

	// Restarting neither creates a second admin nor changes a password.
	before, err := repo.ListUsers(ctx)
	require.NoError(t, err)
	require.NoError(t, store.SeedDefaults(ctx, repo, "another@example.org", "OtherSeedPass!1"))
	after, err := repo.ListUsers(ctx)
	require.NoError(t, err)
	assert.Equal(t, before, after)

	// Recovery
	password, err := store.ResetAdmin(ctx, repo, denied[0].Email)
	require.NoError(t, err)
	pair, err := auth.NewLocalAuthenticator(repo, "secret").Login(ctx, denied[0].Email, password)
	require.NoError(t, err)
	assert.True(t, pair.Principal.MustChangePassword)
	_, err = store.ResetAdmin(ctx, repo, user.Email)
	require.ErrorIs(t, err, domain.ErrValidation)
	_, err = store.ResetAdmin(ctx, repo, "nobody@example.org")
	require.ErrorIs(t, err, domain.ErrNotFound)
}

func TestMemoryStoreUsers(t *testing.T) {
	t.Parallel()
	RunUserContractSuite(t, store.NewMemoryStore())
}
