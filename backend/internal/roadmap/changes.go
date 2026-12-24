package roadmap

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/landscape"
	"github.com/panopticore/panopticore/backend/internal/store"
	"github.com/panopticore/panopticore/backend/internal/tasks"
)

// RelationView is a relation that a change adds or removes.
type RelationView struct {
	ID           domain.RelationID `json:"id"`
	Action       string            `json:"action"`
	RelationType string            `json:"relation_type"`
	Source       tasks.Asset       `json:"source"`
	Target       tasks.Asset       `json:"target"`
}

// ChangeView is a planned change with the names of everything it refers to.
type ChangeView struct {
	domain.PlannedChange
	Target     tasks.Asset    `json:"asset"`
	Successors []tasks.Asset  `json:"successors"`
	Initiative *tasks.Asset   `json:"initiative"`
	Relations  []RelationView `json:"relations"`
	Overdue    bool           `json:"overdue"`
	// Outdated marks changes whose asset was changed or deleted after planning.
	Outdated bool `json:"outdated"`
}

func viewOf(m *landscape.Model, ch landscape.Change) ChangeView {
	v := ChangeView{
		PlannedChange: ch.PlannedChange, Target: asset(m, ch.Asset()), Successors: make([]tasks.Asset, len(ch.Successors)),
		Relations: []RelationView{}, Overdue: ch.DoneAt == nil && ch.EffectiveDate < m.Today, Outdated: outdated(m, ch),
	}
	for i, id := range ch.Successors {
		v.Successors[i] = asset(m, id)
	}
	if ch.InitiativeID != nil {
		a := asset(m, *ch.InitiativeID)
		v.Initiative = &a
	}
	for _, r := range ch.Payload.AddRelations {
		v.Relations = append(v.Relations, RelationView{Action: "add", RelationType: r.RelationType, Source: asset(m, r.SourceID), Target: asset(m, r.TargetID)})
	}
	for _, id := range ch.Payload.RemoveRelations {
		if i := slices.IndexFunc(m.Relations, func(r domain.Relation) bool { return r.ID == id }); i >= 0 {
			r := m.Relations[i]
			v.Relations = append(v.Relations, RelationView{ID: id, Action: "remove", RelationType: r.RelationType, Source: asset(m, r.SourceID), Target: asset(m, r.TargetID)})
		}
	}
	return v
}

// outdated reports whether live data changed after a scenario entry was planned or checked.
func outdated(m *landscape.Model, ch landscape.Change) bool {
	if ch.DoneAt != nil {
		return false
	}
	if ch.ComponentID != nil {
		c, ok := m.Assets[*ch.ComponentID]
		if !ok || ch.ScenarioID != nil && c.Version != ch.BaseVersion {
			return true
		}
	}
	missing := func(id domain.ComponentID) bool { _, ok := m.Assets[id]; return !ok }
	if slices.ContainsFunc(ch.Successors, missing) {
		return true
	}
	for _, r := range ch.Payload.AddRelations {
		if missing(r.SourceID) || missing(r.TargetID) {
			return true
		}
	}
	for _, id := range ch.Payload.RemoveRelations {
		if !slices.ContainsFunc(m.Relations, func(r domain.Relation) bool { return r.ID == id }) {
			return true
		}
	}
	return false
}

// ChangeInput holds the values of a planned change. Missing values stay unchanged.
type ChangeInput struct {
	Kind          *string               `json:"kind"`
	ComponentID   *domain.ComponentID   `json:"component_id"`
	EffectiveDate *string               `json:"effective_date"`
	Description   *string               `json:"description"`
	Successors    *[]domain.ComponentID `json:"successor_ids"`
	Payload       *domain.ChangePayload `json:"payload"`
	// Confirm accepts the current state of an asset that changed after planning.
	Confirm bool  `json:"confirm"`
	Version int64 `json:"version"`
}

