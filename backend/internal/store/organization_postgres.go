package store

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// organizationLock is the key of the advisory lock that serializes changes to the organization.
const organizationLock = 240024

func (s *PostgresStore) LoadOrganization(ctx context.Context) (*domain.Organization, error) {
	tx, err := s.beginSnapshot(ctx)
	if err != nil {
		return nil, fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return loadOrganization(ctx, tx)
}

func (s *PostgresStore) ChangeOrganization(ctx context.Context, change func(*domain.Organization) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, organizationLock); err != nil {
		return fmt.Errorf("locking organization: %w", err)
	}
	before, err := loadOrganization(ctx, tx)
	if err != nil {
		return err
	}
	after := before.Clone()
	if err := change(after); err != nil {
		return err
	}
	touchEmployees(before, after)
	if err := saveOrganization(ctx, tx, before, after); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing organization: %w", err)
	}
	return nil
}

// checkOwnerTeam requires an existing team as a new owner team. A deleted team may stay.
func (s *PostgresStore) checkOwnerTeam(ctx context.Context, id *domain.ComponentID, component domain.ComponentID) error {
	if id == nil || *id == "" {
		return nil
	}
	var ok bool
	if err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM components WHERE id::text = $1 AND type = 'Team' AND deleted_at IS NULL)
		    OR EXISTS(SELECT 1 FROM components WHERE id::text = $2 AND owner_team_id::text = $1)
	`, string(*id), string(component)).Scan(&ok); err != nil {
		return fmt.Errorf("checking owner team: %w", err)
	}
	if !ok {
		return fmt.Errorf("%w: owner_team_id must refer to a team", domain.ErrValidation)
	}
	return nil
}

// ownerTeamNames returns the names of all existing owner teams of the given components.
func (s *PostgresStore) ownerTeamNames(ctx context.Context, items []domain.Component) map[domain.ComponentID]string {
	ids := map[string]struct{}{}
	for _, c := range items {
		if c.OwnerTeamID != nil {
			ids[string(*c.OwnerTeamID)] = struct{}{}
		}
	}
	names := make(map[domain.ComponentID]string, len(ids))
	if len(ids) == 0 {
		return names
	}
	rows, err := s.pool.Query(ctx, `SELECT id::text, name FROM components WHERE id::text = ANY($1) AND deleted_at IS NULL`,
		slices.Collect(maps.Keys(ids)))
	if err != nil {
		return names
	}
	var id, name string
	_, _ = pgx.ForEachRow(rows, []any{&id, &name}, func() error { names[domain.ComponentID(id)] = name; return nil })
	return names
}

func eachRow(ctx context.Context, tx pgx.Tx, sql string, targets []any, fn func()) error {
	rows, err := tx.Query(ctx, sql)
	if err != nil {
		return fmt.Errorf("loading organization: %w", err)
	}
	if _, err := pgx.ForEachRow(rows, targets, func() error { fn(); return nil }); err != nil {
		return fmt.Errorf("loading organization: %w", err)
	}
	return nil
}

func loadOrganization(ctx context.Context, tx pgx.Tx) (*domain.Organization, error) {
	o := domain.NewOrganization()
	var (
		loc            domain.Location
		tag            domain.EmployeeTag
		role           domain.OrgRole
		emp            domain.Employee
		employee, ref  string
		team, teamName string
		isHome         bool
	)
	queries := []struct {
		sql     string
		targets []any
		add     func()
	}{
		{`SELECT id::text, name, city, country_code FROM locations`,
			[]any{&loc.ID, &loc.Name, &loc.City, &loc.CountryCode}, func() { o.Locations[loc.ID] = loc }},
		{`SELECT id::text, name FROM employee_tags`,
			[]any{&tag.ID, &tag.Name}, func() { o.Tags[tag.ID] = tag }},
		{`SELECT id::text, name, sort_order FROM org_roles`,
			[]any{&role.ID, &role.Name, &role.SortOrder}, func() { o.Roles[role.ID] = role }},
		{`SELECT id::text, name FROM components WHERE type = 'Team' AND deleted_at IS NULL`,
			[]any{&team, &teamName}, func() { o.Teams[domain.ComponentID(team)] = teamName }},
		{`SELECT id::text, name, email, COALESCE(location_id::text, ''), COALESCE(org_role_id::text, ''),
			COALESCE(manager_id::text, ''), COALESCE(external_id, ''), version, created_at, updated_at FROM employees`,
			[]any{&emp.ID, &emp.Name, &emp.Email, &emp.LocationID, &emp.RoleID, &emp.ManagerID, &emp.ExternalID,
				&emp.Version, &emp.CreatedAt, &emp.UpdatedAt}, func() { o.Employees[emp.ID] = emp }},
		{`SELECT employee_id::text, tag_id::text FROM employee_tag_assignments ORDER BY tag_id`,
			[]any{&employee, &ref}, func() {
				e := o.Employees[employee]
				e.TagIDs = append(e.TagIDs, ref)
				o.Employees[employee] = e
			}},
		{`SELECT m.employee_id::text, m.team_id::text, m.is_home
			FROM team_members m JOIN components c ON c.id = m.team_id AND c.type = 'Team' AND c.deleted_at IS NULL
			ORDER BY m.is_home DESC, m.team_id`,
			[]any{&employee, &team, &isHome}, func() {
				e := o.Employees[employee]
				e.TeamIDs = append(e.TeamIDs, domain.ComponentID(team))
				if isHome {
					e.HomeTeamID = domain.ComponentID(team)
				}
				o.Employees[employee] = e
			}},
		{`SELECT l.team_id::text, l.employee_id::text
			FROM team_leads l JOIN components c ON c.id = l.team_id AND c.type = 'Team' AND c.deleted_at IS NULL`,
			[]any{&team, &employee}, func() { o.TeamLeads[domain.ComponentID(team)] = employee }},
	}
	for _, q := range queries {
		if err := eachRow(ctx, tx, q.sql, q.targets, q.add); err != nil {
			return nil, err
		}
	}
	return o, nil
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func saveOrganization(ctx context.Context, tx pgx.Tx, before, after *domain.Organization) error {
	locations := diffMaps(before.Locations, after.Locations)
	tags := diffMaps(before.Tags, after.Tags)
	roles := diffMaps(before.Roles, after.Roles)
	employees := diffMaps(before.Employees, after.Employees)
	leads := diffMaps(before.TeamLeads, after.TeamLeads)

	batch := &pgx.Batch{}
	for _, l := range locations.save {
		batch.Queue(`INSERT INTO locations (id, name, city, country_code) VALUES ($1, $2, $3, $4)
			ON CONFLICT (id) DO UPDATE SET name = $2, city = $3, country_code = $4`, l.ID, l.Name, l.City, l.CountryCode)
	}
	for _, t := range tags.save {
		batch.Queue(`INSERT INTO employee_tags (id, name) VALUES ($1, $2) ON CONFLICT (id) DO UPDATE SET name = $2`, t.ID, t.Name)
	}
	for _, r := range roles.save {
		batch.Queue(`INSERT INTO org_roles (id, name, sort_order) VALUES ($1, $2, $3)
			ON CONFLICT (id) DO UPDATE SET name = $2, sort_order = $3`, r.ID, r.Name, r.SortOrder)
	}
	for _, e := range employees.save {
		batch.Queue(`INSERT INTO employees
				(id, name, email, location_id, org_role_id, manager_id, external_id, version, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (id) DO UPDATE SET name = $2, email = $3, location_id = $4, org_role_id = $5, manager_id = $6,
				external_id = $7, version = $8, updated_at = $10`,
			e.ID, e.Name, e.Email, nullable(e.LocationID), nullable(e.RoleID), nullable(e.ManagerID), nullable(e.ExternalID),
			e.Version, e.CreatedAt, e.UpdatedAt)
	}
	if ids := slices.Collect(maps.Keys(employees.save)); len(ids) > 0 {
		batch.Queue(`DELETE FROM employee_tag_assignments WHERE employee_id = ANY($1::uuid[])`, ids)
		batch.Queue(`DELETE FROM team_members WHERE employee_id = ANY($1::uuid[])`, ids)
	}
	for _, e := range employees.save {
		for _, tagID := range e.TagIDs {
			batch.Queue(`INSERT INTO employee_tag_assignments (employee_id, tag_id) VALUES ($1, $2)`, e.ID, tagID)
		}
		for _, teamID := range e.TeamIDs {
			batch.Queue(`INSERT INTO team_members (employee_id, team_id, is_home) VALUES ($1, $2, $3)`,
				e.ID, string(teamID), teamID == e.HomeTeamID)
		}
	}
	for team, employeeID := range leads.save {
		batch.Queue(`INSERT INTO team_leads (team_id, employee_id) VALUES ($1, $2)
			ON CONFLICT (team_id) DO UPDATE SET employee_id = $2`, string(team), employeeID)
	}
	for _, team := range leads.drop {
		batch.Queue(`DELETE FROM team_leads WHERE team_id = $1`, string(team))
	}
	for _, drop := range []struct {
		table string
		ids   []string
	}{{"employees", employees.drop}, {"locations", locations.drop}, {"employee_tags", tags.drop}, {"org_roles", roles.drop}} {
		if len(drop.ids) > 0 {
			batch.Queue(`DELETE FROM `+drop.table+` WHERE id = ANY($1::uuid[])`, drop.ids)
		}
	}
	if batch.Len() == 0 {
		return nil
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return fmt.Errorf("saving organization: %w", err)
	}
	return nil
}

// beginSnapshot starts a consistent read. A surrounding transaction is used as it is.
func (s *PostgresStore) beginSnapshot(ctx context.Context) (pgx.Tx, error) {
	if pool, ok := s.pool.(*pgxpool.Pool); ok {
		return pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	}
	return s.pool.Begin(ctx)
}
