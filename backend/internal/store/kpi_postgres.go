package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

func (p *PostgresStore) ListKPIs(ctx context.Context, includeTargets bool) ([]domain.KPIDefinition, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id::text, key, name, description, category, calculation_type,
		       COALESCE(agg_operator, ''), COALESCE(agg_field, ''), unit, direction,
		       base_filter, matching_filter, version, created_at, updated_at
		FROM kpi_definitions
		ORDER BY category ASC, name ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("listing kpis: %w", err)
	}
	defer rows.Close()

	out := make([]domain.KPIDefinition, 0)
	for rows.Next() {
		def, err := scanKPIDefinition(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, def)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if includeTargets {
		for i := range out {
			targets, err := p.listKPITargets(ctx, out[i].ID)
			if err != nil {
				return nil, err
			}
			out[i].Targets = targets
		}
	}
	return out, nil
}

func (p *PostgresStore) GetKPI(ctx context.Context, id string, includeTargets bool) (domain.KPIDefinition, error) {
	row := p.pool.QueryRow(ctx, `
		SELECT id::text, key, name, description, category, calculation_type,
		       COALESCE(agg_operator, ''), COALESCE(agg_field, ''), unit, direction,
		       base_filter, matching_filter, version, created_at, updated_at
		FROM kpi_definitions
		WHERE id = $1
	`, id)
	def, err := scanKPIDefinition(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.KPIDefinition{}, fmt.Errorf("%w: kpi %s", domain.ErrNotFound, id)
	}
	if err != nil {
		return domain.KPIDefinition{}, fmt.Errorf("getting kpi: %w", err)
	}
	if includeTargets {
		def.Targets, err = p.listKPITargets(ctx, def.ID)
		if err != nil {
			return domain.KPIDefinition{}, err
		}
	}
	return def, nil
}

func (p *PostgresStore) GetKPIByKey(ctx context.Context, key string, includeTargets bool) (domain.KPIDefinition, error) {
	row := p.pool.QueryRow(ctx, `
		SELECT id::text, key, name, description, category, calculation_type,
		       COALESCE(agg_operator, ''), COALESCE(agg_field, ''), unit, direction,
		       base_filter, matching_filter, version, created_at, updated_at
		FROM kpi_definitions
		WHERE LOWER(key) = LOWER($1)
	`, key)
	def, err := scanKPIDefinition(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.KPIDefinition{}, fmt.Errorf("%w: kpi key %s", domain.ErrNotFound, key)
	}
	if err != nil {
		return domain.KPIDefinition{}, fmt.Errorf("getting kpi by key: %w", err)
	}
	if includeTargets {
		def.Targets, err = p.listKPITargets(ctx, def.ID)
		if err != nil {
			return domain.KPIDefinition{}, err
		}
	}
	return def, nil
}

func (p *PostgresStore) CreateKPI(ctx context.Context, def domain.KPIDefinition) (domain.KPIDefinition, error) {
	if err := validateKPIDefinition(def); err != nil {
		return domain.KPIDefinition{}, err
	}
	if def.ID == "" {
		def.ID = uuid.NewString()
	}
	if def.Category == "" {
		def.Category = "governance"
	}
	if def.Unit == "" {
		def.Unit = "percent"
	}
	if def.BaseFilter.Combinator == "" {
		def.BaseFilter.Combinator = "AND"
	}

	baseJSON, err := json.Marshal(def.BaseFilter)
	if err != nil {
		return domain.KPIDefinition{}, err
	}
	var matchJSON []byte
	if def.MatchingFilter != nil {
		matchJSON, err = json.Marshal(def.MatchingFilter)
		if err != nil {
			return domain.KPIDefinition{}, err
		}
	}

	var aggOp, aggField *string
	if def.AggOperator != "" {
		v := def.AggOperator
		aggOp = &v
	}
	if def.AggField != "" {
		v := def.AggField
		aggField = &v
	}

	err = p.pool.QueryRow(ctx, `
		INSERT INTO kpi_definitions (
			id, key, name, description, category, calculation_type,
			agg_operator, agg_field, unit, direction, base_filter, matching_filter
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		RETURNING version, created_at, updated_at
	`, def.ID, def.Key, def.Name, def.Description, def.Category, string(def.CalculationType),
		aggOp, aggField, def.Unit, string(def.Direction), baseJSON, matchJSON,
	).Scan(&def.Version, &def.CreatedAt, &def.UpdatedAt)
	if err != nil {
		return domain.KPIDefinition{}, fmt.Errorf("creating kpi: %w", err)
	}

	savedTargets := make([]domain.KPITarget, 0, len(def.Targets))
	for _, t := range def.Targets {
		t.KPIID = def.ID
		saved, err := p.UpsertKPITarget(ctx, t)
		if err != nil {
			return domain.KPIDefinition{}, err
		}
		savedTargets = append(savedTargets, saved)
	}
	def.Targets = savedTargets
	return def, nil
}

