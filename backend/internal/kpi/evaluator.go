package kpi

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

// EvaluateOptions configures a live KPI evaluation run.
type EvaluateOptions struct {
	ScopeType         domain.KPIScopeType
	ScopeID           *domain.ComponentID
	Category          string
	IncludeViolations bool
}

type evalContext struct {
	now                time.Time
	components         []domain.Component
	compByID           map[domain.ComponentID]domain.Component
	relationsByComp    map[domain.ComponentID][]domain.Relation
	ownerSubsByComp    map[domain.ComponentID]bool
	requiredAttrByType map[string][]string
	requiredAttrByET   map[string][]string
}

func buildEvalContext(ctx context.Context, repo store.Repository) (*evalContext, error) {
	components, err := store.AllComponents(ctx, repo)
	if err != nil {
		return nil, fmt.Errorf("loading components: %w", err)
	}
	rels, err := repo.ListRelations(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("loading relations: %w", err)
	}
	subs, err := repo.ListSubscriptions(ctx, domain.SubscriptionFilter{})
	if err != nil {
		return nil, fmt.Errorf("loading subscriptions: %w", err)
	}
	mm, err := repo.GetMetaModel(ctx)
	if err != nil {
		return nil, fmt.Errorf("loading metamodel: %w", err)
	}

	ec := &evalContext{
		now:                time.Now().UTC(),
		components:         components,
		compByID:           make(map[domain.ComponentID]domain.Component, len(components)),
		relationsByComp:    make(map[domain.ComponentID][]domain.Relation),
		ownerSubsByComp:    make(map[domain.ComponentID]bool),
		requiredAttrByType: make(map[string][]string),
		requiredAttrByET:   make(map[string][]string),
	}

	for _, c := range components {
		ec.compByID[c.ID] = c
	}
	for _, r := range rels {
		ec.relationsByComp[r.SourceID] = append(ec.relationsByComp[r.SourceID], r)
		ec.relationsByComp[r.TargetID] = append(ec.relationsByComp[r.TargetID], r)
	}
	for _, s := range subs {
		if s.ComponentID != nil && !s.UserInactive && (s.Role == domain.SubRoleResponsible || s.Role == domain.SubRoleAccountable) {
			ec.ownerSubsByComp[*s.ComponentID] = true
		}
	}

	// Build required attribute key lookups from AttributeDefinitions & AttributeSets
	attrKeyByID := make(map[string]string, len(mm.Attributes))
	for _, a := range mm.Attributes {
		attrKeyByID[a.ID] = a.Key
		for _, assign := range a.Assignments {
			if assign.IsRequired {
				ec.requiredAttrByType[assign.MetaTypeKey] = append(ec.requiredAttrByType[assign.MetaTypeKey], a.Key)
			}
		}
	}
	for _, set := range mm.AttributeSets {
		var reqKeys []string
		for _, item := range set.Items {
			if item.IsRequired {
				if key, ok := attrKeyByID[item.AttributeID]; ok {
					reqKeys = append(reqKeys, key)
				}
			}
		}
		if len(reqKeys) == 0 {
			continue
		}
		for _, b := range set.Bindings {
			if b.MetaTypeKey != nil && *b.MetaTypeKey != "" {
				ec.requiredAttrByType[*b.MetaTypeKey] = append(ec.requiredAttrByType[*b.MetaTypeKey], reqKeys...)
			}
			if b.ElementTypeID != nil && *b.ElementTypeID != "" {
				ec.requiredAttrByET[*b.ElementTypeID] = append(ec.requiredAttrByET[*b.ElementTypeID], reqKeys...)
			}
		}
	}

	return ec, nil
}

