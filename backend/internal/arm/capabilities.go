package arm

import (
	"context"
	"fmt"
	"sort"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

// GetCapabilityAnalytics computes hierarchical Capability Map rollups and Heatmap breakdowns.
func GetCapabilityAnalytics(
	ctx context.Context,
	repo store.Repository,
	rootID domain.ComponentID,
	maxDepth int,
	metric string,
	ownerUserID domain.UserID,
	appFilter *domain.AdvancedFilter,
) (domain.CapabilityAnalyticsDTO, error) {
	if metric == "" {
		metric = "hosting_model"
	}

	levels, err := repo.ListCapabilityLevels(ctx)
	if err != nil {
		return domain.CapabilityAnalyticsDTO{}, err
	}
	levelNameByNum := map[int]string{}
	for _, l := range levels {
		levelNameByNum[l.LevelNumber] = l.Name
	}

	allAttrs, err := repo.ListAttributes(ctx)
	if err != nil {
		return domain.CapabilityAnalyticsDTO{}, err
	}
	heatmapMetrics := make([]domain.AttributeDefinition, 0)
	for _, a := range allAttrs {
		if a.IsHeatmapEligible {
			heatmapMetrics = append(heatmapMetrics, a)
		}
	}

	components, err := store.AllComponents(ctx, repo)
	if err != nil {
		return domain.CapabilityAnalyticsDTO{}, err
	}
	allRels, err := repo.ListRelations(ctx, "")
	if err != nil {
		return domain.CapabilityAnalyticsDTO{}, err
	}
	allSubs, err := repo.ListSubscriptions(ctx, domain.SubscriptionFilter{})
	if err != nil {
		return domain.CapabilityAnalyticsDTO{}, err
	}
	subsByComp := map[domain.ComponentID][]domain.Subscription{}
	ownerOwnedCapIDs := map[domain.ComponentID]bool{}
	ownerOwnedLevels := map[int]bool{}
	for _, s := range allSubs {
		if s.ComponentID != nil {
			subsByComp[*s.ComponentID] = append(subsByComp[*s.ComponentID], s)
		}
		if ownerUserID != "" && s.UserID != nil && *s.UserID == ownerUserID &&
			(s.Role == domain.SubRoleResponsible || s.Role == domain.SubRoleAccountable) {
			if s.ComponentID != nil {
				ownerOwnedCapIDs[*s.ComponentID] = true
			}
			if s.CapabilityLevelNumber != nil {
				ownerOwnedLevels[*s.CapabilityLevelNumber] = true
			}
		}
	}

	compByID := make(map[domain.ComponentID]domain.Component, len(components))
	caps := make([]domain.Component, 0)
	for _, c := range components {
		compByID[c.ID] = c
		if c.Type == "Capability" || c.Type == "BusinessFunction" {
			caps = append(caps, c)
		}
	}

	serviceToApp := map[domain.ComponentID]domain.Component{}
	productApps := map[domain.ComponentID][]domain.Component{}
	appPlatforms := map[domain.ComponentID][]domain.Component{}
	parentMap := map[domain.ComponentID]domain.ComponentID{}

	for _, rel := range allRels {
		src, hasSrc := compByID[rel.SourceID]
		tgt, hasTgt := compByID[rel.TargetID]
		if !hasSrc || !hasTgt {
			continue
		}
		switch rel.RelationType {
		case "IMPLEMENTS_SERVICE":
			serviceToApp[tgt.ID] = src
		case "CONTAINS_APPLICATION":
			productApps[src.ID] = append(productApps[src.ID], tgt)
		case "RUNS_ON":
			appPlatforms[src.ID] = append(appPlatforms[src.ID], tgt)
		case "PART_OF_CAPABILITY":
			parentMap[src.ID] = tgt.ID
		}
	}

	// Direct Products & Applications per Capability
	capDirectProducts := map[domain.ComponentID]map[domain.ComponentID]domain.Component{}
	capDirectApps := map[domain.ComponentID]map[domain.ComponentID]domain.Component{}

	addProduct := func(capID domain.ComponentID, prod domain.Component) {
		if capDirectProducts[capID] == nil {
			capDirectProducts[capID] = map[domain.ComponentID]domain.Component{}
		}
		capDirectProducts[capID][prod.ID] = prod
	}
	addApp := func(capID domain.ComponentID, app domain.Component) {
		if appFilter != nil && len(appFilter.Rules) > 0 && !store.MatchesFilter(app, *appFilter) {
			return
		}
		if capDirectApps[capID] == nil {
			capDirectApps[capID] = map[domain.ComponentID]domain.Component{}
		}
		capDirectApps[capID][app.ID] = app
	}

	for _, rel := range allRels {
		src, hasSrc := compByID[rel.SourceID]
		if !hasSrc {
			continue
		}
		if rel.RelationType == "SUPPORTS_CAPABILITY" && src.Type == "Product" {
			addProduct(rel.TargetID, src)
			for _, app := range productApps[src.ID] {
				addApp(rel.TargetID, app)
			}
		}
		if rel.RelationType == "REALIZES_FUNCTION" {
			if src.Type == "Application" {
				addApp(rel.TargetID, src)
			} else if owner, ok := serviceToApp[src.ID]; ok {
				addApp(rel.TargetID, owner)
			}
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

	resolveMetric := func(app domain.Component) string {
		switch metric {
		case "lifecycle":
			return string(app.LifecyclePhase)
		case "technology_risk":
			if app.TechRisk == nil {
				return "none"
			}
			return string(app.TechRisk.Level)
		case "hosting_model":
			if v, ok := app.Attributes["hosting_model"].(string); ok && v != "" {
				return v
			}
			// Fallback via RUNS_ON platform
			for _, plat := range appPlatforms[app.ID] {
				if pv, ok := plat.Attributes["hosting_model"].(string); ok && pv != "" {
					return pv
				}
			}
			return "Unknown"
		default:
			if app.Attributes != nil {
				if raw, ok := app.Attributes[metric]; ok && raw != nil {
					switch typed := raw.(type) {
					case string:
						if typed != "" {
							return typed
						}
					case bool:
						if typed {
							return "Yes"
						}
						return "No"
					default:
						return fmt.Sprintf("%v", typed)
					}
				}
			}
			return "Unset"
		}
	}

	var build func(c domain.Component, depth int, inferredLevel int) (domain.CapabilityAnalyticsNode, map[domain.ComponentID]domain.Component)
	build = func(c domain.Component, depth int, inferredLevel int) (domain.CapabilityAnalyticsNode, map[domain.ComponentID]domain.Component) {
		lvl := store.ExtractLevelNumber(c)
		if lvl == 0 {
			lvl = inferredLevel
		}
		lvlName := levelNameByNum[lvl]
		if lvlName == "" {
			lvlName = fmt.Sprintf("Level %d", lvl)
		}

		rolled := map[domain.ComponentID]domain.Component{}
		directApps := make([]domain.Component, 0, len(capDirectApps[c.ID]))
		for _, a := range capDirectApps[c.ID] {
			directApps = append(directApps, a)
			rolled[a.ID] = a
		}
		sort.Slice(directApps, func(i, j int) bool { return directApps[i].Name < directApps[j].Name })

		directProducts := make([]domain.Component, 0, len(capDirectProducts[c.ID]))
		for _, p := range capDirectProducts[c.ID] {
			directProducts = append(directProducts, p)
		}
		sort.Slice(directProducts, func(i, j int) bool { return directProducts[i].Name < directProducts[j].Name })

		kids := childrenByParent[c.ID]
		sort.Slice(kids, func(i, j int) bool { return kids[i].Name < kids[j].Name })

		childNodes := make([]domain.CapabilityAnalyticsNode, 0, len(kids))
		for _, k := range kids {
			childNode, childApps := build(k, depth+1, lvl+1)
			for id, a := range childApps {
				rolled[id] = a
			}
			if maxDepth <= 0 || depth < maxDepth {
				childNodes = append(childNodes, childNode)
			}
		}

		rolledList := make([]domain.Component, 0, len(rolled))
		breakdown := map[string]int{}
		cloudCount := 0
		for _, a := range rolled {
			rolledList = append(rolledList, a)
			val := resolveMetric(a)
			breakdown[val]++
			hm := ""
			if v, ok := a.Attributes["hosting_model"].(string); ok && v != "" {
				hm = v
			} else {
				for _, plat := range appPlatforms[a.ID] {
					if pv, ok := plat.Attributes["hosting_model"].(string); ok && pv != "" {
						hm = pv
						break
					}
				}
			}
			if hm == "Cloud" || hm == "SaaS" {
				cloudCount++
			}
		}
		sort.Slice(rolledList, func(i, j int) bool { return rolledList[i].Name < rolledList[j].Name })

		dominant := ""
		maxCount := -1
		for k, cnt := range breakdown {
			if cnt > maxCount || (cnt == maxCount && k < dominant) {
				maxCount = cnt
				dominant = k
			}
		}

		cloudPct := 0
		if len(rolledList) > 0 {
			cloudPct = (cloudCount * 100) / len(rolledList)
		}

		node := domain.CapabilityAnalyticsNode{
			ID:                c.ID,
			Name:              c.Name,
			Type:              c.Type,
			Description:       c.Description,
			LevelNumber:       lvl,
			LevelName:         lvlName,
			LifecyclePhase:    c.LifecyclePhase,
			Subscriptions:     subsByComp[c.ID],
			DirectProducts:    directProducts,
			DirectApps:        directApps,
			RolledUpAppCount:  len(rolledList),
			RolledUpApps:      rolledList,
			MetricBreakdown:   breakdown,
			DominantValue:     dominant,
			CloudReadinessPct: cloudPct,
			Children:          childNodes,
		}
		if node.Subscriptions == nil {
			node.Subscriptions = []domain.Subscription{}
		}
		return node, rolled
	}

	var startNodes []domain.Component
	if rootID != "" {
		rootComp, ok := compByID[rootID]
		if !ok {
			return domain.CapabilityAnalyticsDTO{}, domain.ErrNotFound
		}
		startNodes = []domain.Component{rootComp}
	} else if ownerUserID != "" {
		for _, c := range caps {
			lvl := store.ExtractLevelNumber(c)
			if ownerOwnedCapIDs[c.ID] || (lvl > 0 && ownerOwnedLevels[lvl]) {
				startNodes = append(startNodes, c)
			}
		}
		sort.Slice(startNodes, func(i, j int) bool { return startNodes[i].Name < startNodes[j].Name })
	} else {
		sort.Slice(roots, func(i, j int) bool { return roots[i].Name < roots[j].Name })
		startNodes = roots
	}

	items := make([]domain.CapabilityAnalyticsNode, 0, len(startNodes))
	for _, s := range startNodes {
		node, _ := build(s, 1, 1)
		items = append(items, node)
	}

	return domain.CapabilityAnalyticsDTO{
		Metric:           metric,
		RootID:           rootID,
		Levels:           levels,
		AvailableMetrics: heatmapMetrics,
		Items:            items,
	}, nil
}
