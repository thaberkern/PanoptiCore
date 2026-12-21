package qualityseal_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/mail"
	"github.com/panopticore/panopticore/backend/internal/qualityseal"
	"github.com/panopticore/panopticore/backend/internal/store"
)

type mockMailer struct {
	sent []mail.Message
}

func (m *mockMailer) Send(_ context.Context, msg mail.Message) error {
	m.sent = append(m.sent, msg)
	return nil
}

func TestQualitySealLifecycleAndReminders(t *testing.T) {
	ctx := context.Background()
	repo := store.NewMemoryStore()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	owner := domain.User{
		ID:          "user-owner-1",
		Email:       "owner@example.com",
		DisplayName: "Alice Owner",
		Roles:       []domain.Role{domain.RoleContributor},
	}
	require.NoError(t, repo.EnsureUser(ctx, owner))

	et := "et-app-standard"
	ownerID := owner.ID
	app, err := repo.CreateComponent(ctx, domain.Component{
		Type:          "Application",
		ElementTypeID: &et,
		Name:          "Order Service",
		OwnerUserID:   &ownerID,
	}, "admin@example.com", "test")
	require.NoError(t, err)
	require.Equal(t, domain.QualitySealUnverified, app.QualitySealStatus)

	// Set individual interval to 30 days for this asset.
	interval := 30
	app, err = repo.SetQualitySealInterval(ctx, app.ID, &interval, "admin@example.com")
	require.NoError(t, err)
	require.Equal(t, 30, app.QualitySealEffectiveIntervalDays)

	// Non-owner non-admin cannot confirm.
	_, err = repo.ConfirmQualitySeal(ctx, app.ID, "other-user", false, "other@example.com")
	require.ErrorIs(t, err, domain.ErrForbidden)

	// Owner confirms the quality seal.
	confirmed, err := repo.ConfirmQualitySeal(ctx, app.ID, owner.ID, false, owner.Email)
	require.NoError(t, err)
	require.Equal(t, domain.QualitySealValid, confirmed.QualitySealStatus)
	require.NotNil(t, confirmed.QualitySealExpiresAt)
	require.False(t, confirmed.QualitySealExpiringSoon)

	mailer := &mockMailer{}

	// 10 days after confirmation (20 days left > 14d lead) -> no reminder, no expiration.
	t10 := confirmed.QualitySealConfirmedAt.Add(10 * 24 * time.Hour)
	exp, rem, err := qualityseal.RunOnce(ctx, logger, repo, mailer, "https://panopticore.local", t10)
	require.NoError(t, err)
	require.Equal(t, 0, exp)
	require.Equal(t, 0, rem)
	require.Empty(t, mailer.sent)

	// 17 days after confirmation (13 days left <= 14d lead) -> 1 reminder email sent.
	t17 := confirmed.QualitySealConfirmedAt.Add(17 * 24 * time.Hour)
	exp, rem, err = qualityseal.RunOnce(ctx, logger, repo, mailer, "https://panopticore.local", t17)
	require.NoError(t, err)
	require.Equal(t, 0, exp)
	require.Equal(t, 1, rem)
	require.Len(t, mailer.sent, 1)
	require.Equal(t, "owner@example.com", mailer.sent[0].To)
	require.Contains(t, mailer.sent[0].Subject, "Order Service")
	require.Contains(t, mailer.sent[0].Body, "https://panopticore.local/components/"+string(app.ID)+"?action=confirm-seal")

	// Running again 1 day later in the same cycle -> no duplicate reminder.
	t18 := confirmed.QualitySealConfirmedAt.Add(18 * 24 * time.Hour)
	exp, rem, err = qualityseal.RunOnce(ctx, logger, repo, mailer, "https://panopticore.local", t18)
	require.NoError(t, err)
	require.Equal(t, 0, exp)
	require.Equal(t, 0, rem)
	require.Len(t, mailer.sent, 1)

	// 31 days after confirmation -> seal expires and transitions to broken.
	t31 := confirmed.QualitySealConfirmedAt.Add(31 * 24 * time.Hour)
	exp, rem, err = qualityseal.RunOnce(ctx, logger, repo, mailer, "https://panopticore.local", t31)
	require.NoError(t, err)
	require.Equal(t, 1, exp)
	require.Equal(t, 0, rem)

	reloaded, err := repo.GetComponent(ctx, app.ID)
	require.NoError(t, err)
	require.Equal(t, domain.QualitySealBroken, reloaded.QualitySealStatus)
}
