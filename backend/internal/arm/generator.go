package arm

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

// GenerateOptions configures automatic ARM diagram generation.
type GenerateOptions struct {
	Scope            domain.DiagramScope
	RootID           domain.ComponentID
	Depth            int
	ShowData         bool
	ShowCapabilities bool
	ShowPlatforms    bool
	GroupBy          string // team | capability
}

// GenerateDiagram builds an AutoDiagramDTO for Product (operational) or Domain (scaled) flight levels.
func GenerateDiagram(ctx context.Context, repo store.Repository, opts GenerateOptions) (domain.AutoDiagramDTO, error) {
	if opts.Depth <= 0 {
		opts.Depth = 1
	}
	if opts.Depth > 3 {
		opts.Depth = 3
	}

	root, err := repo.GetComponent(ctx, opts.RootID)
	if err != nil {
		return domain.AutoDiagramDTO{}, err
	}

	page, err := repo.ListComponents(ctx, domain.ComponentFilter{Limit: 200})
	if err != nil {
		return domain.AutoDiagramDTO{}, fmt.Errorf("loading components: %w", err)
	}
	allRels, err := repo.ListRelations(ctx, "")
	if err != nil {
		return domain.AutoDiagramDTO{}, fmt.Errorf("loading relations: %w", err)
	}

	compByID := make(map[domain.ComponentID]domain.Component, len(page.Items))
	for _, c := range page.Items {
		compByID[c.ID] = c
	}
	compByID[root.ID] = root

	switch opts.Scope {
	case domain.DiagramScopeProduct:
		return buildProductDiagram(root, compByID, allRels, opts), nil
	case domain.DiagramScopeDomain:
		return buildDomainDiagram(root, compByID, allRels, opts), nil
	default:
		return domain.AutoDiagramDTO{}, fmt.Errorf("%w: unsupported scope %q (expected product or domain)", domain.ErrValidation, opts.Scope)
	}
}

