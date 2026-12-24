package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/migrations"
)

// PostgresStore implements Repository backed by PostgreSQL 16 via pgxpool.
type PostgresStore struct {
	// pool is a transaction inside InTx.
	pool pgDB
}

// NewPostgresStore connects to PostgreSQL with tuned pgxpool limits and applies embedded SQL migrations.
func NewPostgresStore(ctx context.Context, databaseURL string) (*PostgresStore, error) {
	poolCfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parsing pgx pool config: %w", err)
	}
	maxConns := int32(25)
	if raw := strings.TrimSpace(os.Getenv("DB_MAX_CONNS")); raw != "" {
		if parsed, pErr := strconv.Atoi(raw); pErr == nil && parsed > 0 {
			maxConns = int32(parsed)
		}
	}
	poolCfg.MaxConns = maxConns
	poolCfg.MinConns = 5
	poolCfg.MaxConnLifetime = 30 * time.Minute
	poolCfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("creating pgx pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pinging postgres: %w", err)
	}

	s := &PostgresStore{pool: pool}
	if err := s.migrate(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("running migrations: %w", err)
	}
	return s, nil
}

// Close closes the underlying connection pool.
func (s *PostgresStore) Close() {
	if pool, ok := s.pool.(*pgxpool.Pool); ok {
		pool.Close()
	}
}

func (s *PostgresStore) migrate(ctx context.Context) error {
	entries, err := fs.Glob(migrations.FS, "*.up.sql")
	if err != nil {
		return fmt.Errorf("listing up migrations: %w", err)
	}
	// Instances that start at the same time migrate one after the other.
	lock, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("starting migration lock: %w", err)
	}
	defer func() { _ = lock.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := lock.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('panopticore-migrations'))`); err != nil {
		return fmt.Errorf("locking migrations: %w", err)
	}
	sort.Strings(entries)
	for _, name := range entries {
		sqlBytes, readErr := migrations.FS.ReadFile(name)
		if readErr != nil {
			return fmt.Errorf("reading %s: %w", name, readErr)
		}
		if _, execErr := s.pool.Exec(ctx, string(sqlBytes)); execErr != nil {
			return fmt.Errorf("executing %s: %w", name, execErr)
		}
	}
	return nil
}

func (s *PostgresStore) EnsureUser(ctx context.Context, user domain.User) error {
	roles := make([]string, len(user.Roles))
	for i, r := range user.Roles {
		roles[i] = string(r)
	}
	if user.ID == "" {
		user.ID = domain.UserID(uuid.NewString())
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO users (id, email, display_name, password_hash, roles)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (email) DO NOTHING
	`, string(user.ID), strings.ToLower(strings.TrimSpace(user.Email)), user.DisplayName, user.PasswordHash, roles)
	if err != nil {
		return fmt.Errorf("ensuring user: %w", err)
	}
	return nil
}

func (s *PostgresStore) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	return s.scanUser(s.pool.QueryRow(ctx, `
		SELECT `+userSelectCols+`
		FROM users WHERE email = $1
	`, strings.ToLower(strings.TrimSpace(email))))
}

func (s *PostgresStore) GetUserByID(ctx context.Context, id domain.UserID) (domain.User, error) {
	return s.scanUser(s.pool.QueryRow(ctx, `
		SELECT `+userSelectCols+`
		FROM users WHERE id = $1
	`, string(id)))
}

