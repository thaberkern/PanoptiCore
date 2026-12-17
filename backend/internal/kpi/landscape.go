package kpi

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

// EvaluateLandscape evaluates one KPI across a single hierarchy level of the system landscape
// (Capability L1..LX -> Product -> Application -> SoftwareComponent -> MicroComponent, or
// Domain -> Product/Team -> Application -> SoftwareComponent -> MicroComponent)
// supporting bidirectional drilldown and rollup.
func EvaluateLandscape(
	ctx context.Context,
	repo store.Repository,
	kpiID string,
	entryType string,
	parentID *domain.ComponentID,
) (domain.KPILandscapeResponse, error) {
	def, err := repo.GetKPI(ctx, kpiID, true)
	if err != nil {
		return domain.KPILandscapeResponse{}, err
	}
	ec, err := buildEvalContext(ctx, repo)
	if err != nil {
		return domain.KPILandscapeResponse{}, err
	}

	entry := strings.ToLower(strings.TrimSpace(entryType))
	if entry != "domain" {
		entry = "capability"
	}

	// Precompute hierarchy adjacency
	h := buildLandscapeHierarchy(ec)

	var nodes []domain.Component
	var breadcrumbs []domain.KPILandscapeBreadcrumb

	if parentID == nil || *parentID == "" {
		if entry == "domain" {
			nodes = h.rootDomains()
		} else {
			nodes = h.rootCapabilities()
		}
	} else {
		parent, ok := ec.compByID[*parentID]
		if !ok {
			return domain.KPILandscapeResponse{}, fmt.Errorf("%w: component %s", domain.ErrNotFound, *parentID)
		}
		breadcrumbs = h.buildBreadcrumbs(parent, entry)
		nodes = h.directChildren(parent)
	}

	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Type != nodes[j].Type {
			return typeRank(nodes[i].Type) < typeRank(nodes[j].Type)
		}
		return strings.ToLower(nodes[i].Name) < strings.ToLower(nodes[j].Name)
	})

	tiles := make([]domain.KPILandscapeTile, 0, len(nodes))
	for _, node := range nodes {
		subtree := h.collectSubtree(node)
		children := h.directChildren(node)
		scopeType := scopeTypeForComponent(node.Type)
		cid := node.ID
		eval := ec.evaluateOne(ctx, repo, def, subtree, EvaluateOptions{
			ScopeType: scopeType,
			ScopeID:   &cid,
		})

		hint := ""
		if len(children) > 0 {
			hint = children[0].Type
		}

		tiles = append(tiles, domain.KPILandscapeTile{
			ComponentID:      node.ID,
			Name:             node.Name,
			Type:             node.Type,
			LevelLabel:       h.levelLabel(node),
			LifecyclePhase:   node.LifecyclePhase,
			ChildCount:       len(children),
			ChildTypeHint:    hint,
			ActualValue:      eval.ActualValue,
			TargetValue:      eval.TargetValue,
			WarningThreshold: eval.WarningThreshold,
			Status:           eval.Status,
			NumeratorCount:   eval.NumeratorCount,
			DenominatorCount: eval.DenominatorCount,
			UnitsToTarget:    eval.UnitsToTarget,
		})
	}

	return domain.KPILandscapeResponse{
		KPI:         def,
		EntryType:   entry,
		ParentID:    parentID,
		Breadcrumbs: breadcrumbs,
		Items:       tiles,
		Total:       len(tiles),
	}, nil
}

type landscapeHierarchy struct {
	ec            *evalContext
	capParent     map[domain.ComponentID]domain.ComponentID
	capChildren   map[domain.ComponentID][]domain.Component
	capProducts   map[domain.ComponentID][]domain.Component
	capApps       map[domain.ComponentID][]domain.Component
	domainProds   map[domain.ComponentID][]domain.Component
	domainTeams   map[domain.ComponentID][]domain.Component
	domainApps    map[domain.ComponentID][]domain.Component
	teamProds     map[domain.ComponentID][]domain.Component
	teamApps      map[domain.ComponentID][]domain.Component
	productApps   map[domain.ComponentID][]domain.Component
	appSubComps   map[domain.ComponentID][]domain.Component
	swMicroComps  map[domain.ComponentID][]domain.Component
	parentLookup  map[domain.ComponentID]domain.ComponentID
	capLevelCache map[domain.ComponentID]int
}