func buildProductDiagram(
	root domain.Component,
	compByID map[domain.ComponentID]domain.Component,
	allRels []domain.Relation,
	opts GenerateOptions,
) domain.AutoDiagramDTO {
	nodes := map[domain.ComponentID]domain.DiagramNode{}
	edges := make([]domain.DiagramEdge, 0)
	versions := map[string]int64{}

	addNode := func(c domain.Component, role, parentNodeID string) {
		if existing, ok := nodes[c.ID]; ok {
			if existing.ParentNodeID == "" && parentNodeID != "" {
				existing.ParentNodeID = parentNodeID
				nodes[c.ID] = existing
			}
			return
		}
		meta := map[string]any{"version": c.Version}
		for k, v := range c.Attributes {
			meta[k] = v
		}
		sourcing, _ := c.Attributes["sourcing"].(string)
		nodes[c.ID] = domain.DiagramNode{
			ID:             string(c.ID),
			EntityID:       c.ID,
			EntityType:     c.Type,
			Label:          c.Name,
			ParentNodeID:   parentNodeID,
			Role:           role,
			LifecyclePhase: c.LifecyclePhase,
			Sourcing:       sourcing,
			Metadata:       meta,
		}
		versions[string(c.ID)] = c.Version
	}

	addEdge := func(rel domain.Relation, crossDomain bool) {
		edges = append(edges, domain.DiagramEdge{
			ID:            string(rel.ID),
			RelationID:    rel.ID,
			Source:        string(rel.SourceID),
			Target:        string(rel.TargetID),
			RelationType:  rel.RelationType,
			Label:         relationLabel(rel.RelationType),
			IsCrossDomain: crossDomain,
		})
	}

	// Build helper maps for Team/Domain lookup and Service -> Owner App lookup
	appToTeam := map[domain.ComponentID]domain.Component{}
	teamToDomain := map[domain.ComponentID]domain.Component{}
	serviceToApp := map[domain.ComponentID]domain.Component{}

	for _, rel := range allRels {
		src, hasSrc := compByID[rel.SourceID]
		tgt, hasTgt := compByID[rel.TargetID]
		if !hasSrc || !hasTgt {
			continue
		}
		switch rel.RelationType {
		case "OWNS_APP":
			appToTeam[tgt.ID] = src
		case "BELONGS_TO_DOMAIN":
			teamToDomain[src.ID] = tgt
		case "IMPLEMENTS_SERVICE":
			serviceToApp[tgt.ID] = src
		}
	}

	addNode(root, "root", "")
	if team, ok := appToTeam[root.ID]; ok {
		nodes[root.ID].Metadata["team_name"] = team.Name
		if dom, ok := teamToDomain[team.ID]; ok {
			nodes[root.ID].Metadata["domain_name"] = dom.Name
		}
	}

	rootServices := map[domain.ComponentID]bool{}

	// 1. Direct relations from/to root Application
	for _, rel := range allRels {
		src, hasSrc := compByID[rel.SourceID]
		tgt, hasTgt := compByID[rel.TargetID]
		if !hasSrc || !hasTgt {
			continue
		}

		// Exposed Services
		if rel.RelationType == "IMPLEMENTS_SERVICE" && rel.SourceID == root.ID {
			rootServices[tgt.ID] = true
			addNode(tgt, "service", string(root.ID))
			addEdge(rel, false)
		}

		// Owned Data Objects
		if opts.ShowData && rel.RelationType == "OWNS_DATA" && rel.SourceID == root.ID {
			addNode(tgt, "data", "")
			addEdge(rel, false)
		}

		// Direct Capability / Business Function shortcut
		if opts.ShowCapabilities && rel.RelationType == "REALIZES_FUNCTION" && rel.SourceID == root.ID {
			addNode(tgt, "capability", "")
			addEdge(rel, false)
		}

		// Downstream dependencies via Service
		if rel.RelationType == "CONSUMES_SERVICE" && rel.SourceID == root.ID {
			if ownerApp, ok := serviceToApp[tgt.ID]; ok && ownerApp.ID != root.ID {
				addNode(ownerApp, "downstream", "")
				addNode(tgt, "service", string(ownerApp.ID))
			} else {
				addNode(tgt, "downstream", "")
			}
			addEdge(rel, false)
		}

		// Simplified Downstream Application dependency
		if rel.RelationType == "DEPENDS_ON_APP" && rel.SourceID == root.ID {
			addNode(tgt, "downstream", "")
			addEdge(rel, false)
		}

		// Simplified Upstream Application consumer
		if rel.RelationType == "DEPENDS_ON_APP" && rel.TargetID == root.ID {
			addNode(src, "upstream", "")
			addEdge(rel, false)
		}

		// Platform Reference (ARM Platform rule: include Platform itself, do NOT traverse its internal dependencies)
		if opts.ShowPlatforms && rel.RelationType == "RUNS_ON" && rel.SourceID == root.ID {
			addNode(tgt, "platform", "")
			addEdge(rel, false)
		}
	}

	// 2. Relations attached to root's exposed Services (Upstream consumers & realized Capabilities)
	for _, rel := range allRels {
		src, hasSrc := compByID[rel.SourceID]
		tgt, hasTgt := compByID[rel.TargetID]
		if !hasSrc || !hasTgt {
			continue
		}

		if rel.RelationType == "CONSUMES_SERVICE" && rootServices[rel.TargetID] && rel.SourceID != root.ID {
			addNode(src, "upstream", "")
			addEdge(rel, false)
		}

		if opts.ShowCapabilities && rel.RelationType == "REALIZES_FUNCTION" && rootServices[rel.SourceID] {
			addNode(tgt, "capability", "")
			addEdge(rel, false)
		}
	}

	return finalizeDiagram(domain.DiagramScopeProduct, root, nodes, edges, versions)
}

