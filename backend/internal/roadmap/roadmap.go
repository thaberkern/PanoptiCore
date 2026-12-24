// Package roadmap manages planned changes, initiatives and scenarios (SPEC-0025).
package roadmap

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/landscape"
	"github.com/panopticore/panopticore/backend/internal/store"
	"github.com/panopticore/panopticore/backend/internal/tasks"
	"github.com/panopticore/panopticore/backend/internal/tech"
)

// Lock serializes all changes of the plan.
const Lock = "roadmap"

// Service holds the use cases of the roadmap.
type Service struct {
	repo store.Repository
	now  func() time.Time
}

// NewService creates the service.
func NewService(repo store.Repository) *Service {
	return &Service{repo: repo, now: func() time.Time { return time.Now().UTC() }}
}

func problem(kind error, code, format string, args ...any) error {
	return &domain.Problem{Kind: kind, Code: code, Message: fmt.Sprintf(format, args...)}
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{domain.ErrValidation}, args...)...)
}

// Selection is a day and an optional scenario. Both empty means the live landscape of today.
type Selection struct {
	At         string
	ScenarioID string
}

// resolve checks the selection and returns the model and the day.
func (s *Service) resolve(ctx context.Context, actor tasks.Actor, sel Selection) (*landscape.Model, string, error) {
	now := s.now()
	today := tasks.Day(now)
	if err := tasks.ValidDay(sel.At); err != nil {
		return nil, "", err
	}
	if sel.At != "" && sel.At < today {
		return nil, "", invalid("only today and future dates are supported")
	}
	day := sel.At
	if sel.ScenarioID != "" {
		row, err := s.visible(ctx, s.repo, actor, sel.ScenarioID)
		if err != nil {
			return nil, "", err
		}
		if day == "" {
			day = row.TargetDate
		}
		// The differences of a scenario are in the future.
		day = max(day, tasks.Day(now.AddDate(0, 0, 1)))
	}
	base, err := landscape.LoadBase(ctx, s.repo, now)
	if err != nil {
		return nil, "", err
	}
	return base.Model(landscape.Options{Initiatives: true, ScenarioID: sel.ScenarioID}), cmp.Or(day, today), nil
}

// Landscape returns the selected landscape as a repository for diagrams, maps and impact analysis.
func (s *Service) Landscape(ctx context.Context, actor tasks.Actor, sel Selection) (store.Repository, error) {
	if sel.ScenarioID == "" && (sel.At == "" || sel.At == tasks.Day(s.now())) {
		return landscape.Today(s.repo), nil
	}
	m, day, err := s.resolve(ctx, actor, sel)
	if err != nil {
		return nil, err
	}
	return m.View(s.repo, day), nil
}

// Differences lists the differences between a selected landscape and today.
type Differences struct {
	At      string        `json:"at"`
	Added   []tasks.Asset `json:"added"`
	Changed []tasks.Asset `json:"changed"`
	Retired []tasks.Asset `json:"retired"`
}

// Differences compares the selected landscape with today.
func (s *Service) Differences(ctx context.Context, actor tasks.Actor, sel Selection) (Differences, error) {
	m, day, err := s.resolve(ctx, actor, sel)
	if err != nil {
		return Differences{}, err
	}
	d := m.DiffAt(day)
	return Differences{At: day, Added: assets(m, d.Added), Changed: assets(m, d.Changed), Retired: assets(m, d.Retired)}, nil
}

func asset(m *landscape.Model, id domain.ComponentID) tasks.Asset {
	c := m.Assets[id]
	return tasks.Asset{ID: id, Name: c.Name, Type: c.Type}
}

