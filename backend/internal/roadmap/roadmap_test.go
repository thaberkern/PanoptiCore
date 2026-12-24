package roadmap

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/landscape"
	"github.com/panopticore/panopticore/backend/internal/store"
	"github.com/panopticore/panopticore/backend/internal/tasks"
)

var (
	now       = time.Date(2027, 1, 15, 9, 0, 0, 0, time.UTC)
	architect = tasks.Actor{ID: "u-architect", Email: "a@example.org", Role: domain.RoleArchitect}
	author    = tasks.Actor{ID: "u-author", Email: "c@example.org", Role: domain.RoleContributor}
	reader    = tasks.Actor{ID: "u-reader", Email: "r@example.org", Role: domain.RoleViewer}
)

type world struct {
	t    *testing.T
	ctx  context.Context
	repo store.Repository
	svc  *Service
}

func newWorld(t *testing.T) world {
	repo := store.NewMemoryStore()
	w := world{t: t, ctx: context.Background(), repo: repo, svc: NewService(repo)}
	w.svc.now = func() time.Time { return now }
	// Meta-model and KPIs without the demo landscape
	t.Setenv("APP_ENV", "production")
	t.Setenv("SEED_DEMO_DATA", "false")
	require.NoError(t, store.SeedDefaults(w.ctx, repo, "", ""))
	for _, a := range []tasks.Actor{architect, author, reader} {
		require.NoError(t, repo.EnsureUser(w.ctx, domain.User{ID: a.ID, Email: a.Email, DisplayName: string(a.ID), Roles: []domain.Role{a.Role}, IsActive: true}))
	}
	return w
}

func (w world) add(kind, name string, phase domain.LifecyclePhase, dates map[string]string, attributes map[string]any) domain.Component {
	mm, err := w.repo.GetMetaModel(w.ctx)
	require.NoError(w.t, err)
	var element *string
	for _, et := range mm.ElementTypes {
		if et.MetaTypeKey == kind {
			element = &et.ID
			break
		}
	}
	if kind == "Application" {
		attributes = map[string]any{"tenant_model": "MultiTenant"}
	}
	c, err := w.repo.CreateComponent(w.ctx, domain.Component{Type: kind, ElementTypeID: element, Name: name, LifecyclePhase: phase, LifecycleDates: dates, Attributes: attributes}, "test", "")
	require.NoError(w.t, err)
	return c
}

func (w world) app(name string, phase domain.LifecyclePhase, dates map[string]string) domain.Component {
	return w.add("Application", name, phase, dates, nil)
}

func (w world) initiative(name, start, end string) domain.Component {
	return w.add(domain.TypeInitiative, name, domain.LifecycleActive, nil, map[string]any{domain.InitiativeStatus: "Planned", domain.InitiativeStart: start, domain.InitiativeEnd: end})
}

func (w world) relate(source domain.Component, kind string, target domain.Component) domain.Relation {
	r, err := w.repo.CreateRelation(w.ctx, domain.Relation{SourceID: source.ID, TargetID: target.ID, RelationType: kind}, "test", "")
	require.NoError(w.t, err)
	return r
}

func (w world) get(id domain.ComponentID) domain.Component {
	c, err := w.repo.GetComponent(w.ctx, id)
	require.NoError(w.t, err)
	return c
}

func input(kind string, id domain.ComponentID, day string, successors ...domain.ComponentID) ChangeInput {
	in := ChangeInput{Kind: &kind, ComponentID: &id, EffectiveDate: &day}
	if len(successors) > 0 {
		in.Successors = &successors
	}
	return in
}

func code(err error) string {
	var p *domain.Problem
	if errors.As(err, &p) {
		return p.Code
	}
	return ""
}

func kinds(list []Conflict) map[string]string {
	out := map[string]string{}
	for _, c := range list {
		out[c.Kind] = c.Date + " " + c.Asset.Name + " < " + c.Other.Name
	}
	return out
}