// change is a planned change while it is edited, with everything needed to check it.
type draft struct {
	ctx  context.Context
	repo store.Repository
	base *landscape.Base
	m    *landscape.Model
	ch   landscape.Change
}

func (s *Service) load(ctx context.Context, repo store.Repository, scenarioID *string) (*landscape.Base, *landscape.Model, error) {
	base, err := landscape.LoadBase(ctx, repo, s.now())
	if err != nil {
		return nil, nil, err
	}
	opts := landscape.Options{Initiatives: true}
	if scenarioID != nil {
		opts.ScenarioID = *scenarioID
	}
	return base, base.Model(opts), nil
}

func (d *draft) apply(in ChangeInput) error {
	ch := &d.ch
	if in.Kind != nil {
		ch.Kind = *in.Kind
	}
	if in.EffectiveDate != nil {
		ch.EffectiveDate = *in.EffectiveDate
	}
	if in.Description != nil {
		ch.Description = strings.TrimSpace(*in.Description)
	}
	if in.Payload != nil {
		ch.Payload = *in.Payload
	}
	if in.Successors != nil {
		ch.Successors = *in.Successors
	}
	if in.ComponentID != nil && *in.ComponentID != "" {
		ch.ComponentID, ch.DraftKey = nil, in.ComponentID.DraftKey()
		if ch.DraftKey == "" {
			ch.ComponentID = in.ComponentID
		}
		ch.BaseVersion = 0
	} else if ch.ComponentID == nil && ch.DraftKey == "" && ch.Kind == domain.ChangeIntroduce && ch.ScenarioID != nil {
		ch.DraftKey = uuid.NewString()[:8]
	}
	if in.Confirm || ch.BaseVersion == 0 {
		ch.BaseVersion = d.base.Components[ch.Asset()].Version
	}
	return d.check()
}

func (d *draft) check() error {
	ch := &d.ch
	if !slices.Contains([]string{domain.ChangeIntroduce, domain.ChangeChange, domain.ChangeReplace, domain.ChangeRetire}, ch.Kind) {
		return invalid("unknown kind %q", ch.Kind)
	}
	if ch.EffectiveDate == "" {
		return invalid("effective_date is required")
	}
	if err := tasks.ValidDay(ch.EffectiveDate); err != nil {
		return err
	}
	if len(ch.Description) > 5000 {
		return invalid("description is too long")
	}
	// The first entry of a new asset defines it, other changes refer to it.
	defines := ch.Kind == domain.ChangeIntroduce && ch.DraftKey != ""
	var target domain.Component
	switch {
	case ch.ComponentID == nil && ch.DraftKey == "":
		return invalid("component_id is required")
	case defines:
		if err := d.checkNewAsset(); err != nil {
			return err
		}
	default:
		var ok bool
		if target, ok = d.m.Assets[ch.Asset()]; !ok {
			return invalid("fact sheet does not exist")
		}
		if !slices.Contains(plannedTypes, target.Type) && !(ch.Kind == domain.ChangeChange && target.Type != domain.TypeInitiative) {
			return invalid("%s has no planned changes", target.Type)
		}
	}
	if ch.Kind == domain.ChangeIntroduce && !defines && target.LifecyclePhase != domain.LifecyclePlan {
		return invalid("only an asset in phase Plan can be introduced")
	}
	if err := d.checkSuccessors(); err != nil {
		return err
	}
	if ch.Kind == domain.ChangeChange && ch.Description == "" && len(ch.Payload.Attributes)+len(ch.Payload.AddRelations)+len(ch.Payload.RemoveRelations) == 0 {
		return invalid("description is required")
	}
	if err := d.checkPayload(target, defines); err != nil {
		return err
	}
	if ch.InitiativeID != nil {
		return d.checkInitiative()
	}
	return nil
}