func assets(m *landscape.Model, ids []domain.ComponentID) []tasks.Asset {
	out := make([]tasks.Asset, len(ids))
	for i, id := range ids {
		out[i] = asset(m, id)
	}
	slices.SortFunc(out, func(a, b tasks.Asset) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

// Conflict is a contradiction in the plan with the names of the assets.
type Conflict struct {
	Kind  string      `json:"kind"`
	Date  string      `json:"date"`
	Asset tasks.Asset `json:"asset"`
	Other tasks.Asset `json:"other"`
}

func conflicts(m *landscape.Model) []Conflict {
	found := m.Conflicts()
	out := make([]Conflict, len(found))
	for i, c := range found {
		out[i] = Conflict{Kind: c.Kind, Date: c.Date, Asset: asset(m, c.Asset), Other: asset(m, c.Other)}
	}
	return out
}

// Item is one asset on the timeline.
type Item struct {
	tasks.Asset
	Phase        domain.LifecyclePhase `json:"phase"`
	Segments     []landscape.Segment   `json:"segments"`
	Changes      []ChangeView          `json:"changes"`
	Deviation    *domain.Deviation     `json:"deviation"`
	Conflicts    int                   `json:"conflicts"`
	Domains      []domain.ComponentID  `json:"domains"`
	Capabilities []domain.ComponentID  `json:"capabilities"`
	Products     []domain.ComponentID  `json:"products"`
	Initiatives  []domain.ComponentID  `json:"initiatives"`
}

// Initiative is a program or project with its dates.
type Initiative struct {
	tasks.Asset
	Status   string              `json:"status"`
	Start    string              `json:"start"`
	End      string              `json:"end"`
	Owner    string              `json:"owner"`
	Team     string              `json:"team"`
	ParentID *domain.ComponentID `json:"parent_id"`
	Open     int                 `json:"open_changes"`
	Overdue  int                 `json:"overdue_changes"`
}

// Roadmap is the plan of the selected assets.
type Roadmap struct {
	Today       string       `json:"today"`
	Items       []Item       `json:"items"`
	Total       int          `json:"total"`
	Initiatives []Initiative `json:"initiatives"`
	Conflicts   []Conflict   `json:"conflicts"`
	// Groups names the domains, capabilities and products of the items.
	Groups []tasks.Asset `json:"groups"`
}

// Filter selects assets of the roadmap.
type Filter struct {
	From, To   string
	Type       string
	Domain     domain.ComponentID
	Capability domain.ComponentID
	Initiative domain.ComponentID
	Query      string
	// Only limits the list to assets with a deviation, a conflict or a planned change.
	Only string
	// Limit is the highest number of assets, 0 for all.
	Limit int
}

var plannedTypes = []string{"Application", "Product", "Service", "SoftwareComponent", "MicroComponent", "ITComponent", "DataObject"}

func (s *Service) today(ctx context.Context) (*landscape.Model, error) {
	base, err := landscape.LoadBase(ctx, s.repo, s.now())
	if err != nil {
		return nil, err
	}
	return base.Model(landscape.Options{Initiatives: true}), nil
}

// Roadmap returns assets with their phases, changes and conflicts.
func (s *Service) Roadmap(ctx context.Context, f Filter) (Roadmap, error) {
	for _, day := range []string{f.From, f.To} {
		if err := tasks.ValidDay(day); err != nil {
			return Roadmap{}, err
		}
	}
	if f.Type != "" && !slices.Contains(plannedTypes, f.Type) {
		return Roadmap{}, invalid("type %q has no roadmap", f.Type)
	}
	if !slices.Contains([]string{"", "deviations", "conflicts", "changes"}, f.Only) {
		return Roadmap{}, invalid("unknown filter %q", f.Only)
	}
	m, err := s.today(ctx)
	if err != nil {
		return Roadmap{}, err
	}
	out := Roadmap{Today: m.Today, Items: []Item{}, Conflicts: conflicts(m), Initiatives: initiatives(m), Groups: []tasks.Asset{}}
	affected := map[domain.ComponentID]int{}
	for _, c := range out.Conflicts {
		affected[c.Asset.ID]++
		if c.Kind != landscape.ConflictCapability || c.Other.ID != c.Asset.ID {
			affected[c.Other.ID]++
		}
	}
	changes := map[domain.ComponentID][]ChangeView{}
	for _, ch := range m.Changes {
		view := viewOf(m, ch)
		for _, id := range append([]domain.ComponentID{ch.Asset()}, ch.Successors...) {
			changes[id] = append(changes[id], view)
		}
	}
	groups, names := groupsOf(m)
	used := map[domain.ComponentID]bool{}
	query := strings.ToLower(strings.TrimSpace(f.Query))
	for _, id := range m.Order() {
		c := m.Assets[id]
		if !slices.Contains(plannedTypes, c.Type) || f.Type != "" && c.Type != f.Type ||
			query != "" && !strings.Contains(strings.ToLower(c.Name), query) {
			continue
		}
		item := Item{
			Asset: asset(m, id), Phase: c.LifecyclePhase, Changes: nonNil(changes[id]), Deviation: c.Deviation(m.Today), Conflicts: affected[id],
			Domains: nonNil(groups["Domain"][id]), Capabilities: nonNil(groups["Capability"][id]), Products: nonNil(groups["Product"][id]),
			Initiatives: []domain.ComponentID{},
		}
		for _, ch := range item.Changes {
			if ch.InitiativeID != nil && !slices.Contains(item.Initiatives, *ch.InitiativeID) {
				item.Initiatives = append(item.Initiatives, *ch.InitiativeID)
			}
		}
		if f.Domain != "" && !slices.Contains(item.Domains, f.Domain) ||
			f.Capability != "" && !slices.Contains(item.Capabilities, f.Capability) ||
			f.Initiative != "" && !slices.Contains(item.Initiatives, f.Initiative) ||
			f.Only == "deviations" && item.Deviation == nil || f.Only == "conflicts" && item.Conflicts == 0 || f.Only == "changes" && len(item.Changes) == 0 {
			continue
		}
		item.Segments = between(m.Segments(id), f.From, f.To)
		if len(item.Segments) == 0 {
			continue
		}
		out.Total++
		if f.Limit > 0 && len(out.Items) >= f.Limit {
			continue
		}
		out.Items = append(out.Items, item)
		for _, list := range [][]domain.ComponentID{item.Domains, item.Capabilities, item.Products} {
			for _, g := range list {
				if !used[g] {
					used[g] = true
					out.Groups = append(out.Groups, names[g])
				}
			}
		}
	}
	return out, nil
}

// between drops segments outside a period.
func between(list []landscape.Segment, from, to string) []landscape.Segment {
	return slices.DeleteFunc(list, func(s landscape.Segment) bool {
		return from != "" && s.To != "" && s.To < from || to != "" && s.From > to
	})
}

func nonNil[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

// groupsOf returns the domains, capabilities and products of every asset.
func groupsOf(m *landscape.Model) (map[string]map[domain.ComponentID][]domain.ComponentID, map[domain.ComponentID]tasks.Asset) {
	components := make([]domain.Component, 0, len(m.Assets))
	for _, id := range m.Order() {
		components = append(components, m.Assets[id])
	}
	relations := m.RelationsAt(m.Today)
	scope := tech.NewScope(components, relations, m.Now())
	groups, names := map[string]map[domain.ComponentID][]domain.ComponentID{}, map[domain.ComponentID]tasks.Asset{}
	for _, kind := range []string{"Domain", "Capability", "Product"} {
		groups[kind] = map[domain.ComponentID][]domain.ComponentID{}
	}
	for _, c := range components {
		byAsset, ok := groups[c.Type]
		if !ok {
			continue
		}
		names[c.ID] = asset(m, c.ID)
		for id := range scope.Applications(c.ID) {
			byAsset[id] = append(byAsset[id], c.ID)
		}
	}
	for _, r := range relations {
		if r.RelationType == "BELONGS_TO_DOMAIN" && m.Assets[r.SourceID].Type != "Application" {
			groups["Domain"][r.SourceID] = append(groups["Domain"][r.SourceID], r.TargetID)
		}
	}
	return groups, names
}

func initiatives(m *landscape.Model) []Initiative {
	open, overdue := map[domain.ComponentID]int{}, map[domain.ComponentID]int{}
	for _, ch := range m.Base.Changes {
		if ch.InitiativeID == nil {
			continue
		}
		open[*ch.InitiativeID]++
		if ch.EffectiveDate < m.Today {
			overdue[*ch.InitiativeID]++
		}
	}
	out := []Initiative{}
	for _, id := range m.Order() {
		c := m.Assets[id]
		if c.Type != domain.TypeInitiative {
			continue
		}
		i := Initiative{
			Asset: asset(m, id), Status: c.Text(domain.InitiativeStatus), Start: c.Text(domain.InitiativeStart), End: c.Text(domain.InitiativeEnd),
			Team: c.OwnerTeamName, ParentID: c.ParentID, Open: open[id], Overdue: overdue[id],
		}
		if c.OwnerUser != nil {
			i.Owner = c.OwnerUser.DisplayName
		}
		out = append(out, i)
	}
	return out
}

// Summary counts what needs attention.
type Summary struct {
	Deviations int `json:"deviations"`
	Conflicts  int `json:"conflicts"`
	Overdue    int `json:"overdue_changes"`
}

// Summary returns the numbers for the dashboard.
func (s *Service) Summary(ctx context.Context) (Summary, error) {
	m, err := s.today(ctx)
	if err != nil {
		return Summary{}, err
	}
	out := Summary{Conflicts: len(m.Conflicts())}
	for _, id := range m.Order() {
		if c := m.Assets[id]; slices.Contains(plannedTypes, c.Type) && c.Deviation(m.Today) != nil {
			out.Deviations++
		}
	}
	for _, ch := range m.Changes {
		if ch.EffectiveDate < m.Today {
			out.Overdue++
		}
	}
	return out, nil
}

// AssetRoadmap is the plan of one asset.
type AssetRoadmap struct {
	Segments     []landscape.Segment `json:"segments"`
	Deviation    *domain.Deviation   `json:"deviation"`
	InvalidDates []string            `json:"invalid_dates"`
	Changes      []ChangeView        `json:"changes"`
	Predecessors []tasks.Asset       `json:"predecessors"`
	Successors   []tasks.Asset       `json:"successors"`
	Conflicts    []Conflict          `json:"conflicts"`
}

// Asset returns planned and completed changes of an asset.
func (s *Service) Asset(ctx context.Context, id domain.ComponentID) (AssetRoadmap, error) {
	m, err := s.today(ctx)
	if err != nil {
		return AssetRoadmap{}, err
	}
	c, ok := m.Assets[id]
	if !ok {
		return AssetRoadmap{}, domain.ErrNotFound
	}
	out := AssetRoadmap{
		Segments: m.Segments(id), Deviation: c.Deviation(m.Today), InvalidDates: nonNil(c.InvalidLifecycleDates()),
		Changes: []ChangeView{}, Predecessors: []tasks.Asset{}, Successors: []tasks.Asset{}, Conflicts: []Conflict{},
	}
	rows, err := landscape.LoadChanges(ctx, s.repo, store.Where{"scenario_id": nil})
	if err != nil {
		return AssetRoadmap{}, err
	}
	add := func(list *[]tasks.Asset, a tasks.Asset) {
		if a.Name != "" && !slices.Contains(*list, a) {
			*list = append(*list, a)
		}
	}
	for _, ch := range rows {
		replaced := slices.Contains(ch.Successors, id)
		if ch.Asset() != id && !replaced || ch.InitiativeID == nil || m.Assets[*ch.InitiativeID].ID == "" {
			continue
		}
		view := viewOf(m, ch)
		out.Changes = append(out.Changes, view)
		if replaced {
			add(&out.Predecessors, view.Target)
		} else {
			for _, a := range view.Successors {
				add(&out.Successors, a)
			}
		}
	}
	for _, conflict := range conflicts(m) {
		if conflict.Asset.ID == id || conflict.Other.ID == id {
			out.Conflicts = append(out.Conflicts, conflict)
		}
	}
	return out, nil
}
