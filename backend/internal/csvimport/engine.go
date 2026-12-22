package csvimport

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

// ParsedSession holds an uploaded CSV in memory for the 4-phase wizard.
type ParsedSession struct {
	ID        string
	Filename  string
	Delimiter rune
	Headers   []string
	Rows      [][]string
	CreatedAt time.Time
}

// Engine manages temporary CSV sessions, distinct value extraction, dry-run validation, and import execution.
type Engine struct {
	mu       sync.RWMutex
	sessions map[string]*ParsedSession
}

// NewEngine creates a new CSV import Engine.
func NewEngine() *Engine {
	return &Engine{
		sessions: make(map[string]*ParsedSession),
	}
}

// Table is the content of a CSV file without blank rows.
type Table struct {
	Delimiter rune
	Headers   []string
	Rows      [][]string
	// Lines holds the line in the file where each row starts.
	Lines []int
}

// Parse auto-detects the delimiter (comma, semicolon, tab) and strips a UTF-8 BOM.
func Parse(raw []byte) (Table, error) {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	trimmed := bytes.TrimLeft(raw, "\r\n")
	skippedLines := bytes.Count(raw[:len(raw)-len(trimmed)], []byte("\n"))
	raw = trimmed
	if len(bytes.TrimSpace(raw)) == 0 {
		return Table{}, fmt.Errorf("%w: CSV file is empty", domain.ErrValidation)
	}

	table := Table{Delimiter: detectDelimiter(raw)}
	reader := csv.NewReader(bytes.NewReader(raw))
	reader.Comma = table.Delimiter
	reader.LazyQuotes = true
	reader.FieldsPerRecord = -1

	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Table{}, fmt.Errorf("%w: parsing CSV: %v", domain.ErrValidation, err)
		}
		if table.Headers == nil {
			table.Headers = make([]string, len(record))
			for i, h := range record {
				table.Headers[i] = strings.TrimSpace(h)
			}
			continue
		}
		if isBlankRow(record) {
			continue
		}
		row := make([]string, len(table.Headers))
		for i := 0; i < len(row) && i < len(record); i++ {
			row[i] = strings.TrimSpace(record[i])
		}
		line, _ := reader.FieldPos(0)
		table.Rows = append(table.Rows, row)
		table.Lines = append(table.Lines, line+skippedLines)
	}
	if len(table.Rows) == 0 {
		return Table{}, fmt.Errorf("%w: CSV must contain a header row and at least one data row", domain.ErrValidation)
	}
	return table, nil
}

// ParseCSV parses an uploaded file and stores a session.
func (e *Engine) ParseCSV(filename string, raw []byte) (domain.CSVParseResponse, error) {
	table, err := Parse(raw)
	if err != nil {
		return domain.CSVParseResponse{}, err
	}
	delim, headers, rows := table.Delimiter, table.Headers, table.Rows

	if filename == "" {
		filename = "upload.csv"
	}
	sess := &ParsedSession{
		ID:        uuid.NewString(),
		Filename:  filename,
		Delimiter: delim,
		Headers:   headers,
		Rows:      rows,
		CreatedAt: time.Now().UTC(),
	}

	e.mu.Lock()
	e.pruneExpiredLocked()
	e.sessions[sess.ID] = sess
	e.mu.Unlock()

	previewLen := len(rows)
	if previewLen > 5 {
		previewLen = 5
	}

	return domain.CSVParseResponse{
		SessionID: sess.ID,
		Filename:  sess.Filename,
		Delimiter: string(delim),
		Headers:   headers,
		RowCount:  len(rows),
		Preview:   rows[:previewLen],
	}, nil
}

func (e *Engine) getSession(id string) (*ParsedSession, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	s, ok := e.sessions[id]
	if !ok {
		return nil, fmt.Errorf("%w: import session expired or not found", domain.ErrNotFound)
	}
	return s, nil
}

func (e *Engine) pruneExpiredLocked() {
	cutoff := time.Now().UTC().Add(-45 * time.Minute)
	for id, s := range e.sessions {
		if s.CreatedAt.Before(cutoff) {
			delete(e.sessions, id)
		}
	}
}