func buildDomainDiagram(
	root domain.Component,
	compByID map[domain.ComponentID]domain.Component,
	allRels []domain.Relation,
	opts GenerateOptions,
) domain.AutoDiagramDTO {
	nodes := map[domain.ComponentID]domain.DiagramNode{}
	edges := make([]domain.DiagramEdge, 0)
	versions := map[string]int64{}

	addNode := func(c domain.Component, role, parentNodeID string) {
		if existing, ok := nodes[c.ID]; ok {
			if existing.ParentNodeID == "" && parentNodeID != "" {
				existing.ParentNodeID = parentNodeID
				nodes[c.ID] = existing
			}
			return
		}
		meta := map[string]any{"version": c.Version}
		for k, v := range c.Attributes {
			meta[k] = v
		}
		sourcing, _ := c.Attributes["sourcing"].(string)
		nodes[c.ID] = domain.DiagramNode{
			ID:             string(c.ID),
			EntityID:       c.ID,
			EntityType:     c.Type,
			Label:          c.Name,
			ParentNodeID:   parentNodeID,
			Role:           role,
			LifecyclePhase: c.LifecyclePhase,
			Sourcing:       sourcing,
			Metadata:       meta,
		}
		versions[string(c.ID)] = c.Version
	}

	// Outer Domain container
	addNode(root, "domain", "")

	domainTeams := map[domain.ComponentID]bool{}
	domainApps := map[domain.ComponentID]bool{}
	serviceToApp := map[domain.ComponentID]domain.Component{}
	appDomain := map[domain.ComponentID]string{}
	teamDomain := map[domain.ComponentID]string{}

	for _, rel := range allRels {
		src, hasSrc := compByID[rel.SourceID]
		tgt, hasTgt := compByID[rel.TargetID]
		if !hasSrc || !hasTgt {
			continue
		}
		if rel.RelationType == "BELONGS_TO_DOMAIN" {
			teamDomain[src.ID] = tgt.Name
			if rel.TargetID == root.ID && src.Type == "Team" {
				domainTeams[src.ID] = true
				addNode(src, "team", string(root.ID))
			}
		}
		if rel.RelationType == "IMPLEMENTS_SERVICE" {
			serviceToApp[tgt.ID] = src
		}
	}

	for _, rel := range allRels {
		src, hasSrc := compByID[rel.SourceID]
		tgt, hasTgt := compByID[rel.TargetID]
		if !hasSrc || !hasTgt {
			continue
		}
		if rel.RelationType == "OWNS_APP" {
			if domName, ok := teamDomain[src.ID]; ok {
				appDomain[tgt.ID] = domName
			}
			if domainTeams[src.ID] {
				domainApps[tgt.ID] = true
				addNode(tgt, "root", string(src.ID))
			}
		}
	}

	// Partition intra-domain vs cross-domain dependencies & platforms
	for _, rel := range allRels {
		src, hasSrc := compByID[rel.SourceID]
		tgt, hasTgt := compByID[rel.TargetID]
		if !hasSrc || !hasTgt {
			continue
		}

		if rel.RelationType == "CONSUMES_SERVICE" {
			ownerApp, hasOwner := serviceToApp[tgt.ID]
			srcIn := domainApps[src.ID]
			tgtIn := hasOwner && domainApps[ownerApp.ID]
			if !srcIn && !tgtIn {
				continue
			}

			if !srcIn {
				addNode(src, "external", "")
				if dn, ok := appDomain[src.ID]; ok {
					nodes[src.ID].Metadata["domain_name"] = dn
				}
			}
			if hasOwner {
				if !tgtIn {
					addNode(ownerApp, "external", "")
					if dn, ok := appDomain[ownerApp.ID]; ok {
						nodes[ownerApp.ID].Metadata["domain_name"] = dn
					}
				}
				edges = append(edges, domain.DiagramEdge{
					ID:            string(rel.ID),
					RelationID:    rel.ID,
					Source:        string(src.ID),
					Target:        string(ownerApp.ID),
					RelationType:  rel.RelationType,
					Label:         "via " + tgt.Name,
					IsCrossDomain: srcIn != tgtIn,
				})
			}
		}

		if rel.RelationType == "DEPENDS_ON_APP" {
			srcIn := domainApps[src.ID]
			tgtIn := domainApps[tgt.ID]
			if !srcIn && !tgtIn {
				continue
			}
			if !srcIn {
				addNode(src, "external", "")
			}
			if !tgtIn {
				addNode(tgt, "external", "")
			}
			edges = append(edges, domain.DiagramEdge{
				ID:            string(rel.ID),
				RelationID:    rel.ID,
				Source:        string(src.ID),
				Target:        string(tgt.ID),
				RelationType:  rel.RelationType,
				Label:         relationLabel(rel.RelationType),
				IsCrossDomain: srcIn != tgtIn,
			})
		}

		if opts.ShowPlatforms && rel.RelationType == "RUNS_ON" && domainApps[src.ID] {
			addNode(tgt, "platform", "")
			edges = append(edges, domain.DiagramEdge{
				ID:            string(rel.ID),
				RelationID:    rel.ID,
				Source:        string(src.ID),
				Target:        string(tgt.ID),
				RelationType:  rel.RelationType,
				Label:         relationLabel(rel.RelationType),
				IsCrossDomain: false,
			})
		}
	}

	return finalizeDiagram(domain.DiagramScopeDomain, root, nodes, edges, versions)
}