func (d *draft) checkNewAsset() error {
	p := &d.ch.Payload
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || len(p.Name) > 200 {
		return invalid("name is required (at most 200 characters)")
	}
	if !slices.Contains(plannedTypes, p.Type) {
		return invalid("type %q cannot be planned", p.Type)
	}
	mm, err := d.repo.GetMetaModel(d.ctx)
	if err != nil {
		return err
	}
	if err := store.ValidateElementType(p.Type, p.ElementTypeID, 0, mm.ElementTypes); err != nil {
		return err
	}
	return store.ValidateComponentAttributes(p.Type, p.ElementTypeID, p.Attributes, mm.Attributes, mm.AttributeSets)
}

func (d *draft) checkSuccessors() error {
	ch := &d.ch
	if ch.Kind != domain.ChangeReplace {
		ch.Successors = nil
		return nil
	}
	if len(ch.Successors) == 0 || len(ch.Successors) > 20 {
		return invalid("between 1 and 20 successors are required")
	}
	for i, id := range ch.Successors {
		c, ok := d.m.Assets[id]
		switch {
		case !ok:
			return invalid("successor does not exist")
		case id == ch.Asset() || slices.Contains(ch.Successors[:i], id):
			return invalid("successors must be different assets")
		case c.Type != d.m.Assets[ch.Asset()].Type:
			return invalid("successor %q must have the same type", c.Name)
		case c.LifecyclePhase == domain.LifecycleEndOfLife:
			return invalid("successor %q is already retired", c.Name)
		}
	}
	return nil
}

func (d *draft) checkPayload(target domain.Component, defines bool) error {
	ch := &d.ch
	p := &ch.Payload
	if !defines {
		p.Name, p.Type, p.ElementTypeID, p.ParentID = "", "", nil, nil
	}
	if ch.Kind != domain.ChangeChange && !defines && (len(p.Attributes) > 0 || len(p.RemoveRelations) > 0 || len(p.AddRelations) > 0) {
		return invalid("%s has no values", ch.Kind)
	}
	if ch.ScenarioID == nil && len(p.AddRelations) > 0 {
		return invalid("relations can only be planned in a scenario")
	}
	if len(p.AddRelations)+len(p.RemoveRelations) > 200 {
		return invalid("too many relations")
	}
	mm, err := d.repo.GetMetaModel(d.ctx)
	if err != nil {
		return err
	}
	if !defines && len(p.Attributes) > 0 {
		merged := target
		merged.Attributes = map[string]any{}
		for key, value := range target.Attributes {
			merged.Attributes[key] = value
		}
		for key, value := range p.Attributes {
			if !slices.ContainsFunc(mm.Attributes, func(a domain.AttributeDefinition) bool { return a.Key == key }) {
				return invalid("unknown attribute %q", key)
			}
			merged.Attributes[key] = value
		}
		if err := store.ValidateComponentAttributes(target.Type, target.ElementTypeID, merged.Attributes, mm.Attributes, mm.AttributeSets); err != nil {
			return err
		}
	}
	typeOf := func(id domain.ComponentID) string {
		if defines && id == ch.Asset() {
			return p.Type
		}
		return d.m.Assets[id].Type
	}
	self := ch.Asset()
	for i := range p.AddRelations {
		r := &p.AddRelations[i]
		// An empty end stands for the asset of this change.
		if r.SourceID == "" {
			r.SourceID = self
		} else if r.TargetID == "" {
			r.TargetID = self
		}
		rule := slices.IndexFunc(mm.RelationTypes, func(t domain.MetaRelationType) bool { return t.Key == r.RelationType })
		if rule < 0 || r.SourceID == r.TargetID || r.SourceID != self && r.TargetID != self ||
			!slices.Contains(mm.RelationTypes[rule].SourceTypes, typeOf(r.SourceID)) || !slices.Contains(mm.RelationTypes[rule].TargetTypes, typeOf(r.TargetID)) {
			return invalid("relation %s is not possible between these assets", r.RelationType)
		}
	}
	for _, id := range p.RemoveRelations {
		if !slices.ContainsFunc(d.m.Relations, func(r domain.Relation) bool { return r.ID == id && (r.SourceID == self || r.TargetID == self) }) {
			return invalid("relation to remove does not belong to this asset")
		}
	}
	return nil
}