// EvaluateAll computes live evaluations for all KPI definitions (optionally filtered by category/scope).
func EvaluateAll(ctx context.Context, repo store.Repository, opts EvaluateOptions) ([]domain.KPIEvaluation, error) {
	if opts.ScopeType == "" {
		opts.ScopeType = domain.KPIScopeGlobal
	}

	defs, err := repo.ListKPIs(ctx, true)
	if err != nil {
		return nil, err
	}
	ec, err := buildEvalContext(ctx, repo)
	if err != nil {
		return nil, err
	}

	scopedComponents := ec.filterByScope(opts.ScopeType, opts.ScopeID)
	results := make([]domain.KPIEvaluation, 0, len(defs))

	for _, def := range defs {
		if opts.Category != "" && !strings.EqualFold(def.Category, opts.Category) {
			continue
		}
		eval := ec.evaluateOne(ctx, repo, def, scopedComponents, opts)
		results = append(results, eval)
	}
	return results, nil
}

// RecordSnapshots evaluates all KPIs for the requested scope and stores snapshots in kpi_snapshots.
func RecordSnapshots(ctx context.Context, repo store.Repository, scopeType domain.KPIScopeType, scopeID *domain.ComponentID) ([]domain.KPISnapshot, error) {
	evals, err := EvaluateAll(ctx, repo, EvaluateOptions{
		ScopeType: scopeType,
		ScopeID:   scopeID,
	})
	if err != nil {
		return nil, err
	}

	recorded := make([]domain.KPISnapshot, 0, len(evals))
	now := time.Now().UTC()
	for _, ev := range evals {
		snap, err := repo.RecordKPISnapshot(ctx, domain.KPISnapshot{
			KPIID:            ev.KPIID,
			ScopeType:        ev.ScopeType,
			ScopeID:          ev.ScopeID,
			ActualValue:      ev.ActualValue,
			TargetValue:      ev.TargetValue,
			Status:           ev.Status,
			NumeratorCount:   ev.NumeratorCount,
			DenominatorCount: ev.DenominatorCount,
			RecordedAt:       now,
		})
		if err != nil {
			return nil, err
		}
		recorded = append(recorded, snap)
	}
	return recorded, nil
}

// StartSnapshotScheduler runs a context-managed periodic ticker that records global KPI snapshots.
func StartSnapshotScheduler(ctx context.Context, logger *slog.Logger, repo store.Repository, interval time.Duration) {
	if interval <= 0 {
		return
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		logger.InfoContext(ctx, "started KPI snapshot scheduler", slog.Duration("interval", interval))
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				snaps, err := RecordSnapshots(ctx, repo, domain.KPIScopeGlobal, nil)
				if err != nil {
					logger.ErrorContext(ctx, "scheduled KPI snapshot failed", slog.String("error", err.Error()))
					continue
				}
				logger.InfoContext(ctx, "recorded scheduled KPI snapshots", slog.Int("count", len(snaps)))
			}
		}
	}()
}

func (ec *evalContext) filterByScope(scopeType domain.KPIScopeType, scopeID *domain.ComponentID) []domain.Component {
	if scopeType == domain.KPIScopeGlobal || scopeID == nil || *scopeID == "" {
		return ec.components
	}

	included := map[domain.ComponentID]bool{*scopeID: true}

	// Expand downward/linked graph up to 4 hops depending on scope type
	switch scopeType {
	case domain.KPIScopeCapability:
		// 1. Recursive child capabilities via ParentID
		changed := true
		for changed {
			changed = false
			for _, c := range ec.components {
				if c.ParentID != nil && included[*c.ParentID] && !included[c.ID] {
					included[c.ID] = true
					changed = true
				}
			}
		}
		// 2. Linked Products, Applications, SoftwareComponents via relations (up to 3 hops)
		ec.expandRelations(included, 3)

	case domain.KPIScopeDomain:
		ec.expandRelations(included, 3)

	case domain.KPIScopeTeam:
		for _, c := range ec.components {
			if c.OwnerTeamID != nil && *c.OwnerTeamID == *scopeID {
				included[c.ID] = true
			}
		}
		ec.expandRelations(included, 2)
	}

	out := make([]domain.Component, 0, len(included))
	for _, c := range ec.components {
		if included[c.ID] {
			out = append(out, c)
		}
	}
	return out
}