func finalizeDiagram(
	scope domain.DiagramScope,
	root domain.Component,
	nodes map[domain.ComponentID]domain.DiagramNode,
	edges []domain.DiagramEdge,
	versions map[string]int64,
) domain.AutoDiagramDTO {
	nodeList := make([]domain.DiagramNode, 0, len(nodes))
	for _, n := range nodes {
		nodeList = append(nodeList, n)
	}
	sort.Slice(nodeList, func(i, j int) bool {
		if nodeList[i].Role == nodeList[j].Role {
			return nodeList[i].Label < nodeList[j].Label
		}
		return nodeList[i].Role < nodeList[j].Role
	})

	return domain.AutoDiagramDTO{
		Scope:          scope,
		RootID:         root.ID,
		RootName:       root.Name,
		GeneratedAt:    time.Now().UTC(),
		Nodes:          nodeList,
		Edges:          edges,
		SourceVersions: versions,
	}
}

// GetImpactAnalysis computes depth-bounded upstream & downstream N-hop impact from a Component.
func GetImpactAnalysis(ctx context.Context, repo store.Repository, rootID domain.ComponentID, maxDepth int) (domain.ImpactAnalysisDTO, error) {
	if maxDepth <= 0 {
		maxDepth = 2
	}
	if maxDepth > 5 {
		maxDepth = 5
	}

	root, err := repo.GetComponent(ctx, rootID)
	if err != nil {
		return domain.ImpactAnalysisDTO{}, err
	}

	page, err := repo.ListComponents(ctx, domain.ComponentFilter{Limit: 200})
	if err != nil {
		return domain.ImpactAnalysisDTO{}, err
	}
	allRels, err := repo.ListRelations(ctx, "")
	if err != nil {
		return domain.ImpactAnalysisDTO{}, err
	}

	compByID := make(map[domain.ComponentID]domain.Component, len(page.Items))
	for _, c := range page.Items {
		compByID[c.ID] = c
	}

	traverse := func(direction string) []domain.ImpactItem {
		type queueItem struct {
			id  domain.ComponentID
			hop int
		}
		visited := map[domain.ComponentID]bool{rootID: true}
		queue := []queueItem{{id: rootID, hop: 0}}
		results := make([]domain.ImpactItem, 0)

		for len(queue) > 0 {
			curr := queue[0]
			queue = queue[1:]
			if curr.hop >= maxDepth {
				continue
			}

			for _, rel := range allRels {
				var nextID domain.ComponentID
				if direction == "downstream" && rel.SourceID == curr.id {
					nextID = rel.TargetID
				} else if direction == "upstream" && rel.TargetID == curr.id {
					nextID = rel.SourceID
				} else {
					continue
				}

				if visited[nextID] {
					continue
				}
				visited[nextID] = true
				if c, ok := compByID[nextID]; ok {
					results = append(results, domain.ImpactItem{
						ComponentID:    c.ID,
						Name:           c.Name,
						Type:           c.Type,
						LifecyclePhase: c.LifecyclePhase,
						Direction:      direction,
						Hop:            curr.hop + 1,
						RelationType:   rel.RelationType,
					})
					queue = append(queue, queueItem{id: nextID, hop: curr.hop + 1})
				}
			}
		}
		return results
	}

	return domain.ImpactAnalysisDTO{
		RootID:     root.ID,
		RootName:   root.Name,
		MaxDepth:   maxDepth,
		Upstream:   traverse("upstream"),
		Downstream: traverse("downstream"),
	}, nil
}