func (d *draft) checkInitiative() error {
	ch := &d.ch
	initiative := d.base.Components[*ch.InitiativeID]
	start, end := initiative.Text(domain.InitiativeStart), initiative.Text(domain.InitiativeEnd)
	if start != "" && ch.EffectiveDate < start || end != "" && ch.EffectiveDate > end {
		return problem(domain.ErrValidation, "OUTSIDE_INITIATIVE", "the date must lie between %s and %s", start, end)
	}
	if ch.Kind != domain.ChangeRetire && ch.Kind != domain.ChangeReplace {
		return nil
	}
	for _, other := range d.base.Changes {
		if other.ID != ch.ID && other.InitiativeID != nil && other.Asset() == ch.Asset() &&
			(other.Kind == domain.ChangeRetire || other.Kind == domain.ChangeReplace) && d.base.InEffect(*other.InitiativeID) {
			return problem(domain.ErrVersionConflict, "ALREADY_RETIRED", "%s", d.base.Components[*other.InitiativeID].Name)
		}
	}
	return nil
}

// save writes a change with its successors.
func save(ctx context.Context, repo store.Repository, base *landscape.Base, ch landscape.Change) error {
	if err := store.PutRows(ctx, repo, ch.PlannedChange); err != nil {
		return err
	}
	if _, err := store.RemoveRows[domain.ChangeSuccessor](ctx, repo, store.Where{"change_id": ch.ID}); err != nil {
		return err
	}
	rows := make([]domain.ChangeSuccessor, len(ch.Successors))
	for i, id := range ch.Successors {
		rows[i] = domain.ChangeSuccessor{ChangeID: ch.ID, Position: i, DraftKey: id.DraftKey(), BaseVersion: base.Components[id].Version}
		if rows[i].DraftKey == "" {
			rows[i].ComponentID = &id
		}
	}
	return store.PutRows(ctx, repo, rows...)
}

func findInitiative(base *landscape.Base, id domain.ComponentID) error {
	if base.Components[id].Type != domain.TypeInitiative {
		return domain.ErrNotFound
	}
	return nil
}

// InitiativeChanges lists all changes of an initiative, also completed ones.
func (s *Service) InitiativeChanges(ctx context.Context, id domain.ComponentID) ([]ChangeView, error) {
	base, m, err := s.load(ctx, s.repo, nil)
	if err != nil {
		return nil, err
	}
	if err := findInitiative(base, id); err != nil {
		return nil, err
	}
	rows, err := landscape.LoadChanges(ctx, s.repo, store.Where{"initiative_id": id})
	out := make([]ChangeView, len(rows))
	for i, ch := range rows {
		out[i] = viewOf(m, ch)
	}
	return out, err
}

// AddToInitiative plans a change in an initiative.
func (s *Service) AddToInitiative(ctx context.Context, id domain.ComponentID, in ChangeInput) (ChangeView, error) {
	return s.create(ctx, in, func(tx store.Repository, base *landscape.Base, ch *landscape.Change) error {
		ch.InitiativeID = &id
		return findInitiative(base, id)
	}, nil)
}

// AddToScenario plans a change in a scenario.
func (s *Service) AddToScenario(ctx context.Context, actor tasks.Actor, id string, in ChangeInput) (ChangeView, error) {
	return s.create(ctx, in, func(tx store.Repository, _ *landscape.Base, ch *landscape.Change) error {
		ch.ScenarioID = &id
		return s.touch(ctx, tx, actor, id)
	}, &id)
}