// DistinctValues extracts unique CSV values (including empty-cell counts) for every mapped target field.
func (e *Engine) DistinctValues(sessionID string, columnMapping map[string]string) (domain.CSVDistinctValuesResponse, error) {
	sess, err := e.getSession(sessionID)
	if err != nil {
		return domain.CSVDistinctValuesResponse{}, err
	}

	headerIdx := map[string]int{}
	for i, h := range sess.Headers {
		headerIdx[h] = i
	}

	counts := map[string]map[string]int{}
	for csvHeader, targetField := range columnMapping {
		if targetField == "" {
			continue
		}
		colIdx, ok := headerIdx[csvHeader]
		if !ok {
			continue
		}
		if counts[targetField] == nil {
			counts[targetField] = map[string]int{}
		}
		for _, row := range sess.Rows {
			v := ""
			if colIdx < len(row) {
				v = strings.TrimSpace(row[colIdx])
			}
			counts[targetField][v]++
		}
	}

	out := make(map[string][]domain.CSVDistinctValue, len(counts))
	for field, vals := range counts {
		list := make([]domain.CSVDistinctValue, 0, len(vals))
		for v, cnt := range vals {
			list = append(list, domain.CSVDistinctValue{Value: v, Count: cnt})
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].Value == "" {
				return false
			}
			if list[j].Value == "" {
				return true
			}
			if list[i].Count != list[j].Count {
				return list[i].Count > list[j].Count
			}
			return list[i].Value < list[j].Value
		})
		out[field] = list
	}
	return domain.CSVDistinctValuesResponse{Fields: out}, nil
}