func (ec *evalContext) expandRelations(included map[domain.ComponentID]bool, hops int) {
	for h := 0; h < hops; h++ {
		var toAdd []domain.ComponentID
		for id := range included {
			for _, rel := range ec.relationsByComp[id] {
				if !included[rel.SourceID] {
					toAdd = append(toAdd, rel.SourceID)
				}
				if !included[rel.TargetID] {
					toAdd = append(toAdd, rel.TargetID)
				}
			}
		}
		if len(toAdd) == 0 {
			break
		}
		for _, id := range toAdd {
			included[id] = true
		}
	}
}

func (ec *evalContext) evaluateOne(
	ctx context.Context,
	repo store.Repository,
	def domain.KPIDefinition,
	scoped []domain.Component,
	opts EvaluateOptions,
) domain.KPIEvaluation {
	target := resolveTarget(def.Targets, opts.ScopeType, opts.ScopeID)

	eval := domain.KPIEvaluation{
		KPIID:             def.ID,
		Key:               def.Key,
		Name:              def.Name,
		Description:       def.Description,
		Category:          def.Category,
		CalculationType:   def.CalculationType,
		Unit:              def.Unit,
		Direction:         def.Direction,
		ScopeType:         opts.ScopeType,
		ScopeID:           opts.ScopeID,
		TargetValue:       target.TargetValue,
		WarningThreshold:  target.WarningThreshold,
		CriticalThreshold: target.CriticalThreshold,
		TargetDate:        target.TargetDate,
		BaseFilter:        def.BaseFilter,
		MatchingFilter:    def.MatchingFilter,
		EvaluatedAt:       ec.now,
	}

	// 1. Evaluate base_filter (denominator / population)
	var baseMatches []domain.Component
	for _, c := range scoped {
		if ec.inPopulation(c, def.BaseFilter) {
			baseMatches = append(baseMatches, c)
		}
	}
	eval.DenominatorCount = len(baseMatches)

	// 2. Compute actual value & violations
	var violations []domain.KPIViolation
	switch def.CalculationType {
	case domain.KPICalcRatioPct:
		if len(baseMatches) == 0 {
			eval.ActualValue = nil
			eval.Status = domain.KPIStatusNoData
		} else {
			matchedCount := 0
			for _, c := range baseMatches {
				matches := true
				if def.MatchingFilter != nil {
					matches = ec.matchesFilter(c, *def.MatchingFilter)
				}
				if matches {
					matchedCount++
					if def.Direction == domain.KPIDirectionLowerIsBetter {
						violations = append(violations, toViolation(c))
					}
				} else if def.Direction == domain.KPIDirectionHigherIsBetter {
					violations = append(violations, toViolation(c))
				}
			}
			eval.NumeratorCount = matchedCount
			val := round2(float64(matchedCount) * 100.0 / float64(len(baseMatches)))
			eval.ActualValue = &val
			eval.Status = evaluateTrafficLight(val, def.Direction, target)
			gap := round2(val - target.TargetValue)
			eval.GapToTarget = &gap
			eval.UnitsToTarget = computeRatioUnitsToTarget(matchedCount, len(baseMatches), target.TargetValue, def.Direction)
		}

	case domain.KPICalcCount:
		eval.NumeratorCount = len(baseMatches)
		val := float64(len(baseMatches))
		eval.ActualValue = &val
		eval.Status = evaluateTrafficLight(val, def.Direction, target)
		gap := round2(val - target.TargetValue)
		eval.GapToTarget = &gap
		if def.Direction == domain.KPIDirectionLowerIsBetter && val > target.TargetValue {
			eval.UnitsToTarget = int(math.Ceil(val - target.TargetValue))
			for _, c := range baseMatches {
				violations = append(violations, toViolation(c))
			}
		} else if def.Direction == domain.KPIDirectionHigherIsBetter && val < target.TargetValue {
			eval.UnitsToTarget = int(math.Ceil(target.TargetValue - val))
		}

	case domain.KPICalcNumberAgg:
		var values []float64
		for _, c := range baseMatches {
			if n, ok := extractNumericField(c, def.AggField); ok {
				values = append(values, n)
			}
		}
		eval.NumeratorCount = len(values)
		if len(values) == 0 {
			eval.ActualValue = nil
			eval.Status = domain.KPIStatusNoData
		} else {
			val := round2(aggregateNumbers(values, def.AggOperator))
			eval.ActualValue = &val
			eval.Status = evaluateTrafficLight(val, def.Direction, target)
			gap := round2(val - target.TargetValue)
			eval.GapToTarget = &gap
		}
	}

	if opts.IncludeViolations && len(violations) > 0 {
		eval.ViolatingComponents = violations
	}

	// 3. Trend delta vs. latest stored snapshot
	if eval.ActualValue != nil {
		if snaps, err := repo.ListKPISnapshots(ctx, def.ID, opts.ScopeType, opts.ScopeID); err == nil && len(snaps) > 0 && snaps[0].ActualValue != nil {
			delta := round2(*eval.ActualValue - *snaps[0].ActualValue)
			eval.TrendDelta = &delta
		}
	}

	return eval
}

