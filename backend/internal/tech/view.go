package tech

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

// cacheTime limits how long evaluations of another instance's changes are delayed.
const cacheTime = 30 * time.Second

type cachedEngine struct {
	engine *Engine
	at     time.Time
}

// Current returns a recent evaluation, so lists do not load the inventory for every request.
func (s *Service) Current(ctx context.Context) (*Engine, error) {
	if c := s.cached.Load(); c != nil && s.now().Sub(c.at) < cacheTime {
		return c.engine, nil
	}
	at := s.now()
	engine, err := s.Load(ctx, s.repo)
	if err != nil {
		return nil, err
	}
	s.cached.Store(&cachedEngine{engine, at})
	return engine, nil
}

// Asset is a Fact Sheet in a list.
type Asset struct {
	ID   domain.ComponentID `json:"id"`
	Name string             `json:"name"`
	Type string             `json:"type"`
}

func (e *Engine) asset(id domain.ComponentID) Asset {
	c := e.byID[id]
	return Asset{ID: id, Name: c.Name, Type: c.Type}
}

// CycleUse is a used version line of a product.
type CycleUse struct {
	Cycle    string            `json:"cycle"` // empty: no matching cycle
	Dates    *domain.TechCycle `json:"dates"`
	Level    domain.TechLevel  `json:"level"`
	Versions []string          `json:"versions"`
	Assets   []AssetUse        `json:"assets,omitempty"`
	Count    int               `json:"asset_count"`
}

// AssetUse is an application, or another asset that no application uses.
type AssetUse struct {
	Asset
	Version string   `json:"version"`
	Path    []string `json:"path"`
}

// ProductUse is a used product.
type ProductUse struct {
	Product domain.TechProduct `json:"product"`
	Level   domain.TechLevel   `json:"level"`
	Cycles  []CycleUse         `json:"cycles"`
	Count   int                `json:"asset_count"`
}

// owners returns the assets to show: all applications, and others only if no application contains them.
func (e *Engine) owners() []domain.ComponentID {
	covered := map[domain.ComponentID]bool{}
	var out []domain.ComponentID
	var cover func(id domain.ComponentID)
	cover = func(id domain.ComponentID) {
		if covered[id] {
			return
		}
		covered[id] = true
		for _, next := range e.uses[id] {
			cover(next)
		}
	}
	for _, c := range e.in.Components {
		if c.Type == "Application" {
			out = append(out, c.ID)
			cover(c.ID)
		}
	}
	for _, c := range e.in.Components {
		if !covered[c.ID] && len(e.findings[c.ID]) > 0 {
			out = append(out, c.ID)
		}
	}
	return out
}

// Products returns all used products with their versions, the most urgent first.
func (e *Engine) Products() []ProductUse {
	type cycleKey struct{ product, cycle string }
	products := map[string]*ProductUse{}
	cycles := map[cycleKey]*CycleUse{}
	assets := map[string]map[domain.ComponentID]bool{}
	for _, id := range e.owners() {
		for _, f := range e.Collect(id) {
			if !f.Relevant || f.Product == nil {
				continue
			}
			p := products[f.Product.ID]
			if p == nil {
				p = &ProductUse{Product: *f.Product, Level: domain.TechUnknown}
				products[f.Product.ID], assets[f.Product.ID] = p, map[domain.ComponentID]bool{}
			}
			assets[f.Product.ID][id] = true
			key := cycleKey{product: f.Product.ID}
			if f.Cycle != nil {
				key.cycle = f.Cycle.Cycle
			}
			c := cycles[key]
			if c == nil {
				c = &CycleUse{Cycle: key.cycle, Dates: f.Cycle, Level: f.Level, Versions: []string{}}
				cycles[key] = c
			}
			if f.Level.Rank() > p.Level.Rank() {
				p.Level = f.Level
			}
			if !slices.Contains(c.Versions, f.Entry.Version) {
				c.Versions = append(c.Versions, f.Entry.Version)
			}
			if !slices.ContainsFunc(c.Assets, func(a AssetUse) bool { return a.ID == id && a.Version == f.Entry.Version }) {
				c.Assets = append(c.Assets, AssetUse{Asset: e.asset(id), Version: f.Entry.Version, Path: f.Path})
			}
		}
	}
	for key, c := range cycles {
		slices.SortFunc(c.Versions, func(a, b string) int { return store.CompareSemVer(b, a) })
		slices.SortFunc(c.Assets, func(a, b AssetUse) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
		seen := map[domain.ComponentID]bool{}
		for _, a := range c.Assets {
			seen[a.ID] = true
		}
		c.Count = len(seen)
		products[key.product].Cycles = append(products[key.product].Cycles, *c)
	}
	out := make([]ProductUse, 0, len(products))
	for id, p := range products {
		p.Count = len(assets[id])
		slices.SortFunc(p.Cycles, func(a, b CycleUse) int { return store.CompareSemVer(b.Cycle, a.Cycle) })
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b ProductUse) int {
		return cmp.Or(cmp.Compare(b.Level.Rank(), a.Level.Rank()), cmp.Compare(b.Count, a.Count), cmp.Compare(a.Product.Name, b.Product.Name))
	})
	return out
}