// Run executes Phase 4 (dryRun=true for validation preview, dryRun=false for actual versioned import).
func (e *Engine) Run(
	ctx context.Context,
	repo store.Repository,
	sessionID string,
	cfg domain.CSVMappingConfig,
	changedBy string,
	dryRun bool,
) (domain.CSVImportReport, error) {
	sess, err := e.getSession(sessionID)
	if err != nil {
		return domain.CSVImportReport{}, err
	}

	if cfg.MetaTypeKey == "" {
		cfg.MetaTypeKey = "Capability"
	}
	if cfg.DuplicateStrategy == "" {
		cfg.DuplicateStrategy = "upsert"
	}
	if cfg.HierarchyMode == "" {
		if cfg.MetaTypeKey == "Capability" {
			cfg.HierarchyMode = "wide"
		} else {
			cfg.HierarchyMode = "flat"
		}
	}

	mm, err := repo.GetMetaModel(ctx)
	if err != nil {
		return domain.CSVImportReport{}, err
	}
	components, err := store.AllComponentsOfType(ctx, repo, cfg.MetaTypeKey)
	if err != nil {
		return domain.CSVImportReport{}, err
	}

	// Build lookup index of existing components for duplicate/parent resolution
	// For Capabilities: key = "<parentID>|<lowerName>"
	// For flat types: key = "<lowerName>"
	existingByKey := map[string]domain.Component{}
	existingByName := map[string]domain.Component{}
	for _, c := range components {
		pID := ""
		if c.ParentID != nil {
			pID = string(*c.ParentID)
		}
		existingByKey[pID+"|"+strings.ToLower(c.Name)] = c
		existingByName[strings.ToLower(c.Name)] = c
	}

	headerIdx := map[string]int{}
	for i, h := range sess.Headers {
		headerIdx[h] = i
	}

	report := domain.CSVImportReport{
		DryRun:    dryRun,
		TotalRows: len(sess.Rows),
		Issues:    []domain.CSVRowIssue{},
	}

	reason := fmt.Sprintf("CSV Import: %s", sess.Filename)

	// Helper to read + apply value mapping (including empty-cell "" mapping) + default fallback for a row
	resolveField := func(row []string, targetField string) any {
		for csvHeader, mapped := range cfg.ColumnMapping {
			if mapped == targetField {
				if idx, ok := headerIdx[csvHeader]; ok && idx < len(row) {
					rawVal := strings.TrimSpace(row[idx])
					if vm, ok2 := cfg.ValueMapping[targetField]; ok2 {
						if mappedVal, hasMap := vm[rawVal]; hasMap && mappedVal != "" {
							return coerceValue(targetField, mappedVal, mm.Attributes)
						}
					}
					if rawVal != "" {
						return coerceValue(targetField, rawVal, mm.Attributes)
					}
				}
			}
		}
		if def, ok := cfg.DefaultValues[targetField]; ok && def != nil && fmt.Sprintf("%v", def) != "" {
			return coerceValue(targetField, fmt.Sprintf("%v", def), mm.Attributes)
		}
		return nil
	}

	// Helper to upsert or skip one component
	upsertOne := func(rowNum int, comp domain.Component, lookupKey string) (domain.Component, bool) {
		// Validate element type & attributes before writing
		if err := store.ValidateElementType(comp.Type, comp.ElementTypeID, store.ExtractLevelNumber(comp), mm.ElementTypes); err != nil {
			report.Failed++
			report.Issues = append(report.Issues, domain.CSVRowIssue{Row: rowNum, Message: err.Error()})
			return domain.Component{}, false
		}
		if err := store.ValidateComponentAttributes(comp.Type, comp.ElementTypeID, comp.Attributes, mm.Attributes, mm.AttributeSets); err != nil {
			report.Failed++
			report.Issues = append(report.Issues, domain.CSVRowIssue{Row: rowNum, Message: err.Error()})
			return domain.Component{}, false
		}

		if existing, exists := existingByKey[lookupKey]; exists {
			if strings.EqualFold(cfg.DuplicateStrategy, "skip") {
				report.Skipped++
				return existing, true
			}
			comp.ID = existing.ID
			if comp.Description == "" {
				comp.Description = existing.Description
			}
			if comp.LifecyclePhase == "" {
				comp.LifecyclePhase = existing.LifecyclePhase
			}
			if !dryRun {
				updated, uErr := repo.UpdateComponent(ctx, comp, existing.Version, changedBy, reason)
				if uErr != nil {
					report.Failed++
					report.Issues = append(report.Issues, domain.CSVRowIssue{Row: rowNum, Message: uErr.Error()})
					return domain.Component{}, false
				}
				existingByKey[lookupKey] = updated
				existingByName[strings.ToLower(updated.Name)] = updated
				report.Updated++
				return updated, true
			}
			report.Updated++
			return existing, true
		}

		if comp.LifecyclePhase == "" {
			comp.LifecyclePhase = domain.LifecycleActive
		}
		if !dryRun {
			created, cErr := repo.CreateComponent(ctx, comp, changedBy, reason)
			if cErr != nil {
				report.Failed++
				report.Issues = append(report.Issues, domain.CSVRowIssue{Row: rowNum, Message: cErr.Error()})
				return domain.Component{}, false
			}
			existingByKey[lookupKey] = created
			existingByName[strings.ToLower(created.Name)] = created
			report.Created++
			return created, true
		}

		// Dry-run virtual ID so child rows in same CSV can reference this parent
		comp.ID = domain.ComponentID("dry-" + uuid.NewString())
		existingByKey[lookupKey] = comp
		existingByName[strings.ToLower(comp.Name)] = comp
		report.Created++
		return comp, true
	}

	buildRowAttrs := func(row []string) (desc string, phase domain.LifecyclePhase, etID *string, tags []string, attrs map[string]any) {
		attrs = map[string]any{}
		if v := resolveField(row, "description"); v != nil {
			desc = fmt.Sprintf("%v", v)
		}
		if v := resolveField(row, "lifecycle_phase"); v != nil {
			phase = domain.LifecyclePhase(fmt.Sprintf("%v", v))
		}
		if v := resolveField(row, "element_type_id"); v != nil {
			s := fmt.Sprintf("%v", v)
			if s != "" {
				etID = &s
			}
		}
		if v := resolveField(row, "tags"); v != nil {
			for _, p := range strings.Split(fmt.Sprintf("%v", v), ",") {
				if trimmed := strings.TrimSpace(p); trimmed != "" {
					tags = append(tags, trimmed)
				}
			}
		}
		for _, def := range mm.Attributes {
			if v := resolveField(row, "attr:"+def.Key); v != nil {
				attrs[def.Key] = v
			}
		}
		return desc, phase, etID, tags, attrs
	}

	switch {
	case cfg.MetaTypeKey == "Capability" && cfg.HierarchyMode == "wide":
		// Find all mapped level_1 .. level_N columns
		maxLevel := 0
		for _, mapped := range cfg.ColumnMapping {
			if strings.HasPrefix(mapped, "level_") {
				if n, nErr := strconv.Atoi(strings.TrimPrefix(mapped, "level_")); nErr == nil && n > maxLevel {
					maxLevel = n
				}
			}
		}
		if maxLevel == 0 {
			return report, fmt.Errorf("%w: wide mode requires at least one level_1..level_N column mapped", domain.ErrValidation)
		}

		for i, row := range sess.Rows {
			rowNum := i + 2 // 1-based including header
			// Determine deepest non-empty level on this row
			deepest := 0
			levelNames := make([]string, maxLevel+1)
			for lvl := 1; lvl <= maxLevel; lvl++ {
				if v := resolveField(row, fmt.Sprintf("level_%d", lvl)); v != nil {
					s := strings.TrimSpace(fmt.Sprintf("%v", v))
					if s != "" {
						levelNames[lvl] = s
						deepest = lvl
					}
				}
			}
			if deepest == 0 {
				report.Skipped++
				continue
			}

			desc, phase, etID, tags, attrs := buildRowAttrs(row)
			var parentID *domain.ComponentID
			for lvl := 1; lvl <= deepest; lvl++ {
				name := levelNames[lvl]
				if name == "" {
					report.Failed++
					report.Issues = append(report.Issues, domain.CSVRowIssue{
						Row:     rowNum,
						Message: fmt.Sprintf("strict N-1 hierarchy violated: Level %d is empty while Level %d (%q) is set", lvl, deepest, levelNames[deepest]),
					})
					break
				}
				pStr := ""
				if parentID != nil {
					pStr = string(*parentID)
				}
				lKey := pStr + "|" + strings.ToLower(name)

				// Intermediate ancestor already exists? Reuse it without counting as duplicate update
				if lvl < deepest {
					if ex, ok := existingByKey[lKey]; ok {
						idCopy := ex.ID
						parentID = &idCopy
						continue
					}
				}

				nodeAttrs := map[string]any{"level_number": lvl}
				nodeDesc := ""
				nodeTags := []string{}
				if lvl == deepest {
					for k, v := range attrs {
						nodeAttrs[k] = v
					}
					nodeDesc = desc
					nodeTags = tags
				}

				comp := domain.Component{
					Type:           "Capability",
					ElementTypeID:  etID,
					ParentID:       parentID,
					Name:           name,
					Description:    nodeDesc,
					LifecyclePhase: phase,
					Tags:           nodeTags,
					Attributes:     nodeAttrs,
				}
				saved, ok := upsertOne(rowNum, comp, lKey)
				if !ok {
					break
				}
				idCopy := saved.ID
				parentID = &idCopy
			}
		}

	case cfg.MetaTypeKey == "Capability" && cfg.HierarchyMode == "parent_ref":
		type indexedRow struct {
			rowNum int
			level  int
			row    []string
		}
		ordered := make([]indexedRow, 0, len(sess.Rows))
		for i, row := range sess.Rows {
			lvl := 1
			if v := resolveField(row, "level_number"); v != nil {
				if n, nErr := strconv.Atoi(strings.TrimPrefix(strings.ToLower(fmt.Sprintf("%v", v)), "l")); nErr == nil && n >= 1 {
					lvl = n
				}
			}
			ordered = append(ordered, indexedRow{rowNum: i + 2, level: lvl, row: row})
		}
		sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].level < ordered[j].level })

		for _, item := range ordered {
			nameVal := resolveField(item.row, "name")
			if nameVal == nil || strings.TrimSpace(fmt.Sprintf("%v", nameVal)) == "" {
				report.Failed++
				report.Issues = append(report.Issues, domain.CSVRowIssue{Row: item.rowNum, Message: "name is required"})
				continue
			}
			name := strings.TrimSpace(fmt.Sprintf("%v", nameVal))
			desc, phase, etID, tags, attrs := buildRowAttrs(item.row)
			attrs["level_number"] = item.level

			var parentID *domain.ComponentID
			if item.level > 1 {
				pRef := resolveField(item.row, "parent_ref")
				if pRef == nil || strings.TrimSpace(fmt.Sprintf("%v", pRef)) == "" {
					report.Failed++
					report.Issues = append(report.Issues, domain.CSVRowIssue{Row: item.rowNum, Message: fmt.Sprintf("Level %d capability requires parent_ref", item.level)})
					continue
				}
				pKey := strings.ToLower(strings.TrimSpace(fmt.Sprintf("%v", pRef)))
				parentComp, ok := existingByName[pKey]
				if !ok {
					report.Failed++
					report.Issues = append(report.Issues, domain.CSVRowIssue{Row: item.rowNum, Message: fmt.Sprintf("parent capability %q not found", pRef)})
					continue
				}
				idCopy := parentComp.ID
				parentID = &idCopy
			}

			pStr := ""
			if parentID != nil {
				pStr = string(*parentID)
			}
			lKey := pStr + "|" + strings.ToLower(name)
			upsertOne(item.rowNum, domain.Component{
				Type:           "Capability",
				ElementTypeID:  etID,
				ParentID:       parentID,
				Name:           name,
				Description:    desc,
				LifecyclePhase: phase,
				Tags:           tags,
				Attributes:     attrs,
			}, lKey)
		}

	default:
		// Generic flat import for Application, Product, SoftwareComponent, MicroComponent, etc.
		for i, row := range sess.Rows {
			rowNum := i + 2
			nameVal := resolveField(row, "name")
			if nameVal == nil || strings.TrimSpace(fmt.Sprintf("%v", nameVal)) == "" {
				report.Failed++
				report.Issues = append(report.Issues, domain.CSVRowIssue{Row: rowNum, Message: "name is required"})
				continue
			}
			name := strings.TrimSpace(fmt.Sprintf("%v", nameVal))
			desc, phase, etID, tags, attrs := buildRowAttrs(row)
			lKey := "|" + strings.ToLower(name)
			upsertOne(rowNum, domain.Component{
				Type:           cfg.MetaTypeKey,
				ElementTypeID:  etID,
				Name:           name,
				Description:    desc,
				LifecyclePhase: phase,
				Tags:           tags,
				Attributes:     attrs,
			}, lKey)
		}
	}

	return report, nil
}