func (s *Service) create(ctx context.Context, in ChangeInput, attach func(store.Repository, *landscape.Base, *landscape.Change) error, scenarioID *string) (ChangeView, error) {
	now := s.now()
	ch := landscape.Change{PlannedChange: domain.PlannedChange{ID: uuid.NewString(), Version: 1, CreatedAt: now, UpdatedAt: now}}
	return s.edit(ctx, scenarioID, func(tx store.Repository, base *landscape.Base, m *landscape.Model) (landscape.Change, error) {
		if err := attach(tx, base, &ch); err != nil {
			return ch, err
		}
		if scenarioID != nil && len(ownChanges(base, *scenarioID)) >= 1000 {
			return ch, invalid("a scenario can contain at most 1000 changes")
		}
		d := draft{ctx: ctx, repo: tx, base: base, m: m, ch: ch}
		err := d.apply(in)
		return d.ch, err
	})
}

func ownChanges(base *landscape.Base, scenarioID string) []landscape.Change {
	var out []landscape.Change
	for _, ch := range base.Changes {
		if ch.ScenarioID != nil && *ch.ScenarioID == scenarioID {
			out = append(out, ch)
		}
	}
	return out
}

// edit runs fn on the current plan, saves the returned change and returns its view.
func (s *Service) edit(ctx context.Context, scenarioID *string, fn func(store.Repository, *landscape.Base, *landscape.Model) (landscape.Change, error)) (ChangeView, error) {
	var out ChangeView
	err := s.repo.InTx(ctx, Lock, func(tx store.Repository) error {
		base, m, err := s.load(ctx, tx, scenarioID)
		if err != nil {
			return err
		}
		ch, err := fn(tx, base, m)
		if err != nil {
			return err
		}
		if err := save(ctx, tx, base, ch); err != nil {
			return err
		}
		if ch.DraftKey != "" && ch.Kind == domain.ChangeIntroduce {
			// The view names the new asset.
			if _, m, err = s.load(ctx, tx, scenarioID); err != nil {
				return err
			}
		}
		out = viewOf(m, ch)
		return nil
	})
	return out, err
}

// open loads a change that is not done and that the actor may edit.
func (s *Service) open(ctx context.Context, tx store.Repository, actor tasks.Actor, id string, version int64) (landscape.Change, error) {
	rows, err := landscape.LoadChanges(ctx, tx, store.Where{"id": id})
	if err != nil {
		return landscape.Change{}, err
	}
	if len(rows) == 0 {
		return landscape.Change{}, domain.ErrNotFound
	}
	ch := rows[0]
	if ch.ScenarioID != nil {
		if err := s.touch(ctx, tx, actor, *ch.ScenarioID); err != nil {
			return ch, err
		}
	}
	if ch.DoneAt != nil {
		return ch, problem(domain.ErrVersionConflict, "CHANGE_DONE", "this change is already done")
	}
	if version != 0 && version != ch.Version {
		return ch, domain.ErrVersionConflict
	}
	return ch, nil
}

func (s *Service) scenarioOf(ctx context.Context, id string) (*string, error) {
	row, err := store.FirstRow[domain.PlannedChange](ctx, s.repo, store.Where{"id": id})
	return row.ScenarioID, err
}

// UpdateChange edits a planned change.
func (s *Service) UpdateChange(ctx context.Context, actor tasks.Actor, id string, in ChangeInput) (ChangeView, error) {
	scenarioID, err := s.scenarioOf(ctx, id)
	if err != nil {
		return ChangeView{}, err
	}
	return s.edit(ctx, scenarioID, func(tx store.Repository, base *landscape.Base, m *landscape.Model) (landscape.Change, error) {
		ch, err := s.open(ctx, tx, actor, id, in.Version)
		if err != nil {
			return ch, err
		}
		if ch.DraftKey != "" && ch.Kind == domain.ChangeIntroduce && (in.Kind != nil && *in.Kind != ch.Kind || in.ComponentID != nil && *in.ComponentID != ch.Asset()) {
			return ch, invalid("a new asset stays an introduction")
		}
		d := draft{ctx: ctx, repo: tx, base: base, m: m, ch: ch}
		if err := d.apply(in); err != nil {
			return ch, err
		}
		d.ch.Version++
		d.ch.UpdatedAt = s.now()
		return d.ch, nil
	})
}

