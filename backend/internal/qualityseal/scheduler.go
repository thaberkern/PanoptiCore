package qualityseal

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/panopticore/panopticore/backend/internal/mail"
	"github.com/panopticore/panopticore/backend/internal/store"
)

// RunOnce expires overdue Quality Seals and sends 14-day advance reminder emails to Owners.
func RunOnce(ctx context.Context, logger *slog.Logger, repo store.Repository, mailer mail.Mailer, appBaseURL string, now time.Time) (expiredCount int, remindedCount int, err error) {
	expired, err := repo.ProcessQualitySealExpirations(ctx, now)
	if err != nil {
		return 0, 0, fmt.Errorf("processing quality seal expirations: %w", err)
	}
	expiredCount = len(expired)
	if expiredCount > 0 && logger != nil {
		logger.InfoContext(ctx, "quality seals expired", slog.Int("count", expiredCount))
	}

	due, err := repo.ListQualitySealRemindersDue(ctx, now)
	if err != nil {
		return expiredCount, 0, fmt.Errorf("listing quality seal reminders: %w", err)
	}

	baseURL := strings.TrimRight(strings.TrimSpace(appBaseURL), "/")
	if baseURL == "" {
		baseURL = "http://localhost:5173"
	}

	for _, comp := range due {
		if comp.OwnerUser == nil || comp.OwnerUser.Inactive || strings.TrimSpace(comp.OwnerUser.Email) == "" || comp.QualitySealExpiresAt == nil {
			continue
		}
		factSheetURL := fmt.Sprintf("%s/components/%s?action=confirm-seal", baseURL, comp.ID)
		expiresStr := comp.QualitySealExpiresAt.UTC().Format("2006-01-02")
		subject := fmt.Sprintf("[PanoptiCore] Quality Seal expiring soon: %s (%s)", comp.Name, comp.Type)
		body := fmt.Sprintf(
			"Hello %s,\n\n"+
				"The Quality Seal for the %s \"%s\" will expire on %s.\n\n"+
				"Please review the Fact Sheet in PanoptiCore to verify that all data is accurate and up to date, and confirm the Quality Seal:\n"+
				"%s\n\n"+
				"If not confirmed before %s, the Quality Seal will automatically break.\n\n"+
				"Best regards,\nPanoptiCore Governance",
			comp.OwnerUser.DisplayName,
			comp.Type,
			comp.Name,
			expiresStr,
			factSheetURL,
			expiresStr,
		)

		if sendErr := mailer.Send(ctx, mail.Message{
			To:      comp.OwnerUser.Email,
			Subject: subject,
			Body:    body,
		}); sendErr != nil {
			if logger != nil {
				logger.WarnContext(ctx, "failed sending quality seal reminder email",
					slog.String("component_id", string(comp.ID)),
					slog.String("owner_email", comp.OwnerUser.Email),
					slog.String("error", sendErr.Error()),
				)
			}
			continue
		}

		if markErr := repo.MarkQualitySealReminderSent(ctx, comp.ID, now); markErr != nil {
			if logger != nil {
				logger.WarnContext(ctx, "failed marking quality seal reminder sent",
					slog.String("component_id", string(comp.ID)),
					slog.String("error", markErr.Error()),
				)
			}
			continue
		}
		remindedCount++
	}

	return expiredCount, remindedCount, nil
}

// StartScheduler runs the periodic Quality Seal expiration & email reminder worker until ctx is cancelled.
func StartScheduler(ctx context.Context, logger *slog.Logger, repo store.Repository, mailer mail.Mailer, appBaseURL string, interval time.Duration) {
	if interval <= 0 {
		return
	}
	go func() {
		if _, _, err := RunOnce(ctx, logger, repo, mailer, appBaseURL, time.Now().UTC()); err != nil && logger != nil {
			logger.WarnContext(ctx, "initial quality seal check failed", slog.String("error", err.Error()))
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, _, err := RunOnce(ctx, logger, repo, mailer, appBaseURL, time.Now().UTC()); err != nil && logger != nil {
					logger.WarnContext(ctx, "periodic quality seal check failed", slog.String("error", err.Error()))
				}
			}
		}
	}()
}
