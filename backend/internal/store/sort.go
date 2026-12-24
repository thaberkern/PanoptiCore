package store

import (
	"encoding/base64"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// EncodeCursor encodes the next position into an opaque base64url token for Infinite Scroll.
func EncodeCursor(nextOffset int, lastID domain.ComponentID) string {
	raw := fmt.Sprintf("v1:%d:%s", nextOffset, string(lastID))
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

// DecodeCursorOffset extracts the position from an opaque cursor token (or falls back to offset).
func DecodeCursorOffset(cursor string, fallbackOffset int) int {
	if strings.TrimSpace(cursor) == "" {
		if fallbackOffset < 0 {
			return 0
		}
		return fallbackOffset
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(cursor))
	if err != nil {
		return fallbackOffset
	}
	parts := strings.SplitN(string(decoded), ":", 3)
	if len(parts) >= 2 && parts[0] == "v1" {
		if n, err := strconv.Atoi(parts[1]); err == nil && n >= 0 {
			return n
		}
	}
	return fallbackOffset
}

// SliceComponentPage slices a sorted slice of Components and populates NextCursor & HasMore.
func SliceComponentPage(matched []domain.Component, cursor string, limit, offset int) domain.ComponentPage {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	resolvedOffset := DecodeCursorOffset(cursor, offset)
	total := len(matched)
	if resolvedOffset >= total {
		return domain.ComponentPage{
			Items:   []domain.Component{},
			Total:   total,
			Limit:   limit,
			Offset:  resolvedOffset,
			HasMore: false,
		}
	}
	end := resolvedOffset + limit
	hasMore := end < total
	if end > total {
		end = total
	}
	slice := matched[resolvedOffset:end]
	nextCursor := ""
	if hasMore && len(slice) > 0 {
		nextCursor = EncodeCursor(end, slice[len(slice)-1].ID)
	}
	return domain.ComponentPage{
		Items:      slice,
		Total:      total,
		Limit:      limit,
		Offset:     resolvedOffset,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}
}

// DefaultInventoryColumnConfig returns the built-in global column configuration matching migration 0008.
func DefaultInventoryColumnConfig() domain.InventoryColumnConfig {
	return domain.InventoryColumnConfig{
		Columns: []domain.InventoryColumnDef{
			{Key: "name", Visible: true},
			{Key: "type", Visible: true},
			{Key: "element_type", Visible: true},
			{Key: "lifecycle_phase", Visible: true},
			{Key: "owner", Visible: true},
			{Key: "quality_seal", Visible: true},
			{Key: "tech_risk", Visible: true},
			{Key: "version", Visible: true},
			{Key: "attr:hosting_model", Visible: true},
			{Key: "description", Visible: true},
		},
		DefaultSortBy:  "updated_at",
		DefaultSortDir: "desc",
		IsCustom:       false,
		UpdatedAt:      time.Now().UTC(),
	}
}

// SortComponents sorts a slice of Components deterministically by any fixed column or attr:<key>.
func SortComponents(items []domain.Component, etLabels map[string]string, sortBy, sortDir string) {
	if sortBy == "" {
		sortBy = "updated_at"
	}
	desc := strings.EqualFold(sortDir, "desc")
	if sortDir == "" && sortBy == "updated_at" {
		desc = true
	}

	sort.SliceStable(items, func(i, j int) bool {
		cmp := compareComponents(items[i], items[j], etLabels, sortBy)
		if cmp == 0 {
			cmp = strings.Compare(strings.ToLower(items[i].Name), strings.ToLower(items[j].Name))
		}
		if cmp == 0 {
			// Paging needs a stable order for equal names.
			cmp = strings.Compare(string(items[i].ID), string(items[j].ID))
		}
		if desc {
			return cmp > 0
		}
		return cmp < 0
	})
}

func compareComponents(a, b domain.Component, etLabels map[string]string, sortBy string) int {
	if strings.HasPrefix(sortBy, "attr:") {
		key := strings.TrimPrefix(sortBy, "attr:")
		av, aOk := a.Attributes[key]
		bv, bOk := b.Attributes[key]
		if !aOk && !bOk {
			return 0
		}
		if !aOk {
			return -1
		}
		if !bOk {
			return 1
		}
		if af, okA := toFloat(av); okA {
			if bf, okB := toFloat(bv); okB {
				switch {
				case af < bf:
					return -1
				case af > bf:
					return 1
				default:
					return 0
				}
			}
		}
		return strings.Compare(strings.ToLower(fmt.Sprintf("%v", av)), strings.ToLower(fmt.Sprintf("%v", bv)))
	}

	switch sortBy {
	case "name":
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	case "type":
		return strings.Compare(strings.ToLower(a.Type), strings.ToLower(b.Type))
	case "element_type", "element_type_id":
		al := ""
		if a.ElementTypeID != nil {
			al = etLabels[*a.ElementTypeID]
		}
		bl := ""
		if b.ElementTypeID != nil {
			bl = etLabels[*b.ElementTypeID]
		}
		return strings.Compare(strings.ToLower(al), strings.ToLower(bl))
	case "lifecycle_phase":
		return strings.Compare(strings.ToLower(string(a.LifecyclePhase)), strings.ToLower(string(b.LifecyclePhase)))
	case "owner_team", "owner_team_id":
		return strings.Compare(strings.ToLower(a.OwnerTeamName), strings.ToLower(b.OwnerTeamName))
	case "owner", "owner_user_id":
		ao, bo := "", ""
		if a.OwnerUser != nil {
			ao = a.OwnerUser.DisplayName
		} else if a.OwnerUserID != nil {
			ao = string(*a.OwnerUserID)
		}
		if b.OwnerUser != nil {
			bo = b.OwnerUser.DisplayName
		} else if b.OwnerUserID != nil {
			bo = string(*b.OwnerUserID)
		}
		return strings.Compare(strings.ToLower(ao), strings.ToLower(bo))
	case "quality_seal", "quality_seal_status":
		return strings.Compare(strings.ToLower(string(a.QualitySealStatus)), strings.ToLower(string(b.QualitySealStatus)))
	case "tech_risk":
		rank := func(c domain.Component) int {
			if c.TechRisk == nil {
				return -1
			}
			return c.TechRisk.Level.Rank()
		}
		return rank(a) - rank(b)
	case "quality_seal_expires_at":
		var at, bt time.Time
		if a.QualitySealExpiresAt != nil {
			at = *a.QualitySealExpiresAt
		}
		if b.QualitySealExpiresAt != nil {
			bt = *b.QualitySealExpiresAt
		}
		switch {
		case at.Before(bt):
			return -1
		case at.After(bt):
			return 1
		default:
			return 0
		}
	case "version":
		switch {
		case a.Version < b.Version:
			return -1
		case a.Version > b.Version:
			return 1
		default:
			return 0
		}
	case "description":
		return strings.Compare(strings.ToLower(a.Description), strings.ToLower(b.Description))
	case "created_at":
		switch {
		case a.CreatedAt.Before(b.CreatedAt):
			return -1
		case a.CreatedAt.After(b.CreatedAt):
			return 1
		default:
			return 0
		}
	case "updated_at":
		switch {
		case a.UpdatedAt.Before(b.UpdatedAt):
			return -1
		case a.UpdatedAt.After(b.UpdatedAt):
			return 1
		default:
			return 0
		}
	default:
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	}
}

// BuildHierarchyChildren maps every parent ComponentID -> direct child ComponentIDs along the PanoptiCore chain:
// Capability (L1..LX) -> Product -> Application -> SoftwareComponent -> MicroComponent.
func BuildHierarchyChildren(
	comps []domain.Component,
	rels []domain.Relation,
) (childrenMap map[domain.ComponentID][]domain.ComponentID, hasParent map[domain.ComponentID]bool) {
	byID := make(map[domain.ComponentID]domain.Component, len(comps))
	for _, c := range comps {
		byID[c.ID] = c
	}

	seenEdge := make(map[string]bool)
	childrenMap = make(map[domain.ComponentID][]domain.ComponentID)
	hasParent = make(map[domain.ComponentID]bool)

	addEdge := func(parentID, childID domain.ComponentID) {
		if parentID == "" || childID == "" || parentID == childID {
			return
		}
		if _, ok := byID[parentID]; !ok {
			return
		}
		if _, ok := byID[childID]; !ok {
			return
		}
		key := string(parentID) + "|" + string(childID)
		if seenEdge[key] {
			return
		}
		seenEdge[key] = true
		childrenMap[parentID] = append(childrenMap[parentID], childID)
		hasParent[childID] = true
	}

	// 1. Direct parent_id on Capabilities (and any other hierarchical type)
	for _, c := range comps {
		if c.ParentID != nil && *c.ParentID != "" {
			addEdge(*c.ParentID, c.ID)
		}
	}

	// 2. Hierarchy relations
	serviceToApp := map[domain.ComponentID]domain.ComponentID{}
	for _, r := range rels {
		if r.RelationType == "IMPLEMENTS_SERVICE" {
			serviceToApp[r.TargetID] = r.SourceID
		}
	}

	for _, r := range rels {
		switch r.RelationType {
		case "PART_OF_CAPABILITY":
			// child -> parent
			addEdge(r.TargetID, r.SourceID)
		case "SUPPORTS_CAPABILITY":
			// Product -> Capability => Capability is parent of Product
			addEdge(r.TargetID, r.SourceID)
		case "CONTAINS_APPLICATION":
			// Product -> Application
			addEdge(r.SourceID, r.TargetID)
		case "CONTAINS_COMPONENT":
			// Application -> SoftwareComponent (or MicroComponent)
			addEdge(r.SourceID, r.TargetID)
		case "CONTAINS_MICROCOMPONENT":
			// SoftwareComponent (or Application) -> MicroComponent
			addEdge(r.SourceID, r.TargetID)
		case "REALIZES_FUNCTION":
			// Service/Application -> Capability: link Application under Capability if not already under a Product
			if src, ok := byID[r.SourceID]; ok {
				if src.Type == "Application" {
					addEdge(r.TargetID, src.ID)
				} else if ownerApp, ok2 := serviceToApp[src.ID]; ok2 {
					addEdge(r.TargetID, ownerApp)
				}
			}
		}
	}

	return childrenMap, hasParent
}

// buildTreePage computes one paginated, sorted level of the lazy-loaded Inventory hierarchy tree,
// respecting active search/filter rules (including parent paths that lead to matching descendants).
func buildTreePage(
	allComps []domain.Component,
	compByID map[domain.ComponentID]domain.Component,
	activeRels []domain.Relation,
	etLabels map[string]string,
	rolledBOMs map[domain.ComponentID][]domain.BOMEntry,
	req domain.ComponentTreeRequest,
) domain.ComponentTreePage {
	childrenMap, hasParent := BuildHierarchyChildren(allComps, activeRels)

	q := strings.ToLower(strings.TrimSpace(req.Query))
	hasFilter := q != "" || len(req.Filter.Rules) > 0

	matchesDirect := func(c domain.Component) bool {
		if q != "" {
			hay := strings.ToLower(c.Name + " " + c.Description + " " + c.Type)
			if !strings.Contains(hay, q) {
				return false
			}
		}
		if len(req.Filter.Rules) > 0 {
			if HasBOMRules(req.Filter) {
				if !MatchesFilterWithBOM(c, req.Filter, rolledBOMs[c.ID]) {
					return false
				}
			} else if !MatchesFilter(c, req.Filter) {
				return false
			}
		}
		return true
	}

	// Memoized subtree match check so filtered tree views show ancestor paths leading to matches
	subtreeMemo := map[domain.ComponentID]bool{}
	var hasMatchInSubtree func(id domain.ComponentID, visited map[domain.ComponentID]bool) bool
	hasMatchInSubtree = func(id domain.ComponentID, visited map[domain.ComponentID]bool) bool {
		if !hasFilter {
			return true
		}
		if v, ok := subtreeMemo[id]; ok {
			return v
		}
		if visited[id] {
			return false
		}
		visited[id] = true
		c, ok := compByID[id]
		if !ok {
			return false
		}
		if matchesDirect(c) {
			subtreeMemo[id] = true
			return true
		}
		for _, kidID := range childrenMap[id] {
			if hasMatchInSubtree(kidID, visited) {
				subtreeMemo[id] = true
				return true
			}
		}
		subtreeMemo[id] = false
		return false
	}

	var candidates []domain.Component
	if req.ParentID == "" {
		for _, c := range allComps {
			if !hasParent[c.ID] && hasMatchInSubtree(c.ID, map[domain.ComponentID]bool{}) {
				candidates = append(candidates, c)
			}
		}
	} else {
		for _, kidID := range childrenMap[req.ParentID] {
			if kid, ok := compByID[kidID]; ok && hasMatchInSubtree(kidID, map[domain.ComponentID]bool{}) {
				candidates = append(candidates, kid)
			}
		}
	}

	SortComponents(candidates, etLabels, req.SortBy, req.SortDir)

	limit := req.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	offset := DecodeCursorOffset(req.Cursor, req.Offset)
	total := len(candidates)
	if offset >= total {
		return domain.ComponentTreePage{
			ParentID: req.ParentID,
			Items:    []domain.ComponentTreeNode{},
			Total:    total,
			Limit:    limit,
			Offset:   offset,
			HasMore:  false,
		}
	}
	end := offset + limit
	hasMore := end < total
	if end > total {
		end = total
	}

	nodes := make([]domain.ComponentTreeNode, 0, end-offset)
	for _, c := range candidates[offset:end] {
		visibleKids := 0
		for _, kidID := range childrenMap[c.ID] {
			if hasMatchInSubtree(kidID, map[domain.ComponentID]bool{}) {
				visibleKids++
			}
		}
		etLabel := ""
		if c.ElementTypeID != nil {
			etLabel = etLabels[*c.ElementTypeID]
		}
		nodes = append(nodes, domain.ComponentTreeNode{
			Component:        c,
			ElementTypeLabel: etLabel,
			HasChildren:      visibleKids > 0,
			ChildCount:       visibleKids,
		})
	}

	nextCursor := ""
	if hasMore && len(nodes) > 0 {
		nextCursor = EncodeCursor(end, nodes[len(nodes)-1].Component.ID)
	}

	return domain.ComponentTreePage{
		ParentID:   req.ParentID,
		Items:      nodes,
		Total:      total,
		Limit:      limit,
		Offset:     offset,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}
}