// UnassignedEntry is a group of BOM entries without a product.
type UnassignedEntry struct {
	Name        string               `json:"name"`
	Vendor      string               `json:"vendor"`
	PackageType string               `json:"package_type"`
	Versions    []string             `json:"versions"`
	Count       int                  `json:"asset_count"`
	Suggestions []domain.TechProduct `json:"suggestions"`
}

// Unassigned returns relevant entries without a product, the most used first.
func (e *Engine) Unassigned() []UnassignedEntry {
	groups := map[string]*UnassignedEntry{}
	last := map[string]domain.ComponentID{}
	for _, id := range e.owners() {
		for _, f := range e.Collect(id) {
			if !f.Relevant || f.Product != nil {
				continue
			}
			key := entryKey(f.Entry.Name, f.Entry.Vendor, f.Entry.PackageType)
			g := groups[key]
			if g == nil {
				g = &UnassignedEntry{Name: f.Entry.Name, Vendor: f.Entry.Vendor, PackageType: f.Entry.PackageType, Versions: []string{}}
				groups[key] = g
			}
			if last[key] != id {
				last[key] = id
				g.Count++
			}
			if !slices.Contains(g.Versions, f.Entry.Version) {
				g.Versions = append(g.Versions, f.Entry.Version)
			}
		}
	}
	out := make([]UnassignedEntry, 0, len(groups))
	for _, g := range groups {
		slices.SortFunc(g.Versions, func(a, b string) int { return store.CompareSemVer(b, a) })
		g.Suggestions = e.in.Catalog.Suggest(g.Name)
		out = append(out, *g)
	}
	slices.SortFunc(out, func(a, b UnassignedEntry) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Vendor, b.Vendor))
	})
	return out
}

// Scope finds the applications of domains, teams, products and capabilities.
type Scope struct {
	next map[domain.ComponentID][]domain.ComponentID
	apps map[domain.ComponentID]bool
}

// NewScope builds the hierarchy from the relations valid at a point in time.
func NewScope(components []domain.Component, relations []domain.Relation, at time.Time) *Scope {
	valid := slices.DeleteFunc(slices.Clone(relations), func(r domain.Relation) bool { return !r.ValidAt(at) })
	children, _ := store.BuildHierarchyChildren(components, valid)
	s := &Scope{next: children, apps: map[domain.ComponentID]bool{}}
	for _, c := range components {
		s.apps[c.ID] = c.Type == "Application"
		if c.OwnerTeamID != nil {
			s.next[*c.OwnerTeamID] = append(s.next[*c.OwnerTeamID], c.ID)
		}
	}
	for _, r := range valid {
		switch r.RelationType {
		case "BELONGS_TO_DOMAIN":
			s.next[r.TargetID] = append(s.next[r.TargetID], r.SourceID)
		case "OWNS_APP", "OWNS_PRODUCT":
			s.next[r.SourceID] = append(s.next[r.SourceID], r.TargetID)
		}
	}
	return s
}

// Applications returns the applications below a Fact Sheet, including itself.
func (s *Scope) Applications(id domain.ComponentID) map[domain.ComponentID]bool {
	out, seen := map[domain.ComponentID]bool{}, map[domain.ComponentID]bool{}
	var visit func(id domain.ComponentID)
	visit = func(id domain.ComponentID) {
		if seen[id] {
			return
		}
		seen[id] = true
		if s.apps[id] {
			out[id] = true
			return
		}
		for _, next := range s.next[id] {
			visit(next)
		}
	}
	visit(id)
	return out
}

