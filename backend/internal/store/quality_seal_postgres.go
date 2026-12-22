package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

const componentSelectCols = `id, type, element_type_id, parent_id, name, description, lifecycle_phase, lifecycle_dates, owner_team_id, owner_user_id, quality_seal_status, quality_seal_interval_days, quality_seal_confirmed_at, quality_seal_confirmed_by, quality_seal_expires_at, quality_seal_reminder_sent_at, tags, attributes, version, deleted_at, created_at, updated_at`

func nullableUserID(id *domain.UserID) *string {
	if id == nil || *id == "" {
		return nil
	}
	s := string(*id)
	return &s
}

func (s *PostgresStore) enrichComponents(ctx context.Context, items []domain.Component) {
	if len(items) == 0 {
		return
	}
	settings, err := s.GetQualitySealSettings(ctx)
	if err != nil {
		settings = domain.QualitySealSettings{DefaultIntervalDays: 180, ReminderLeadDays: 14}
	}
	if settings.DefaultIntervalDays <= 0 {
		settings.DefaultIntervalDays = 180
	}

	userIDSet := make(map[string]struct{})
	for _, c := range items {
		if c.OwnerUserID != nil && *c.OwnerUserID != "" {
			userIDSet[string(*c.OwnerUserID)] = struct{}{}
		}
		if c.QualitySealConfirmedBy != nil && *c.QualitySealConfirmedBy != "" {
			userIDSet[string(*c.QualitySealConfirmedBy)] = struct{}{}
		}
	}

	usersByID := make(map[domain.UserID]domain.UserSummary)
	if len(userIDSet) > 0 {
		ids := make([]string, 0, len(userIDSet))
		for id := range userIDSet {
			ids = append(ids, id)
		}
		rows, qErr := s.pool.Query(ctx, `SELECT id::text, display_name, email, NOT is_active FROM users WHERE id = ANY($1::uuid[])`, ids)
		if qErr == nil {
			defer rows.Close()
			for rows.Next() {
				var uid, name, email string
				var inactive bool
				if scanErr := rows.Scan(&uid, &name, &email, &inactive); scanErr == nil {
					u := domain.UserSummary{
						ID:          domain.UserID(uid),
						DisplayName: name,
						Email:       email,
						Inactive:    inactive,
					}
					usersByID[u.ID] = u
				}
			}
		}
	}

	teamNames := s.ownerTeamNames(ctx, items)
	now := time.Now().UTC()
	lead := time.Duration(settings.ReminderLeadDays) * 24 * time.Hour
	for i := range items {
		c := &items[i]
		if c.OwnerTeamID != nil {
			c.OwnerTeamName = teamNames[*c.OwnerTeamID]
		}
		if c.OwnerUserID != nil {
			if u, ok := usersByID[*c.OwnerUserID]; ok {
				uCopy := u
				c.OwnerUser = &uCopy
			}
		}
		if c.QualitySealConfirmedBy != nil {
			if u, ok := usersByID[*c.QualitySealConfirmedBy]; ok {
				uCopy := u
				c.QualitySealConfirmedByUser = &uCopy
			}
		}
		if !domain.IsQualitySealEligible(c.Type) {
			c.QualitySealStatus = ""
			c.QualitySealExpiringSoon = false
			continue
		}
		if c.QualitySealStatus == "" {
			c.QualitySealStatus = domain.QualitySealUnverified
		}
		c.QualitySealEffectiveIntervalDays = resolveEffectiveInterval(*c, settings)

		if c.QualitySealStatus == domain.QualitySealValid && c.QualitySealExpiresAt != nil {
			if !c.QualitySealExpiresAt.After(now) {
				c.QualitySealStatus = domain.QualitySealBroken
				c.QualitySealExpiringSoon = false
			} else if lead >= 0 && !c.QualitySealExpiresAt.After(now.Add(lead)) {
				c.QualitySealExpiringSoon = true
			}
		}
	}
}

