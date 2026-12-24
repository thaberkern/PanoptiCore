package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// pgDB is the part of a pool that a transaction offers as well.
type pgDB interface {
	Begin(ctx context.Context) (pgx.Tx, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// InTx runs fn in one transaction. Changes with the same lock run one after the other.
func (s *PostgresStore) InTx(ctx context.Context, lock string, fn func(Repository) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("starting tx: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if lock != "" {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, lock); err != nil {
			return fmt.Errorf("locking %s: %w", lock, err)
		}
	}
	if err := fn(&PostgresStore{pool: tx}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return rowError("transaction", err)
	}
	return nil
}

func rowError(table string, err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "22P02": // malformed UUID in a request
			return domain.ErrNotFound
		case "23505":
			return fmt.Errorf("%w: entry already exists", domain.ErrVersionConflict)
		case "23503":
			return fmt.Errorf("%w: referenced entry does not exist", domain.ErrValidation)
		}
	}
	return fmt.Errorf("accessing %s: %w", table, err)
}

// whereSQL lets PostgreSQL convert the values to the column types, so indexes stay usable.
func whereSQL(table string, where Where) (string, []any, error) {
	conds := []string{"TRUE"}
	var args []any
	for _, col := range sortedKeys(where) {
		name := pgx.Identifier{col}.Sanitize()
		if where[col] == nil {
			conds = append(conds, "t."+name+" IS NULL")
			continue
		}
		values := whereValues(where[col])
		objects := make([]map[string]any, len(values))
		for i, v := range values {
			objects[i] = map[string]any{col: v}
		}
		raw, err := json.Marshal(objects)
		if err != nil {
			return "", nil, err
		}
		args = append(args, string(raw))
		conds = append(conds, fmt.Sprintf("t.%s IN (SELECT v.%s FROM jsonb_populate_recordset(NULL::%s, $%d::jsonb) v)",
			name, name, pgx.Identifier{table}.Sanitize(), len(args)))
	}
	return strings.Join(conds, " AND "), args, nil
}

func sortedKeys(m Where) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func (s *PostgresStore) FetchRows(ctx context.Context, table string, where Where) ([]json.RawMessage, error) {
	cond, args, err := whereSQL(table, where)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT to_jsonb(t) FROM `+pgx.Identifier{table}.Sanitize()+` t WHERE `+cond, args...)
	if err != nil {
		return nil, rowError(table, err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (json.RawMessage, error) {
		var raw []byte
		err := row.Scan(&raw)
		return raw, err
	})
	if err != nil {
		return nil, rowError(table, err)
	}
	return out, nil
}

func (s *PostgresStore) PutRows(ctx context.Context, table string, key, columns []string, rows json.RawMessage) error {
	quoted := make([]string, len(columns))
	var updates []string
	for i, col := range columns {
		quoted[i] = pgx.Identifier{col}.Sanitize()
		if !slices.Contains(key, col) {
			updates = append(updates, quoted[i]+" = EXCLUDED."+quoted[i])
		}
	}
	action := "DO NOTHING"
	if len(updates) > 0 {
		action = "DO UPDATE SET " + strings.Join(updates, ", ")
	}
	name, cols := pgx.Identifier{table}.Sanitize(), strings.Join(quoted, ", ")
	_, err := s.pool.Exec(ctx, fmt.Sprintf(
		`INSERT INTO %s (%s) SELECT %s FROM jsonb_populate_recordset(NULL::%s, $1::jsonb) ON CONFLICT (%s) %s`,
		name, cols, cols, name, strings.Join(key, ", "), action), string(rows))
	if err != nil {
		return rowError(table, err)
	}
	return nil
}

func (s *PostgresStore) RemoveRows(ctx context.Context, table string, where Where) (int, error) {
	cond, args, err := whereSQL(table, where)
	if err != nil {
		return 0, err
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM `+pgx.Identifier{table}.Sanitize()+` t WHERE `+cond, args...)
	if err != nil {
		return 0, rowError(table, err)
	}
	return int(tag.RowsAffected()), nil
}

// AllBOMEntries loads the direct entries of every component.
func (s *PostgresStore) AllBOMEntries(ctx context.Context) (map[domain.ComponentID][]domain.BOMEntry, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, component_id::text, name, version, vendor, package_type, purl, license, source, created_at, updated_at
		FROM component_bom_entries ORDER BY LOWER(name) ASC, version ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("loading bom entries: %w", err)
	}
	defer rows.Close()
	out := map[domain.ComponentID][]domain.BOMEntry{}
	for rows.Next() {
		var (
			e   domain.BOMEntry
			cid string
		)
		if err := rows.Scan(&e.ID, &cid, &e.Name, &e.Version, &e.Vendor, &e.PackageType, &e.PURL, &e.License, &e.Source, &e.CreatedAt, &e.UpdatedAt); err != nil {
			return nil, fmt.Errorf("reading bom entry: %w", err)
		}
		e.ComponentID = domain.ComponentID(cid)
		out[e.ComponentID] = append(out[e.ComponentID], e)
	}
	return out, rows.Err()
}