// Levels counts applications per level. None means that no technology is recorded.
type Levels struct {
	High     int `json:"high"`
	Medium   int `json:"medium"`
	Low      int `json:"low"`
	Unknown  int `json:"unknown"`
	None     int `json:"none"`
	Accepted int `json:"accepted"`
	Total    int `json:"total"`
}

func (l *Levels) add(risk *domain.TechRisk) {
	l.Total++
	if risk == nil {
		l.None++
		return
	}
	if risk.Accepted {
		l.Accepted++
	}
	switch risk.Level {
	case domain.TechHigh:
		l.High++
	case domain.TechMedium:
		l.Medium++
	case domain.TechLow:
		l.Low++
	default:
		l.Unknown++
	}
}

type GroupLevels struct {
	Asset
	Levels Levels `json:"levels"`
}

type QuarterEnd struct {
	Quarter      string `json:"quarter"`
	Applications int    `json:"applications"`
}

// Overview is the summary on the technology page.
type Overview struct {
	Levels       Levels        `json:"levels"`
	Quarters     []QuarterEnd  `json:"quarters"`
	Domains      []GroupLevels `json:"domains"`
	Capabilities []GroupLevels `json:"capabilities"`
}

const (
	overviewQuarters = 9 // the current one and the next 24 months
	overviewGroups   = 10
)

func quarterOf(t time.Time) string { return fmt.Sprintf("%d-Q%d", t.Year(), (int(t.Month())+2)/3) }

// Overview summarises the stored risks.
func (s *Service) Overview(ctx context.Context) (Overview, error) {
	components, scope, err := s.scope(ctx)
	if err != nil {
		return Overview{}, err
	}
	engine, err := s.Current(ctx)
	if err != nil {
		return Overview{}, err
	}
	out := Overview{Quarters: make([]QuarterEnd, overviewQuarters), Domains: []GroupLevels{}, Capabilities: []GroupLevels{}}
	today := s.now()
	start := time.Date(today.Year(), (today.Month()-1)/3*3+1, 1, 0, 0, 0, 0, time.UTC)
	index := map[string]int{}
	for i := range out.Quarters {
		out.Quarters[i].Quarter = quarterOf(start.AddDate(0, 3*i, 0))
		index[out.Quarters[i].Quarter] = i
	}
	risks := map[domain.ComponentID]*domain.TechRisk{}
	for _, c := range components {
		risks[c.ID] = c.TechRisk
		if c.Type != "Application" {
			continue
		}
		out.Levels.add(c.TechRisk)
		ends := map[int]bool{}
		for _, f := range engine.Collect(c.ID) {
			if !f.Relevant || f.Cycle == nil {
				continue
			}
			if end, ok := dateOf(f.Cycle.SecuritySupport); ok && end.After(today) {
				if i, ok := index[quarterOf(end)]; ok {
					ends[i] = true
				}
			}
		}
		for i := range ends {
			out.Quarters[i].Applications++
		}
	}
	for _, c := range components {
		if c.Type != "Domain" && c.Type != "Capability" {
			continue
		}
		g := GroupLevels{Asset: Asset{c.ID, c.Name, c.Type}, Levels: levelsOf(scope.Applications(c.ID), risks)}
		if g.Levels.High+g.Levels.Medium == 0 {
			continue
		}
		if c.Type == "Domain" {
			out.Domains = append(out.Domains, g)
		} else {
			out.Capabilities = append(out.Capabilities, g)
		}
	}
	for _, list := range []*[]GroupLevels{&out.Domains, &out.Capabilities} {
		slices.SortFunc(*list, func(a, b GroupLevels) int {
			return cmp.Or(cmp.Compare(b.Levels.High, a.Levels.High), cmp.Compare(b.Levels.Medium, a.Levels.Medium), cmp.Compare(a.Name, b.Name))
		})
		*list = (*list)[:min(overviewGroups, len(*list))]
	}
	return out, nil
}

func levelsOf(apps map[domain.ComponentID]bool, risks map[domain.ComponentID]*domain.TechRisk) Levels {
	var l Levels
	for id := range apps {
		l.add(risks[id])
	}
	return l
}