// DeleteChange removes a planned change.
func (s *Service) DeleteChange(ctx context.Context, actor tasks.Actor, id string, version int64) error {
	return s.repo.InTx(ctx, Lock, func(tx store.Repository) error {
		ch, err := s.open(ctx, tx, actor, id, version)
		if err != nil {
			return err
		}
		if ch.DraftKey != "" && ch.Kind == domain.ChangeIntroduce {
			others, err := landscape.LoadChanges(ctx, tx, store.Where{"scenario_id": *ch.ScenarioID})
			if err != nil {
				return err
			}
			uses := func(o landscape.Change) bool {
				return o.ID != ch.ID && (o.Asset() == ch.Asset() || slices.Contains(o.Successors, ch.Asset()) ||
					slices.ContainsFunc(o.Payload.AddRelations, func(r domain.PlannedRelation) bool { return r.SourceID == ch.Asset() || r.TargetID == ch.Asset() }))
			}
			if slices.ContainsFunc(others, uses) {
				return problem(domain.ErrVersionConflict, "ASSET_IN_USE", "other changes of the scenario use this new asset")
			}
		}
		if _, err := store.RemoveRows[domain.ChangeSuccessor](ctx, tx, store.Where{"change_id": id}); err != nil {
			return err
		}
		_, err = store.RemoveRows[domain.PlannedChange](ctx, tx, store.Where{"id": id})
		return err
	})
}

// Move assigns a relation of a replaced asset to one of its successors.
type Move struct {
	RelationID  domain.RelationID  `json:"relation_id"`
	SuccessorID domain.ComponentID `json:"successor_id"`
}

// Completion describes what happened when a change took place.
type Completion struct {
	// DoneOn is the day of the change, today by default.
	DoneOn    string `json:"done_on"`
	Relations []Move `json:"relations"`
	Version   int64  `json:"version"`
}

// Complete applies a change to the live Fact Sheets, or nothing at all.
func (s *Service) Complete(ctx context.Context, actor tasks.Actor, id string, in Completion) (ChangeView, error) {
	now := s.now()
	if in.DoneOn == "" {
		in.DoneOn = tasks.Day(now)
	}
	if err := tasks.ValidDay(in.DoneOn); err != nil {
		return ChangeView{}, err
	}
	if in.DoneOn > tasks.Day(now) {
		return ChangeView{}, invalid("the day of completion cannot be in the future")
	}
	return s.edit(ctx, nil, func(tx store.Repository, base *landscape.Base, _ *landscape.Model) (landscape.Change, error) {
		ch, err := s.open(ctx, tx, actor, id, in.Version)
		if err != nil {
			return ch, err
		}
		if ch.InitiativeID == nil {
			return ch, invalid("changes of a scenario cannot be completed")
		}
		initiative, ok := base.Components[*ch.InitiativeID]
		if !ok {
			return ch, domain.ErrNotFound
		}
		if !base.InEffect(*ch.InitiativeID) {
			return ch, problem(domain.ErrVersionConflict, "INITIATIVE_STOPPED", "the initiative is stopped")
		}
		c := completion{ctx: ctx, repo: tx, by: actor.Email, reason: "Initiative: " + initiative.Name, day: in.DoneOn}
		if err := c.run(ch, in.Relations); err != nil {
			return ch, err
		}
		ch.DoneAt, ch.DoneBy, ch.Version, ch.UpdatedAt = &now, &actor.ID, ch.Version+1, now
		return ch, nil
	})
}