func (p *PostgresStore) UpdateKPI(ctx context.Context, def domain.KPIDefinition, expectedVersion int64) (domain.KPIDefinition, error) {
	if err := validateKPIDefinition(def); err != nil {
		return domain.KPIDefinition{}, err
	}
	baseJSON, err := json.Marshal(def.BaseFilter)
	if err != nil {
		return domain.KPIDefinition{}, err
	}
	var matchJSON []byte
	if def.MatchingFilter != nil {
		matchJSON, err = json.Marshal(def.MatchingFilter)
		if err != nil {
			return domain.KPIDefinition{}, err
		}
	}
	var aggOp, aggField *string
	if def.AggOperator != "" {
		v := def.AggOperator
		aggOp = &v
	}
	if def.AggField != "" {
		v := def.AggField
		aggField = &v
	}

	query := `
		UPDATE kpi_definitions
		SET key=$2, name=$3, description=$4, category=$5, calculation_type=$6,
		    agg_operator=$7, agg_field=$8, unit=$9, direction=$10,
		    base_filter=$11, matching_filter=$12, version=version+1, updated_at=NOW()
		WHERE id=$1
	`
	args := []any{
		def.ID, def.Key, def.Name, def.Description, def.Category, string(def.CalculationType),
		aggOp, aggField, def.Unit, string(def.Direction), baseJSON, matchJSON,
	}
	if expectedVersion > 0 {
		query += " AND version=$13"
		args = append(args, expectedVersion)
	}
	query += " RETURNING version, created_at, updated_at"

	err = p.pool.QueryRow(ctx, query, args...).Scan(&def.Version, &def.CreatedAt, &def.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		if expectedVersion > 0 {
			return domain.KPIDefinition{}, fmt.Errorf("%w: kpi version conflict or not found", domain.ErrVersionConflict)
		}
		return domain.KPIDefinition{}, fmt.Errorf("%w: kpi %s", domain.ErrNotFound, def.ID)
	}
	if err != nil {
		return domain.KPIDefinition{}, fmt.Errorf("updating kpi: %w", err)
	}
	def.Targets, err = p.listKPITargets(ctx, def.ID)
	if err != nil {
		return domain.KPIDefinition{}, err
	}
	return def, nil
}

func (p *PostgresStore) DeleteKPI(ctx context.Context, id string) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM kpi_definitions WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting kpi: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: kpi %s", domain.ErrNotFound, id)
	}
	return nil
}

func (p *PostgresStore) UpsertKPITarget(ctx context.Context, target domain.KPITarget) (domain.KPITarget, error) {
	if err := validateKPITarget(target); err != nil {
		return domain.KPITarget{}, err
	}
	if target.ID == "" {
		target.ID = uuid.NewString()
	}

	var scopeID *string
	if target.ScopeID != nil && *target.ScopeID != "" {
		s := string(*target.ScopeID)
		scopeID = &s
	}

	err := p.pool.QueryRow(ctx, `
		INSERT INTO kpi_targets (id, kpi_id, scope_type, scope_id, target_value, warning_threshold, critical_threshold, target_date)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (kpi_id, scope_type, COALESCE(scope_id, '00000000-0000-0000-0000-000000000000'::uuid))
		DO UPDATE SET
			target_value = EXCLUDED.target_value,
			warning_threshold = EXCLUDED.warning_threshold,
			critical_threshold = EXCLUDED.critical_threshold,
			target_date = EXCLUDED.target_date,
			updated_at = NOW()
		RETURNING id::text, created_at, updated_at
	`, target.ID, target.KPIID, string(target.ScopeType), scopeID,
		target.TargetValue, target.WarningThreshold, target.CriticalThreshold, target.TargetDate,
	).Scan(&target.ID, &target.CreatedAt, &target.UpdatedAt)
	if err != nil {
		return domain.KPITarget{}, fmt.Errorf("upserting kpi target: %w", err)
	}
	return target, nil
}