// inPopulation counts initiatives only if the filter names their type.
func (ec *evalContext) inPopulation(c domain.Component, f domain.AdvancedFilter) bool {
	if c.Type == domain.TypeInitiative && !slices.ContainsFunc(f.Rules, func(r domain.FilterRule) bool { return r.Field == "type" }) {
		return false
	}
	return ec.matchesFilter(c, f)
}

func (ec *evalContext) matchesFilter(c domain.Component, f domain.AdvancedFilter) bool {
	if len(f.Rules) == 0 {
		return true
	}
	isOr := strings.EqualFold(f.Combinator, "OR")
	for _, rule := range f.Rules {
		var matched bool
		if strings.HasPrefix(rule.Field, "meta:") {
			matched = ec.evalMetaRule(c, rule)
		} else {
			matched = store.MatchesFilter(c, domain.AdvancedFilter{
				Combinator: "AND",
				Rules:      []domain.FilterRule{rule},
			})
		}
		if isOr && matched {
			return true
		}
		if !isOr && !matched {
			return false
		}
	}
	return !isOr
}

func (ec *evalContext) evalMetaRule(c domain.Component, rule domain.FilterRule) bool {
	op := strings.ToLower(strings.TrimSpace(rule.Operator))
	switch rule.Field {
	case "meta:has_owner":
		ownerActive := c.OwnerUser == nil || !c.OwnerUser.Inactive
		hasOwner := (c.OwnerUserID != nil && *c.OwnerUserID != "" && ownerActive) || (c.OwnerTeamID != nil && *c.OwnerTeamID != "") || ec.ownerSubsByComp[c.ID]
		expected := toBool(rule.Value)
		if op == "neq" {
			return hasOwner != expected
		}
		return hasOwner == expected

	case "meta:quality_seal_valid":
		valid := domain.IsQualitySealEligible(c.Type) && c.QualitySealStatus == domain.QualitySealValid
		expected := toBool(rule.Value)
		if op == "neq" {
			return valid != expected
		}
		return valid == expected

	case "meta:tech_risk":
		rule.Field = "tech:risk"
		return store.MatchesFilter(c, domain.AdvancedFilter{Combinator: "AND", Rules: []domain.FilterRule{rule}})

	case "meta:attributes_complete":
		complete := ec.areRequiredAttributesComplete(c)
		expected := toBool(rule.Value)
		if op == "neq" {
			return complete != expected
		}
		return complete == expected

	case "meta:has_relation":
		relType := strings.TrimSpace(fmt.Sprint(rule.Value))
		hasRel := false
		for _, r := range ec.relationsByComp[c.ID] {
			if strings.EqualFold(r.RelationType, relType) {
				hasRel = true
				break
			}
		}
		if op == "neq" {
			return !hasRel
		}
		return hasRel

	case "meta:updated_within_days":
		days, ok := toFloat(rule.Value)
		if !ok {
			return false
		}
		ageDays := ec.now.Sub(c.UpdatedAt).Hours() / 24.0
		switch op {
		case "lte", "eq":
			return ageDays <= days
		case "lt":
			return ageDays < days
		case "gt":
			return ageDays > days
		case "gte":
			return ageDays >= days
		default:
			return ageDays <= days
		}
	}
	return false
}

