// Package tech matches BOM entries with support dates and calculates technology risks (SPEC-0026).
package tech

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

const (
	dayFormat           = time.DateOnly
	DefaultMediumMonths = 12
	MaxAcceptanceMonths = 12
)

func dateOf(d domain.SupportDate) (time.Time, bool) {
	t, err := time.Parse(dayFormat, string(d))
	return t, err == nil
}

// ValidSupportDate reports whether d is one of the allowed forms.
func ValidSupportDate(d domain.SupportDate) bool {
	_, isDay := dateOf(d)
	return isDay || d == "" || d == domain.SupportEnded || d == domain.SupportContinues
}

func hasEnded(d domain.SupportDate, today time.Time) bool {
	end, isDay := dateOf(d)
	return d == domain.SupportEnded || (isDay && !end.After(today))
}

// CycleLevel returns the level of a release cycle and the next day on which it can change.
func CycleLevel(c domain.TechCycle, today time.Time, mediumMonths int) (level domain.TechLevel, nextChange string) {
	end, isDay := dateOf(c.SecuritySupport)
	switch {
	case hasEnded(c.SecuritySupport, today):
		if c.ExtendedSupport == "" || hasEnded(c.ExtendedSupport, today) {
			return domain.TechHigh, ""
		}
		if _, ok := dateOf(c.ExtendedSupport); ok {
			nextChange = string(c.ExtendedSupport)
		}
		return domain.TechMedium, nextChange
	case isDay:
		warnFrom := end.AddDate(0, -mediumMonths, 0)
		if warnFrom.After(today) {
			return domain.TechLow, warnFrom.Format(dayFormat)
		}
		return domain.TechMedium, end.Format(dayFormat)
	case c.SecuritySupport == domain.SupportContinues:
		return domain.TechLow, ""
	default:
		return domain.TechUnknown, ""
	}
}

// Finding is a BOM entry with its technology.
type Finding struct {
	Entry   domain.BOMEntry
	Product *domain.TechProduct
	Cycle   *domain.TechCycle
	Level   domain.TechLevel
	// Relevant is false for ignored entries and libraries outside the catalog.
	Relevant        bool
	Vulnerabilities *domain.PackageVulnerabilities
	next            string
}

// Input is everything the calculation depends on.
type Input struct {
	Components      []domain.Component
	Relations       []domain.Relation
	BOM             map[domain.ComponentID][]domain.BOMEntry
	Catalog         *Catalog
	Acceptances     []domain.TechAcceptance
	Vulnerabilities map[string]domain.PackageVulnerabilities
	MediumMonths    int
	Today           time.Time
}

// Engine evaluates an Input.
type Engine struct {
	in          Input
	byID        map[domain.ComponentID]domain.Component
	uses        map[domain.ComponentID][]domain.ComponentID
	findings    map[domain.ComponentID][]Finding
	acceptances map[domain.ComponentID][]domain.TechAcceptance
}

// Assessable reports whether assets of this type have a technology risk of their own.
func Assessable(typeKey string) bool {
	switch typeKey {
	case "Application", "SoftwareComponent", "MicroComponent", "ITComponent":
		return true
	}
	return false
}

func NewEngine(in Input) *Engine {
	if in.MediumMonths <= 0 {
		in.MediumMonths = DefaultMediumMonths
	}
	in.Today = in.Today.UTC().Truncate(24 * time.Hour)
	e := &Engine{
		in:          in,
		byID:        make(map[domain.ComponentID]domain.Component, len(in.Components)),
		uses:        map[domain.ComponentID][]domain.ComponentID{},
		findings:    make(map[domain.ComponentID][]Finding, len(in.BOM)),
		acceptances: map[domain.ComponentID][]domain.TechAcceptance{},
	}
	for _, c := range in.Components {
		e.byID[c.ID] = c
	}
	valid := slices.DeleteFunc(slices.Clone(in.Relations), func(r domain.Relation) bool { return !r.ValidAt(in.Today) })
	children, _ := store.BuildHierarchyChildren(in.Components, valid)
	for id, kids := range children {
		for _, kid := range kids {
			if Assessable(e.byID[id].Type) && Assessable(e.byID[kid].Type) {
				e.uses[id] = append(e.uses[id], kid)
			}
		}
	}
	for _, r := range valid {
		if r.RelationType == "RUNS_ON" {
			e.uses[r.SourceID] = append(e.uses[r.SourceID], r.TargetID)
		}
	}
	for id, entries := range in.BOM {
		if _, exists := e.byID[id]; !exists {
			continue
		}
		for _, entry := range entries {
			e.findings[id] = append(e.findings[id], e.evaluate(entry))
		}
	}
	for _, a := range in.Acceptances {
		if a.ValidUntil >= in.Today.Format(dayFormat) {
			e.acceptances[a.ComponentID] = append(e.acceptances[a.ComponentID], a)
		}
	}
	return e
}

func (e *Engine) evaluate(entry domain.BOMEntry) Finding {
	f := Finding{Entry: entry, Level: domain.TechUnknown}
	match := e.in.Catalog.Match(entry)
	f.Relevant = !match.Ignored && (match.Product != nil || !isLibrary(entry.PackageType))
	f.Product = match.Product
	if match.Product != nil {
		if f.Cycle = e.in.Catalog.FindCycle(match.Product.ID, entry.Version); f.Cycle != nil {
			f.Level, f.next = CycleLevel(*f.Cycle, e.in.Today, e.in.MediumMonths)
		}
	}
	if v, ok := e.in.Vulnerabilities[PackageKey(entry)]; ok {
		f.Vulnerabilities = &v
	}
	return f
}

