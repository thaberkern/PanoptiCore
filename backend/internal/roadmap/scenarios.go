package roadmap

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/kpi"
	"github.com/panopticore/panopticore/backend/internal/landscape"
	"github.com/panopticore/panopticore/backend/internal/store"
	"github.com/panopticore/panopticore/backend/internal/tasks"
)

// ScenarioView is a scenario with names and rights of the reader.
type ScenarioView struct {
	domain.Scenario
	Owner    *tasks.Person  `json:"owner"`
	Editors  []tasks.Person `json:"editors"`
	Changes  int            `json:"changes_count"`
	CanEdit  bool           `json:"can_edit"`
	Entries  []ChangeView   `json:"changes,omitempty"`
	Outdated int            `json:"outdated_count"`
}

// ScenarioInput holds the values of a scenario. Missing values stay unchanged.
type ScenarioInput struct {
	Name        *string          `json:"name"`
	Description *string          `json:"description"`
	TargetDate  *string          `json:"target_date"`
	Status      *string          `json:"status"`
	EditorIDs   *[]domain.UserID `json:"editor_ids"`
	// CopyOf creates a variant of another scenario.
	CopyOf  string `json:"copy_of"`
	Version int64  `json:"version"`
}

func editorsOf(ctx context.Context, repo store.Repository, id string) ([]domain.UserID, error) {
	rows, err := store.Rows[domain.ScenarioEditor](ctx, repo, store.Where{"scenario_id": id})
	out := make([]domain.UserID, len(rows))
	for i, row := range rows {
		out[i] = row.UserID
	}
	return out, err
}

func mayEdit(actor tasks.Actor, row domain.Scenario, editors []domain.UserID) bool {
	own := row.OwnerUserID != nil && *row.OwnerUserID == actor.ID || slices.Contains(editors, actor.ID)
	return actor.AtLeast(domain.RoleArchitect) || own && actor.AtLeast(domain.RoleContributor)
}

func maySee(actor tasks.Actor, row domain.Scenario, editors []domain.UserID) bool {
	return row.Status == domain.ScenarioInReview || row.Status == domain.ScenarioApproved || mayEdit(actor, row, editors)
}

// visible loads a scenario the actor may see.
func (s *Service) visible(ctx context.Context, repo store.Repository, actor tasks.Actor, id string) (domain.Scenario, error) {
	row, err := store.FirstRow[domain.Scenario](ctx, repo, store.Where{"id": id})
	if err != nil {
		return row, err
	}
	editors, err := editorsOf(ctx, repo, id)
	if err == nil && !maySee(actor, row, editors) {
		err = domain.ErrNotFound
	}
	return row, err
}

func (s *Service) editable(ctx context.Context, repo store.Repository, actor tasks.Actor, id string) (domain.Scenario, error) {
	row, err := s.visible(ctx, repo, actor, id)
	if err != nil {
		return row, err
	}
	editors, err := editorsOf(ctx, repo, id)
	if err == nil && !mayEdit(actor, row, editors) {
		err = domain.ErrForbidden
	}
	return row, err
}

func scenarioState(message string) error {
	return problem(domain.ErrVersionConflict, "SCENARIO_STATE", "%s", message)
}