func detectDelimiter(raw []byte) rune {
	firstLine := string(raw)
	if idx := strings.IndexAny(firstLine, "\r\n"); idx >= 0 {
		firstLine = firstLine[:idx]
	}
	semis := strings.Count(firstLine, ";")
	commas := strings.Count(firstLine, ",")
	tabs := strings.Count(firstLine, "\t")
	if tabs > commas && tabs > semis {
		return '\t'
	}
	if semis > commas {
		return ';'
	}
	return ','
}

func isBlankRow(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

func coerceValue(targetField, raw string, defs []domain.AttributeDefinition) any {
	if !strings.HasPrefix(targetField, "attr:") {
		return raw
	}
	key := strings.TrimPrefix(targetField, "attr:")
	for _, d := range defs {
		if d.Key == key {
			switch d.FieldType {
			case domain.FieldTypeCheckbox:
				low := strings.ToLower(strings.TrimSpace(raw))
				return low == "true" || low == "1" || low == "yes" || low == "ja" || low == "y"
			case domain.FieldTypeNumber:
				if f, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil {
					return f
				}
			case domain.FieldTypeMultiSelect:
				parts := strings.Split(raw, ",")
				out := make([]string, 0, len(parts))
				for _, p := range parts {
					if s := strings.TrimSpace(p); s != "" {
						out = append(out, s)
					}
				}
				return out
			}
		}
	}
	return raw
}