func (f Finding) worstVulnerability() string {
	if f.Vulnerabilities == nil {
		return ""
	}
	id := ""
	for _, v := range f.Vulnerabilities.Findings {
		switch v.Severity {
		case "critical":
			return v.ID
		case "high":
			if id == "" {
				id = v.ID
			}
		}
	}
	return id
}

// Located is a finding on the way from an asset to the component that contains it.
type Located struct {
	Finding
	ComponentID domain.ComponentID
	Path        []string
}

// Collect gathers the findings of an asset, its child components and the platforms it runs on.
func (e *Engine) Collect(id domain.ComponentID) []Located {
	var out []Located
	seen := map[domain.ComponentID]bool{}
	var visit func(id domain.ComponentID, path []string)
	visit = func(id domain.ComponentID, path []string) {
		c, exists := e.byID[id]
		if seen[id] || !exists {
			return
		}
		seen[id] = true
		path = append(slices.Clone(path), c.Name)
		for _, f := range e.findings[id] {
			out = append(out, Located{Finding: f, ComponentID: id, Path: path})
		}
		for _, next := range e.uses[id] {
			visit(next, path)
		}
	}
	visit(id, nil)
	return out
}

// Causes returns every reason for a level, the most urgent first.
func (e *Engine) Causes(found []Located) []struct {
	Level domain.TechLevel
	Cause domain.TechCause
} {
	type item = struct {
		Level domain.TechLevel
		Cause domain.TechCause
	}
	var out []item
	for _, f := range found {
		base := domain.TechCause{
			ComponentID: f.ComponentID, ComponentName: f.Path[len(f.Path)-1], Path: f.Path,
			Package: f.Entry.Name, Version: f.Entry.Version,
		}
		if f.Relevant && f.Cycle != nil && f.Level != domain.TechUnknown {
			c := base
			c.Kind, c.ProductID, c.Product, c.Cycle, c.SupportEnd = "support", f.Product.ID, f.Product.Name, f.Cycle.Cycle, f.Cycle.SecuritySupport
			out = append(out, item{f.Level, c})
		}
		if id := f.worstVulnerability(); id != "" {
			c := base
			c.Kind, c.ProductID, c.Product, c.Cycle, c.Vulnerability = "vulnerability", stripPURL(f.Entry.PURL), f.Entry.Name, f.Entry.Version, id
			out = append(out, item{domain.TechHigh, c})
		}
	}
	slices.SortStableFunc(out, func(a, b item) int {
		return cmp.Or(
			cmp.Compare(b.Level.Rank(), a.Level.Rank()),
			strings.Compare(endKey(a.Cause.SupportEnd), endKey(b.Cause.SupportEnd)),
			strings.Compare(a.Cause.Package, b.Cause.Package),
		)
	})
	return out
}

// endKey sorts ended support first and continued support last.
func endKey(d domain.SupportDate) string {
	switch d {
	case domain.SupportEnded:
		return "0"
	case domain.SupportContinues, "":
		return "9"
	}
	return string(d)
}

func (e *Engine) accepted(id domain.ComponentID, c domain.TechCause) (string, bool) {
	for _, a := range e.acceptances[id] {
		if a.ProductID == c.ProductID && a.Cycle == c.Cycle {
			return a.ValidUntil, true
		}
	}
	return "", false
}

// Risk calculates one asset. It returns nil if nothing relevant is known about its technology.
func (e *Engine) Risk(id domain.ComponentID) *domain.TechRisk {
	found := e.Collect(id)
	risk := domain.TechRisk{ComponentID: id, Level: domain.TechUnknown, Products: []string{}}
	products, relevant := map[string]bool{}, false
	earliest := func(day string) {
		if day != "" && (risk.NextChangeOn == "" || day < risk.NextChangeOn) {
			risk.NextChangeOn = day
		}
	}
	for _, f := range found {
		if !f.Relevant {
			continue
		}
		relevant = true
		if f.Level == domain.TechUnknown {
			risk.UnknownCount++
		}
		if f.Product != nil {
			products[f.Product.ID] = true
		}
		if f.Cycle != nil {
			end := f.Cycle.SecuritySupport
			if _, isDay := dateOf(end); (isDay || end == domain.SupportEnded) && (risk.SupportEnd == "" || endKey(end) < endKey(risk.SupportEnd)) {
				risk.SupportEnd = end
			}
		}
		earliest(f.next)
	}
	causes := e.Causes(found)
	if !relevant && len(causes) == 0 {
		return nil
	}
	risk.Products = slices.Sorted(maps.Keys(products))
	if len(causes) > 0 {
		risk.Level, risk.Cause = causes[0].Level, &causes[0].Cause
		risk.Accepted = risk.Level != domain.TechLow
		for _, c := range causes {
			if c.Level != risk.Level {
				break
			}
			until, ok := e.accepted(id, c.Cause)
			if !ok {
				if risk.Accepted {
					// The first open reason is more useful than an accepted one.
					cause := c.Cause
					risk.Cause = &cause
				}
				risk.Accepted = false
				continue
			}
			if day, err := time.Parse(dayFormat, until); err == nil {
				earliest(day.AddDate(0, 0, 1).Format(dayFormat))
			}
		}
	}
	return &risk
}

// All calculates every asset.
func (e *Engine) All() []domain.TechRisk {
	var out []domain.TechRisk
	for _, c := range e.in.Components {
		if Assessable(c.Type) {
			if risk := e.Risk(c.ID); risk != nil {
				out = append(out, *risk)
			}
		}
	}
	return out
}