func (ec *evalContext) areRequiredAttributesComplete(c domain.Component) bool {
	checkKeys := func(keys []string) bool {
		for _, k := range keys {
			v, ok := c.Attributes[k]
			if !ok || v == nil {
				return false
			}
			if s, isStr := v.(string); isStr && strings.TrimSpace(s) == "" {
				return false
			}
		}
		return true
	}
	if !checkKeys(ec.requiredAttrByType[c.Type]) {
		return false
	}
	if c.ElementTypeID != nil && *c.ElementTypeID != "" {
		if !checkKeys(ec.requiredAttrByET[*c.ElementTypeID]) {
			return false
		}
	}
	return true
}

func resolveTarget(targets []domain.KPITarget, scopeType domain.KPIScopeType, scopeID *domain.ComponentID) domain.KPITarget {
	var globalTarget *domain.KPITarget
	for i := range targets {
		t := &targets[i]
		if t.ScopeType == domain.KPIScopeGlobal {
			globalTarget = t
		}
		if scopeType != domain.KPIScopeGlobal && scopeID != nil && t.ScopeType == scopeType && t.ScopeID != nil && *t.ScopeID == *scopeID {
			return *t
		}
	}
	if globalTarget != nil {
		return *globalTarget
	}
	return domain.KPITarget{
		ScopeType:        domain.KPIScopeGlobal,
		TargetValue:      0,
		WarningThreshold: 0,
	}
}

func evaluateTrafficLight(actual float64, dir domain.KPIDirection, target domain.KPITarget) domain.KPIStatus {
	if dir == domain.KPIDirectionLowerIsBetter {
		if actual <= target.TargetValue {
			return domain.KPIStatusGreen
		}
		if target.CriticalThreshold != nil && actual >= *target.CriticalThreshold {
			return domain.KPIStatusRed
		}
		if actual <= target.WarningThreshold {
			return domain.KPIStatusYellow
		}
		return domain.KPIStatusRed
	}

	// higher_is_better
	if actual >= target.TargetValue {
		return domain.KPIStatusGreen
	}
	if target.CriticalThreshold != nil && actual <= *target.CriticalThreshold {
		return domain.KPIStatusRed
	}
	if actual >= target.WarningThreshold {
		return domain.KPIStatusYellow
	}
	return domain.KPIStatusRed
}

func computeRatioUnitsToTarget(matched, total int, targetPct float64, dir domain.KPIDirection) int {
	if total == 0 {
		return 0
	}
	if dir == domain.KPIDirectionHigherIsBetter {
		needed := int(math.Ceil((targetPct / 100.0) * float64(total)))
		if needed > matched {
			return needed - matched
		}
		return 0
	}
	allowed := int(math.Floor((targetPct / 100.0) * float64(total)))
	if matched > allowed {
		return matched - allowed
	}
	return 0
}

func extractNumericField(c domain.Component, field string) (float64, bool) {
	if strings.HasPrefix(field, "attr:") {
		key := strings.TrimPrefix(field, "attr:")
		if v, ok := c.Attributes[key]; ok {
			return toFloat(v)
		}
	}
	return 0, false
}

func aggregateNumbers(values []float64, op string) float64 {
	if len(values) == 0 {
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(op)) {
	case "sum":
		sum := 0.0
		for _, v := range values {
			sum += v
		}
		return sum
	case "avg":
		sum := 0.0
		for _, v := range values {
			sum += v
		}
		return sum / float64(len(values))
	case "min":
		m := values[0]
		for _, v := range values[1:] {
			if v < m {
				m = v
			}
		}
		return m
	case "max":
		m := values[0]
		for _, v := range values[1:] {
			if v > m {
				m = v
			}
		}
		return m
	default:
		return 0
	}
}

func toViolation(c domain.Component) domain.KPIViolation {
	return domain.KPIViolation{
		ComponentID:    c.ID,
		Name:           c.Name,
		Type:           c.Type,
		LifecyclePhase: c.LifecyclePhase,
	}
}

func toBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return strings.EqualFold(strings.TrimSpace(x), "true")
	default:
		return false
	}
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
