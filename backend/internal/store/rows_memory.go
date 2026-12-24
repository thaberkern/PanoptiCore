package store

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// memoryTable keeps rows as JSON by primary key.
type memoryTable map[string]json.RawMessage

// memoryTx is a MemoryStore inside a running transaction.
type memoryTx struct{ *MemoryStore }

func (m memoryTx) InTx(_ context.Context, _ string, fn func(Repository) error) error { return fn(m) }

// InTx runs one transaction at a time and restores the previous state on failure.
func (m *MemoryStore) InTx(_ context.Context, _ string, fn func(Repository) error) error {
	m.txMu.Lock()
	defer m.txMu.Unlock()

	m.mu.RLock()
	components, componentVersions := maps.Clone(m.components), maps.Clone(m.componentVersions)
	relations, relationVersions := maps.Clone(m.relations), maps.Clone(m.relationVersions)
	rows := make(map[string]memoryTable, len(m.rows))
	for name, table := range m.rows {
		rows[name] = maps.Clone(table)
	}
	m.mu.RUnlock()

	err := fn(memoryTx{m})
	if err != nil {
		m.mu.Lock()
		m.components, m.componentVersions = components, componentVersions
		m.relations, m.relationVersions = relations, relationVersions
		m.rows = rows
		m.mu.Unlock()
	}
	return err
}

func jsonText(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func rowMatches(raw json.RawMessage, where map[string]map[string]bool) bool {
	if len(where) == 0 {
		return true
	}
	var row map[string]json.RawMessage
	if json.Unmarshal(raw, &row) != nil {
		return false
	}
	for col, accepted := range where {
		value, ok := row[col]
		if !ok {
			value = json.RawMessage("null")
		}
		if !accepted[string(value)] {
			return false
		}
	}
	return true
}

func acceptedValues(where Where) map[string]map[string]bool {
	out := make(map[string]map[string]bool, len(where))
	for col, v := range where {
		out[col] = map[string]bool{}
		if v == nil {
			out[col]["null"] = true
			continue
		}
		for _, value := range whereValues(v) {
			out[col][jsonText(value)] = true
		}
	}
	return out
}

func (m *MemoryStore) FetchRows(_ context.Context, table string, where Where) ([]json.RawMessage, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	accepted := acceptedValues(where)
	var out []json.RawMessage
	for _, key := range slices.Sorted(maps.Keys(m.rows[table])) {
		if raw := m.rows[table][key]; rowMatches(raw, accepted) {
			out = append(out, raw)
		}
	}
	return out, nil
}

func (m *MemoryStore) PutRows(_ context.Context, table string, key, _ []string, rows json.RawMessage) error {
	var items []json.RawMessage
	if err := json.Unmarshal(rows, &items); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rows[table] == nil {
		m.rows[table] = memoryTable{}
	}
	for _, raw := range items {
		var row map[string]json.RawMessage
		if err := json.Unmarshal(raw, &row); err != nil {
			return err
		}
		parts := make([]string, len(key))
		for i, col := range key {
			parts[i] = strings.Trim(string(row[col]), `"`)
		}
		m.rows[table][strings.Join(parts, "\x00")] = slices.Clone(raw)
	}
	return nil
}

func (m *MemoryStore) RemoveRows(_ context.Context, table string, where Where) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	accepted, removed := acceptedValues(where), 0
	for key, raw := range m.rows[table] {
		if rowMatches(raw, accepted) {
			delete(m.rows[table], key)
			removed++
		}
	}
	return removed, nil
}

// AllBOMEntries loads the direct entries of every component.
func (m *MemoryStore) AllBOMEntries(_ context.Context) (map[domain.ComponentID][]domain.BOMEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[domain.ComponentID][]domain.BOMEntry, len(m.bomEntries))
	for id, list := range m.bomEntries {
		out[id] = slices.Clone(list)
	}
	return out, nil
}