func buildLandscapeHierarchy(ec *evalContext) *landscapeHierarchy {
	h := &landscapeHierarchy{
		ec:            ec,
		capParent:     map[domain.ComponentID]domain.ComponentID{},
		capChildren:   map[domain.ComponentID][]domain.Component{},
		capProducts:   map[domain.ComponentID][]domain.Component{},
		capApps:       map[domain.ComponentID][]domain.Component{},
		domainProds:   map[domain.ComponentID][]domain.Component{},
		domainTeams:   map[domain.ComponentID][]domain.Component{},
		domainApps:    map[domain.ComponentID][]domain.Component{},
		teamProds:     map[domain.ComponentID][]domain.Component{},
		teamApps:      map[domain.ComponentID][]domain.Component{},
		productApps:   map[domain.ComponentID][]domain.Component{},
		appSubComps:   map[domain.ComponentID][]domain.Component{},
		swMicroComps:  map[domain.ComponentID][]domain.Component{},
		parentLookup:  map[domain.ComponentID]domain.ComponentID{},
		capLevelCache: map[domain.ComponentID]int{},
	}

	serviceToApp := map[domain.ComponentID]domain.Component{}
	// First pass: ParentID & relations
	for _, c := range ec.components {
		if c.ParentID != nil && *c.ParentID != "" {
			if p, ok := ec.compByID[*c.ParentID]; ok {
				h.parentLookup[c.ID] = p.ID
				switch {
				case isCapability(c.Type) && isCapability(p.Type):
					h.capParent[c.ID] = p.ID
					h.capChildren[p.ID] = appendUniqueComp(h.capChildren[p.ID], c)
				case c.Type == "Product" && isCapability(p.Type):
					h.capProducts[p.ID] = appendUniqueComp(h.capProducts[p.ID], c)
				case c.Type == "Product" && p.Type == "Domain":
					h.domainProds[p.ID] = appendUniqueComp(h.domainProds[p.ID], c)
				case c.Type == "Application" && p.Type == "Product":
					h.productApps[p.ID] = appendUniqueComp(h.productApps[p.ID], c)
				case c.Type == "Application" && p.Type == "Domain":
					h.domainApps[p.ID] = appendUniqueComp(h.domainApps[p.ID], c)
				case (c.Type == "SoftwareComponent" || c.Type == "MicroComponent" || c.Type == "Service") && p.Type == "Application":
					h.appSubComps[p.ID] = appendUniqueComp(h.appSubComps[p.ID], c)
				case c.Type == "MicroComponent" && p.Type == "SoftwareComponent":
					h.swMicroComps[p.ID] = appendUniqueComp(h.swMicroComps[p.ID], c)
				}
			}
		}
		if c.OwnerTeamID != nil && *c.OwnerTeamID != "" {
			if c.Type == "Product" {
				h.teamProds[*c.OwnerTeamID] = appendUniqueComp(h.teamProds[*c.OwnerTeamID], c)
			} else if c.Type == "Application" {
				h.teamApps[*c.OwnerTeamID] = appendUniqueComp(h.teamApps[*c.OwnerTeamID], c)
			}
		}
	}

	// Collect all unique relations once
	seenRel := map[domain.RelationID]bool{}
	var allRels []domain.Relation
	for _, list := range ec.relationsByComp {
		for _, r := range list {
			if !seenRel[r.ID] {
				seenRel[r.ID] = true
				allRels = append(allRels, r)
			}
		}
	}

	for _, rel := range allRels {
		src, okS := ec.compByID[rel.SourceID]
		tgt, okT := ec.compByID[rel.TargetID]
		if !okS || !okT {
			continue
		}
		if rel.RelationType == "IMPLEMENTS_SERVICE" {
			serviceToApp[tgt.ID] = src
		}
	}

	for _, rel := range allRels {
		src, okS := ec.compByID[rel.SourceID]
		tgt, okT := ec.compByID[rel.TargetID]
		if !okS || !okT {
			continue
		}
		switch rel.RelationType {
		case "PART_OF_CAPABILITY":
			if isCapability(src.Type) && isCapability(tgt.Type) {
				h.capParent[src.ID] = tgt.ID
				h.parentLookup[src.ID] = tgt.ID
				h.capChildren[tgt.ID] = appendUniqueComp(h.capChildren[tgt.ID], src)
			}
		case "SUPPORTS_CAPABILITY":
			if src.Type == "Product" && isCapability(tgt.Type) {
				h.capProducts[tgt.ID] = appendUniqueComp(h.capProducts[tgt.ID], src)
				if _, has := h.parentLookup[src.ID]; !has {
					h.parentLookup[src.ID] = tgt.ID
				}
			}
		case "REALIZES_FUNCTION", "REALIZES":
			if src.Type == "Application" && isCapability(tgt.Type) {
				h.capApps[tgt.ID] = appendUniqueComp(h.capApps[tgt.ID], src)
			} else if owner, ok := serviceToApp[src.ID]; ok && isCapability(tgt.Type) {
				h.capApps[tgt.ID] = appendUniqueComp(h.capApps[tgt.ID], owner)
			}
		case "CONTAINS_APPLICATION":
			if src.Type == "Product" && tgt.Type == "Application" {
				h.productApps[src.ID] = appendUniqueComp(h.productApps[src.ID], tgt)
				h.parentLookup[tgt.ID] = src.ID
			}
		case "BELONGS_TO_DOMAIN":
			if tgt.Type == "Domain" {
				switch src.Type {
				case "Product":
					h.domainProds[tgt.ID] = appendUniqueComp(h.domainProds[tgt.ID], src)
					h.parentLookup[src.ID] = tgt.ID
				case "Team":
					h.domainTeams[tgt.ID] = appendUniqueComp(h.domainTeams[tgt.ID], src)
					h.parentLookup[src.ID] = tgt.ID
				case "Application":
					h.domainApps[tgt.ID] = appendUniqueComp(h.domainApps[tgt.ID], src)
					if _, has := h.parentLookup[src.ID]; !has {
						h.parentLookup[src.ID] = tgt.ID
					}
				}
			}
		case "OWNS_APP":
			if src.Type == "Team" && tgt.Type == "Application" {
				h.teamApps[src.ID] = appendUniqueComp(h.teamApps[src.ID], tgt)
			}
		case "IMPLEMENTS_SERVICE", "CONTAINS_COMPONENT":
			if src.Type == "Application" && (tgt.Type == "SoftwareComponent" || tgt.Type == "Service" || tgt.Type == "MicroComponent") {
				h.appSubComps[src.ID] = appendUniqueComp(h.appSubComps[src.ID], tgt)
				h.parentLookup[tgt.ID] = src.ID
			}
		case "CONTAINS_MICROCOMPONENT":
			if src.Type == "SoftwareComponent" && tgt.Type == "MicroComponent" {
				h.swMicroComps[src.ID] = appendUniqueComp(h.swMicroComps[src.ID], tgt)
				h.parentLookup[tgt.ID] = src.ID
			}
		}
	}

	return h
}