func (s *Service) scope(ctx context.Context) ([]domain.Component, *Scope, error) {
	components, err := store.AllComponents(ctx, s.repo)
	if err != nil {
		return nil, nil, err
	}
	relations, err := s.repo.ListRelations(ctx, "")
	if err != nil {
		return nil, nil, err
	}
	return components, NewScope(components, relations, s.now()), nil
}

// RiskFilter selects assets of the risk list.
type RiskFilter struct {
	Levels []string
	// Within limits the list to applications below all of these Fact Sheets.
	Within []domain.ComponentID
	Until  string
	Type   string
}

type AssetRisk struct {
	Asset
	Risk domain.TechRisk `json:"risk"`
}

// Risks lists assets with their level and cause, the most urgent first.
func (s *Service) Risks(ctx context.Context, filter RiskFilter) ([]AssetRisk, error) {
	if filter.Until != "" && !isDay(filter.Until) {
		return nil, fmt.Errorf("%w: until must be a date (YYYY-MM-DD)", domain.ErrValidation)
	}
	components, scope, err := s.scope(ctx)
	if err != nil {
		return nil, err
	}
	allowed := make([]map[domain.ComponentID]bool, len(filter.Within))
	for i, id := range filter.Within {
		allowed[i] = scope.Applications(id)
	}
	out := []AssetRisk{}
	for _, c := range components {
		if c.TechRisk == nil || (filter.Type != "" && c.Type != filter.Type) ||
			(len(filter.Levels) > 0 && !slices.Contains(filter.Levels, string(c.TechRisk.Level))) ||
			slices.ContainsFunc(allowed, func(m map[domain.ComponentID]bool) bool { return !m[c.ID] }) {
			continue
		}
		if end := string(c.TechRisk.SupportEnd); filter.Until != "" && end != string(domain.SupportEnded) && (end == "" || end > filter.Until) {
			continue
		}
		out = append(out, AssetRisk{Asset{c.ID, c.Name, c.Type}, *c.TechRisk})
	}
	slices.SortStableFunc(out, func(a, b AssetRisk) int {
		return cmp.Or(
			cmp.Compare(b.Risk.Level.Rank(), a.Risk.Level.Rank()),
			strings.Compare(endKey(a.Risk.SupportEnd), endKey(b.Risk.SupportEnd)),
			strings.Compare(a.Name, b.Name),
		)
	})
	return out, nil
}

func isDay(s string) bool {
	_, err := time.Parse(dayFormat, s)
	return err == nil
}

// EntryView is a BOM entry with its technology.
type EntryView struct {
	EntryID     string                         `json:"entry_id"`
	ComponentID domain.ComponentID             `json:"component_id"`
	Relevant    bool                           `json:"relevant"`
	Ignored     bool                           `json:"ignored"`
	Level       domain.TechLevel               `json:"level"`
	Product     *domain.TechProduct            `json:"product"`
	Cycle       *domain.TechCycle              `json:"cycle"`
	Checked     *domain.PackageVulnerabilities `json:"vulnerabilities"`
}

// ComponentView is the technology of one Fact Sheet.
type ComponentView struct {
	Risk        *domain.TechRisk        `json:"risk"`
	Causes      []CauseView             `json:"causes"`
	Entries     []EntryView             `json:"entries"`
	Acceptances []domain.TechAcceptance `json:"acceptances"`
	// Levels is set for Fact Sheets above applications.
	Levels *Levels `json:"levels,omitempty"`
}

type CauseView struct {
	Level    domain.TechLevel `json:"level"`
	Accepted bool             `json:"accepted"`
	domain.TechCause
}