func (s *PostgresStore) SearchUsers(ctx context.Context, query string, limit, offset int) ([]domain.User, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	q := strings.TrimSpace(query)
	var total int
	var rows pgx.Rows
	var err error
	if q != "" {
		like := "%" + q + "%"
		if err = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE is_active AND (display_name ILIKE $1 OR email ILIKE $1)`, like).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("counting users: %w", err)
		}
		rows, err = s.pool.Query(ctx, `
			SELECT `+userSelectCols+`
			FROM users
			WHERE is_active AND (display_name ILIKE $1 OR email ILIKE $1)
			ORDER BY LOWER(display_name) ASC
			LIMIT $2 OFFSET $3
		`, like, limit, offset)
	} else {
		if err = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE is_active`).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("counting users: %w", err)
		}
		rows, err = s.pool.Query(ctx, `
			SELECT `+userSelectCols+`
			FROM users
			WHERE is_active
			ORDER BY LOWER(display_name) ASC
			LIMIT $1 OFFSET $2
		`, limit, offset)
	}
	if err != nil {
		return nil, 0, fmt.Errorf("searching users: %w", err)
	}
	defer rows.Close()

	out := make([]domain.User, 0)
	for rows.Next() {
		u, scanErr := s.scanUser(rows)
		if scanErr != nil {
			return nil, 0, scanErr
		}
		out = append(out, u)
	}
	return out, total, nil
}

func (s *PostgresStore) GetQualitySealSettings(ctx context.Context) (domain.QualitySealSettings, error) {
	var cfg domain.QualitySealSettings
	err := s.pool.QueryRow(ctx, `
		SELECT default_interval_days, reminder_lead_days, updated_by, updated_at
		FROM quality_seal_settings
		WHERE id = 1
	`).Scan(&cfg.DefaultIntervalDays, &cfg.ReminderLeadDays, &cfg.UpdatedBy, &cfg.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			cfg = domain.QualitySealSettings{DefaultIntervalDays: 180, ReminderLeadDays: 14, UpdatedAt: time.Now().UTC()}
		} else {
			return domain.QualitySealSettings{}, fmt.Errorf("loading quality seal settings: %w", err)
		}
	}
	cfg.TypeIntervals = []domain.QualitySealTypeInterval{}
	rows, qErr := s.pool.Query(ctx, `
		SELECT meta_type_key, capability_level_number, interval_days
		FROM quality_seal_type_intervals
		ORDER BY meta_type_key ASC, COALESCE(capability_level_number, 0) ASC
	`)
	if qErr == nil {
		defer rows.Close()
		for rows.Next() {
			var ti domain.QualitySealTypeInterval
			if scanErr := rows.Scan(&ti.MetaTypeKey, &ti.CapabilityLevelNumber, &ti.IntervalDays); scanErr == nil {
				cfg.TypeIntervals = append(cfg.TypeIntervals, ti)
			}
		}
	}
	return cfg, nil
}