func (p *PostgresStore) DeleteKPITarget(ctx context.Context, kpiID, targetID string) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM kpi_targets WHERE kpi_id = $1 AND id = $2`, kpiID, targetID)
	if err != nil {
		return fmt.Errorf("deleting kpi target: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: kpi target %s", domain.ErrNotFound, targetID)
	}
	return nil
}

func (p *PostgresStore) RecordKPISnapshot(ctx context.Context, snap domain.KPISnapshot) (domain.KPISnapshot, error) {
	if snap.ID == "" {
		snap.ID = uuid.NewString()
	}
	if snap.RecordedAt.IsZero() {
		snap.RecordedAt = time.Now().UTC()
	}
	var scopeID *string
	if snap.ScopeID != nil && *snap.ScopeID != "" {
		s := string(*snap.ScopeID)
		scopeID = &s
	}
	err := p.pool.QueryRow(ctx, `
		INSERT INTO kpi_snapshots (id, kpi_id, scope_type, scope_id, actual_value, target_value, status, numerator_count, denominator_count, recorded_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		RETURNING recorded_at
	`, snap.ID, snap.KPIID, string(snap.ScopeType), scopeID,
		snap.ActualValue, snap.TargetValue, string(snap.Status), snap.NumeratorCount, snap.DenominatorCount, snap.RecordedAt,
	).Scan(&snap.RecordedAt)
	if err != nil {
		return domain.KPISnapshot{}, fmt.Errorf("recording kpi snapshot: %w", err)
	}
	return snap, nil
}

func (p *PostgresStore) ListKPISnapshots(ctx context.Context, kpiID string, scopeType domain.KPIScopeType, scopeID *domain.ComponentID) ([]domain.KPISnapshot, error) {
	if scopeType == "" {
		scopeType = domain.KPIScopeGlobal
	}
	var rows pgx.Rows
	var err error
	if scopeID == nil || *scopeID == "" {
		rows, err = p.pool.Query(ctx, `
			SELECT id::text, kpi_id::text, scope_type, scope_id::text, actual_value, target_value, status, numerator_count, denominator_count, recorded_at
			FROM kpi_snapshots
			WHERE kpi_id = $1 AND scope_type = $2 AND scope_id IS NULL
			ORDER BY recorded_at DESC
		`, kpiID, string(scopeType))
	} else {
		rows, err = p.pool.Query(ctx, `
			SELECT id::text, kpi_id::text, scope_type, scope_id::text, actual_value, target_value, status, numerator_count, denominator_count, recorded_at
			FROM kpi_snapshots
			WHERE kpi_id = $1 AND scope_type = $2 AND scope_id = $3
			ORDER BY recorded_at DESC
		`, kpiID, string(scopeType), string(*scopeID))
	}
	if err != nil {
		return nil, fmt.Errorf("listing kpi snapshots: %w", err)
	}
	defer rows.Close()

	out := make([]domain.KPISnapshot, 0)
	for rows.Next() {
		var s domain.KPISnapshot
		var st, status string
		var sid *string
		if err := rows.Scan(&s.ID, &s.KPIID, &st, &sid, &s.ActualValue, &s.TargetValue, &status, &s.NumeratorCount, &s.DenominatorCount, &s.RecordedAt); err != nil {
			return nil, err
		}
		s.ScopeType = domain.KPIScopeType(st)
		s.Status = domain.KPIStatus(status)
		if sid != nil && *sid != "" {
			cid := domain.ComponentID(*sid)
			s.ScopeID = &cid
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (p *PostgresStore) listKPITargets(ctx context.Context, kpiID string) ([]domain.KPITarget, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id::text, kpi_id::text, scope_type, scope_id::text, target_value, warning_threshold, critical_threshold,
		       TO_CHAR(target_date, 'YYYY-MM-DD'), created_at, updated_at
		FROM kpi_targets
		WHERE kpi_id = $1
		ORDER BY scope_type ASC, created_at ASC
	`, kpiID)
	if err != nil {
		return nil, fmt.Errorf("listing kpi targets: %w", err)
	}
	defer rows.Close()

	out := make([]domain.KPITarget, 0)
	for rows.Next() {
		var t domain.KPITarget
		var st string
		var sid *string
		if err := rows.Scan(&t.ID, &t.KPIID, &st, &sid, &t.TargetValue, &t.WarningThreshold, &t.CriticalThreshold, &t.TargetDate, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.ScopeType = domain.KPIScopeType(st)
		if sid != nil && *sid != "" {
			cid := domain.ComponentID(*sid)
			t.ScopeID = &cid
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type kpiRowScanner interface {
	Scan(dest ...any) error
}

func scanKPIDefinition(row kpiRowScanner) (domain.KPIDefinition, error) {
	var def domain.KPIDefinition
	var calcType, dir string
	var baseRaw, matchRaw []byte
	if err := row.Scan(
		&def.ID, &def.Key, &def.Name, &def.Description, &def.Category, &calcType,
		&def.AggOperator, &def.AggField, &def.Unit, &dir,
		&baseRaw, &matchRaw, &def.Version, &def.CreatedAt, &def.UpdatedAt,
	); err != nil {
		return domain.KPIDefinition{}, err
	}
	def.CalculationType = domain.KPICalculationType(calcType)
	def.Direction = domain.KPIDirection(dir)
	if len(baseRaw) > 0 {
		_ = json.Unmarshal(baseRaw, &def.BaseFilter)
	}
	if len(matchRaw) > 0 {
		var mf domain.AdvancedFilter
		if err := json.Unmarshal(matchRaw, &mf); err == nil {
			def.MatchingFilter = &mf
		}
	}
	return def, nil
}