func (h *landscapeHierarchy) rootCapabilities() []domain.Component {
	var roots []domain.Component
	for _, c := range h.ec.components {
		if !isCapability(c.Type) {
			continue
		}
		if _, hasParent := h.capParent[c.ID]; !hasParent {
			roots = append(roots, c)
		}
	}
	return roots
}

func (h *landscapeHierarchy) rootDomains() []domain.Component {
	var roots []domain.Component
	for _, c := range h.ec.components {
		if c.Type == "Domain" {
			roots = append(roots, c)
		}
	}
	return roots
}

func (h *landscapeHierarchy) directChildren(parent domain.Component) []domain.Component {
	switch {
	case isCapability(parent.Type):
		out := make([]domain.Component, 0)
		for _, c := range h.capChildren[parent.ID] {
			out = appendUniqueComp(out, c)
		}
		for _, p := range h.capProducts[parent.ID] {
			out = appendUniqueComp(out, p)
		}
		// Include direct Applications if not already covered via Products
		if len(h.capProducts[parent.ID]) == 0 {
			for _, a := range h.capApps[parent.ID] {
				out = appendUniqueComp(out, a)
			}
		}
		return out

	case parent.Type == "Domain":
		out := make([]domain.Component, 0)
		for _, p := range h.domainProds[parent.ID] {
			out = appendUniqueComp(out, p)
		}
		// Also include products owned by teams belonging to this domain
		for _, team := range h.domainTeams[parent.ID] {
			for _, p := range h.teamProds[team.ID] {
				out = appendUniqueComp(out, p)
			}
		}
		if len(out) > 0 {
			return out
		}
		// Fallback: show direct Applications or Teams in this domain
		for _, a := range h.domainApps[parent.ID] {
			out = appendUniqueComp(out, a)
		}
		for _, team := range h.domainTeams[parent.ID] {
			for _, a := range h.teamApps[team.ID] {
				out = appendUniqueComp(out, a)
			}
		}
		if len(out) == 0 {
			for _, team := range h.domainTeams[parent.ID] {
				out = appendUniqueComp(out, team)
			}
		}
		return out

	case parent.Type == "Team":
		out := make([]domain.Component, 0)
		for _, p := range h.teamProds[parent.ID] {
			out = appendUniqueComp(out, p)
		}
		for _, a := range h.teamApps[parent.ID] {
			out = appendUniqueComp(out, a)
		}
		return out

	case parent.Type == "Product":
		return h.productApps[parent.ID]

	case parent.Type == "Application":
		return h.appSubComps[parent.ID]

	case parent.Type == "SoftwareComponent":
		return h.swMicroComps[parent.ID]
	}
	return nil
}