func TestPhasesDeviationAndConflicts(t *testing.T) {
	w := newWorld(t)
	old := w.app("Old", domain.LifecycleActive, map[string]string{"active": "2020-01-01", "end_of_life": "2027-06-30"})
	shop := w.app("Shop", domain.LifecycleActive, nil)
	late := w.app("Late", domain.LifecyclePlan, map[string]string{"active": "2026-12-01"})
	next := w.app("Next", domain.LifecyclePlan, map[string]string{"active": "2027-12-01"})
	pay := w.add("Capability", "Pay", domain.LifecycleActive, nil, nil)
	w.relate(shop, "DEPENDS_ON_APP", old)
	w.relate(old, "REALIZES_FUNCTION", pay)
	first, second := w.initiative("First", "2027-01-01", "2027-08-31"), w.initiative("Second", "2027-01-01", "2027-12-31")
	w.relate(first, domain.RelDependsOnInitiative, second)

	_, err := w.svc.AddToInitiative(w.ctx, first.ID, input(domain.ChangeReplace, old.ID, "2027-05-31", next.ID))
	require.NoError(t, err)
	r, err := w.svc.Roadmap(w.ctx, Filter{})
	require.NoError(t, err)
	assert.Equal(t, 4, r.Total)
	assert.Equal(t, map[string]string{
		landscape.ConflictDependency: "2027-05-31 Shop < Old",
		landscape.ConflictCapability: "2027-05-31 Pay < Old",
		landscape.ConflictSuccessor:  "2027-05-31 Old < Next",
		landscape.ConflictInitiative: "2027-08-31 First < Second",
	}, kinds(r.Conflicts))

	items := map[string]Item{}
	for _, i := range r.Items {
		items[i.Name] = i
	}
	assert.Equal(t, []landscape.Segment{{Phase: domain.LifecycleActive, From: "2020-01-01", To: "2027-05-31"}, {Phase: domain.LifecycleEndOfLife, From: "2027-05-31"}}, items["Old"].Segments)
	assert.Equal(t, &domain.Deviation{Phase: domain.LifecycleActive, Since: "2026-12-01"}, items["Late"].Deviation)
	assert.Nil(t, items["Old"].Deviation)
	assert.Equal(t, late.ID, items["Late"].ID)
	assert.Contains(t, items["Next"].Initiatives, first.ID)

	summary, err := w.svc.Summary(w.ctx)
	require.NoError(t, err)
	assert.Equal(t, Summary{Deviations: 1, Conflicts: 4}, summary)

	// Stopping the initiative removes its effect.
	stopped := w.get(first.ID)
	stopped.Attributes[domain.InitiativeStatus] = domain.InitiativeStopped
	_, err = w.repo.UpdateComponent(w.ctx, stopped, stopped.Version, "test", "")
	require.NoError(t, err)
	r, err = w.svc.Roadmap(w.ctx, Filter{Query: "old"})
	require.NoError(t, err)
	require.Len(t, r.Items, 1)
	assert.Equal(t, "2027-06-30", r.Items[0].Segments[1].From)
	assert.NotContains(t, kinds(r.Conflicts), landscape.ConflictInitiative)
}

func TestLandscapeAtDate(t *testing.T) {
	w := newWorld(t)
	a := w.app("A", domain.LifecycleActive, map[string]string{"end_of_life": "2027-03-01"})
	b := w.app("B", domain.LifecyclePlan, map[string]string{"active": "2027-02-01"})
	from := now.AddDate(0, 2, 0)
	_, err := w.repo.CreateRelation(w.ctx, domain.Relation{SourceID: b.ID, TargetID: a.ID, RelationType: "DEPENDS_ON_APP", ValidFrom: &from}, "test", "")
	require.NoError(t, err)
	names := func(at string) []string {
		view, err := w.svc.Landscape(w.ctx, reader, Selection{At: at})
		require.NoError(t, err)
		all, err := store.AllComponents(w.ctx, view)
		require.NoError(t, err)
		out := []string{}
		for _, c := range all {
			out = append(out, c.Name)
		}
		return out
	}
	assert.ElementsMatch(t, []string{"A", "B"}, names(""), "without a date everything stays visible")
	assert.ElementsMatch(t, []string{"A", "B"}, names("2027-02-01"))
	assert.ElementsMatch(t, []string{"B"}, names("2027-03-01"))
	view, err := w.svc.Landscape(w.ctx, reader, Selection{})
	require.NoError(t, err)
	relations, err := view.ListRelations(w.ctx, "")
	require.NoError(t, err)
	assert.Empty(t, relations, "the relation is not valid yet")
	d, err := w.svc.Differences(w.ctx, reader, Selection{At: "2027-03-01"})
	require.NoError(t, err)
	assert.Equal(t, []tasks.Asset{{ID: b.ID, Name: "B", Type: "Application"}}, d.Added)
	assert.Equal(t, []tasks.Asset{{ID: a.ID, Name: "A", Type: "Application"}}, d.Retired)
	_, err = w.svc.Landscape(w.ctx, reader, Selection{At: "2026-01-01"})
	assert.ErrorIs(t, err, domain.ErrValidation)
}

