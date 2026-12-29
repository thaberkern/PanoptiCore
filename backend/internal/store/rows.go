package store

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// Row is a record of a table whose columns are named like its JSON fields (ADR-0009).
type Row interface {
	// Table returns the table and its primary key columns.
	Table() (name string, key []string)
}

// Where selects rows by column. A slice matches any of its values, nil matches NULL.
type Where map[string]any

// RowStore reads and writes rows as JSON. Use the typed functions below.
type RowStore interface {
	FetchRows(ctx context.Context, table string, where Where) ([]json.RawMessage, error)
	PutRows(ctx context.Context, table string, key, columns []string, rows json.RawMessage) error
	RemoveRows(ctx context.Context, table string, where Where) (int, error)
}

var columnCache sync.Map

func columnsOf(t reflect.Type) []string {
	if cached, ok := columnCache.Load(t); ok {
		return cached.([]string)
	}
	var out []string
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		if name != "" && name != "-" {
			out = append(out, name)
		}
	}
	columnCache.Store(t, out)
	return out
}

// Rows loads all rows matching where.
func Rows[T Row](ctx context.Context, repo RowStore, where Where) ([]T, error) {
	var zero T
	table, _ := zero.Table()
	raw, err := repo.FetchRows(ctx, table, where)
	if err != nil {
		return nil, err
	}
	out := make([]T, len(raw))
	for i, r := range raw {
		if err := json.Unmarshal(r, &out[i]); err != nil {
			return nil, fmt.Errorf("decoding row of %s: %w", table, err)
		}
	}
	return out, nil
}

// FirstRow loads one row or returns ErrNotFound.
func FirstRow[T Row](ctx context.Context, repo RowStore, where Where) (T, error) {
	rows, err := Rows[T](ctx, repo, where)
	if err != nil || len(rows) == 0 {
		var zero T
		if err == nil {
			err = domain.ErrNotFound
		}
		return zero, err
	}
	return rows[0], nil
}

// PutRows inserts rows or replaces those with the same key.
func PutRows[T Row](ctx context.Context, repo RowStore, rows ...T) error {
	if len(rows) == 0 {
		return nil
	}
	table, key := rows[0].Table()
	raw, err := json.Marshal(withoutNil(rows))
	if err != nil {
		return fmt.Errorf("encoding rows of %s: %w", table, err)
	}
	return repo.PutRows(ctx, table, key, columnsOf(reflect.TypeFor[T]()), raw)
}

// withoutNil returns copies whose nil lists and maps are empty, as their columns are NOT NULL.
func withoutNil[T Row](rows []T) []T {
	out := slices.Clone(rows)
	for i := range out {
		row := reflect.ValueOf(&out[i]).Elem()
		for j := range row.NumField() {
			field := row.Field(j)
			switch field.Kind() {
			case reflect.Slice:
				if field.IsNil() {
					field.Set(reflect.MakeSlice(field.Type(), 0, 0))
				}
			case reflect.Map:
				if field.IsNil() {
					field.Set(reflect.MakeMap(field.Type()))
				}
			}
		}
	}
	return out
}

// RemoveRows deletes all rows matching where and returns their number.
func RemoveRows[T Row](ctx context.Context, repo RowStore, where Where) (int, error) {
	var zero T
	table, _ := zero.Table()
	return repo.RemoveRows(ctx, table, where)
}

// whereValues returns the accepted values of a condition.
func whereValues(v any) []any {
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Slice {
		return []any{v}
	}
	out := make([]any, rv.Len())
	for i := range out {
		out[i] = rv.Index(i).Interface()
	}
	return out
}