// Component evaluates one Fact Sheet with current data.
func (s *Service) Component(ctx context.Context, id domain.ComponentID) (ComponentView, error) {
	c, err := s.repo.GetComponent(ctx, id)
	if err != nil {
		return ComponentView{}, err
	}
	out := ComponentView{Risk: c.TechRisk, Causes: []CauseView{}, Entries: []EntryView{}, Acceptances: []domain.TechAcceptance{}}
	if !Assessable(c.Type) {
		components, scope, err := s.scope(ctx)
		if err != nil {
			return out, err
		}
		risks := map[domain.ComponentID]*domain.TechRisk{}
		for _, other := range components {
			risks[other.ID] = other.TechRisk
		}
		if apps := scope.Applications(id); len(apps) > 0 {
			levels := levelsOf(apps, risks)
			out.Levels = &levels
		}
		return out, nil
	}
	engine, err := s.Current(ctx)
	if err != nil {
		return out, err
	}
	found := engine.Collect(id)
	out.Risk = engine.Risk(id)
	for _, f := range found {
		out.Entries = append(out.Entries, EntryView{
			EntryID: f.Entry.ID, ComponentID: f.ComponentID, Relevant: f.Relevant,
			Ignored: engine.in.Catalog.Match(f.Entry).Ignored,
			Level:   f.Level, Product: f.Product, Cycle: f.Cycle, Checked: f.Vulnerabilities,
		})
	}
	for _, cause := range engine.Causes(found) {
		if cause.Level != domain.TechHigh && cause.Level != domain.TechMedium {
			continue
		}
		_, accepted := engine.accepted(id, cause.Cause)
		out.Causes = append(out.Causes, CauseView{cause.Level, accepted, cause.Cause})
	}
	if out.Acceptances, err = store.Rows[domain.TechAcceptance](ctx, s.repo, store.Where{"component_id": id}); err != nil {
		return out, err
	}
	slices.SortFunc(out.Acceptances, func(a, b domain.TechAcceptance) int { return strings.Compare(b.ValidUntil, a.ValidUntil) })
	if out.Acceptances == nil {
		out.Acceptances = []domain.TechAcceptance{}
	}
	return out, nil
}

// changed recalculates after a change of assignments, dates or acceptances.
func (s *Service) changed(ctx context.Context) error {
	s.cached.Store(nil)
	return s.Recalculate(ctx)
}

// AssignmentInput assigns entries to a product or marks them as not relevant.
type AssignmentInput struct {
	Name        string  `json:"name"`
	Vendor      string  `json:"vendor"`
	PackageType string  `json:"package_type"`
	ProductID   *string `json:"product_id"`
	Ignored     bool    `json:"ignored"`
	// Reset removes the assignment, so the automatic matching applies again.
	Reset bool `json:"reset"`
}

const maxAssignments = 500