func (s *PostgresStore) UpdateQualitySealSettings(ctx context.Context, settings domain.QualitySealSettings) (domain.QualitySealSettings, error) {
	if settings.DefaultIntervalDays <= 0 {
		return domain.QualitySealSettings{}, fmt.Errorf("%w: default_interval_days must be greater than 0", domain.ErrValidation)
	}
	if settings.ReminderLeadDays < 0 {
		return domain.QualitySealSettings{}, fmt.Errorf("%w: reminder_lead_days must be >= 0", domain.ErrValidation)
	}
	validated, valErr := validateTypeIntervals(settings.TypeIntervals)
	if valErr != nil {
		return domain.QualitySealSettings{}, valErr
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.QualitySealSettings{}, fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var out domain.QualitySealSettings
	err = tx.QueryRow(ctx, `
		INSERT INTO quality_seal_settings (id, default_interval_days, reminder_lead_days, updated_by, updated_at)
		VALUES (1, $1, $2, $3, NOW())
		ON CONFLICT (id) DO UPDATE SET
			default_interval_days = EXCLUDED.default_interval_days,
			reminder_lead_days = EXCLUDED.reminder_lead_days,
			updated_by = EXCLUDED.updated_by,
			updated_at = NOW()
		RETURNING default_interval_days, reminder_lead_days, updated_by, updated_at
	`, settings.DefaultIntervalDays, settings.ReminderLeadDays, settings.UpdatedBy).Scan(
		&out.DefaultIntervalDays, &out.ReminderLeadDays, &out.UpdatedBy, &out.UpdatedAt,
	)
	if err != nil {
		return domain.QualitySealSettings{}, fmt.Errorf("updating quality seal settings: %w", err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM quality_seal_type_intervals`); err != nil {
		return domain.QualitySealSettings{}, fmt.Errorf("clearing type intervals: %w", err)
	}
	for _, ti := range validated {
		if _, err := tx.Exec(ctx, `
			INSERT INTO quality_seal_type_intervals (id, meta_type_key, capability_level_number, interval_days, updated_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, NOW())
		`, uuid.NewString(), ti.MetaTypeKey, ti.CapabilityLevelNumber, ti.IntervalDays, settings.UpdatedBy); err != nil {
			return domain.QualitySealSettings{}, fmt.Errorf("inserting type interval: %w", err)
		}
	}
	out.TypeIntervals = validated

	if err := tx.Commit(ctx); err != nil {
		return domain.QualitySealSettings{}, fmt.Errorf("committing quality seal settings: %w", err)
	}
	return out, nil
}

func (s *PostgresStore) ListQualitySealAssets(ctx context.Context, filter domain.QualitySealAssetFilter) (domain.ComponentPage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+componentSelectCols+`
		FROM components
		WHERE deleted_at IS NULL AND type IN ('Capability', 'Product', 'Application', 'SoftwareComponent', 'MicroComponent', 'Domain', 'Team', 'DataObject', 'Service', 'BusinessFunction')
		ORDER BY LOWER(name) ASC
	`)
	if err != nil {
		return domain.ComponentPage{}, fmt.Errorf("listing quality seal assets: %w", err)
	}
	defer rows.Close()

	all := make([]domain.Component, 0)
	for rows.Next() {
		c, scanErr := scanComponent(rows)
		if scanErr != nil {
			return domain.ComponentPage{}, scanErr
		}
		all = append(all, c)
	}
	s.enrichComponents(ctx, all)

	q := strings.ToLower(strings.TrimSpace(filter.Query))
	matched := make([]domain.Component, 0, len(all))
	for _, c := range all {
		if filter.Type != "" && c.Type != filter.Type {
			continue
		}
		if filter.Status != "" {
			switch filter.Status {
			case "expiring_soon":
				if !c.QualitySealExpiringSoon {
					continue
				}
			default:
				if string(c.QualitySealStatus) != filter.Status {
					continue
				}
			}
		}
		if q != "" {
			ownerStr := ""
			if c.OwnerUser != nil {
				ownerStr = c.OwnerUser.DisplayName + " " + c.OwnerUser.Email
			}
			if !strings.Contains(strings.ToLower(c.Name+" "+c.Type+" "+ownerStr), q) {
				continue
			}
		}
		matched = append(matched, c)
	}
	return SliceComponentPage(matched, "", filter.Limit, filter.Offset), nil
}

func (s *PostgresStore) ConfirmQualitySeal(ctx context.Context, id domain.ComponentID, actorID domain.UserID, isAdmin bool, changedBy string) (domain.Component, error) {
	settings, err := s.GetQualitySealSettings(ctx)
	if err != nil {
		return domain.Component{}, err
	}
	if settings.DefaultIntervalDays <= 0 {
		settings.DefaultIntervalDays = 180
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Component{}, fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row := tx.QueryRow(ctx, `SELECT `+componentSelectCols+` FROM components WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, string(id))
	existing, err := scanComponent(row)
	if err != nil {
		return domain.Component{}, err
	}
	if !domain.IsQualitySealEligible(existing.Type) {
		return domain.Component{}, fmt.Errorf("%w: quality seal is only supported on Application and higher asset types", domain.ErrValidation)
	}
	if existing.OwnerUserID == nil || *existing.OwnerUserID == "" {
		return domain.Component{}, fmt.Errorf("%w: an owner must be assigned before confirming the quality seal", domain.ErrValidation)
	}
	if !isAdmin && *existing.OwnerUserID != actorID {
		return domain.Component{}, fmt.Errorf("%w: only the assigned owner or an admin can confirm the quality seal", domain.ErrForbidden)
	}

	interval := resolveEffectiveInterval(existing, settings)
	now := time.Now().UTC()
	expiresAt := now.Add(time.Duration(interval) * 24 * time.Hour)

	updRow := tx.QueryRow(ctx, `
		UPDATE components
		SET quality_seal_status = 'valid',
		    quality_seal_confirmed_at = $2,
		    quality_seal_confirmed_by = $3,
		    quality_seal_expires_at = $4,
		    quality_seal_reminder_sent_at = NULL,
		    version = version + 1,
		    updated_at = $2
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING `+componentSelectCols,
		string(id), now, string(actorID), expiresAt,
	)
	updated, err := scanComponent(updRow)
	if err != nil {
		return domain.Component{}, err
	}

	snapJSON, _ := json.Marshal(updated)
	if _, err := tx.Exec(ctx, `
		INSERT INTO component_versions (entity_id, version, snapshot, changed_by, change_reason)
		VALUES ($1, $2, $3, $4, $5)
	`, string(updated.ID), updated.Version, snapJSON, changedBy, "Quality seal confirmed"); err != nil {
		return domain.Component{}, fmt.Errorf("writing component version: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Component{}, fmt.Errorf("committing quality seal confirm: %w", err)
	}
	items := []domain.Component{updated}
	s.enrichComponents(ctx, items)
	return items[0], nil
}

func (s *PostgresStore) SetQualitySealInterval(ctx context.Context, id domain.ComponentID, intervalDays *int, changedBy string) (domain.Component, error) {
	if intervalDays != nil && *intervalDays <= 0 {
		return domain.Component{}, fmt.Errorf("%w: interval_days must be greater than 0", domain.ErrValidation)
	}
	settings, err := s.GetQualitySealSettings(ctx)
	if err != nil {
		return domain.Component{}, err
	}
	if settings.DefaultIntervalDays <= 0 {
		settings.DefaultIntervalDays = 180
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Component{}, fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row := tx.QueryRow(ctx, `SELECT `+componentSelectCols+` FROM components WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`, string(id))
	existing, err := scanComponent(row)
	if err != nil {
		return domain.Component{}, err
	}
	if !domain.IsQualitySealEligible(existing.Type) {
		return domain.Component{}, fmt.Errorf("%w: quality seal is only supported on Application and higher asset types", domain.ErrValidation)
	}

	existing.QualitySealIntervalDays = intervalDays
	effective := resolveEffectiveInterval(existing, settings)

	now := time.Now().UTC()
	newStatus := existing.QualitySealStatus
	newExpires := existing.QualitySealExpiresAt
	if existing.QualitySealConfirmedAt != nil {
		exp := existing.QualitySealConfirmedAt.Add(time.Duration(effective) * 24 * time.Hour)
		newExpires = &exp
		if newStatus == domain.QualitySealValid && !exp.After(now) {
			newStatus = domain.QualitySealBroken
		}
	}

	updRow := tx.QueryRow(ctx, `
		UPDATE components
		SET quality_seal_interval_days = $2,
		    quality_seal_status = $3,
		    quality_seal_expires_at = $4,
		    version = version + 1,
		    updated_at = $5
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING `+componentSelectCols,
		string(id), intervalDays, string(newStatus), newExpires, now,
	)
	updated, err := scanComponent(updRow)
	if err != nil {
		return domain.Component{}, err
	}

	snapJSON, _ := json.Marshal(updated)
	if _, err := tx.Exec(ctx, `
		INSERT INTO component_versions (entity_id, version, snapshot, changed_by, change_reason)
		VALUES ($1, $2, $3, $4, $5)
	`, string(updated.ID), updated.Version, snapJSON, changedBy, "Quality seal interval updated"); err != nil {
		return domain.Component{}, fmt.Errorf("writing component version: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Component{}, fmt.Errorf("committing quality seal interval: %w", err)
	}
	items := []domain.Component{updated}
	s.enrichComponents(ctx, items)
	return items[0], nil
}

func (s *PostgresStore) ProcessQualitySealExpirations(ctx context.Context, now time.Time) ([]domain.Component, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		UPDATE components
		SET quality_seal_status = 'broken',
		    version = version + 1,
		    updated_at = $1
		WHERE deleted_at IS NULL
		  AND type IN ('Capability', 'Product', 'Application', 'SoftwareComponent', 'MicroComponent', 'Domain', 'Team', 'DataObject', 'Service', 'BusinessFunction')
		  AND quality_seal_status = 'valid'
		  AND quality_seal_expires_at IS NOT NULL
		  AND quality_seal_expires_at <= $1
		RETURNING `+componentSelectCols, now)
	if err != nil {
		return nil, fmt.Errorf("expiring quality seals: %w", err)
	}
	defer rows.Close()

	expired := make([]domain.Component, 0)
	for rows.Next() {
		c, scanErr := scanComponent(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		expired = append(expired, c)
	}
	rows.Close()

	for _, c := range expired {
		snapJSON, _ := json.Marshal(c)
		if _, err := tx.Exec(ctx, `
			INSERT INTO component_versions (entity_id, version, snapshot, changed_by, change_reason)
			VALUES ($1, $2, $3, $4, $5)
		`, string(c.ID), c.Version, snapJSON, "system:quality-seal-scheduler", "Quality seal expired"); err != nil {
			return nil, fmt.Errorf("writing component version: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("committing quality seal expirations: %w", err)
	}
	s.enrichComponents(ctx, expired)
	return expired, nil
}

func (s *PostgresStore) ListQualitySealRemindersDue(ctx context.Context, now time.Time) ([]domain.Component, error) {
	settings, err := s.GetQualitySealSettings(ctx)
	if err != nil {
		return nil, err
	}
	cutoff := now.Add(time.Duration(settings.ReminderLeadDays) * 24 * time.Hour)
	rows, err := s.pool.Query(ctx, `
		SELECT `+componentSelectCols+`
		FROM components
		WHERE deleted_at IS NULL
		  AND type IN ('Capability', 'Product', 'Application', 'SoftwareComponent', 'MicroComponent', 'Domain', 'Team', 'DataObject', 'Service', 'BusinessFunction')
		  AND quality_seal_status = 'valid'
		  AND owner_user_id IS NOT NULL
		  AND quality_seal_reminder_sent_at IS NULL
		  AND quality_seal_expires_at IS NOT NULL
		  AND quality_seal_expires_at > $1
		  AND quality_seal_expires_at <= $2
	`, now, cutoff)
	if err != nil {
		return nil, fmt.Errorf("listing quality seal reminders due: %w", err)
	}
	defer rows.Close()

	due := make([]domain.Component, 0)
	for rows.Next() {
		c, scanErr := scanComponent(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		due = append(due, c)
	}
	s.enrichComponents(ctx, due)
	return due, nil
}

func (s *PostgresStore) MarkQualitySealReminderSent(ctx context.Context, id domain.ComponentID, sentAt time.Time) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE components
		SET quality_seal_reminder_sent_at = $2
		WHERE id = $1 AND deleted_at IS NULL
	`, string(id), sentAt.UTC())
	if err != nil {
		return fmt.Errorf("marking reminder sent: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}