func TestReplacementMovesSelectedRelations(t *testing.T) {
	w := newWorld(t)
	old, next, user, other := w.app("Old", domain.LifecycleActive, map[string]string{"end_of_life": "2028-01-01"}), w.app("Next", domain.LifecyclePlan, nil), w.app("User", domain.LifecycleActive, nil), w.app("Other", domain.LifecycleActive, nil)
	moved, kept := w.relate(user, "DEPENDS_ON_APP", old), w.relate(other, "DEPENDS_ON_APP", old)
	i, j := w.initiative("Renewal", "2027-01-01", "2027-12-31"), w.initiative("Rival", "", "")

	_, err := w.svc.AddToInitiative(w.ctx, i.ID, input(domain.ChangeRetire, old.ID, "2028-06-01"))
	assert.Equal(t, "OUTSIDE_INITIATIVE", code(err))
	_, err = w.svc.AddToInitiative(w.ctx, old.ID, input(domain.ChangeRetire, old.ID, "2027-06-01"))
	require.ErrorIs(t, err, domain.ErrNotFound)
	ch, err := w.svc.AddToInitiative(w.ctx, i.ID, input(domain.ChangeReplace, old.ID, "2027-01-10", next.ID))
	require.NoError(t, err)
	assert.True(t, ch.Overdue)
	_, err = w.svc.AddToInitiative(w.ctx, j.ID, input(domain.ChangeRetire, old.ID, "2027-06-01"))
	assert.Equal(t, "ALREADY_RETIRED", code(err))
	assert.EqualError(t, err, "Renewal")

	// An error in the last step leaves everything as it was.
	_, err = w.svc.Complete(w.ctx, author, ch.ID, Completion{Relations: []Move{{RelationID: moved.ID}, {RelationID: "unknown"}}})
	require.Error(t, err)
	assert.Equal(t, domain.LifecycleActive, w.get(old.ID).LifecyclePhase)
	relations, err := w.repo.ListRelations(w.ctx, old.ID)
	require.NoError(t, err)
	assert.Len(t, relations, 2)

	done, err := w.svc.Complete(w.ctx, author, ch.ID, Completion{Relations: []Move{{RelationID: moved.ID}}, Version: ch.Version})
	require.NoError(t, err)
	assert.NotNil(t, done.DoneAt)
	assert.Equal(t, domain.LifecycleEndOfLife, w.get(old.ID).LifecyclePhase)
	assert.Equal(t, "2027-01-15", w.get(old.ID).LifecycleDates["end_of_life"])
	assert.Equal(t, domain.LifecycleActive, w.get(next.ID).LifecyclePhase)
	relations, err = w.repo.ListRelations(w.ctx, old.ID)
	require.NoError(t, err)
	require.Len(t, relations, 1)
	assert.Equal(t, kept.ID, relations[0].ID)
	relations, err = w.repo.ListRelations(w.ctx, next.ID)
	require.NoError(t, err)
	require.Len(t, relations, 1)
	assert.Equal(t, user.ID, relations[0].SourceID)
	versions, err := w.repo.ListComponentVersions(w.ctx, old.ID)
	require.NoError(t, err)
	assert.Contains(t, fmt.Sprint(versions), "Initiative: Renewal")

	_, err = w.svc.Complete(w.ctx, author, ch.ID, Completion{})
	assert.Equal(t, "CHANGE_DONE", code(err))
	view, err := w.svc.Asset(w.ctx, next.ID)
	require.NoError(t, err)
	assert.Equal(t, "Old", view.Predecessors[0].Name)
}