// touch checks that the content of a scenario may be changed now.
func (s *Service) touch(ctx context.Context, tx store.Repository, actor tasks.Actor, id string) error {
	row, err := s.editable(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	if row.Status != domain.ScenarioDraft {
		return scenarioState("only a draft can be edited")
	}
	row.UpdatedAt = s.now()
	return store.PutRows(ctx, tx, row)
}

func (s *Service) scenarioView(ctx context.Context, repo store.Repository, actor tasks.Actor, row domain.Scenario, people map[domain.UserID]domain.User) (ScenarioView, error) {
	editors, err := editorsOf(ctx, repo, row.ID)
	out := ScenarioView{Scenario: row, Owner: tasks.PersonOf(people, row.OwnerUserID), Editors: []tasks.Person{}, CanEdit: mayEdit(actor, row, editors)}
	for _, id := range editors {
		if p := tasks.PersonOf(people, &id); p != nil {
			out.Editors = append(out.Editors, *p)
		}
	}
	return out, err
}

// Scenarios lists all scenarios the actor may see, the latest first.
func (s *Service) Scenarios(ctx context.Context, actor tasks.Actor) ([]ScenarioView, error) {
	rows, err := store.Rows[domain.Scenario](ctx, s.repo, nil)
	if err != nil {
		return nil, err
	}
	people, err := tasks.People(ctx, s.repo)
	if err != nil {
		return nil, err
	}
	changes, err := store.Rows[domain.PlannedChange](ctx, s.repo, store.Where{"initiative_id": nil})
	if err != nil {
		return nil, err
	}
	editors, err := store.Rows[domain.ScenarioEditor](ctx, s.repo, nil)
	if err != nil {
		return nil, err
	}
	count, invited := map[string]int{}, map[string][]domain.UserID{}
	for _, ch := range changes {
		count[*ch.ScenarioID]++
	}
	for _, e := range editors {
		invited[e.ScenarioID] = append(invited[e.ScenarioID], e.UserID)
	}
	out := []ScenarioView{}
	for _, row := range rows {
		if maySee(actor, row, invited[row.ID]) {
			out = append(out, ScenarioView{
				Scenario: row, Owner: tasks.PersonOf(people, row.OwnerUserID), Editors: []tasks.Person{},
				Changes: count[row.ID], CanEdit: mayEdit(actor, row, invited[row.ID]),
			})
		}
	}
	slices.SortFunc(out, func(a, b ScenarioView) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	return out, nil
}

// Scenario returns one scenario with its changes.
func (s *Service) Scenario(ctx context.Context, actor tasks.Actor, id string) (ScenarioView, error) {
	return s.scenario(ctx, s.repo, actor, id)
}

func (s *Service) scenario(ctx context.Context, repo store.Repository, actor tasks.Actor, id string) (ScenarioView, error) {
	row, err := s.visible(ctx, repo, actor, id)
	if err != nil {
		return ScenarioView{}, err
	}
	people, err := tasks.People(ctx, repo)
	if err != nil {
		return ScenarioView{}, err
	}
	out, err := s.scenarioView(ctx, repo, actor, row, people)
	if err != nil {
		return out, err
	}
	base, m, err := s.load(ctx, repo, &id)
	if err != nil {
		return out, err
	}
	out.Entries = []ChangeView{}
	for _, ch := range ownChanges(base, id) {
		view := viewOf(m, ch)
		out.Entries = append(out.Entries, view)
		if view.Outdated {
			out.Outdated++
		}
	}
	out.Changes = len(out.Entries)
	return out, nil
}

func (in ScenarioInput) apply(ctx context.Context, repo store.Repository, row *domain.Scenario) error {
	if in.Name != nil {
		row.Name = strings.TrimSpace(*in.Name)
	}
	if in.Description != nil {
		row.Description = strings.TrimSpace(*in.Description)
	}
	if in.TargetDate != nil {
		row.TargetDate = *in.TargetDate
	}
	if row.Name == "" || len(row.Name) > 200 || len(row.Description) > 5000 {
		return invalid("name is required (at most 200 characters)")
	}
	if row.TargetDate == "" {
		return invalid("target_date is required")
	}
	if err := tasks.ValidDay(row.TargetDate); err != nil {
		return err
	}
	if in.EditorIDs == nil {
		return nil
	}
	if _, err := store.RemoveRows[domain.ScenarioEditor](ctx, repo, store.Where{"scenario_id": row.ID}); err != nil {
		return err
	}
	var rows []domain.ScenarioEditor
	for i, id := range *in.EditorIDs {
		if err := tasks.CheckActive(ctx, repo, id); err != nil {
			return err
		}
		if !slices.Contains((*in.EditorIDs)[:i], id) {
			rows = append(rows, domain.ScenarioEditor{ScenarioID: row.ID, UserID: id})
		}
	}
	return store.PutRows(ctx, repo, rows...)
}

// CreateScenario adds a draft, optionally as a copy of another scenario.
func (s *Service) CreateScenario(ctx context.Context, actor tasks.Actor, in ScenarioInput) (ScenarioView, error) {
	now := s.now()
	row := domain.Scenario{ID: uuid.NewString(), OwnerUserID: &actor.ID, Status: domain.ScenarioDraft, Version: 1, CreatedAt: now, UpdatedAt: now}
	var out ScenarioView
	err := s.repo.InTx(ctx, Lock, func(tx store.Repository) error {
		var source []landscape.Change
		if in.CopyOf != "" {
			original, err := s.visible(ctx, tx, actor, in.CopyOf)
			if err != nil {
				return err
			}
			row.Description, row.TargetDate = original.Description, original.TargetDate
			if source, err = landscape.LoadChanges(ctx, tx, store.Where{"scenario_id": in.CopyOf}); err != nil {
				return err
			}
		}
		editors := in.EditorIDs
		in.EditorIDs = nil
		if err := in.apply(ctx, tx, &row); err != nil {
			return err
		}
		if err := store.PutRows(ctx, tx, row); err != nil {
			return err
		}
		in.EditorIDs = editors
		if err := in.apply(ctx, tx, &row); err != nil {
			return err
		}
		base, _, err := s.load(ctx, tx, nil)
		if err != nil {
			return err
		}
		for _, ch := range source {
			ch.ID, ch.ScenarioID, ch.Version, ch.UpdatedAt = uuid.NewString(), &row.ID, 1, now
			if err := save(ctx, tx, base, ch); err != nil {
				return err
			}
		}
		out, err = s.scenario(ctx, tx, actor, row.ID)
		return err
	})
	return out, err
}

// UpdateScenario edits a scenario or moves it to another state.
func (s *Service) UpdateScenario(ctx context.Context, actor tasks.Actor, id string, in ScenarioInput) (ScenarioView, error) {
	var out ScenarioView
	err := s.repo.InTx(ctx, Lock, func(tx store.Repository) error {
		row, err := s.editable(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if in.Version != 0 && in.Version != row.Version {
			return domain.ErrVersionConflict
		}
		if in.Name != nil || in.Description != nil || in.TargetDate != nil || in.EditorIDs != nil {
			if row.Status != domain.ScenarioDraft {
				return scenarioState("only a draft can be edited")
			}
			if err := in.apply(ctx, tx, &row); err != nil {
				return err
			}
		}
		if in.Status != nil && *in.Status != row.Status {
			switch row.Status + ">" + *in.Status {
			case domain.ScenarioDraft + ">" + domain.ScenarioInReview, domain.ScenarioInReview + ">" + domain.ScenarioDraft,
				domain.ScenarioRejected + ">" + domain.ScenarioDraft:
			case domain.ScenarioInReview + ">" + domain.ScenarioRejected:
				if !actor.AtLeast(domain.RoleArchitect) {
					return domain.ErrForbidden
				}
			default:
				return scenarioState("this change of status is not possible")
			}
			row.Status = *in.Status
		}
		row.Version++
		row.UpdatedAt = s.now()
		if err := store.PutRows(ctx, tx, row); err != nil {
			return err
		}
		out, err = s.scenario(ctx, tx, actor, id)
		return err
	})
	return out, err
}

// DeleteScenario removes a scenario with its changes. Approved ones document a decision and stay.
func (s *Service) DeleteScenario(ctx context.Context, actor tasks.Actor, id string) error {
	return s.repo.InTx(ctx, Lock, func(tx store.Repository) error {
		row, err := s.editable(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if row.Status == domain.ScenarioApproved {
			return scenarioState("an approved scenario cannot be deleted")
		}
		changes, err := store.Rows[domain.PlannedChange](ctx, tx, store.Where{"scenario_id": id})
		if err != nil {
			return err
		}
		ids := make([]string, len(changes))
		for i, ch := range changes {
			ids[i] = ch.ID
		}
		if len(ids) > 0 {
			if _, err := store.RemoveRows[domain.ChangeSuccessor](ctx, tx, store.Where{"change_id": ids}); err != nil {
				return err
			}
		}
		if _, err := store.RemoveRows[domain.PlannedChange](ctx, tx, store.Where{"scenario_id": id}); err != nil {
			return err
		}
		if _, err := store.RemoveRows[domain.ScenarioEditor](ctx, tx, store.Where{"scenario_id": id}); err != nil {
			return err
		}
		_, err = store.RemoveRows[domain.Scenario](ctx, tx, store.Where{"id": id})
		return err
	})
}

// Approve turns a scenario into an initiative, once and completely.
func (s *Service) Approve(ctx context.Context, actor tasks.Actor, id string, version int64) (ScenarioView, error) {
	if !actor.AtLeast(domain.RoleArchitect) {
		return ScenarioView{}, domain.ErrForbidden
	}
	var out ScenarioView
	err := s.repo.InTx(ctx, Lock, func(tx store.Repository) error {
		row, err := s.editable(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if row.Status != domain.ScenarioInReview {
			return scenarioState("only a scenario in review can be approved")
		}
		if version != 0 && version != row.Version {
			return domain.ErrVersionConflict
		}
		base, m, err := s.load(ctx, tx, &id)
		if err != nil {
			return err
		}
		changes := ownChanges(base, id)
		if len(changes) == 0 {
			return invalid("the scenario contains no changes")
		}
		if slices.ContainsFunc(changes, func(ch landscape.Change) bool { return outdated(m, ch) }) {
			return problem(domain.ErrVersionConflict, "SCENARIO_OUTDATED", "check the outdated entries first")
		}
		a := approval{ctx: ctx, repo: tx, now: s.now(), by: actor.Email, reason: "Scenario: " + row.Name, created: map[domain.ComponentID]domain.ComponentID{}}
		if err := a.run(base, &row, changes); err != nil {
			return err
		}
		row.Status, row.Version, row.UpdatedAt = domain.ScenarioApproved, row.Version+1, a.now
		if err := store.PutRows(ctx, tx, row); err != nil {
			return err
		}
		out, err = s.scenario(ctx, tx, actor, id)
		return err
	})
	return out, err
}

type approval struct {
	ctx        context.Context
	repo       store.Repository
	now        time.Time
	by, reason string
	// created maps assets of the scenario to their new Fact Sheets.
	created map[domain.ComponentID]domain.ComponentID
}

func (a approval) live(id domain.ComponentID) domain.ComponentID { return cmp.Or(a.created[id], id) }

func (a approval) run(base *landscape.Base, row *domain.Scenario, changes []landscape.Change) error {
	mm, err := a.repo.GetMetaModel(a.ctx)
	if err != nil {
		return err
	}
	first, last := tasks.Day(a.now), row.TargetDate
	for _, ch := range changes {
		first, last = min(first, ch.EffectiveDate), max(last, ch.EffectiveDate)
	}
	initiative := domain.Component{
		Type: domain.TypeInitiative, Name: row.Name, Description: row.Description, LifecyclePhase: domain.LifecycleActive,
		Attributes: map[string]any{domain.InitiativeStatus: "Planned", domain.InitiativeStart: first, domain.InitiativeEnd: last},
	}
	for _, et := range mm.ElementTypes {
		if et.MetaTypeKey == domain.TypeInitiative && (initiative.ElementTypeID == nil || et.Key == "project") {
			initiative.ElementTypeID = &et.ID
		}
	}
	if row.OwnerUserID != nil && tasks.CheckActive(a.ctx, a.repo, *row.OwnerUserID) == nil {
		initiative.OwnerUserID = row.OwnerUserID
	}
	if initiative, err = a.repo.CreateComponent(a.ctx, initiative, a.by, a.reason); err != nil {
		return err
	}
	row.InitiativeID = &initiative.ID

	for _, ch := range changes {
		if ch.DraftKey == "" || ch.Kind != domain.ChangeIntroduce {
			continue
		}
		c, err := a.repo.CreateComponent(a.ctx, domain.Component{
			Type: ch.Payload.Type, ElementTypeID: ch.Payload.ElementTypeID, Name: ch.Payload.Name, Description: ch.Description,
			LifecyclePhase: domain.LifecyclePlan, Attributes: maps.Clone(ch.Payload.Attributes),
		}, a.by, a.reason)
		if err != nil {
			return err
		}
		a.created[ch.Asset()] = c.ID
	}
	// The checks below see the new initiative and assets.
	base.Components[initiative.ID] = initiative
	for _, ch := range changes {
		if err := a.adopt(base, initiative.ID, ch); err != nil {
			return err
		}
	}
	return nil
}

// adopt copies a change of the scenario to the initiative. New relations are stored at once with their first day.
func (a approval) adopt(base *landscape.Base, initiative domain.ComponentID, ch landscape.Change) error {
	from, _ := time.Parse(time.DateOnly, ch.EffectiveDate)
	for _, r := range ch.Payload.AddRelations {
		source, target := a.live(r.SourceID), a.live(r.TargetID)
		existing, err := a.repo.ListRelations(a.ctx, source)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(existing, func(e domain.Relation) bool {
			return e.SourceID == source && e.TargetID == target && e.RelationType == r.RelationType
		}) {
			continue
		}
		if _, err := a.repo.CreateRelation(a.ctx, domain.Relation{SourceID: source, TargetID: target, RelationType: r.RelationType, ValidFrom: &from}, a.by, a.reason); err != nil {
			return err
		}
	}
	asset := a.live(ch.Asset())
	payload := ch.Payload
	payload.AddRelations = nil
	if ch.Kind == domain.ChangeIntroduce {
		payload = domain.ChangePayload{}
	}
	if ch.Kind == domain.ChangeChange && ch.Description == "" && len(payload.Attributes)+len(payload.RemoveRelations) == 0 {
		return nil
	}
	successors := make([]domain.ComponentID, len(ch.Successors))
	for i, id := range ch.Successors {
		successors[i] = a.live(id)
	}
	next := landscape.Change{Successors: successors, PlannedChange: domain.PlannedChange{
		ID: uuid.NewString(), InitiativeID: &initiative, Kind: ch.Kind, ComponentID: &asset, EffectiveDate: ch.EffectiveDate,
		Description: ch.Description, Payload: payload, BaseVersion: max(1, base.Components[asset].Version), Version: 1, CreatedAt: a.now, UpdatedAt: a.now,
	}}
	d := draft{base: base, ch: next}
	if err := d.checkInitiative(); err != nil {
		return err
	}
	return save(a.ctx, a.repo, base, next)
}

// Column is one landscape of a comparison.
type Column struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Date         string        `json:"date"`
	Applications int           `json:"applications"`
	Introduced   []tasks.Asset `json:"introduced"`
	Retired      []tasks.Asset `json:"retired"`
	KPIs         []KPI         `json:"kpis"`
	Unsupported  []tasks.Asset `json:"unsupported_capabilities"`
	Conflicts    []Conflict    `json:"conflicts"`
	// HighRisk counts applications whose support has ended by the date. Accepted risks do not count.
	HighRisk int `json:"high_risk_applications"`
}

// KPI is the value of a KPI in a landscape.
type KPI struct {
	Key       string              `json:"key"`
	Name      string              `json:"name"`
	Unit      string              `json:"unit"`
	Direction domain.KPIDirection `json:"direction"`
	Value     *float64            `json:"value"`
	Status    domain.KPIStatus    `json:"status"`
}

// Names of the comparison columns that are not scenarios.
const (
	ColumnToday       = "today"
	ColumnInitiatives = "initiatives"
)

// Compare calculates two to four landscapes. Without a date, scenarios use their target date.
func (s *Service) Compare(ctx context.Context, actor tasks.Actor, ids []string, date string) ([]Column, error) {
	if len(ids) < 2 || len(ids) > 4 {
		return nil, invalid("between 2 and 4 columns can be compared")
	}
	now := s.now()
	today, tomorrow := tasks.Day(now), tasks.Day(now.AddDate(0, 0, 1))
	if err := tasks.ValidDay(date); err != nil {
		return nil, err
	}
	if date != "" && date < today {
		return nil, invalid("only today and future dates are supported")
	}
	scenarios, latest := map[string]domain.Scenario{}, tomorrow
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			return nil, invalid("columns must be different")
		}
		if id == ColumnToday || id == ColumnInitiatives {
			continue
		}
		row, err := s.visible(ctx, s.repo, actor, id)
		if err != nil {
			return nil, err
		}
		scenarios[id] = row
		latest = max(latest, row.TargetDate)
	}
	base, err := landscape.LoadBase(ctx, s.repo, now)
	if err != nil {
		return nil, err
	}
	out := make([]Column, len(ids))
	for i, id := range ids {
		row, isScenario := scenarios[id]
		day := today
		switch {
		case isScenario:
			day = max(cmp.Or(date, row.TargetDate), tomorrow)
		case id == ColumnInitiatives:
			day = max(cmp.Or(date, latest), tomorrow)
		}
		m := base.Model(landscape.Options{Initiatives: id != ColumnToday, ScenarioID: row.ID})
		if out[i], err = s.column(ctx, m, day); err != nil {
			return nil, err
		}
		out[i].ID, out[i].Name = id, row.Name
	}
	return out, nil
}

func (s *Service) column(ctx context.Context, m *landscape.Model, day string) (Column, error) {
	diff := m.DiffAt(day)
	out := Column{
		Date: day, Introduced: assets(m, diff.Added), Retired: assets(m, diff.Retired), Unsupported: assets(m, m.Unsupported(day)),
		KPIs: []KPI{}, Conflicts: conflicts(m),
	}
	for _, c := range m.ComponentsAt(day) {
		if c.Type != "Application" {
			continue
		}
		out.Applications++
		if c.TechRisk != nil && !c.TechRisk.Accepted && (c.TechRisk.Level == domain.TechHigh || c.TechRisk.SupportEnd.EndsBy(day)) {
			out.HighRisk++
		}
	}
	values, err := kpi.EvaluateAll(ctx, m.View(s.repo, day), kpi.EvaluateOptions{ScopeType: domain.KPIScopeGlobal})
	if err != nil {
		return out, err
	}
	for _, v := range values {
		out.KPIs = append(out.KPIs, KPI{Key: v.Key, Name: v.Name, Unit: v.Unit, Direction: v.Direction, Value: v.ActualValue, Status: v.Status})
	}
	return out, nil
}