func (h *landscapeHierarchy) collectSubtree(root domain.Component) []domain.Component {
	visited := map[domain.ComponentID]bool{}
	var out []domain.Component
	var walk func(c domain.Component)
	walk = func(c domain.Component) {
		if visited[c.ID] {
			return
		}
		visited[c.ID] = true
		out = append(out, c)
		for _, ch := range h.directChildren(c) {
			walk(ch)
		}
		// Ensure direct capability apps and team apps are always included in subtree rollups
		if isCapability(c.Type) {
			for _, a := range h.capApps[c.ID] {
				walk(a)
			}
		}
		if c.Type == "Domain" {
			for _, t := range h.domainTeams[c.ID] {
				walk(t)
			}
			for _, a := range h.domainApps[c.ID] {
				walk(a)
			}
		}
	}
	walk(root)
	return out
}

func (h *landscapeHierarchy) buildBreadcrumbs(current domain.Component, entry string) []domain.KPILandscapeBreadcrumb {
	var chain []domain.KPILandscapeBreadcrumb
	seen := map[domain.ComponentID]bool{}
	curr := current
	for {
		if seen[curr.ID] {
			break
		}
		seen[curr.ID] = true
		chain = append(chain, domain.KPILandscapeBreadcrumb{
			ID:         curr.ID,
			Name:       curr.Name,
			Type:       curr.Type,
			LevelLabel: h.levelLabel(curr),
		})
		if entry == "domain" && curr.Type == "Domain" {
			break
		}
		parentID, ok := h.parentLookup[curr.ID]
		if !ok || parentID == "" {
			break
		}
		parent, exists := h.ec.compByID[parentID]
		if !exists {
			break
		}
		curr = parent
	}
	// Reverse so root is first
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain
}

func (h *landscapeHierarchy) levelLabel(c domain.Component) string {
	if isCapability(c.Type) {
		lvl := h.capabilityLevel(c.ID, 0)
		return fmt.Sprintf("Capability L%d", lvl)
	}
	return c.Type
}

func (h *landscapeHierarchy) capabilityLevel(id domain.ComponentID, depth int) int {
	if depth > 12 {
		return depth
	}
	if cached, ok := h.capLevelCache[id]; ok {
		return cached
	}
	parentID, hasParent := h.capParent[id]
	if !hasParent {
		h.capLevelCache[id] = 1
		return 1
	}
	lvl := h.capabilityLevel(parentID, depth+1) + 1
	h.capLevelCache[id] = lvl
	return lvl
}

func isCapability(t string) bool {
	return t == "Capability" || t == "BusinessFunction"
}

func scopeTypeForComponent(t string) domain.KPIScopeType {
	switch {
	case isCapability(t):
		return domain.KPIScopeCapability
	case t == "Domain":
		return domain.KPIScopeDomain
	case t == "Team":
		return domain.KPIScopeTeam
	default:
		return domain.KPIScopeGlobal
	}
}

func typeRank(t string) int {
	switch t {
	case "Capability", "BusinessFunction":
		return 1
	case "Domain":
		return 2
	case "Product":
		return 3
	case "Team":
		return 4
	case "Application":
		return 5
	case "SoftwareComponent", "Service":
		return 6
	case "MicroComponent":
		return 7
	default:
		return 99
	}
}

func appendUniqueComp(list []domain.Component, c domain.Component) []domain.Component {
	for _, existing := range list {
		if existing.ID == c.ID {
			return list
		}
	}
	return append(list, c)
}