func TestScenarioFromDraftToInitiative(t *testing.T) {
	w := newWorld(t)
	old := w.app("Old", domain.LifecycleActive, nil)
	pay := w.add("Capability", "Pay", domain.LifecycleActive, nil, nil)
	relation := w.relate(old, "REALIZES_FUNCTION", pay)
	name, target := "Cloud first", "2027-12-31"
	sc, err := w.svc.CreateScenario(w.ctx, author, ScenarioInput{Name: &name, TargetDate: &target})
	require.NoError(t, err)

	introduce, day := domain.ChangeIntroduce, "2027-06-01"
	draft, err := w.svc.AddToScenario(w.ctx, author, sc.ID, ChangeInput{Kind: &introduce, EffectiveDate: &day, Payload: &domain.ChangePayload{
		Name: "New", Type: "Application", ElementTypeID: old.ElementTypeID, Attributes: old.Attributes, AddRelations: []domain.PlannedRelation{{RelationType: "REALIZES_FUNCTION", TargetID: pay.ID}},
	}})
	require.NoError(t, err)
	assert.Equal(t, "New", draft.Target.Name)
	_, err = w.svc.AddToScenario(w.ctx, author, sc.ID, input(domain.ChangeReplace, old.ID, "2027-07-01", draft.Target.ID))
	require.NoError(t, err)
	change := input(domain.ChangeChange, old.ID, "2027-07-01")
	change.Payload = &domain.ChangePayload{RemoveRelations: []domain.RelationID{relation.ID}}
	_, err = w.svc.AddToScenario(w.ctx, author, sc.ID, change)
	require.NoError(t, err)
	assert.Equal(t, "ASSET_IN_USE", code(w.svc.DeleteChange(w.ctx, author, draft.ID, 0)))

	// Drafts are private, live data stays untouched.
	_, err = w.svc.Scenario(w.ctx, reader, sc.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
	_, err = w.svc.Landscape(w.ctx, reader, Selection{ScenarioID: sc.ID})
	require.ErrorIs(t, err, domain.ErrNotFound)
	assert.Equal(t, int64(1), w.get(old.ID).Version)

	columns, err := w.svc.Compare(w.ctx, author, []string{ColumnToday, ColumnInitiatives, sc.ID}, "")
	require.NoError(t, err)
	assert.Equal(t, []int{1, 1, 1}, []int{columns[0].Applications, columns[1].Applications, columns[2].Applications})
	assert.Equal(t, "New", columns[2].Introduced[0].Name)
	assert.Equal(t, "Old", columns[2].Retired[0].Name)
	assert.Empty(t, columns[2].Unsupported)
	assert.NotEmpty(t, columns[2].KPIs)

	title := "Variant"
	variant, err := w.svc.CreateScenario(w.ctx, author, ScenarioInput{Name: &title, CopyOf: sc.ID})
	require.NoError(t, err)
	assert.Equal(t, 3, variant.Changes)
	require.NoError(t, w.svc.DeleteScenario(w.ctx, author, variant.ID))

	review := domain.ScenarioInReview
	_, err = w.svc.UpdateScenario(w.ctx, author, sc.ID, ScenarioInput{Status: &review})
	require.NoError(t, err)
	_, err = w.svc.Approve(w.ctx, author, sc.ID, 0)
	require.ErrorIs(t, err, domain.ErrForbidden)

	// Changed live data must be checked first.
	live := w.get(old.ID)
	live.Description = "changed"
	_, err = w.repo.UpdateComponent(w.ctx, live, live.Version, "test", "")
	require.NoError(t, err)
	_, err = w.svc.Approve(w.ctx, architect, sc.ID, 0)
	assert.Equal(t, "SCENARIO_OUTDATED", code(err))
	back := domain.ScenarioDraft
	sc, err = w.svc.UpdateScenario(w.ctx, author, sc.ID, ScenarioInput{Status: &back})
	require.NoError(t, err)
	assert.Equal(t, 2, sc.Outdated)
	for _, ch := range sc.Entries {
		if ch.Outdated {
			_, err = w.svc.UpdateChange(w.ctx, author, ch.ID, ChangeInput{Confirm: true})
			require.NoError(t, err)
		}
	}
	_, err = w.svc.UpdateScenario(w.ctx, author, sc.ID, ScenarioInput{Status: &review})
	require.NoError(t, err)

	// Two approvals at the same time create one initiative.
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := range results {
		wg.Go(func() { _, results[i] = w.svc.Approve(w.ctx, architect, sc.ID, 0) })
	}
	wg.Wait()
	assert.True(t, (results[0] == nil) != (results[1] == nil), "%v", results)
	initiatives, err := store.AllComponentsOfType(w.ctx, w.repo, domain.TypeInitiative)
	require.NoError(t, err)
	require.Len(t, initiatives, 1)
	assert.Equal(t, "Cloud first", initiatives[0].Name)
	changes, err := w.svc.InitiativeChanges(w.ctx, initiatives[0].ID)
	require.NoError(t, err)
	assert.Len(t, changes, 3)
	apps, err := store.AllComponentsOfType(w.ctx, w.repo, "Application")
	require.NoError(t, err)
	require.Len(t, apps, 2)
	for _, c := range apps {
		if c.Name != "New" {
			continue
		}
		assert.Equal(t, domain.LifecyclePlan, c.LifecyclePhase)
		relations, err := w.repo.ListRelations(w.ctx, c.ID)
		require.NoError(t, err)
		require.Len(t, relations, 1)
		assert.Equal(t, "2027-06-01", relations[0].ValidFrom.Format(time.DateOnly))
	}
	_, err = w.svc.AddToScenario(w.ctx, author, sc.ID, input(domain.ChangeRetire, old.ID, day))
	assert.Equal(t, "SCENARIO_STATE", code(err))
	sc, err = w.svc.Scenario(w.ctx, reader, sc.ID)
	require.NoError(t, err)
	assert.Equal(t, initiatives[0].ID, *sc.InitiativeID)
}

func TestSpeed(t *testing.T) {
	w := newWorld(t)
	capabilities := make([]domain.Component, 50)
	for i := range capabilities {
		capabilities[i] = w.add("Capability", fmt.Sprintf("C%d", i), domain.LifecycleActive, nil, nil)
	}
	var previous domain.Component
	apps := make([]domain.Component, 2000)
	for i := range apps {
		apps[i] = w.app(fmt.Sprintf("App %04d", i), domain.LifecycleActive, map[string]string{"end_of_life": now.AddDate(0, 0, 30+i%700).Format(time.DateOnly)})
		w.relate(apps[i], "REALIZES_FUNCTION", capabilities[i%50])
		if i > 0 {
			w.relate(apps[i], "DEPENDS_ON_APP", previous)
		}
		previous = apps[i]
	}
	ids := make([]string, 3)
	for i := range ids {
		name, day := fmt.Sprintf("S%d", i), "2028-06-30"
		sc, err := w.svc.CreateScenario(w.ctx, author, ScenarioInput{Name: &name, TargetDate: &day})
		require.NoError(t, err)
		ids[i] = sc.ID
		_, err = w.svc.AddToScenario(w.ctx, author, sc.ID, input(domain.ChangeRetire, apps[i].ID, "2027-02-01"))
		require.NoError(t, err)
	}
	start := time.Now()
	_, err := w.svc.Roadmap(w.ctx, Filter{})
	require.NoError(t, err)
	timeline := time.Since(start)
	start = time.Now()
	_, err = w.svc.Compare(w.ctx, author, ids, "")
	require.NoError(t, err)
	compare := time.Since(start)
	t.Logf("timeline %v, comparison %v", timeline, compare)
	assert.Less(t, timeline, 2*time.Second)
	assert.Less(t, compare, 2*time.Second)
}
