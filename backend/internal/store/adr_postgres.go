package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

func (p *PostgresStore) ListADRTypes(ctx context.Context) ([]domain.ADRType, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT id::text, key, name, description, color_token, allowed_meta_types, extra_sections, custom_fields, created_at, updated_at
		FROM adr_types
		ORDER BY LOWER(name) ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("listing adr types: %w", err)
	}
	defer rows.Close()

	out := make([]domain.ADRType, 0)
	for rows.Next() {
		t, err := scanADRType(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (p *PostgresStore) GetADRType(ctx context.Context, id string) (domain.ADRType, error) {
	row := p.pool.QueryRow(ctx, `
		SELECT id::text, key, name, description, color_token, allowed_meta_types, extra_sections, custom_fields, created_at, updated_at
		FROM adr_types
		WHERE id = $1
	`, id)
	t, err := scanADRType(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ADRType{}, fmt.Errorf("%w: adr type %s", domain.ErrNotFound, id)
	}
	if err != nil {
		return domain.ADRType{}, fmt.Errorf("getting adr type: %w", err)
	}
	return t, nil
}

func (p *PostgresStore) GetADRTypeByKey(ctx context.Context, key string) (domain.ADRType, error) {
	row := p.pool.QueryRow(ctx, `
		SELECT id::text, key, name, description, color_token, allowed_meta_types, extra_sections, custom_fields, created_at, updated_at
		FROM adr_types
		WHERE LOWER(key) = LOWER($1)
	`, key)
	t, err := scanADRType(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ADRType{}, fmt.Errorf("%w: adr type key %s", domain.ErrNotFound, key)
	}
	if err != nil {
		return domain.ADRType{}, fmt.Errorf("getting adr type by key: %w", err)
	}
	return t, nil
}

func (p *PostgresStore) CreateADRType(ctx context.Context, t domain.ADRType) (domain.ADRType, error) {
	if err := validateADRType(t); err != nil {
		return domain.ADRType{}, err
	}
	if t.ID == "" {
		t.ID = uuid.NewString()
	}
	if t.ColorToken == "" {
		t.ColorToken = "info"
	}
	if t.AllowedMetaTypes == nil {
		t.AllowedMetaTypes = []string{}
	}
	secJSON, _ := json.Marshal(t.ExtraSections)
	fldJSON, _ := json.Marshal(t.CustomFields)

	err := p.pool.QueryRow(ctx, `
		INSERT INTO adr_types (id, key, name, description, color_token, allowed_meta_types, extra_sections, custom_fields)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		RETURNING created_at, updated_at
	`, t.ID, t.Key, t.Name, t.Description, t.ColorToken, t.AllowedMetaTypes, secJSON, fldJSON).Scan(&t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return domain.ADRType{}, fmt.Errorf("creating adr type: %w", err)
	}
	return t, nil
}

func (p *PostgresStore) UpdateADRType(ctx context.Context, t domain.ADRType) (domain.ADRType, error) {
	if err := validateADRType(t); err != nil {
		return domain.ADRType{}, err
	}
	if t.AllowedMetaTypes == nil {
		t.AllowedMetaTypes = []string{}
	}
	secJSON, _ := json.Marshal(t.ExtraSections)
	fldJSON, _ := json.Marshal(t.CustomFields)

	err := p.pool.QueryRow(ctx, `
		UPDATE adr_types
		SET key=$2, name=$3, description=$4, color_token=$5, allowed_meta_types=$6,
		    extra_sections=$7, custom_fields=$8, updated_at=NOW()
		WHERE id=$1
		RETURNING created_at, updated_at
	`, t.ID, t.Key, t.Name, t.Description, t.ColorToken, t.AllowedMetaTypes, secJSON, fldJSON).Scan(&t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ADRType{}, fmt.Errorf("%w: adr type %s", domain.ErrNotFound, t.ID)
	}
	if err != nil {
		return domain.ADRType{}, fmt.Errorf("updating adr type: %w", err)
	}
	return t, nil
}

func (p *PostgresStore) DeleteADRType(ctx context.Context, id string) error {
	var inUse int
	_ = p.pool.QueryRow(ctx, `SELECT COUNT(*) FROM architecture_decisions WHERE adr_type_id = $1`, id).Scan(&inUse)
	if inUse > 0 {
		return fmt.Errorf("%w: adr type is in use by %d ADRs", domain.ErrVersionConflict, inUse)
	}
	tag, err := p.pool.Exec(ctx, `DELETE FROM adr_types WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting adr type: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: adr type %s", domain.ErrNotFound, id)
	}
	return nil
}

func (p *PostgresStore) ListADRs(ctx context.Context, filter domain.ADRFilter) ([]domain.ArchitectureDecision, error) {
	rows, err := p.pool.Query(ctx, `
		SELECT d.id::text, d.adr_number, d.adr_type_id::text, t.key, t.name, t.color_token,
		       d.component_id::text, c.name, c.type,
		       COALESCE(ARRAY(SELECT x::text FROM unnest(d.related_component_ids) AS x), '{}'),
		       d.title, d.status, TO_CHAR(d.decision_date, 'YYYY-MM-DD'), d.deciders,
		       d.context, d.decision, d.extra_sections_data, d.custom_fields_data,
		       d.tags, d.created_by, d.updated_by, d.version, d.created_at, d.updated_at
		FROM architecture_decisions d
		JOIN adr_types t ON t.id = d.adr_type_id
		JOIN components c ON c.id = d.component_id
		ORDER BY d.adr_number DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("listing adrs: %w", err)
	}
	defer rows.Close()

	var all []domain.ArchitectureDecision
	for rows.Next() {
		adr, err := scanADR(rows)
		if err != nil {
			return nil, err
		}
		all = append(all, adr)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var scopeIDs map[domain.ComponentID]bool
	if filter.ComponentID != "" {
		if filter.IncludeDescendants {
			scopeIDs, err = p.collectDescendantComponentIDs(ctx, filter.ComponentID)
			if err != nil {
				return nil, err
			}
		} else {
			scopeIDs = map[domain.ComponentID]bool{filter.ComponentID: true}
		}
	}

	q := strings.ToLower(strings.TrimSpace(filter.Query))
	out := make([]domain.ArchitectureDecision, 0, len(all))
	for _, adr := range all {
		if scopeIDs != nil {
			matched := scopeIDs[adr.ComponentID]
			if !matched {
				for _, rid := range adr.RelatedComponentIDs {
					if scopeIDs[rid] {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
		}
		if filter.ADRTypeID != "" && adr.ADRTypeID != filter.ADRTypeID {
			continue
		}
		if filter.ADRTypeKey != "" && !strings.EqualFold(adr.ADRTypeKey, filter.ADRTypeKey) {
			continue
		}
		if filter.Status != "" && adr.Status != filter.Status {
			continue
		}
		if q != "" && !adrMatchesQuery(adr, q) {
			continue
		}
		out = append(out, adr)
	}
	return out, nil
}

func (p *PostgresStore) GetADR(ctx context.Context, idOrCode string) (domain.ArchitectureDecision, error) {
	baseSQL := `
		SELECT d.id::text, d.adr_number, d.adr_type_id::text, t.key, t.name, t.color_token,
		       d.component_id::text, c.name, c.type,
		       COALESCE(ARRAY(SELECT x::text FROM unnest(d.related_component_ids) AS x), '{}'),
		       d.title, d.status, TO_CHAR(d.decision_date, 'YYYY-MM-DD'), d.deciders,
		       d.context, d.decision, d.extra_sections_data, d.custom_fields_data,
		       d.tags, d.created_by, d.updated_by, d.version, d.created_at, d.updated_at
		FROM architecture_decisions d
		JOIN adr_types t ON t.id = d.adr_type_id
		JOIN components c ON c.id = d.component_id
	`
	var row pgx.Row
	if num, ok := parseADRNumberFromCode(idOrCode); ok {
		row = p.pool.QueryRow(ctx, baseSQL+" WHERE d.adr_number = $1", num)
	} else {
		row = p.pool.QueryRow(ctx, baseSQL+" WHERE d.id = $1", idOrCode)
	}
	adr, err := scanADR(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ArchitectureDecision{}, fmt.Errorf("%w: adr %s", domain.ErrNotFound, idOrCode)
	}
	if err != nil {
		return domain.ArchitectureDecision{}, fmt.Errorf("getting adr: %w", err)
	}
	if len(adr.RelatedComponentIDs) > 0 {
		adr.RelatedAssets = p.lookupADRAssetRefs(ctx, adr.RelatedComponentIDs)
	}
	return adr, nil
}

func (p *PostgresStore) CreateADR(ctx context.Context, adr domain.ArchitectureDecision, actor string) (domain.ArchitectureDecision, error) {
	var adrType domain.ADRType
	var err error
	if adr.ADRTypeID != "" {
		adrType, err = p.GetADRType(ctx, adr.ADRTypeID)
	} else if adr.ADRTypeKey != "" {
		adrType, err = p.GetADRTypeByKey(ctx, adr.ADRTypeKey)
	} else {
		return domain.ArchitectureDecision{}, fmt.Errorf("%w: adr_type_id or adr_type_key is required", domain.ErrValidation)
	}
	if err != nil {
		return domain.ArchitectureDecision{}, fmt.Errorf("%w: %v", domain.ErrValidation, err)
	}
	adr.ADRTypeID = adrType.ID

	primaryComp, err := p.GetComponent(ctx, adr.ComponentID)
	if err != nil {
		return domain.ArchitectureDecision{}, fmt.Errorf("%w: primary asset not found", domain.ErrValidation)
	}
	if err := validateADR(&adr, adrType, primaryComp); err != nil {
		return domain.ArchitectureDecision{}, err
	}

	if adr.ID == "" {
		adr.ID = uuid.NewString()
	}
	relIDs := make([]string, len(adr.RelatedComponentIDs))
	for i, id := range adr.RelatedComponentIDs {
		relIDs[i] = string(id)
	}
	extraJSON, _ := json.Marshal(adr.ExtraSectionsData)
	fieldsJSON, _ := json.Marshal(adr.CustomFieldsData)

	err = p.pool.QueryRow(ctx, `
		INSERT INTO architecture_decisions (
			id, adr_type_id, component_id, related_component_ids, title, status,
			decision_date, deciders, context, decision, extra_sections_data,
			custom_fields_data, tags, created_by, updated_by
		) VALUES ($1,$2,$3,$4::uuid[],$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$14)
		RETURNING adr_number, version, created_at, updated_at
	`, adr.ID, adr.ADRTypeID, string(adr.ComponentID), relIDs, adr.Title, string(adr.Status),
		adr.DecisionDate, adr.Deciders, adr.Context, adr.Decision, extraJSON, fieldsJSON, adr.Tags, actor,
	).Scan(&adr.ADRNumber, &adr.Version, &adr.CreatedAt, &adr.UpdatedAt)
	if err != nil {
		return domain.ArchitectureDecision{}, fmt.Errorf("creating adr: %w", err)
	}
	return p.GetADR(ctx, adr.ID)
}

func (p *PostgresStore) UpdateADR(ctx context.Context, adr domain.ArchitectureDecision, expectedVersion int64, actor string) (domain.ArchitectureDecision, error) {
	existing, err := p.GetADR(ctx, adr.ID)
	if err != nil {
		return domain.ArchitectureDecision{}, err
	}
	if adr.ADRTypeID == "" {
		adr.ADRTypeID = existing.ADRTypeID
	}
	if adr.ComponentID == "" {
		adr.ComponentID = existing.ComponentID
	}
	adrType, err := p.GetADRType(ctx, adr.ADRTypeID)
	if err != nil {
		return domain.ArchitectureDecision{}, fmt.Errorf("%w: adr type not found", domain.ErrValidation)
	}
	primaryComp, err := p.GetComponent(ctx, adr.ComponentID)
	if err != nil {
		return domain.ArchitectureDecision{}, fmt.Errorf("%w: primary asset not found", domain.ErrValidation)
	}
	if err := validateADR(&adr, adrType, primaryComp); err != nil {
		return domain.ArchitectureDecision{}, err
	}

	relIDs := make([]string, len(adr.RelatedComponentIDs))
	for i, id := range adr.RelatedComponentIDs {
		relIDs[i] = string(id)
	}
	extraJSON, _ := json.Marshal(adr.ExtraSectionsData)
	fieldsJSON, _ := json.Marshal(adr.CustomFieldsData)

	query := `
		UPDATE architecture_decisions
		SET adr_type_id=$2, component_id=$3, related_component_ids=$4::uuid[], title=$5, status=$6,
		    decision_date=$7, deciders=$8, context=$9, decision=$10, extra_sections_data=$11,
		    custom_fields_data=$12, tags=$13, updated_by=$14, version=version+1, updated_at=NOW()
		WHERE id=$1
	`
	args := []any{
		adr.ID, adr.ADRTypeID, string(adr.ComponentID), relIDs, adr.Title, string(adr.Status),
		adr.DecisionDate, adr.Deciders, adr.Context, adr.Decision, extraJSON, fieldsJSON, adr.Tags, actor,
	}
	if expectedVersion > 0 {
		query += " AND version=$15"
		args = append(args, expectedVersion)
	}
	tag, err := p.pool.Exec(ctx, query, args...)
	if err != nil {
		return domain.ArchitectureDecision{}, fmt.Errorf("updating adr: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ArchitectureDecision{}, fmt.Errorf("%w: adr version conflict or not found", domain.ErrVersionConflict)
	}
	return p.GetADR(ctx, adr.ID)
}

func (p *PostgresStore) DeleteADR(ctx context.Context, id string) error {
	tag, err := p.pool.Exec(ctx, `DELETE FROM architecture_decisions WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("deleting adr: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: adr %s", domain.ErrNotFound, id)
	}
	return nil
}

func (p *PostgresStore) collectDescendantComponentIDs(ctx context.Context, rootID domain.ComponentID) (map[domain.ComponentID]bool, error) {
	page, err := p.ListComponents(ctx, domain.ComponentFilter{Limit: 100000})
	if err != nil {
		return nil, err
	}
	rels, err := p.ListRelations(ctx, "")
	if err != nil {
		return nil, err
	}
	included := map[domain.ComponentID]bool{rootID: true}
	changed := true
	for changed {
		changed = false
		for _, c := range page.Items {
			if c.ParentID != nil && included[*c.ParentID] && !included[c.ID] {
				included[c.ID] = true
				changed = true
			}
		}
		for _, rel := range rels {
			switch rel.RelationType {
			case "PART_OF_CAPABILITY", "SUPPORTS_CAPABILITY", "BELONGS_TO_DOMAIN", "REALIZES_FUNCTION", "REALIZES":
				if included[rel.TargetID] && !included[rel.SourceID] {
					included[rel.SourceID] = true
					changed = true
				}
			case "CONTAINS_APPLICATION", "OWNS_APP", "IMPLEMENTS_SERVICE", "CONTAINS_COMPONENT", "CONTAINS_MICROCOMPONENT":
				if included[rel.SourceID] && !included[rel.TargetID] {
					included[rel.TargetID] = true
					changed = true
				}
			}
		}
	}
	return included, nil
}

func (p *PostgresStore) lookupADRAssetRefs(ctx context.Context, ids []domain.ComponentID) []domain.ADRAssetRef {
	out := make([]domain.ADRAssetRef, 0, len(ids))
	for _, id := range ids {
		if c, err := p.GetComponent(ctx, id); err == nil {
			out = append(out, domain.ADRAssetRef{ID: c.ID, Name: c.Name, Type: c.Type})
		}
	}
	return out
}

func scanADRType(row kpiRowScanner) (domain.ADRType, error) {
	var t domain.ADRType
	var secRaw, fldRaw []byte
	if err := row.Scan(
		&t.ID, &t.Key, &t.Name, &t.Description, &t.ColorToken,
		&t.AllowedMetaTypes, &secRaw, &fldRaw, &t.CreatedAt, &t.UpdatedAt,
	); err != nil {
		return domain.ADRType{}, err
	}
	if t.AllowedMetaTypes == nil {
		t.AllowedMetaTypes = []string{}
	}
	_ = json.Unmarshal(secRaw, &t.ExtraSections)
	_ = json.Unmarshal(fldRaw, &t.CustomFields)
	if t.ExtraSections == nil {
		t.ExtraSections = []domain.ADRSectionDef{}
	}
	if t.CustomFields == nil {
		t.CustomFields = []domain.ADRFieldDef{}
	}
	return t, nil
}

func scanADR(row kpiRowScanner) (domain.ArchitectureDecision, error) {
	var a domain.ArchitectureDecision
	var compID, status string
	var relIDs []string
	var extraRaw, fieldsRaw []byte
	if err := row.Scan(
		&a.ID, &a.ADRNumber, &a.ADRTypeID, &a.ADRTypeKey, &a.ADRTypeName, &a.ADRTypeColor,
		&compID, &a.ComponentName, &a.ComponentType, &relIDs,
		&a.Title, &status, &a.DecisionDate, &a.Deciders,
		&a.Context, &a.Decision, &extraRaw, &fieldsRaw,
		&a.Tags, &a.CreatedBy, &a.UpdatedBy, &a.Version, &a.CreatedAt, &a.UpdatedAt,
	); err != nil {
		return domain.ArchitectureDecision{}, err
	}
	a.Code = domain.FormatADRCode(a.ADRNumber)
	a.ComponentID = domain.ComponentID(compID)
	a.Status = domain.ADRStatus(status)
	a.RelatedComponentIDs = make([]domain.ComponentID, len(relIDs))
	for i, s := range relIDs {
		a.RelatedComponentIDs[i] = domain.ComponentID(s)
	}
	if a.Tags == nil {
		a.Tags = []string{}
	}
	a.ExtraSectionsData = map[string]string{}
	a.CustomFieldsData = map[string]any{}
	_ = json.Unmarshal(extraRaw, &a.ExtraSectionsData)
	_ = json.Unmarshal(fieldsRaw, &a.CustomFieldsData)
	return a, nil
}