type completion struct {
	ctx             context.Context
	repo            store.Repository
	by, reason, day string
}

func (c completion) update(id domain.ComponentID, change func(domain.Component) domain.Component) error {
	current, err := c.repo.GetComponent(c.ctx, id)
	if err != nil {
		return err
	}
	_, err = c.repo.UpdateComponent(c.ctx, change(current), current.Version, c.by, c.reason)
	return err
}

func (c completion) reach(phase domain.LifecyclePhase) func(domain.Component) domain.Component {
	return func(current domain.Component) domain.Component {
		if phase == domain.LifecycleActive && current.LifecyclePhase.Rank() >= phase.Rank() {
			return current
		}
		return current.WithPhase(phase, c.day)
	}
}

func (c completion) run(ch landscape.Change, moves []Move) error {
	if len(moves) > 0 && ch.Kind != domain.ChangeReplace {
		return invalid("only a replacement moves relations")
	}
	id := ch.Asset()
	switch ch.Kind {
	case domain.ChangeIntroduce:
		return c.update(id, c.reach(domain.LifecycleActive))
	case domain.ChangeRetire:
		return c.update(id, c.reach(domain.LifecycleEndOfLife))
	case domain.ChangeChange:
		if len(ch.Payload.Attributes) > 0 {
			if err := c.update(id, func(current domain.Component) domain.Component {
				attributes := map[string]any{}
				for key, value := range current.Attributes {
					attributes[key] = value
				}
				for key, value := range ch.Payload.Attributes {
					if value == nil {
						delete(attributes, key)
					} else {
						attributes[key] = value
					}
				}
				current.Attributes = attributes
				return current
			}); err != nil {
				return err
			}
		}
		for _, r := range ch.Payload.RemoveRelations {
			if err := c.repo.DeleteRelation(c.ctx, r, c.by, c.reason); err != nil {
				return err
			}
		}
		return nil
	}
	if err := c.update(id, c.reach(domain.LifecycleEndOfLife)); err != nil {
		return err
	}
	for _, successor := range ch.Successors {
		if err := c.update(successor, c.reach(domain.LifecycleActive)); err != nil {
			return err
		}
	}
	return c.move(id, ch.Successors, moves)
}

// move replaces relations of the old asset by the same relations of a successor.
func (c completion) move(old domain.ComponentID, successors []domain.ComponentID, moves []Move) error {
	if len(moves) == 0 {
		return nil
	}
	relations, err := c.repo.ListRelations(c.ctx, old)
	if err != nil {
		return err
	}
	from, _ := time.Parse(time.DateOnly, c.day)
	for _, move := range moves {
		if move.SuccessorID == "" && len(successors) == 1 {
			move.SuccessorID = successors[0]
		}
		i := slices.IndexFunc(relations, func(r domain.Relation) bool { return r.ID == move.RelationID })
		if i < 0 || !slices.Contains(successors, move.SuccessorID) {
			return invalid("relation or successor does not belong to this change")
		}
		r := relations[i]
		if err := c.repo.DeleteRelation(c.ctx, r.ID, c.by, c.reason); err != nil {
			return err
		}
		if r.SourceID == old {
			r.SourceID = move.SuccessorID
		} else {
			r.TargetID = move.SuccessorID
		}
		if r.SourceID == r.TargetID {
			continue
		}
		existing, err := c.repo.ListRelations(c.ctx, move.SuccessorID)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(existing, func(e domain.Relation) bool {
			return e.SourceID == r.SourceID && e.TargetID == r.TargetID && e.RelationType == r.RelationType
		}) {
			continue
		}
		if r.ValidTo != nil && r.ValidTo.Before(from) {
			r.ValidFrom = nil
		} else {
			r.ValidFrom = &from
		}
		r.ID, r.Version = "", 0
		if _, err := c.repo.CreateRelation(c.ctx, r, c.by, c.reason); err != nil {
			return err
		}
	}
	return nil
}
