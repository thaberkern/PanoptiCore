package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

const userSelectCols = `id, email, display_name, password_hash, roles, is_active, must_change_password,
	temp_password_expires_at, session_version, last_login_at, created_at, updated_at`

// highestRoleSQL mirrors domain.HighestRole.
const highestRoleSQL = `CASE
	WHEN 'Admin' = ANY(roles) THEN 'Admin'
	WHEN 'Architect' = ANY(roles) THEN 'Architect'
	WHEN 'Contributor' = ANY(roles) THEN 'Contributor'
	WHEN 'Viewer' = ANY(roles) THEN 'Viewer'
	ELSE '' END`

// statusSQL mirrors domain.User.Status.
const statusSQL = `CASE
	WHEN NOT is_active THEN 'inactive'
	WHEN must_change_password THEN 'password_pending'
	ELSE 'active' END`

const pgUniqueViolation = "23505"

// userScanTargets returns the scan destinations for userSelectCols and a function that completes the user.
func userScanTargets(u *domain.User) ([]any, func()) {
	var (
		id    string
		roles []string
	)
	targets := []any{
		&id, &u.Email, &u.DisplayName, &u.PasswordHash, &roles, &u.IsActive, &u.MustChangePassword,
		&u.TempPasswordExpiresAt, &u.SessionVersion, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt,
	}
	return targets, func() {
		u.ID = domain.UserID(id)
		u.Roles = make([]domain.Role, len(roles))
		for i, r := range roles {
			u.Roles[i] = domain.Role(r)
		}
	}
}

func (s *PostgresStore) scanUser(row pgx.Row) (domain.User, error) {
	var u domain.User
	targets, finish := userScanTargets(&u)
	if err := row.Scan(targets...); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, domain.ErrNotFound
		}
		return domain.User{}, fmt.Errorf("scanning user: %w", err)
	}
	finish()
	return u, nil
}

func (s *PostgresStore) CreateUser(ctx context.Context, user domain.User) (domain.User, error) {
	if user.ID == "" {
		user.ID = domain.UserID(uuid.NewString())
	}
	created, err := s.scanUser(s.pool.QueryRow(ctx, `
		INSERT INTO users (id, email, display_name, password_hash, roles, must_change_password, temp_password_expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING `+userSelectCols,
		string(user.ID), strings.ToLower(strings.TrimSpace(user.Email)), user.DisplayName, user.PasswordHash,
		roleStrings(user.Roles), user.MustChangePassword, user.TempPasswordExpiresAt))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
		return domain.User{}, domain.ErrEmailTaken
	}
	return created, err
}

func (s *PostgresStore) ListManagedUsers(ctx context.Context, filter domain.UserFilter) ([]domain.ManagedUser, int, error) {
	where := `($1 = '' OR display_name ILIKE '%' || $1 || '%' OR email ILIKE '%' || $1 || '%')
		AND ($2 = '' OR ` + highestRoleSQL + ` = $2)
		AND ($3 = '' OR ` + statusSQL + ` = $3)`
	args := []any{strings.TrimSpace(filter.Query), string(filter.Role), string(filter.Status)}

	var total int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting users: %w", err)
	}
	limit, offset := normalizeUserPage(filter.Limit, filter.Offset)
	rows, err := s.pool.Query(ctx, `
		SELECT `+userSelectCols+`,
		       (SELECT COUNT(*) FROM components c WHERE c.owner_user_id = users.id AND c.deleted_at IS NULL)
		FROM users WHERE `+where+`
		ORDER BY LOWER(display_name), email
		LIMIT $4 OFFSET $5`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("listing managed users: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ManagedUser, 0)
	for rows.Next() {
		var mu domain.ManagedUser
		targets, finish := userScanTargets(&mu.User)
		if err := rows.Scan(append(targets, &mu.OwnedComponents)...); err != nil {
			return nil, 0, fmt.Errorf("scanning managed user: %w", err)
		}
		finish()
		out = append(out, mu)
	}
	return out, total, rows.Err()
}

// inUserTx runs fn in a transaction. With guardAdmin, it first locks all active admins and fails
// with ErrLastAdmin if id is the only one, so parallel requests cannot remove the last two admins.
func (s *PostgresStore) inUserTx(ctx context.Context, id domain.UserID, guardAdmin bool, fn func(tx pgx.Tx) (domain.User, error)) (domain.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.User{}, fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if guardAdmin {
		rows, err := tx.Query(ctx, `
			SELECT id::text FROM users WHERE is_active AND 'Admin' = ANY(roles) ORDER BY id FOR UPDATE`)
		if err != nil {
			return domain.User{}, fmt.Errorf("locking admins: %w", err)
		}
		admins, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return domain.User{}, fmt.Errorf("locking admins: %w", err)
		}
		if len(admins) == 1 && admins[0] == string(id) {
			return domain.User{}, domain.ErrLastAdmin
		}
	}
	user, err := fn(tx)
	if err != nil {
		return domain.User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.User{}, fmt.Errorf("committing user change: %w", err)
	}
	return user, nil
}