func (s *PostgresStore) ListUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+userSelectCols+`
		FROM users ORDER BY display_name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("listing users: %w", err)
	}
	defer rows.Close()

	out := make([]domain.User, 0)
	for rows.Next() {
		u, err := s.scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, nil
}

func (s *PostgresStore) ListSubscriptions(ctx context.Context, filter domain.SubscriptionFilter) ([]domain.Subscription, error) {
	where := []string{"1=1"}
	args := make([]any, 0, 3)
	idx := 1
	if filter.ComponentID != "" {
		where = append(where, fmt.Sprintf("component_id = $%d", idx))
		args = append(args, string(filter.ComponentID))
		idx++
	}
	if filter.UserID != "" {
		where = append(where, fmt.Sprintf("user_id = $%d", idx))
		args = append(args, string(filter.UserID))
		idx++
	}
	if filter.CapabilityLevelNumber > 0 {
		where = append(where, fmt.Sprintf("capability_level_number = $%d", idx))
		args = append(args, filter.CapabilityLevelNumber)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, component_id, capability_level_number, user_id, external_subject, user_email, user_display_name, role, created_at,
		       EXISTS(SELECT 1 FROM users u WHERE u.id = subscriptions.user_id AND NOT u.is_active)
		FROM subscriptions WHERE `+strings.Join(where, " AND ")+` ORDER BY created_at DESC
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("listing subscriptions: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Subscription, 0)
	for rows.Next() {
		sub, err := scanSubscription(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	return out, nil
}

func (s *PostgresStore) CreateSubscription(ctx context.Context, sub domain.Subscription) (domain.Subscription, error) {
	if (sub.ComponentID == nil || *sub.ComponentID == "") && sub.CapabilityLevelNumber == nil {
		return domain.Subscription{}, fmt.Errorf("%w: component_id or capability_level_number is required", domain.ErrValidation)
	}
	if sub.Role != domain.SubRoleResponsible && sub.Role != domain.SubRoleAccountable && sub.Role != domain.SubRoleObserver {
		return domain.Subscription{}, fmt.Errorf("%w: invalid subscription role %q", domain.ErrValidation, sub.Role)
	}
	if sub.UserID != nil && *sub.UserID != "" {
		if err := s.checkAssignable(ctx, "user_id", *sub.UserID); err != nil {
			return domain.Subscription{}, err
		}
		if u, err := s.GetUserByID(ctx, *sub.UserID); err == nil {
			sub.UserEmail = u.Email
			sub.UserDisplayName = u.DisplayName
		}
	}
	if sub.ID == "" {
		sub.ID = uuid.NewString()
	}
	var uid *string
	if sub.UserID != nil && *sub.UserID != "" {
		v := string(*sub.UserID)
		uid = &v
	}
	row := s.pool.QueryRow(ctx, `
		INSERT INTO subscriptions (id, component_id, capability_level_number, user_id, external_subject, user_email, user_display_name, role)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, component_id, capability_level_number, user_id, external_subject, user_email, user_display_name, role, created_at, FALSE
	`, sub.ID, nullableComponentID(sub.ComponentID), sub.CapabilityLevelNumber, uid, sub.ExternalSubject, sub.UserEmail, sub.UserDisplayName, string(sub.Role))
	return scanSubscription(row)
}

func (s *PostgresStore) DeleteSubscription(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM subscriptions WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting subscription: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func scanSubscription(row scannable) (domain.Subscription, error) {
	var (
		sub   domain.Subscription
		cid   *string
		uid   *string
		role  string
	)
	if err := row.Scan(&sub.ID, &cid, &sub.CapabilityLevelNumber, &uid, &sub.ExternalSubject, &sub.UserEmail, &sub.UserDisplayName, &role, &sub.CreatedAt, &sub.UserInactive); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Subscription{}, domain.ErrNotFound
		}
		return domain.Subscription{}, fmt.Errorf("scanning subscription: %w", err)
	}
	if cid != nil {
		c := domain.ComponentID(*cid)
		sub.ComponentID = &c
	}
	if uid != nil {
		u := domain.UserID(*uid)
		sub.UserID = &u
	}
	sub.Role = domain.SubscriptionRole(role)
	return sub, nil
}

func (s *PostgresStore) GetMetaModel(ctx context.Context) (domain.MetaModel, error) {
	var mm domain.MetaModel

	typeRows, err := s.pool.Query(ctx, `SELECT key, label, layer, description, schema FROM meta_types ORDER BY key`)
	if err != nil {
		return mm, fmt.Errorf("querying meta_types: %w", err)
	}
	defer typeRows.Close()

	for typeRows.Next() {
		var (
			t         domain.MetaType
			schemaRaw []byte
		)
		if err := typeRows.Scan(&t.Key, &t.Label, &t.Layer, &t.Description, &schemaRaw); err != nil {
			return mm, fmt.Errorf("scanning meta_type: %w", err)
		}
		if len(schemaRaw) > 0 {
			_ = json.Unmarshal(schemaRaw, &t.Schema)
		}
		mm.Types = append(mm.Types, t)
	}

	relRows, err := s.pool.Query(ctx, `SELECT key, label, source_types, target_types, description FROM meta_relation_types ORDER BY key`)
	if err != nil {
		return mm, fmt.Errorf("querying meta_relation_types: %w", err)
	}
	defer relRows.Close()

	for relRows.Next() {
		var rt domain.MetaRelationType
		if err := relRows.Scan(&rt.Key, &rt.Label, &rt.SourceTypes, &rt.TargetTypes, &rt.Description); err != nil {
			return mm, fmt.Errorf("scanning meta_relation_type: %w", err)
		}
		mm.RelationTypes = append(mm.RelationTypes, rt)
	}

	levels, err := s.ListCapabilityLevels(ctx)
	if err != nil {
		return mm, err
	}
	mm.CapabilityLevels = levels

	attrs, err := s.ListAttributes(ctx)
	if err != nil {
		return mm, err
	}
	mm.Attributes = attrs

	ets, err := s.ListElementTypes(ctx)
	if err != nil {
		return mm, err
	}
	mm.ElementTypes = ets

	sets, err := s.ListAttributeSets(ctx)
	if err != nil {
		return mm, err
	}
	mm.AttributeSets = sets

	return mm, nil
}

func (s *PostgresStore) ListCapabilityLevels(ctx context.Context) ([]domain.CapabilityLevel, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT level_number, name, description, color_token, created_at, updated_at
		FROM capability_levels ORDER BY level_number ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("listing capability levels: %w", err)
	}
	defer rows.Close()

	out := make([]domain.CapabilityLevel, 0)
	for rows.Next() {
		var l domain.CapabilityLevel
		if err := rows.Scan(&l.LevelNumber, &l.Name, &l.Description, &l.ColorToken, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning capability level: %w", err)
		}
		out = append(out, l)
	}
	return out, nil
}

func (s *PostgresStore) UpsertCapabilityLevel(ctx context.Context, lvl domain.CapabilityLevel) (domain.CapabilityLevel, error) {
	if lvl.LevelNumber < 1 {
		return domain.CapabilityLevel{}, fmt.Errorf("%w: level_number must be >= 1", domain.ErrValidation)
	}
	if strings.TrimSpace(lvl.Name) == "" {
		lvl.Name = fmt.Sprintf("Level %d", lvl.LevelNumber)
	}
	if lvl.ColorToken == "" {
		lvl.ColorToken = "info"
	}
	var out domain.CapabilityLevel
	err := s.pool.QueryRow(ctx, `
		INSERT INTO capability_levels (level_number, name, description, color_token)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (level_number) DO UPDATE SET
			name = EXCLUDED.name,
			description = EXCLUDED.description,
			color_token = EXCLUDED.color_token,
			updated_at = NOW()
		RETURNING level_number, name, description, color_token, created_at, updated_at
	`, lvl.LevelNumber, lvl.Name, lvl.Description, lvl.ColorToken).Scan(
		&out.LevelNumber, &out.Name, &out.Description, &out.ColorToken, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return domain.CapabilityLevel{}, fmt.Errorf("upserting capability level: %w", err)
	}
	return out, nil
}

func (s *PostgresStore) DeleteCapabilityLevel(ctx context.Context, levelNumber int) error {
	var inUse int
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM components
		WHERE deleted_at IS NULL AND type = 'Capability' AND (attributes->>'level_number')::int = $1
	`, levelNumber).Scan(&inUse); err == nil && inUse > 0 {
		return fmt.Errorf("%w: level %d is still assigned to %d capability(ies)", domain.ErrValidation, levelNumber, inUse)
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM capability_levels WHERE level_number = $1`, levelNumber)
	if err != nil {
		return fmt.Errorf("deleting capability level: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *PostgresStore) ReorderCapabilityLevels(ctx context.Context, order []int) ([]domain.CapabilityLevel, error) {
	current, err := s.ListCapabilityLevels(ctx)
	if err != nil {
		return nil, err
	}
	if len(order) != len(current) {
		return nil, fmt.Errorf("%w: order must include all %d configured levels", domain.ErrValidation, len(current))
	}

	byNum := make(map[int]domain.CapabilityLevel, len(current))
	for _, l := range current {
		byNum[l.LevelNumber] = l
	}

	seen := make(map[int]bool, len(order))
	oldToNew := make(map[int]int, len(order))
	updates := make([]domain.CapabilityLevel, 0, len(order))
	for idx, oldNum := range order {
		if seen[oldNum] {
			return nil, fmt.Errorf("%w: duplicate level %d in order", domain.ErrValidation, oldNum)
		}
		orig, ok := byNum[oldNum]
		if !ok {
			return nil, fmt.Errorf("%w: unknown capability level %d", domain.ErrValidation, oldNum)
		}
		seen[oldNum] = true
		newNum := current[idx].LevelNumber
		oldToNew[oldNum] = newNum
		orig.LevelNumber = newNum
		updates = append(updates, orig)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	for _, u := range updates {
		if _, err := tx.Exec(ctx, `
			UPDATE capability_levels
			SET name = $2, description = $3, color_token = $4, updated_at = NOW()
			WHERE level_number = $1
		`, u.LevelNumber, u.Name, u.Description, u.ColorToken); err != nil {
			return nil, fmt.Errorf("updating capability level %d: %w", u.LevelNumber, err)
		}
	}

	rows, err := tx.Query(ctx, `SELECT id, (attributes->>'level_number')::int FROM components WHERE deleted_at IS NULL AND type = 'Capability' AND attributes ? 'level_number'`)
	if err == nil {
		type remapItem struct {
			id     string
			newLvl int
		}
		var remaps []remapItem
		for rows.Next() {
			var (
				cid    string
				oldLvl int
			)
			if scanErr := rows.Scan(&cid, &oldLvl); scanErr == nil {
				if newLvl, ok := oldToNew[oldLvl]; ok && newLvl != oldLvl {
					remaps = append(remaps, remapItem{id: cid, newLvl: newLvl})
				}
			}
		}
		rows.Close()

		for _, rm := range remaps {
			if _, err := tx.Exec(ctx, `
				UPDATE components
				SET attributes = jsonb_set(attributes, '{level_number}', to_jsonb($2::int), true), updated_at = NOW()
				WHERE id = $1
			`, rm.id, rm.newLvl); err != nil {
				return nil, fmt.Errorf("remapping capability %s: %w", rm.id, err)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("committing capability level reorder: %w", err)
	}
	return s.ListCapabilityLevels(ctx)
}

func (s *PostgresStore) ListAttributes(ctx context.Context) ([]domain.AttributeDefinition, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, key, label, description, field_type, options, default_value, is_heatmap_eligible, created_at, updated_at
		FROM attribute_definitions ORDER BY key ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("listing attributes: %w", err)
	}
	defer rows.Close()

	defs := make([]domain.AttributeDefinition, 0)
	byID := map[string]int{}
	for rows.Next() {
		var (
			d          domain.AttributeDefinition
			ft         string
			optsRaw    []byte
			defaultRaw []byte
		)
		if err := rows.Scan(&d.ID, &d.Key, &d.Label, &d.Description, &ft, &optsRaw, &defaultRaw, &d.IsHeatmapEligible, &d.CreatedAt, &d.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning attribute: %w", err)
		}
		d.FieldType = domain.AttributeFieldType(ft)
		d.Options = []domain.AttributeOption{}
		d.Assignments = []domain.AttributeAssignment{}
		if len(optsRaw) > 0 {
			_ = json.Unmarshal(optsRaw, &d.Options)
		}
		if len(defaultRaw) > 0 {
			_ = json.Unmarshal(defaultRaw, &d.DefaultValue)
		}
		byID[d.ID] = len(defs)
		defs = append(defs, d)
	}

	assignRows, err := s.pool.Query(ctx, `
		SELECT attribute_id, meta_type_key, is_required, section, sort_order
		FROM attribute_assignments ORDER BY sort_order ASC, meta_type_key ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("listing attribute assignments: %w", err)
	}
	defer assignRows.Close()

	for assignRows.Next() {
		var a domain.AttributeAssignment
		if err := assignRows.Scan(&a.AttributeID, &a.MetaTypeKey, &a.IsRequired, &a.Section, &a.SortOrder); err != nil {
			return nil, fmt.Errorf("scanning attribute assignment: %w", err)
		}
		if idx, ok := byID[a.AttributeID]; ok {
			defs[idx].Assignments = append(defs[idx].Assignments, a)
		}
	}
	return defs, nil
}

func (s *PostgresStore) GetAttribute(ctx context.Context, id string) (domain.AttributeDefinition, error) {
	defs, err := s.ListAttributes(ctx)
	if err != nil {
		return domain.AttributeDefinition{}, err
	}
	for _, d := range defs {
		if d.ID == id {
			return d, nil
		}
	}
	return domain.AttributeDefinition{}, domain.ErrNotFound
}