// Assign saves assignments. They also apply to entries imported later.
func (s *Service) Assign(ctx context.Context, items []AssignmentInput, actor string) error {
	if len(items) == 0 || len(items) > maxAssignments {
		return fmt.Errorf("%w: between 1 and %d assignments are required", domain.ErrValidation, maxAssignments)
	}
	err := s.repo.InTx(ctx, lockCatalog, func(repo store.Repository) error {
		for _, item := range items {
			key := strings.Split(entryKey(item.Name, item.Vendor, item.PackageType), "\x00")
			if key[0] == "" {
				return fmt.Errorf("%w: name is required", domain.ErrValidation)
			}
			if item.Reset {
				if _, err := store.RemoveRows[domain.TechAssignment](ctx, repo, store.Where{"name": key[0], "vendor": key[1], "package_type": key[2]}); err != nil {
					return err
				}
				continue
			}
			if item.Ignored == (item.ProductID != nil) {
				return fmt.Errorf("%w: either product_id or ignored is required", domain.ErrValidation)
			}
			if item.ProductID != nil {
				if _, err := store.FirstRow[domain.TechProduct](ctx, repo, store.Where{"id": *item.ProductID}); errors.Is(err, domain.ErrNotFound) {
					return fmt.Errorf("%w: unknown product %q", domain.ErrValidation, *item.ProductID)
				} else if err != nil {
					return err
				}
			}
			row := domain.TechAssignment{
				Name: key[0], Vendor: key[1], PackageType: key[2], ProductID: item.ProductID, CreatedBy: actor, CreatedAt: s.now(),
			}
			if err := store.PutRows(ctx, repo, row); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.changed(ctx)
}

// Accept accepts one product and version line for one asset until a day.
func (s *Service) Accept(ctx context.Context, id domain.ComponentID, in domain.TechAcceptance, actor string) (domain.TechAcceptance, error) {
	c, err := s.repo.GetComponent(ctx, id)
	if err != nil {
		return in, err
	}
	until, err := time.Parse(dayFormat, in.ValidUntil)
	today := s.now().Truncate(24 * time.Hour)
	in.Reason = strings.TrimSpace(in.Reason)
	switch {
	case !Assessable(c.Type) || in.ProductID == "":
		return in, fmt.Errorf("%w: product_id is required", domain.ErrValidation)
	case in.Reason == "" || len(in.Reason) > 2000:
		return in, fmt.Errorf("%w: a reason with at most 2000 characters is required", domain.ErrValidation)
	case err != nil || until.Before(today) || until.After(today.AddDate(0, MaxAcceptanceMonths, 0)):
		return in, fmt.Errorf("%w: valid_until must be within the next %d months", domain.ErrValidation, MaxAcceptanceMonths)
	}
	in.ID, in.ComponentID, in.CreatedBy, in.CreatedAt = uuid.NewString(), id, actor, s.now()
	if err := store.PutRows(ctx, s.repo, in); err != nil {
		return in, err
	}
	return in, s.changed(ctx)
}

// Withdraw removes an acceptance.
func (s *Service) Withdraw(ctx context.Context, id domain.ComponentID, acceptanceID string) error {
	n, err := store.RemoveRows[domain.TechAcceptance](ctx, s.repo, store.Where{"id": acceptanceID, "component_id": id})
	if err != nil {
		return err
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return s.changed(ctx)
}

// ProductDetail is a product with all its cycles.
type ProductDetail struct {
	domain.TechProduct
	Cycles []domain.TechCycle `json:"cycles"`
}

// SearchCatalog finds products by name or alias.
func (s *Service) SearchCatalog(ctx context.Context, query, source string) ([]ProductDetail, error) {
	catalog, err := LoadCatalog(ctx, s.repo)
	if err != nil {
		return nil, err
	}
	want := nameKey(query)
	out := []ProductDetail{}
	for id, p := range catalog.products {
		names := append([]string{p.Name, p.ID}, p.Aliases...)
		hasOwn := slices.ContainsFunc(catalog.cycles[id], func(c domain.TechCycle) bool { return c.Source == domain.TechSourceCustom })
		if source == domain.TechSourceCustom && p.Source != source && !hasOwn {
			continue
		}
		if want == "" || slices.ContainsFunc(names, func(n string) bool { return strings.Contains(nameKey(n), want) }) {
			cycles := slices.Clone(catalog.cycles[id])
			slices.SortFunc(cycles, func(a, b domain.TechCycle) int {
				return cmp.Or(store.CompareSemVer(b.Cycle, a.Cycle), cmp.Compare(b.Source, a.Source))
			})
			if cycles == nil {
				cycles = []domain.TechCycle{}
			}
			out = append(out, ProductDetail{*p, cycles})
		}
	}
	slices.SortFunc(out, func(a, b ProductDetail) int {
		exact := func(p ProductDetail) int {
			if nameKey(p.Name) == want || nameKey(p.ID) == want {
				return 0
			}
			return 1
		}
		return cmp.Or(cmp.Compare(exact(a), exact(b)), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	return out, nil
}

// CustomInput holds own dates for a product of the catalog (ID set) or an own product.
type CustomInput struct {
	Name     *string             `json:"name"`
	Vendor   *string             `json:"vendor"`
	Category *string             `json:"category"`
	Aliases  *[]string           `json:"aliases"`
	PURLs    *[]string           `json:"purls"`
	Cycles   *[]domain.TechCycle `json:"cycles"`
}

const maxCycles = 200

// SaveCustom creates an own product (empty id) or changes own data. Missing fields stay unchanged.
func (s *Service) SaveCustom(ctx context.Context, id string, in CustomInput) (ProductDetail, error) {
	var out ProductDetail
	err := s.repo.InTx(ctx, lockCatalog, func(repo store.Repository) error {
		product := domain.TechProduct{ID: customPrefix + uuid.NewString(), Source: domain.TechSourceCustom, Category: "app", Aliases: []string{}, PURLs: []string{}}
		if id != "" {
			var err error
			if product, err = store.FirstRow[domain.TechProduct](ctx, repo, store.Where{"id": id}); err != nil {
				return err
			}
		}
		if product.Source == domain.TechSourceCustom {
			for target, value := range map[*string]*string{&product.Name: in.Name, &product.Vendor: in.Vendor, &product.Category: in.Category} {
				if value != nil {
					*target = strings.TrimSpace(*value)
				}
			}
			if in.Aliases != nil {
				product.Aliases = cleanList(*in.Aliases)
			}
			if in.PURLs != nil {
				product.PURLs = cleanList(*in.PURLs)
			}
			if product.Name == "" || len(product.Name) > 200 {
				return fmt.Errorf("%w: name is required and must have at most 200 characters", domain.ErrValidation)
			}
			products, err := store.Rows[domain.TechProduct](ctx, repo, nil)
			if err != nil {
				return err
			}
			for _, other := range products {
				if other.ID != product.ID && strings.EqualFold(other.Name, product.Name) {
					return domain.ErrNameTaken
				}
			}
			if err := store.PutRows(ctx, repo, product); err != nil {
				return err
			}
		}
		if in.Cycles != nil {
			if err := replaceOwnCycles(ctx, repo, product.ID, *in.Cycles); err != nil {
				return err
			}
		}
		cycles, err := store.Rows[domain.TechCycle](ctx, repo, store.Where{"product_id": product.ID})
		out = ProductDetail{product, cycles}
		return err
	})
	if err != nil {
		return out, err
	}
	return out, s.changed(ctx)
}

func replaceOwnCycles(ctx context.Context, repo store.Repository, productID string, cycles []domain.TechCycle) error {
	if len(cycles) > maxCycles {
		return fmt.Errorf("%w: at most %d versions are allowed", domain.ErrValidation, maxCycles)
	}
	seen := map[string]bool{}
	rows := make([]domain.TechCycle, 0, len(cycles))
	for _, c := range cycles {
		c.Cycle, c.ProductID, c.Source = strings.TrimSpace(c.Cycle), productID, domain.TechSourceCustom
		if c.Cycle == "" || seen[c.Cycle] {
			return fmt.Errorf("%w: every version must be set and unique", domain.ErrValidation)
		}
		seen[c.Cycle] = true
		if !ValidSupportDate(c.ActiveSupport) || !ValidSupportDate(c.SecuritySupport) || !ValidSupportDate(c.ExtendedSupport) ||
			(c.ReleasedOn != "" && !isDay(c.ReleasedOn)) {
			return fmt.Errorf("%w: support of version %q must be a date, ended or supported", domain.ErrValidation, c.Cycle)
		}
		rows = append(rows, c)
	}
	if _, err := store.RemoveRows[domain.TechCycle](ctx, repo, store.Where{"product_id": productID, "source": domain.TechSourceCustom}); err != nil {
		return err
	}
	return store.PutRows(ctx, repo, rows...)
}

func cleanList(in []string) []string {
	out := []string{}
	for _, v := range in {
		if v = strings.TrimSpace(v); v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// DeleteCustom removes an own product, or the own dates of a catalog product.
func (s *Service) DeleteCustom(ctx context.Context, id string) error {
	err := s.repo.InTx(ctx, lockCatalog, func(repo store.Repository) error {
		product, err := store.FirstRow[domain.TechProduct](ctx, repo, store.Where{"id": id})
		if err != nil {
			return err
		}
		if _, err := store.RemoveRows[domain.TechCycle](ctx, repo, store.Where{"product_id": id, "source": domain.TechSourceCustom}); err != nil {
			return err
		}
		if product.Source != domain.TechSourceCustom {
			return nil
		}
		if _, err := store.RemoveRows[domain.TechAssignment](ctx, repo, store.Where{"product_id": id}); err != nil {
			return err
		}
		_, err = store.RemoveRows[domain.TechProduct](ctx, repo, store.Where{"id": id})
		return err
	})
	if err != nil {
		return err
	}
	return s.changed(ctx)
}

// SetMediumMonths changes the period in which an end of support counts as medium.
func (s *Service) SetMediumMonths(ctx context.Context, months int) error {
	if months < 1 || months > 60 {
		return fmt.Errorf("%w: medium_months must be between 1 and 60", domain.ErrValidation)
	}
	if err := store.PutRows(ctx, s.repo, domain.TechSettings{ID: "default", MediumMonths: months}); err != nil {
		return err
	}
	return s.changed(ctx)
}