func (s *PostgresStore) UpdateUserProfile(ctx context.Context, id domain.UserID, displayName string, role domain.Role) (domain.User, error) {
	return s.inUserTx(ctx, id, role != domain.RoleAdmin, func(tx pgx.Tx) (domain.User, error) {
		return s.scanUser(tx.QueryRow(ctx, `
			UPDATE users SET display_name = $2, roles = $3, updated_at = NOW()
			WHERE id = $1 RETURNING `+userSelectCols, string(id), displayName, []string{string(role)}))
	})
}

func (s *PostgresStore) SetUserPassword(ctx context.Context, id domain.UserID, upd domain.PasswordUpdate) (domain.User, error) {
	return s.inUserTx(ctx, id, false, func(tx pgx.Tx) (domain.User, error) {
		user, err := s.scanUser(tx.QueryRow(ctx, `
			UPDATE users
			SET password_hash = $2, must_change_password = $3, temp_password_expires_at = $4,
			    is_active = is_active OR $5, session_version = session_version + 1, updated_at = NOW()
			WHERE id = $1 RETURNING `+userSelectCols,
			string(id), upd.Hash, upd.TempExpiresAt != nil, upd.TempExpiresAt, upd.Activate))
		if err != nil || !upd.RevokeTokens {
			return user, err
		}
		return user, revokeUserTokens(ctx, tx, id)
	})
}

func (s *PostgresStore) DeactivateUser(ctx context.Context, id domain.UserID) (domain.User, error) {
	return s.inUserTx(ctx, id, true, func(tx pgx.Tx) (domain.User, error) {
		user, err := s.scanUser(tx.QueryRow(ctx, `
			UPDATE users SET is_active = FALSE, session_version = session_version + 1, updated_at = NOW()
			WHERE id = $1 RETURNING `+userSelectCols, string(id)))
		if err != nil {
			return user, err
		}
		return user, revokeUserTokens(ctx, tx, id)
	})
}

func (s *PostgresStore) RecordUserLogin(ctx context.Context, id domain.UserID, at time.Time) error {
	if _, err := s.pool.Exec(ctx, `UPDATE users SET last_login_at = $2 WHERE id = $1`, string(id), at); err != nil {
		return fmt.Errorf("recording login: %w", err)
	}
	return nil
}

func revokeUserTokens(ctx context.Context, tx pgx.Tx, id domain.UserID) error {
	if _, err := tx.Exec(ctx, `
		UPDATE api_tokens SET revoked_at = NOW() WHERE owner_user_id = $1 AND revoked_at IS NULL`, string(id)); err != nil {
		return fmt.Errorf("revoking api tokens: %w", err)
	}
	return nil
}

// checkAssignable rejects unknown and inactive users as new assignees.
func (s *PostgresStore) checkAssignable(ctx context.Context, field string, id domain.UserID) error {
	if _, err := uuid.Parse(string(id)); err != nil {
		return fmt.Errorf("%w: %s not found", domain.ErrValidation, field)
	}
	u, err := s.GetUserByID(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return fmt.Errorf("%w: %s not found", domain.ErrValidation, field)
	}
	if err != nil {
		return err
	}
	if !u.IsActive {
		return fmt.Errorf("%w: %s refers to an inactive user", domain.ErrValidation, field)
	}
	return nil
}

func roleStrings(roles []domain.Role) []string {
	out := make([]string, len(roles))
	for i, r := range roles {
		out[i] = string(r)
	}
	return out
}