func (s *PostgresStore) CreateAttribute(ctx context.Context, def domain.AttributeDefinition) (domain.AttributeDefinition, error) {
	if err := ValidateAttributeDefinition(def); err != nil {
		return domain.AttributeDefinition{}, err
	}
	if def.ID == "" {
		def.ID = uuid.NewString()
	}
	def.IsHeatmapEligible = IsHeatmapEligibleType(def.FieldType)
	optsJSON, _ := json.Marshal(def.Options)
	var defValJSON []byte
	if def.DefaultValue != nil {
		defValJSON, _ = json.Marshal(def.DefaultValue)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.AttributeDefinition{}, fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO attribute_definitions (id, key, label, description, field_type, options, default_value, is_heatmap_eligible)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, def.ID, def.Key, def.Label, def.Description, string(def.FieldType), optsJSON, defValJSON, def.IsHeatmapEligible); err != nil {
		return domain.AttributeDefinition{}, fmt.Errorf("%w: %v", domain.ErrValidation, err)
	}

	for _, a := range def.Assignments {
		sec := a.Section
		if sec == "" {
			sec = "General"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO attribute_assignments (attribute_id, meta_type_key, is_required, section, sort_order)
			VALUES ($1, $2, $3, $4, $5)
		`, def.ID, a.MetaTypeKey, a.IsRequired, sec, a.SortOrder); err != nil {
			return domain.AttributeDefinition{}, fmt.Errorf("inserting assignment: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.AttributeDefinition{}, err
	}
	return s.GetAttribute(ctx, def.ID)
}

func (s *PostgresStore) UpdateAttribute(ctx context.Context, def domain.AttributeDefinition) (domain.AttributeDefinition, error) {
	if err := ValidateAttributeDefinition(def); err != nil {
		return domain.AttributeDefinition{}, err
	}
	def.IsHeatmapEligible = IsHeatmapEligibleType(def.FieldType)
	optsJSON, _ := json.Marshal(def.Options)
	var defValJSON []byte
	if def.DefaultValue != nil {
		defValJSON, _ = json.Marshal(def.DefaultValue)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.AttributeDefinition{}, fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `
		UPDATE attribute_definitions
		SET key = $2, label = $3, description = $4, field_type = $5, options = $6, default_value = $7, is_heatmap_eligible = $8, updated_at = NOW()
		WHERE id = $1
	`, def.ID, def.Key, def.Label, def.Description, string(def.FieldType), optsJSON, defValJSON, def.IsHeatmapEligible)
	if err != nil {
		return domain.AttributeDefinition{}, fmt.Errorf("%w: %v", domain.ErrValidation, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.AttributeDefinition{}, domain.ErrNotFound
	}

	if _, err := tx.Exec(ctx, `DELETE FROM attribute_assignments WHERE attribute_id = $1`, def.ID); err != nil {
		return domain.AttributeDefinition{}, err
	}
	for _, a := range def.Assignments {
		sec := a.Section
		if sec == "" {
			sec = "General"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO attribute_assignments (attribute_id, meta_type_key, is_required, section, sort_order)
			VALUES ($1, $2, $3, $4, $5)
		`, def.ID, a.MetaTypeKey, a.IsRequired, sec, a.SortOrder); err != nil {
			return domain.AttributeDefinition{}, fmt.Errorf("inserting assignment: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.AttributeDefinition{}, err
	}
	return s.GetAttribute(ctx, def.ID)
}

func (s *PostgresStore) DeleteAttribute(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM attribute_definitions WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting attribute: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *PostgresStore) ListElementTypes(ctx context.Context) ([]domain.ElementType, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, meta_type_key, capability_level_number, key, label, description, color_token, created_at, updated_at
		FROM element_types ORDER BY meta_type_key ASC, label ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("listing element types: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ElementType, 0)
	for rows.Next() {
		var et domain.ElementType
		if err := rows.Scan(&et.ID, &et.MetaTypeKey, &et.CapabilityLevelNumber, &et.Key, &et.Label, &et.Description, &et.ColorToken, &et.CreatedAt, &et.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning element type: %w", err)
		}
		out = append(out, et)
	}
	return out, nil
}

func (s *PostgresStore) CreateElementType(ctx context.Context, et domain.ElementType) (domain.ElementType, error) {
	if strings.TrimSpace(et.Key) == "" || strings.TrimSpace(et.Label) == "" {
		return domain.ElementType{}, fmt.Errorf("%w: key and label are required", domain.ErrValidation)
	}
	if et.ID == "" {
		et.ID = uuid.NewString()
	}
	if et.ColorToken == "" {
		et.ColorToken = "info"
	}
	var out domain.ElementType
	err := s.pool.QueryRow(ctx, `
		INSERT INTO element_types (id, meta_type_key, capability_level_number, key, label, description, color_token)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, meta_type_key, capability_level_number, key, label, description, color_token, created_at, updated_at
	`, et.ID, et.MetaTypeKey, et.CapabilityLevelNumber, et.Key, et.Label, et.Description, et.ColorToken).Scan(
		&out.ID, &out.MetaTypeKey, &out.CapabilityLevelNumber, &out.Key, &out.Label, &out.Description, &out.ColorToken, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return domain.ElementType{}, fmt.Errorf("%w: %v", domain.ErrValidation, err)
	}
	return out, nil
}

func (s *PostgresStore) UpdateElementType(ctx context.Context, et domain.ElementType) (domain.ElementType, error) {
	if strings.TrimSpace(et.Key) == "" || strings.TrimSpace(et.Label) == "" {
		return domain.ElementType{}, fmt.Errorf("%w: key and label are required", domain.ErrValidation)
	}
	if et.ColorToken == "" {
		et.ColorToken = "info"
	}
	var out domain.ElementType
	err := s.pool.QueryRow(ctx, `
		UPDATE element_types
		SET meta_type_key = $2, capability_level_number = $3, key = $4, label = $5, description = $6, color_token = $7, updated_at = NOW()
		WHERE id = $1
		RETURNING id, meta_type_key, capability_level_number, key, label, description, color_token, created_at, updated_at
	`, et.ID, et.MetaTypeKey, et.CapabilityLevelNumber, et.Key, et.Label, et.Description, et.ColorToken).Scan(
		&out.ID, &out.MetaTypeKey, &out.CapabilityLevelNumber, &out.Key, &out.Label, &out.Description, &out.ColorToken, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ElementType{}, domain.ErrNotFound
		}
		return domain.ElementType{}, fmt.Errorf("%w: %v", domain.ErrValidation, err)
	}
	return out, nil
}

func (s *PostgresStore) DeleteElementType(ctx context.Context, id string) error {
	var inUse int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM components WHERE deleted_at IS NULL AND element_type_id = $1`, id).Scan(&inUse); err == nil && inUse > 0 {
		return fmt.Errorf("%w: element type is still assigned to %d component(s)", domain.ErrValidation, inUse)
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM element_types WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting element type: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *PostgresStore) ListAttributeSets(ctx context.Context) ([]domain.AttributeSet, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, key, label, description, created_at, updated_at FROM attribute_sets ORDER BY label ASC`)
	if err != nil {
		return nil, fmt.Errorf("listing attribute sets: %w", err)
	}
	defer rows.Close()

	sets := make([]domain.AttributeSet, 0)
	byID := map[string]int{}
	for rows.Next() {
		var set domain.AttributeSet
		if err := rows.Scan(&set.ID, &set.Key, &set.Label, &set.Description, &set.CreatedAt, &set.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scanning attribute set: %w", err)
		}
		set.Items = []domain.AttributeSetItem{}
		set.Bindings = []domain.AttributeSetBinding{}
		byID[set.ID] = len(sets)
		sets = append(sets, set)
	}

	itemRows, err := s.pool.Query(ctx, `SELECT attribute_set_id, attribute_id, is_required, sort_order FROM attribute_set_items ORDER BY sort_order ASC`)
	if err != nil {
		return nil, err
	}
	defer itemRows.Close()
	for itemRows.Next() {
		var (
			setID string
			item  domain.AttributeSetItem
		)
		if err := itemRows.Scan(&setID, &item.AttributeID, &item.IsRequired, &item.SortOrder); err != nil {
			return nil, err
		}
		if idx, ok := byID[setID]; ok {
			sets[idx].Items = append(sets[idx].Items, item)
		}
	}

	bindRows, err := s.pool.Query(ctx, `SELECT attribute_set_id, meta_type_key, element_type_id, sort_order FROM element_type_attribute_sets ORDER BY sort_order ASC`)
	if err != nil {
		return nil, err
	}
	defer bindRows.Close()
	for bindRows.Next() {
		var (
			setID string
			b     domain.AttributeSetBinding
		)
		if err := bindRows.Scan(&setID, &b.MetaTypeKey, &b.ElementTypeID, &b.SortOrder); err != nil {
			return nil, err
		}
		if idx, ok := byID[setID]; ok {
			sets[idx].Bindings = append(sets[idx].Bindings, b)
		}
	}
	return sets, nil
}

func (s *PostgresStore) CreateAttributeSet(ctx context.Context, set domain.AttributeSet) (domain.AttributeSet, error) {
	if strings.TrimSpace(set.Key) == "" || strings.TrimSpace(set.Label) == "" {
		return domain.AttributeSet{}, fmt.Errorf("%w: key and label are required", domain.ErrValidation)
	}
	if set.ID == "" {
		set.ID = uuid.NewString()
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.AttributeSet{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `INSERT INTO attribute_sets (id, key, label, description) VALUES ($1, $2, $3, $4)`, set.ID, set.Key, set.Label, set.Description); err != nil {
		return domain.AttributeSet{}, fmt.Errorf("%w: %v", domain.ErrValidation, err)
	}
	for _, it := range set.Items {
		if _, err := tx.Exec(ctx, `INSERT INTO attribute_set_items (attribute_set_id, attribute_id, is_required, sort_order) VALUES ($1, $2, $3, $4)`, set.ID, it.AttributeID, it.IsRequired, it.SortOrder); err != nil {
			return domain.AttributeSet{}, err
		}
	}
	for _, b := range set.Bindings {
		if _, err := tx.Exec(ctx, `INSERT INTO element_type_attribute_sets (attribute_set_id, meta_type_key, element_type_id, sort_order) VALUES ($1, $2, $3, $4)`, set.ID, b.MetaTypeKey, b.ElementTypeID, b.SortOrder); err != nil {
			return domain.AttributeSet{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.AttributeSet{}, err
	}
	all, err := s.ListAttributeSets(ctx)
	if err != nil {
		return domain.AttributeSet{}, err
	}
	for _, found := range all {
		if found.ID == set.ID {
			return found, nil
		}
	}
	return set, nil
}

func (s *PostgresStore) UpdateAttributeSet(ctx context.Context, set domain.AttributeSet) (domain.AttributeSet, error) {
	if strings.TrimSpace(set.Key) == "" || strings.TrimSpace(set.Label) == "" {
		return domain.AttributeSet{}, fmt.Errorf("%w: key and label are required", domain.ErrValidation)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.AttributeSet{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx, `UPDATE attribute_sets SET key = $2, label = $3, description = $4, updated_at = NOW() WHERE id = $1`, set.ID, set.Key, set.Label, set.Description)
	if err != nil {
		return domain.AttributeSet{}, fmt.Errorf("%w: %v", domain.ErrValidation, err)
	}
	if tag.RowsAffected() == 0 {
		return domain.AttributeSet{}, domain.ErrNotFound
	}
	_, _ = tx.Exec(ctx, `DELETE FROM attribute_set_items WHERE attribute_set_id = $1`, set.ID)
	_, _ = tx.Exec(ctx, `DELETE FROM element_type_attribute_sets WHERE attribute_set_id = $1`, set.ID)
	for _, it := range set.Items {
		if _, err := tx.Exec(ctx, `INSERT INTO attribute_set_items (attribute_set_id, attribute_id, is_required, sort_order) VALUES ($1, $2, $3, $4)`, set.ID, it.AttributeID, it.IsRequired, it.SortOrder); err != nil {
			return domain.AttributeSet{}, err
		}
	}
	for _, b := range set.Bindings {
		if _, err := tx.Exec(ctx, `INSERT INTO element_type_attribute_sets (attribute_set_id, meta_type_key, element_type_id, sort_order) VALUES ($1, $2, $3, $4)`, set.ID, b.MetaTypeKey, b.ElementTypeID, b.SortOrder); err != nil {
			return domain.AttributeSet{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.AttributeSet{}, err
	}
	all, err := s.ListAttributeSets(ctx)
	if err != nil {
		return domain.AttributeSet{}, err
	}
	for _, found := range all {
		if found.ID == set.ID {
			return found, nil
		}
	}
	return set, nil
}

func (s *PostgresStore) DeleteAttributeSet(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM attribute_sets WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting attribute set: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *PostgresStore) ListComponents(ctx context.Context, filter domain.ComponentFilter) (domain.ComponentPage, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := DecodeCursorOffset(filter.Cursor, filter.Offset)

	where := []string{"deleted_at IS NULL"}
	args := make([]any, 0, 6)
	argIdx := 1

	if filter.Type != "" {
		where = append(where, fmt.Sprintf("type = $%d", argIdx))
		args = append(args, filter.Type)
		argIdx++
	}
	if filter.LifecyclePhase != "" {
		where = append(where, fmt.Sprintf("lifecycle_phase = $%d", argIdx))
		args = append(args, filter.LifecyclePhase)
		argIdx++
	}
	if filter.Tag != "" {
		where = append(where, fmt.Sprintf("$%d = ANY(tags)", argIdx))
		args = append(args, filter.Tag)
		argIdx++
	}
	if q := strings.TrimSpace(filter.Query); q != "" {
		where = append(where, fmt.Sprintf("(search_vector @@ plainto_tsquery('simple', $%d) OR name ILIKE $%d)", argIdx, argIdx+1))
		args = append(args, q, "%"+q+"%")
		argIdx += 2
	}

	whereSQL := strings.Join(where, " AND ")

	var total int
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM components WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return domain.ComponentPage{}, fmt.Errorf("counting components: %w", err)
	}

	orderSQL := postgresOrderBy(filter.SortBy, filter.SortDir)
	query := fmt.Sprintf(`
		SELECT %s
		FROM components
		WHERE %s
		ORDER BY %s
		LIMIT $%d OFFSET $%d
	`, componentSelectCols, whereSQL, orderSQL, argIdx, argIdx+1)
	args = append(args, limit, offset)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return domain.ComponentPage{}, fmt.Errorf("listing components: %w", err)
	}
	defer rows.Close()

	items := make([]domain.Component, 0)
	for rows.Next() {
		comp, err := scanComponent(rows)
		if err != nil {
			return domain.ComponentPage{}, err
		}
		items = append(items, comp)
	}
	s.enrichComponents(ctx, items)
	hasMore := offset+len(items) < total
	nextCursor := ""
	if hasMore && len(items) > 0 {
		nextCursor = EncodeCursor(offset+len(items), items[len(items)-1].ID)
	}
	return domain.ComponentPage{
		Items:      items,
		Total:      total,
		Limit:      limit,
		Offset:     offset,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

func (s *PostgresStore) QueryComponents(ctx context.Context, req domain.ComponentQueryRequest) (domain.ComponentPage, error) {
	var rolledBOMs map[domain.ComponentID][]domain.BOMEntry
	if HasBOMRules(req.Filter) {
		rolledBOMs = s.loadRolledUpBOMs(ctx)
	}
	// Fetch active components (pre-filtered by full-text query if provided) and apply deterministic MatchesFilter
	var (
		rows pgx.Rows
		err  error
	)
	if q := strings.TrimSpace(req.Query); q != "" {
		rows, err = s.pool.Query(ctx, `
			SELECT `+componentSelectCols+`
			FROM components
			WHERE deleted_at IS NULL AND (search_vector @@ plainto_tsquery('simple', $1) OR name ILIKE $2)
			ORDER BY updated_at DESC, name ASC
		`, q, "%"+q+"%")
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT `+componentSelectCols+`
			FROM components
			WHERE deleted_at IS NULL
			ORDER BY updated_at DESC, name ASC
		`)
	}
	if err != nil {
		return domain.ComponentPage{}, fmt.Errorf("querying components: %w", err)
	}
	defer rows.Close()

	rawComps := make([]domain.Component, 0)
	for rows.Next() {
		comp, scanErr := scanComponent(rows)
		if scanErr != nil {
			return domain.ComponentPage{}, scanErr
		}
		rawComps = append(rawComps, comp)
	}
	s.enrichComponents(ctx, rawComps)

	matched := make([]domain.Component, 0, len(rawComps))
	for _, comp := range rawComps {
		if HasBOMRules(req.Filter) {
			if MatchesFilterWithBOM(comp, req.Filter, rolledBOMs[comp.ID]) {
				matched = append(matched, comp)
			}
		} else if MatchesFilter(comp, req.Filter) {
			matched = append(matched, comp)
		}
	}

	etLabels := s.elementTypeLabels(ctx)
	SortComponents(matched, etLabels, req.SortBy, req.SortDir)

	return SliceComponentPage(matched, req.Cursor, req.Limit, req.Offset), nil
}

func (s *PostgresStore) ListSavedFilters(ctx context.Context, scope string, userID domain.UserID) ([]domain.SavedFilter, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, scope, owner_user_id, is_shared, filter, created_at, updated_at
		FROM saved_filters
		WHERE ($1 = '' OR scope = $1) AND (is_shared = true OR owner_user_id = $2)
		ORDER BY updated_at DESC
	`, scope, string(userID))
	if err != nil {
		return nil, fmt.Errorf("listing saved filters: %w", err)
	}
	defer rows.Close()

	out := make([]domain.SavedFilter, 0)
	for rows.Next() {
		sf, scanErr := scanSavedFilter(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, sf)
	}
	return out, nil
}

func (s *PostgresStore) SaveFilter(ctx context.Context, sf domain.SavedFilter) (domain.SavedFilter, error) {
	if strings.TrimSpace(sf.Name) == "" {
		return domain.SavedFilter{}, fmt.Errorf("%w: filter name is required", domain.ErrValidation)
	}
	if sf.Scope != "inventory" && sf.Scope != "capabilities" {
		sf.Scope = "inventory"
	}
	if sf.ID == "" {
		sf.ID = uuid.NewString()
	}
	filterJSON, _ := json.Marshal(sf.Filter)
	row := s.pool.QueryRow(ctx, `
		INSERT INTO saved_filters (id, name, scope, owner_user_id, is_shared, filter)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			is_shared = EXCLUDED.is_shared,
			filter = EXCLUDED.filter,
			updated_at = NOW()
		RETURNING id, name, scope, owner_user_id, is_shared, filter, created_at, updated_at
	`, sf.ID, sf.Name, sf.Scope, string(sf.OwnerUserID), sf.IsShared, filterJSON)
	return scanSavedFilter(row)
}

func (s *PostgresStore) DeleteSavedFilter(ctx context.Context, id string, userID domain.UserID, isAdmin bool) error {
	var ownerID string
	if err := s.pool.QueryRow(ctx, `SELECT owner_user_id FROM saved_filters WHERE id = $1`, id).Scan(&ownerID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		return err
	}
	if !isAdmin && domain.UserID(ownerID) != userID {
		return domain.ErrForbidden
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM saved_filters WHERE id = $1`, id)
	return err
}

func (s *PostgresStore) elementTypeLabels(ctx context.Context) map[string]string {
	out := map[string]string{}
	if ets, err := s.ListElementTypes(ctx); err == nil {
		for _, et := range ets {
			out[et.ID] = et.Label
		}
	}
	return out
}

func postgresOrderBy(sortBy, sortDir string) string {
	dir := "ASC"
	if strings.EqualFold(sortDir, "desc") || (sortDir == "" && (sortBy == "" || sortBy == "updated_at")) {
		dir = "DESC"
	}
	switch sortBy {
	case "name":
		return fmt.Sprintf("LOWER(name) %s, id ASC", dir)
	case "type":
		return fmt.Sprintf("type %s, LOWER(name) ASC", dir)
	case "lifecycle_phase":
		return fmt.Sprintf("lifecycle_phase %s, LOWER(name) ASC", dir)
	case "quality_seal", "quality_seal_status":
		return fmt.Sprintf("quality_seal_status %s, LOWER(name) ASC", dir)
	case "quality_seal_expires_at":
		return fmt.Sprintf("quality_seal_expires_at %s NULLS LAST, LOWER(name) ASC", dir)
	case "version":
		return fmt.Sprintf("version %s, LOWER(name) ASC", dir)
	case "description":
		return fmt.Sprintf("LOWER(description) %s, LOWER(name) ASC", dir)
	case "created_at":
		return fmt.Sprintf("created_at %s, LOWER(name) ASC", dir)
	case "updated_at", "":
		return fmt.Sprintf("updated_at %s, LOWER(name) ASC", dir)
	default:
		if strings.HasPrefix(sortBy, "attr:") {
			key := strings.TrimPrefix(sortBy, "attr:")
			if isSafeAttrKey(key) {
				return fmt.Sprintf("LOWER(COALESCE(attributes->>'%s', '')) %s, LOWER(name) ASC", key, dir)
			}
		}
		return fmt.Sprintf("updated_at %s, LOWER(name) ASC", dir)
	}
}

func isSafeAttrKey(key string) bool {
	if key == "" || len(key) > 64 {
		return false
	}
	for _, r := range key {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func (s *PostgresStore) QueryComponentTree(ctx context.Context, req domain.ComponentTreeRequest) (domain.ComponentTreePage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+componentSelectCols+`
		FROM components WHERE deleted_at IS NULL
	`)
	if err != nil {
		return domain.ComponentTreePage{}, fmt.Errorf("loading components for tree: %w", err)
	}
	defer rows.Close()

	allComps := make([]domain.Component, 0)
	compByID := map[domain.ComponentID]domain.Component{}
	for rows.Next() {
		c, scanErr := scanComponent(rows)
		if scanErr != nil {
			return domain.ComponentTreePage{}, scanErr
		}
		allComps = append(allComps, c)
	}
	s.enrichComponents(ctx, allComps)
	for _, c := range allComps {
		compByID[c.ID] = c
	}

	rels, err := s.ListRelations(ctx, "")
	if err != nil {
		return domain.ComponentTreePage{}, err
	}

	var rolledBOMs map[domain.ComponentID][]domain.BOMEntry
	if HasBOMRules(req.Filter) {
		directBOMs := s.loadAllDirectBOMs(ctx)
		rolledBOMs = CollectRolledUpBOMs(allComps, rels, directBOMs)
	}

	return buildTreePage(allComps, compByID, rels, s.elementTypeLabels(ctx), rolledBOMs, req), nil
}

func (s *PostgresStore) GetInventoryColumns(ctx context.Context, userID domain.UserID) (domain.InventoryColumnConfig, error) {
	if userID != "" {
		var (
			cfg    domain.InventoryColumnConfig
			colRaw []byte
		)
		err := s.pool.QueryRow(ctx, `
			SELECT columns, default_sort_by, default_sort_dir, updated_at
			FROM inventory_column_configs WHERE user_id = $1
		`, string(userID)).Scan(&colRaw, &cfg.DefaultSortBy, &cfg.DefaultSortDir, &cfg.UpdatedAt)
		if err == nil {
			_ = json.Unmarshal(colRaw, &cfg.Columns)
			cfg.IsCustom = true
			return cfg, nil
		}
	}

	var (
		cfg    domain.InventoryColumnConfig
		colRaw []byte
	)
	err := s.pool.QueryRow(ctx, `
		SELECT columns, default_sort_by, default_sort_dir, updated_at
		FROM inventory_column_configs WHERE user_id IS NULL
	`).Scan(&colRaw, &cfg.DefaultSortBy, &cfg.DefaultSortDir, &cfg.UpdatedAt)
	if err != nil {
		return DefaultInventoryColumnConfig(), nil
	}
	_ = json.Unmarshal(colRaw, &cfg.Columns)
	cfg.IsCustom = false
	return cfg, nil
}

func (s *PostgresStore) SaveInventoryColumns(ctx context.Context, userID domain.UserID, cfg domain.InventoryColumnConfig) (domain.InventoryColumnConfig, error) {
	if len(cfg.Columns) == 0 {
		return domain.InventoryColumnConfig{}, fmt.Errorf("%w: at least one column is required", domain.ErrValidation)
	}
	if cfg.DefaultSortBy == "" {
		cfg.DefaultSortBy = "updated_at"
	}
	if cfg.DefaultSortDir != "asc" && cfg.DefaultSortDir != "desc" {
		cfg.DefaultSortDir = "desc"
	}
	colJSON, _ := json.Marshal(cfg.Columns)

	if userID == "" {
		var updatedAt time.Time
		err := s.pool.QueryRow(ctx, `
			INSERT INTO inventory_column_configs (user_id, columns, default_sort_by, default_sort_dir)
			VALUES (NULL, $1, $2, $3)
			ON CONFLICT ((user_id IS NULL)) WHERE user_id IS NULL DO UPDATE SET
				columns = EXCLUDED.columns,
				default_sort_by = EXCLUDED.default_sort_by,
				default_sort_dir = EXCLUDED.default_sort_dir,
				updated_at = NOW()
			RETURNING updated_at
		`, colJSON, cfg.DefaultSortBy, cfg.DefaultSortDir).Scan(&updatedAt)
		if err != nil {
			return domain.InventoryColumnConfig{}, fmt.Errorf("saving global inventory columns: %w", err)
		}
		cfg.IsCustom = false
		cfg.UpdatedAt = updatedAt
		return cfg, nil
	}

	var updatedAt time.Time
	err := s.pool.QueryRow(ctx, `
		INSERT INTO inventory_column_configs (user_id, columns, default_sort_by, default_sort_dir)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id) DO UPDATE SET
			columns = EXCLUDED.columns,
			default_sort_by = EXCLUDED.default_sort_by,
			default_sort_dir = EXCLUDED.default_sort_dir,
			updated_at = NOW()
		RETURNING updated_at
	`, string(userID), colJSON, cfg.DefaultSortBy, cfg.DefaultSortDir).Scan(&updatedAt)
	if err != nil {
		return domain.InventoryColumnConfig{}, fmt.Errorf("saving user inventory columns: %w", err)
	}
	cfg.IsCustom = true
	cfg.UpdatedAt = updatedAt
	return cfg, nil
}

func (s *PostgresStore) DeleteUserInventoryColumns(ctx context.Context, userID domain.UserID) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM inventory_column_configs WHERE user_id = $1`, string(userID))
	return err
}

func (s *PostgresStore) loadAllDirectBOMs(ctx context.Context) map[domain.ComponentID][]domain.BOMEntry {
	out, err := s.AllBOMEntries(ctx)
	if err != nil {
		return map[domain.ComponentID][]domain.BOMEntry{}
	}
	return out
}

func (s *PostgresStore) loadRolledUpBOMs(ctx context.Context) map[domain.ComponentID][]domain.BOMEntry {
	components, err := AllComponents(ctx, s)
	if err != nil {
		return map[domain.ComponentID][]domain.BOMEntry{}
	}
	rels, _ := s.ListRelations(ctx, "")
	return CollectRolledUpBOMs(components, rels, s.loadAllDirectBOMs(ctx))
}

func (s *PostgresStore) ListBOMEntries(ctx context.Context, componentID domain.ComponentID, includeChildren bool) ([]domain.BOMEntry, error) {
	comp, err := s.GetComponent(ctx, componentID)
	if err != nil {
		return nil, err
	}
	if includeChildren {
		rolled := s.loadRolledUpBOMs(ctx)
		if list := rolled[componentID]; list != nil {
			return list, nil
		}
		return []domain.BOMEntry{}, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, component_id, name, version, vendor, package_type, purl, license, source, created_at, updated_at
		FROM component_bom_entries WHERE component_id = $1 ORDER BY LOWER(name) ASC, version ASC
	`, string(componentID))
	if err != nil {
		return nil, fmt.Errorf("listing bom entries: %w", err)
	}
	defer rows.Close()

	out := make([]domain.BOMEntry, 0)
	for rows.Next() {
		var (
			e   domain.BOMEntry
			cid string
		)
		if err := rows.Scan(&e.ID, &cid, &e.Name, &e.Version, &e.Vendor, &e.PackageType, &e.PURL, &e.License, &e.Source, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, err
		}
		e.ComponentID = domain.ComponentID(cid)
		e.SourceComponentID = componentID
		e.SourceComponentName = comp.Name
		out = append(out, e)
	}
	return out, nil
}

func (s *PostgresStore) AddBOMEntry(ctx context.Context, entry domain.BOMEntry) (domain.BOMEntry, error) {
	comp, err := s.GetComponent(ctx, entry.ComponentID)
	if err != nil {
		return domain.BOMEntry{}, err
	}
	if strings.TrimSpace(entry.Name) == "" || strings.TrimSpace(entry.Version) == "" {
		return domain.BOMEntry{}, fmt.Errorf("%w: name and version are required", domain.ErrValidation)
	}
	if entry.ID == "" {
		entry.ID = uuid.NewString()
	}
	if entry.PackageType == "" {
		entry.PackageType = "library"
	}
	if entry.Source == "" {
		entry.Source = "manual"
	}
	var cid string
	err = s.pool.QueryRow(ctx, `
		INSERT INTO component_bom_entries (id, component_id, name, version, vendor, package_type, purl, license, source)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, component_id, name, version, vendor, package_type, purl, license, source, created_at, updated_at
	`, entry.ID, string(entry.ComponentID), entry.Name, entry.Version, entry.Vendor, entry.PackageType, entry.PURL, entry.License, entry.Source).Scan(
		&entry.ID, &cid, &entry.Name, &entry.Version, &entry.Vendor, &entry.PackageType, &entry.PURL, &entry.License, &entry.Source, &entry.CreatedAt, &entry.UpdatedAt,
	)
	if err != nil {
		return domain.BOMEntry{}, fmt.Errorf("inserting bom entry: %w", err)
	}
	entry.ComponentID = domain.ComponentID(cid)
	entry.SourceComponentID = comp.ID
	entry.SourceComponentName = comp.Name
	return entry, nil
}

func (s *PostgresStore) DeleteBOMEntry(ctx context.Context, componentID domain.ComponentID, entryID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM component_bom_entries WHERE id = $1 AND component_id = $2`, entryID, string(componentID))
	if err != nil {
		return fmt.Errorf("deleting bom entry: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (s *PostgresStore) ImportBOMEntries(ctx context.Context, componentID domain.ComponentID, entries []domain.BOMEntry, mode string) ([]domain.BOMEntry, error) {
	if _, err := s.GetComponent(ctx, componentID); err != nil {
		return nil, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if !strings.EqualFold(mode, "merge") {
		if _, err := tx.Exec(ctx, `DELETE FROM component_bom_entries WHERE component_id = $1`, string(componentID)); err != nil {
			return nil, err
		}
	}

	for _, e := range entries {
		if strings.TrimSpace(e.Name) == "" {
			continue
		}
		if e.ID == "" {
			e.ID = uuid.NewString()
		}
		if e.PackageType == "" {
			e.PackageType = "library"
		}
		if e.Source == "" {
			e.Source = "manual"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO component_bom_entries (id, component_id, name, version, vendor, package_type, purl, license, source)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		`, e.ID, string(componentID), e.Name, e.Version, e.Vendor, e.PackageType, e.PURL, e.License, e.Source); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.ListBOMEntries(ctx, componentID, false)
}

func (s *PostgresStore) ListCSVTemplates(ctx context.Context) ([]domain.CSVImportTemplate, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, meta_type_key, hierarchy_mode, duplicate_strategy, column_mapping, value_mapping, default_values, created_by, created_at, updated_at
		FROM csv_import_templates ORDER BY name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("listing csv templates: %w", err)
	}
	defer rows.Close()

	out := make([]domain.CSVImportTemplate, 0)
	for rows.Next() {
		var (
			t                      domain.CSVImportTemplate
			colRaw, valRaw, defRaw []byte
		)
		if err := rows.Scan(&t.ID, &t.Name, &t.MetaTypeKey, &t.HierarchyMode, &t.DuplicateStrategy, &colRaw, &valRaw, &defRaw, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.ColumnMapping = map[string]string{}
		t.ValueMapping = map[string]map[string]string{}
		t.DefaultValues = map[string]any{}
		_ = json.Unmarshal(colRaw, &t.ColumnMapping)
		_ = json.Unmarshal(valRaw, &t.ValueMapping)
		_ = json.Unmarshal(defRaw, &t.DefaultValues)
		out = append(out, t)
	}
	return out, nil
}

func (s *PostgresStore) SaveCSVTemplate(ctx context.Context, tpl domain.CSVImportTemplate) (domain.CSVImportTemplate, error) {
	if strings.TrimSpace(tpl.Name) == "" {
		return domain.CSVImportTemplate{}, fmt.Errorf("%w: template name is required", domain.ErrValidation)
	}
	if tpl.ID == "" {
		tpl.ID = uuid.NewString()
	}
	colJSON, _ := json.Marshal(tpl.ColumnMapping)
	valJSON, _ := json.Marshal(tpl.ValueMapping)
	defJSON, _ := json.Marshal(tpl.DefaultValues)

	err := s.pool.QueryRow(ctx, `
		INSERT INTO csv_import_templates (id, name, meta_type_key, hierarchy_mode, duplicate_strategy, column_mapping, value_mapping, default_values, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (name) DO UPDATE SET
			meta_type_key = EXCLUDED.meta_type_key,
			hierarchy_mode = EXCLUDED.hierarchy_mode,
			duplicate_strategy = EXCLUDED.duplicate_strategy,
			column_mapping = EXCLUDED.column_mapping,
			value_mapping = EXCLUDED.value_mapping,
			default_values = EXCLUDED.default_values,
			updated_at = NOW()
		RETURNING id, created_at, updated_at
	`, tpl.ID, tpl.Name, tpl.MetaTypeKey, tpl.HierarchyMode, tpl.DuplicateStrategy, colJSON, valJSON, defJSON, tpl.CreatedBy).Scan(&tpl.ID, &tpl.CreatedAt, &tpl.UpdatedAt)
	if err != nil {
		return domain.CSVImportTemplate{}, fmt.Errorf("saving csv template: %w", err)
	}
	return tpl, nil
}

func (s *PostgresStore) DeleteCSVTemplate(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM csv_import_templates WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func scanSavedFilter(row scannable) (domain.SavedFilter, error) {
	var (
		sf        domain.SavedFilter
		ownerID   string
		filterRaw []byte
	)
	if err := row.Scan(&sf.ID, &sf.Name, &sf.Scope, &ownerID, &sf.IsShared, &filterRaw, &sf.CreatedAt, &sf.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.SavedFilter{}, domain.ErrNotFound
		}
		return domain.SavedFilter{}, fmt.Errorf("scanning saved filter: %w", err)
	}
	sf.OwnerUserID = domain.UserID(ownerID)
	if len(filterRaw) > 0 {
		_ = json.Unmarshal(filterRaw, &sf.Filter)
	}
	return sf, nil
}

func (s *PostgresStore) GetComponent(ctx context.Context, id domain.ComponentID) (domain.Component, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT `+componentSelectCols+`
		FROM components WHERE id = $1 AND deleted_at IS NULL
	`, string(id))
	comp, err := scanComponent(row)
	if err != nil {
		return domain.Component{}, err
	}
	items := []domain.Component{comp}
	s.enrichComponents(ctx, items)
	return items[0], nil
}

func (s *PostgresStore) CreateComponent(ctx context.Context, comp domain.Component, changedBy, reason string) (domain.Component, error) {
	if strings.TrimSpace(comp.Name) == "" {
		return domain.Component{}, fmt.Errorf("%w: name is required", domain.ErrValidation)
	}
	if ets, etErr := s.ListElementTypes(ctx); etErr == nil {
		if valErr := ValidateElementType(comp.Type, comp.ElementTypeID, ExtractLevelNumber(comp), ets); valErr != nil {
			return domain.Component{}, valErr
		}
	}
	if defs, attrErr := s.ListAttributes(ctx); attrErr == nil {
		sets, _ := s.ListAttributeSets(ctx)
		if valErr := ValidateComponentAttributes(comp.Type, comp.ElementTypeID, comp.Attributes, defs, sets); valErr != nil {
			return domain.Component{}, valErr
		}
	}
	if comp.OwnerUserID != nil && *comp.OwnerUserID != "" {
		if err := s.checkAssignable(ctx, "owner_user_id", *comp.OwnerUserID); err != nil {
			return domain.Component{}, err
		}
	}
	if err := s.checkOwnerTeam(ctx, comp.OwnerTeamID, comp.ID); err != nil {
		return domain.Component{}, err
	}
	if comp.ID == "" {
		comp.ID = domain.ComponentID(uuid.NewString())
	}
	if comp.LifecyclePhase == "" {
		comp.LifecyclePhase = domain.LifecycleActive
	}
	if err := domain.CheckLifecycleDates(nil, comp.LifecycleDates); err != nil {
		return domain.Component{}, err
	}
	if comp.LifecycleDates == nil {
		comp.LifecycleDates = map[string]string{}
	}
	if comp.Tags == nil {
		comp.Tags = []string{}
	}
	if comp.Attributes == nil {
		comp.Attributes = map[string]any{}
	}

	datesJSON, _ := json.Marshal(comp.LifecycleDates)
	attrsJSON, _ := json.Marshal(comp.Attributes)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Component{}, fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row := tx.QueryRow(ctx, `
		INSERT INTO components (id, type, element_type_id, parent_id, name, description, lifecycle_phase, lifecycle_dates, owner_team_id, owner_user_id, quality_seal_status, tags, attributes, version)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'unverified', $11, $12, 1)
		RETURNING `+componentSelectCols+`
	`, string(comp.ID), comp.Type, comp.ElementTypeID, nullableComponentID(comp.ParentID), comp.Name, comp.Description, string(comp.LifecyclePhase), datesJSON, nullableComponentID(comp.OwnerTeamID), nullableUserID(comp.OwnerUserID), comp.Tags, attrsJSON)

	created, err := scanComponent(row)
	if err != nil {
		return domain.Component{}, err
	}

	snapJSON, _ := json.Marshal(created)
	if _, err := tx.Exec(ctx, `
		INSERT INTO component_versions (entity_id, version, snapshot, changed_by, change_reason)
		VALUES ($1, $2, $3, $4, $5)
	`, string(created.ID), created.Version, snapJSON, changedBy, defaultReason(reason, "created")); err != nil {
		return domain.Component{}, fmt.Errorf("writing component version: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Component{}, fmt.Errorf("committing component create: %w", err)
	}
	items := []domain.Component{created}
	s.enrichComponents(ctx, items)
	return items[0], nil
}

func (s *PostgresStore) UpdateComponent(ctx context.Context, comp domain.Component, expectedVersion int64, changedBy, reason string) (domain.Component, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Component{}, fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if comp.OwnerUserID != nil && *comp.OwnerUserID != "" {
		// An inactive owner may stay, but cannot be newly assigned.
		var unchanged bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM components WHERE id = $1 AND owner_user_id::text = $2)
		`, string(comp.ID), string(*comp.OwnerUserID)).Scan(&unchanged); err != nil {
			return domain.Component{}, fmt.Errorf("checking owner: %w", err)
		}
		if !unchanged {
			if err := s.checkAssignable(ctx, "owner_user_id", *comp.OwnerUserID); err != nil {
				return domain.Component{}, err
			}
		}
	}
	if err := s.checkOwnerTeam(ctx, comp.OwnerTeamID, comp.ID); err != nil {
		return domain.Component{}, err
	}
	if len(comp.LifecycleDates) > 0 {
		var before map[string]string
		if err := tx.QueryRow(ctx, `SELECT lifecycle_dates FROM components WHERE id = $1`, string(comp.ID)).Scan(&before); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return domain.Component{}, fmt.Errorf("loading lifecycle dates: %w", err)
		}
		if err := domain.CheckLifecycleDates(before, comp.LifecycleDates); err != nil {
			return domain.Component{}, err
		}
	}

	datesJSON, _ := json.Marshal(comp.LifecycleDates)
	attrsJSON, _ := json.Marshal(comp.Attributes)

	row := tx.QueryRow(ctx, `
		UPDATE components
		SET type = COALESCE(NULLIF($2, ''), type),
		    element_type_id = COALESCE($3, element_type_id),
		    parent_id = $4,
		    name = COALESCE(NULLIF($5, ''), name),
		    description = $6,
		    lifecycle_phase = COALESCE(NULLIF($7, ''), lifecycle_phase),
		    lifecycle_dates = COALESCE($8::jsonb, lifecycle_dates),
		    owner_team_id = $9,
		    owner_user_id = $10,
		    quality_seal_status = CASE WHEN $10::uuid IS NULL THEN 'unverified' ELSE quality_seal_status END,
		    quality_seal_confirmed_at = CASE WHEN $10::uuid IS NULL THEN NULL ELSE quality_seal_confirmed_at END,
		    quality_seal_confirmed_by = CASE WHEN $10::uuid IS NULL THEN NULL ELSE quality_seal_confirmed_by END,
		    quality_seal_expires_at = CASE WHEN $10::uuid IS NULL THEN NULL ELSE quality_seal_expires_at END,
		    quality_seal_reminder_sent_at = CASE WHEN $10::uuid IS NULL THEN NULL ELSE quality_seal_reminder_sent_at END,
		    tags = COALESCE($11, tags),
		    attributes = COALESCE($12::jsonb, attributes),
		    version = version + 1,
		    updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL AND ($13::bigint = 0 OR version = $13)
		RETURNING `+componentSelectCols+`
	`, string(comp.ID), comp.Type, comp.ElementTypeID, nullableComponentID(comp.ParentID), comp.Name, comp.Description, string(comp.LifecyclePhase), datesJSON, nullableComponentID(comp.OwnerTeamID), nullableUserID(comp.OwnerUserID), comp.Tags, attrsJSON, expectedVersion)

	updated, err := scanComponent(row)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			var exists bool
			_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM components WHERE id = $1 AND deleted_at IS NULL)`, string(comp.ID)).Scan(&exists)
			if exists {
				return domain.Component{}, domain.ErrVersionConflict
			}
		}
		return domain.Component{}, err
	}

	snapJSON, _ := json.Marshal(updated)
	if _, err := tx.Exec(ctx, `
		INSERT INTO component_versions (entity_id, version, snapshot, changed_by, change_reason)
		VALUES ($1, $2, $3, $4, $5)
	`, string(updated.ID), updated.Version, snapJSON, changedBy, defaultReason(reason, "updated")); err != nil {
		return domain.Component{}, fmt.Errorf("writing component version: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Component{}, fmt.Errorf("committing component update: %w", err)
	}
	items := []domain.Component{updated}
	s.enrichComponents(ctx, items)
	return items[0], nil
}

func (s *PostgresStore) DeleteComponent(ctx context.Context, id domain.ComponentID, expectedVersion int64, changedBy, reason string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row := tx.QueryRow(ctx, `
		UPDATE components
		SET deleted_at = NOW(), version = version + 1, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL AND ($2::bigint = 0 OR version = $2)
		RETURNING `+componentSelectCols+`
	`, string(id), expectedVersion)

	deleted, err := scanComponent(row)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			var exists bool
			_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM components WHERE id = $1 AND deleted_at IS NULL)`, string(id)).Scan(&exists)
			if exists {
				return domain.ErrVersionConflict
			}
		}
		return err
	}

	snapJSON, _ := json.Marshal(deleted)
	if _, err := tx.Exec(ctx, `
		INSERT INTO component_versions (entity_id, version, snapshot, changed_by, change_reason)
		VALUES ($1, $2, $3, $4, $5)
	`, string(deleted.ID), deleted.Version, snapJSON, changedBy, defaultReason(reason, "deleted")); err != nil {
		return fmt.Errorf("writing delete tombstone: %w", err)
	}

	return tx.Commit(ctx)
}

func (s *PostgresStore) ListComponentVersions(ctx context.Context, id domain.ComponentID) ([]domain.ComponentVersion, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT entity_id, version, snapshot, changed_by, changed_at, change_reason
		FROM component_versions
		WHERE entity_id = $1
		ORDER BY version DESC
	`, string(id))
	if err != nil {
		return nil, fmt.Errorf("querying component versions: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ComponentVersion, 0)
	for rows.Next() {
		var (
			v        domain.ComponentVersion
			entityID string
			snapRaw  []byte
		)
		if err := rows.Scan(&entityID, &v.Version, &snapRaw, &v.ChangedBy, &v.ChangedAt, &v.ChangeReason); err != nil {
			return nil, fmt.Errorf("scanning component version: %w", err)
		}
		v.EntityID = domain.ComponentID(entityID)
		_ = json.Unmarshal(snapRaw, &v.Snapshot)
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, domain.ErrNotFound
	}
	return out, nil
}

func (s *PostgresStore) ListRelations(ctx context.Context, componentID domain.ComponentID) ([]domain.Relation, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if componentID == "" {
		rows, err = s.pool.Query(ctx, `
			SELECT id, source_id, target_id, relation_type, attributes, valid_from, valid_to, version, deleted_at, created_at, updated_at
			FROM relations WHERE deleted_at IS NULL ORDER BY created_at DESC
		`)
	} else {
		rows, err = s.pool.Query(ctx, `
			SELECT id, source_id, target_id, relation_type, attributes, valid_from, valid_to, version, deleted_at, created_at, updated_at
			FROM relations WHERE deleted_at IS NULL AND (source_id = $1 OR target_id = $1) ORDER BY created_at DESC
		`, string(componentID))
	}
	if err != nil {
		return nil, fmt.Errorf("listing relations: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Relation, 0)
	for rows.Next() {
		rel, err := scanRelation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rel)
	}
	return out, nil
}

func (s *PostgresStore) CreateRelation(ctx context.Context, rel domain.Relation, changedBy, reason string) (domain.Relation, error) {
	if rel.SourceID == rel.TargetID {
		return domain.Relation{}, fmt.Errorf("%w: cannot link a component to itself", domain.ErrValidation)
	}

	var sourceTypes, targetTypes []string
	if err := s.pool.QueryRow(ctx, `SELECT source_types, target_types FROM meta_relation_types WHERE key = $1`, rel.RelationType).Scan(&sourceTypes, &targetTypes); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Relation{}, fmt.Errorf("%w: unknown relation type %q", domain.ErrValidation, rel.RelationType)
		}
		return domain.Relation{}, fmt.Errorf("loading relation type: %w", err)
	}

	src, err := s.GetComponent(ctx, rel.SourceID)
	if err != nil {
		return domain.Relation{}, fmt.Errorf("%w: source component not found", domain.ErrValidation)
	}
	tgt, err := s.GetComponent(ctx, rel.TargetID)
	if err != nil {
		return domain.Relation{}, fmt.Errorf("%w: target component not found", domain.ErrValidation)
	}

	if !containsString(sourceTypes, src.Type) {
		return domain.Relation{}, fmt.Errorf("%w: relation %s does not allow source type %s", domain.ErrValidation, rel.RelationType, src.Type)
	}
	if !containsString(targetTypes, tgt.Type) {
		return domain.Relation{}, fmt.Errorf("%w: relation %s does not allow target type %s", domain.ErrValidation, rel.RelationType, tgt.Type)
	}

	var dupExists bool
	if err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM relations
			WHERE deleted_at IS NULL AND source_id = $1 AND target_id = $2 AND relation_type = $3
		)
	`, string(rel.SourceID), string(rel.TargetID), rel.RelationType).Scan(&dupExists); err == nil && dupExists {
		return domain.Relation{}, fmt.Errorf("%w: identical relation already exists", domain.ErrVersionConflict)
	}

	if rel.ID == "" {
		rel.ID = domain.RelationID(uuid.NewString())
	}
	if rel.Attributes == nil {
		rel.Attributes = map[string]any{}
	}
	attrsJSON, _ := json.Marshal(rel.Attributes)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return domain.Relation{}, fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row := tx.QueryRow(ctx, `
		INSERT INTO relations (id, source_id, target_id, relation_type, attributes, valid_from, valid_to, version)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 1)
		RETURNING id, source_id, target_id, relation_type, attributes, valid_from, valid_to, version, deleted_at, created_at, updated_at
	`, string(rel.ID), string(rel.SourceID), string(rel.TargetID), rel.RelationType, attrsJSON, rel.ValidFrom, rel.ValidTo)

	created, err := scanRelation(row)
	if err != nil {
		return domain.Relation{}, err
	}

	snapJSON, _ := json.Marshal(created)
	if _, err := tx.Exec(ctx, `
		INSERT INTO relation_versions (entity_id, version, snapshot, changed_by, change_reason)
		VALUES ($1, $2, $3, $4, $5)
	`, string(created.ID), created.Version, snapJSON, changedBy, defaultReason(reason, "created")); err != nil {
		return domain.Relation{}, fmt.Errorf("writing relation version: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Relation{}, fmt.Errorf("committing relation create: %w", err)
	}
	return created, nil
}

func (s *PostgresStore) DeleteRelation(ctx context.Context, id domain.RelationID, changedBy, reason string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	row := tx.QueryRow(ctx, `
		UPDATE relations SET deleted_at = NOW(), version = version + 1, updated_at = NOW()
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING id, source_id, target_id, relation_type, attributes, valid_from, valid_to, version, deleted_at, created_at, updated_at
	`, string(id))

	deleted, err := scanRelation(row)
	if err != nil {
		return err
	}

	snapJSON, _ := json.Marshal(deleted)
	if _, err := tx.Exec(ctx, `
		INSERT INTO relation_versions (entity_id, version, snapshot, changed_by, change_reason)
		VALUES ($1, $2, $3, $4, $5)
	`, string(deleted.ID), deleted.Version, snapJSON, changedBy, defaultReason(reason, "deleted")); err != nil {
		return fmt.Errorf("writing relation delete version: %w", err)
	}

	return tx.Commit(ctx)
}

func (s *PostgresStore) ListDiagrams(ctx context.Context) ([]domain.PinnedDiagram, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, scope, root_id, filters, positions, version, created_by, created_at, updated_at
		FROM diagrams ORDER BY updated_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("listing diagrams: %w", err)
	}
	defer rows.Close()

	out := make([]domain.PinnedDiagram, 0)
	for rows.Next() {
		d, err := scanDiagram(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func (s *PostgresStore) GetDiagram(ctx context.Context, id string) (domain.PinnedDiagram, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, name, scope, root_id, filters, positions, version, created_by, created_at, updated_at
		FROM diagrams WHERE id = $1
	`, id)
	return scanDiagram(row)
}

func (s *PostgresStore) SaveDiagram(ctx context.Context, diag domain.PinnedDiagram) (domain.PinnedDiagram, error) {
	if diag.ID == "" {
		diag.ID = uuid.NewString()
	}
	if diag.Filters == nil {
		diag.Filters = map[string]any{}
	}
	if diag.Positions == nil {
		diag.Positions = map[string]domain.NodePosition{}
	}
	filtersJSON, _ := json.Marshal(diag.Filters)
	posJSON, _ := json.Marshal(diag.Positions)

	row := s.pool.QueryRow(ctx, `
		INSERT INTO diagrams (id, name, scope, root_id, filters, positions, version, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, 1, $7)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			filters = EXCLUDED.filters,
			positions = EXCLUDED.positions,
			version = diagrams.version + 1,
			updated_at = NOW()
		RETURNING id, name, scope, root_id, filters, positions, version, created_by, created_at, updated_at
	`, diag.ID, diag.Name, string(diag.Scope), string(diag.RootID), filtersJSON, posJSON, diag.CreatedBy)
	return scanDiagram(row)
}

func (s *PostgresStore) DeleteDiagram(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM diagrams WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting diagram: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func scanDiagram(row scannable) (domain.PinnedDiagram, error) {
	var (
		d          domain.PinnedDiagram
		scope      string
		rootID     string
		filtersRaw []byte
		posRaw     []byte
	)
	if err := row.Scan(&d.ID, &d.Name, &scope, &rootID, &filtersRaw, &posRaw, &d.Version, &d.CreatedBy, &d.CreatedAt, &d.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.PinnedDiagram{}, domain.ErrNotFound
		}
		return domain.PinnedDiagram{}, fmt.Errorf("scanning diagram: %w", err)
	}
	d.Scope = domain.DiagramScope(scope)
	d.RootID = domain.ComponentID(rootID)
	d.Filters = map[string]any{}
	d.Positions = map[string]domain.NodePosition{}
	if len(filtersRaw) > 0 {
		_ = json.Unmarshal(filtersRaw, &d.Filters)
	}
	if len(posRaw) > 0 {
		_ = json.Unmarshal(posRaw, &d.Positions)
	}
	return d, nil
}

type scannable interface {
	Scan(dest ...any) error
}

func scanComponent(row scannable) (domain.Component, error) {
	var (
		c               domain.Component
		id              string
		parentID        *string
		ownerID         *string
		ownerUserID     *string
		sealStatus      string
		sealInterval    *int
		sealConfirmedAt *time.Time
		sealConfirmedBy *string
		sealExpiresAt   *time.Time
		sealReminderAt  *time.Time
		phase           string
		datesRaw        []byte
		attrsRaw        []byte
		deletedAt       *time.Time
	)
	if err := row.Scan(
		&id, &c.Type, &c.ElementTypeID, &parentID, &c.Name, &c.Description, &phase, &datesRaw, &ownerID,
		&ownerUserID, &sealStatus, &sealInterval, &sealConfirmedAt, &sealConfirmedBy, &sealExpiresAt, &sealReminderAt,
		&c.Tags, &attrsRaw, &c.Version, &deletedAt, &c.CreatedAt, &c.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Component{}, domain.ErrNotFound
		}
		return domain.Component{}, fmt.Errorf("scanning component: %w", err)
	}
	c.ID = domain.ComponentID(id)
	if parentID != nil {
		p := domain.ComponentID(*parentID)
		c.ParentID = &p
	}
	if ownerID != nil {
		o := domain.ComponentID(*ownerID)
		c.OwnerTeamID = &o
	}
	if ownerUserID != nil && *ownerUserID != "" {
		u := domain.UserID(*ownerUserID)
		c.OwnerUserID = &u
	}
	if domain.IsQualitySealEligible(c.Type) {
		if sealStatus == "" {
			sealStatus = string(domain.QualitySealUnverified)
		}
		c.QualitySealStatus = domain.QualitySealStatus(sealStatus)
	}
	c.QualitySealIntervalDays = sealInterval
	c.QualitySealConfirmedAt = sealConfirmedAt
	if sealConfirmedBy != nil && *sealConfirmedBy != "" {
		cb := domain.UserID(*sealConfirmedBy)
		c.QualitySealConfirmedBy = &cb
	}
	c.QualitySealExpiresAt = sealExpiresAt
	c.QualitySealReminderSentAt = sealReminderAt
	c.LifecyclePhase = domain.LifecyclePhase(phase)
	c.DeletedAt = deletedAt
	c.LifecycleDates = map[string]string{}
	c.Attributes = map[string]any{}
	if len(datesRaw) > 0 {
		_ = json.Unmarshal(datesRaw, &c.LifecycleDates)
	}
	if len(attrsRaw) > 0 {
		_ = json.Unmarshal(attrsRaw, &c.Attributes)
	}
	if c.Tags == nil {
		c.Tags = []string{}
	}
	return c, nil
}

func scanRelation(row scannable) (domain.Relation, error) {
	var (
		r         domain.Relation
		id        string
		sourceID  string
		targetID  string
		attrsRaw  []byte
	)
	if err := row.Scan(
		&id, &sourceID, &targetID, &r.RelationType, &attrsRaw, &r.ValidFrom, &r.ValidTo, &r.Version, &r.DeletedAt, &r.CreatedAt, &r.UpdatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Relation{}, domain.ErrNotFound
		}
		return domain.Relation{}, fmt.Errorf("scanning relation: %w", err)
	}
	r.ID = domain.RelationID(id)
	r.SourceID = domain.ComponentID(sourceID)
	r.TargetID = domain.ComponentID(targetID)
	r.Attributes = map[string]any{}
	if len(attrsRaw) > 0 {
		_ = json.Unmarshal(attrsRaw, &r.Attributes)
	}
	return r, nil
}

func nullableComponentID(id *domain.ComponentID) *string {
	if id == nil || *id == "" {
		return nil
	}
	s := string(*id)
	return &s
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func (p *PostgresStore) CreateAPIToken(ctx context.Context, tok domain.APIToken) (domain.APIToken, error) {
	if strings.TrimSpace(tok.Name) == "" || strings.TrimSpace(tok.TokenHash) == "" {
		return domain.APIToken{}, fmt.Errorf("%w: token name and hash are required", domain.ErrValidation)
	}
	if tok.ID == "" {
		tok.ID = uuid.NewString()
	}
	roles := make([]string, len(tok.Roles))
	for i, r := range tok.Roles {
		roles[i] = string(r)
	}
	err := p.pool.QueryRow(ctx, `
		INSERT INTO api_tokens (id, name, prefix, token_hash, owner_user_id, roles, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING created_at
	`, tok.ID, tok.Name, tok.Prefix, tok.TokenHash, string(tok.OwnerUserID), roles, tok.ExpiresAt).Scan(&tok.CreatedAt)
	if err != nil {
		return domain.APIToken{}, fmt.Errorf("creating api token: %w", err)
	}
	return tok, nil
}

func (p *PostgresStore) ListAPITokens(ctx context.Context, ownerUserID domain.UserID, includeAll bool) ([]domain.APIToken, error) {
	query := `
		SELECT id::text, name, prefix, owner_user_id::text, roles, expires_at, last_used_at, revoked_at, created_at
		FROM api_tokens
	`
	var args []any
	if !includeAll {
		query += " WHERE owner_user_id = $1"
		args = append(args, string(ownerUserID))
	}
	query += " ORDER BY created_at DESC"

	rows, err := p.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing api tokens: %w", err)
	}
	defer rows.Close()

	out := make([]domain.APIToken, 0)
	for rows.Next() {
		var tok domain.APIToken
		var ownerID string
		var roles []string
		if err := rows.Scan(
			&tok.ID, &tok.Name, &tok.Prefix, &ownerID, &roles,
			&tok.ExpiresAt, &tok.LastUsedAt, &tok.RevokedAt, &tok.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning api token: %w", err)
		}
		tok.OwnerUserID = domain.UserID(ownerID)
		tok.Roles = make([]domain.Role, len(roles))
		for i, r := range roles {
			tok.Roles[i] = domain.Role(r)
		}
		out = append(out, tok)
	}
	return out, rows.Err()
}

func (p *PostgresStore) GetAPITokenByHash(ctx context.Context, tokenHash string) (domain.APIToken, error) {
	var tok domain.APIToken
	var ownerID string
	var roles []string
	err := p.pool.QueryRow(ctx, `
		SELECT id::text, name, prefix, token_hash, owner_user_id::text, roles, expires_at, last_used_at, revoked_at, created_at
		FROM api_tokens
		WHERE token_hash = $1
	`, tokenHash).Scan(
		&tok.ID, &tok.Name, &tok.Prefix, &tok.TokenHash, &ownerID, &roles,
		&tok.ExpiresAt, &tok.LastUsedAt, &tok.RevokedAt, &tok.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.APIToken{}, fmt.Errorf("%w: api token not found", domain.ErrNotFound)
	}
	if err != nil {
		return domain.APIToken{}, fmt.Errorf("getting api token: %w", err)
	}
	tok.OwnerUserID = domain.UserID(ownerID)
	tok.Roles = make([]domain.Role, len(roles))
	for i, r := range roles {
		tok.Roles[i] = domain.Role(r)
	}
	return tok, nil
}

func (p *PostgresStore) TouchAPITokenLastUsed(ctx context.Context, id string) error {
	_, err := p.pool.Exec(ctx, `UPDATE api_tokens SET last_used_at = NOW() WHERE id = $1`, id)
	return err
}

func (p *PostgresStore) RevokeAPIToken(ctx context.Context, id string, ownerUserID domain.UserID, isAdmin bool) error {
	var existingOwner string
	err := p.pool.QueryRow(ctx, `SELECT owner_user_id::text FROM api_tokens WHERE id = $1`, id).Scan(&existingOwner)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: api token not found", domain.ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("checking api token owner: %w", err)
	}
	if !isAdmin && existingOwner != string(ownerUserID) {
		return fmt.Errorf("%w: cannot revoke another user's token", domain.ErrForbidden)
	}
	if _, err := p.pool.Exec(ctx, `UPDATE api_tokens SET revoked_at = NOW() WHERE id = $1`, id); err != nil {
		return fmt.Errorf("revoking api token: %w", err)
	}
	return nil
}
