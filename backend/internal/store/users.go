package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/domain"
)

func normalizeUserPage(limit, offset int) (int, int) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return limit, max(offset, 0)
}

func hasActiveAdmin(ctx context.Context, repo Repository) (bool, error) {
	users, err := repo.ListUsers(ctx)
	if err != nil {
		return false, err
	}
	for _, u := range users {
		if u.IsActive && u.Role() == domain.RoleAdmin {
			return true, nil
		}
	}
	return false, nil
}

// ResetAdmin issues a one-time password for an existing admin and reactivates the account.
// It is the recovery path for operators when nobody can sign in anymore.
func ResetAdmin(ctx context.Context, repo Repository, email string) (string, error) {
	user, err := repo.GetUserByEmail(ctx, email)
	if errors.Is(err, domain.ErrNotFound) {
		return "", fmt.Errorf("%w: no user with this email address", domain.ErrNotFound)
	}
	if err != nil {
		return "", err
	}
	if user.Role() != domain.RoleAdmin {
		return "", fmt.Errorf("%w: user is not an admin", domain.ErrValidation)
	}
	password, upd, err := auth.NewOneTimePassword(time.Now().UTC())
	if err != nil {
		return "", err
	}
	upd.Activate = true
	if _, err := repo.SetUserPassword(ctx, user.ID, upd); err != nil {
		return "", err
	}
	return password, nil
}