// GetCapabilityMap constructs the hierarchical Capability tree with mapped Applications.
func GetCapabilityMap(ctx context.Context, repo store.Repository) ([]domain.CapabilityMapNode, error) {
	page, err := repo.ListComponents(ctx, domain.ComponentFilter{Limit: 200})
	if err != nil {
		return nil, err
	}
	allRels, err := repo.ListRelations(ctx, "")
	if err != nil {
		return nil, err
	}

	compByID := make(map[domain.ComponentID]domain.Component, len(page.Items))
	caps := make([]domain.Component, 0)
	for _, c := range page.Items {
		compByID[c.ID] = c
		if c.Type == "Capability" || c.Type == "BusinessFunction" {
			caps = append(caps, c)
		}
	}

	serviceToApp := map[domain.ComponentID]domain.Component{}
	capApps := map[domain.ComponentID]map[domain.ComponentID]domain.Component{}
	parentMap := map[domain.ComponentID]domain.ComponentID{}

	for _, rel := range allRels {
		if rel.RelationType == "IMPLEMENTS_SERVICE" {
			if src, ok := compByID[rel.SourceID]; ok {
				serviceToApp[rel.TargetID] = src
			}
		}
		if rel.RelationType == "PART_OF_CAPABILITY" {
			parentMap[rel.SourceID] = rel.TargetID
		}
	}

	for _, rel := range allRels {
		if rel.RelationType != "REALIZES_FUNCTION" {
			continue
		}
		var app domain.Component
		if src, ok := compByID[rel.SourceID]; ok {
			if src.Type == "Application" {
				app = src
			} else if owner, ok := serviceToApp[src.ID]; ok {
				app = owner
			}
		}
		if app.ID != "" {
			if capApps[rel.TargetID] == nil {
				capApps[rel.TargetID] = map[domain.ComponentID]domain.Component{}
			}
			capApps[rel.TargetID][app.ID] = app
		}
	}

	childrenByParent := map[domain.ComponentID][]domain.Component{}
	roots := make([]domain.Component, 0)

	for _, c := range caps {
		var pID domain.ComponentID
		if c.ParentID != nil && *c.ParentID != "" {
			pID = *c.ParentID
		} else if relParent, ok := parentMap[c.ID]; ok {
			pID = relParent
		}
		if pID == "" {
			roots = append(roots, c)
		} else {
			childrenByParent[pID] = append(childrenByParent[pID], c)
		}
	}

	var buildNode func(c domain.Component) domain.CapabilityMapNode
	buildNode = func(c domain.Component) domain.CapabilityMapNode {
		apps := make([]domain.Component, 0, len(capApps[c.ID]))
		for _, a := range capApps[c.ID] {
			apps = append(apps, a)
		}
		sort.Slice(apps, func(i, j int) bool { return apps[i].Name < apps[j].Name })

		kids := childrenByParent[c.ID]
		sort.Slice(kids, func(i, j int) bool { return kids[i].Name < kids[j].Name })
		childNodes := make([]domain.CapabilityMapNode, len(kids))
		for i, k := range kids {
			childNodes[i] = buildNode(k)
		}

		return domain.CapabilityMapNode{
			ID:             c.ID,
			Name:           c.Name,
			Type:           c.Type,
			Description:    c.Description,
			LifecyclePhase: c.LifecyclePhase,
			Applications:   apps,
			Children:       childNodes,
		}
	}

	sort.Slice(roots, func(i, j int) bool { return roots[i].Name < roots[j].Name })
	result := make([]domain.CapabilityMapNode, len(roots))
	for i, r := range roots {
		result[i] = buildNode(r)
	}
	return result, nil
}

func relationLabel(relType string) string {
	switch relType {
	case "IMPLEMENTS_SERVICE":
		return "implements"
	case "CONSUMES_SERVICE":
		return "consumes"
	case "DEPENDS_ON_APP":
		return "depends on"
	case "OWNS_DATA":
		return "owns"
	case "REALIZES_FUNCTION":
		return "realizes"
	case "RUNS_ON":
		return "runs on"
	default:
		return relType
	}
}
