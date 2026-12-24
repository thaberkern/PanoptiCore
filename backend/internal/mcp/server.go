package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/panopticore/panopticore/backend/internal/arm"
	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/kpi"
	"github.com/panopticore/panopticore/backend/internal/landscape"
	"github.com/panopticore/panopticore/backend/internal/roadmap"
	"github.com/panopticore/panopticore/backend/internal/store"
	"github.com/panopticore/panopticore/backend/internal/tasks"
	"github.com/panopticore/panopticore/backend/internal/tech"
)

const protocolVersion = "2025-03-26"

// Server implements a native Streamable HTTP MCP (JSON-RPC 2.0) server backed by PanoptiCore.
type Server struct {
	logger  *slog.Logger
	version string
	repo    store.Repository
	tech    *tech.Service
}

// NewServer creates a new native PanoptiCore MCP Server.
func NewServer(logger *slog.Logger, version string, repo store.Repository, technology *tech.Service) *Server {
	return &Server{
		logger:  logger,
		version: version,
		repo:    repo,
		tech:    technology,
	}
}

// landscape returns the landscape of today or of a future day.
func (s *Server) landscape(ctx context.Context, p auth.Principal, at string) (store.Repository, error) {
	return roadmap.NewService(s.repo).Landscape(ctx, tasks.Actor{ID: p.UserID, Role: domain.RoleViewer}, roadmap.Selection{At: at})
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id,omitempty"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

// ServeHTTP handles MCP JSON-RPC 2.0 requests on POST /mcp and discovery info on GET /mcp.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.writeJSON(r.Context(), w, http.StatusOK, map[string]any{
			"name":            "panopticore-mcp",
			"version":         s.version,
			"protocolVersion": protocolVersion,
			"transport":       "streamable-http",
			"endpoint":        "/mcp",
		})
		return
	}

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req rpcRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.writeJSON(r.Context(), w, http.StatusBadRequest, rpcResponse{
			JSONRPC: "2.0",
			Error:   &rpcError{Code: -32700, Message: "parse error: invalid JSON"},
		})
		return
	}

	// JSON-RPC notifications have no ID and expect 202 Accepted
	if req.ID == nil && strings.HasPrefix(req.Method, "notifications/") {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	result, rpcErr := s.dispatch(r.Context(), req.Method, req.Params)
	resp := rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  result,
		Error:   rpcErr,
	}
	s.writeJSON(r.Context(), w, http.StatusOK, resp)
}

func (s *Server) dispatch(ctx context.Context, method string, params json.RawMessage) (any, *rpcError) {
	switch method {
	case "initialize":
		return map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities": map[string]any{
				"resources": map[string]any{"listChanged": false},
				"tools":     map[string]any{"listChanged": false},
			},
			"serverInfo": map[string]any{
				"name":    "panopticore-mcp",
				"version": s.version,
			},
		}, nil

	case "ping":
		return map[string]any{}, nil

	case "resources/list":
		return map[string]any{
			"resources": []map[string]any{
				{
					"uri":         "eam://metamodel",
					"name":        "PanoptiCore Meta-Model",
					"description": "All registered node types, relation types, capability levels, element types, custom attributes, and attribute sets.",
					"mimeType":    "application/json",
				},
				{
					"uri":         "eam://capabilities/map",
					"name":        "Hierarchical Business Capability Map",
					"description": "Full hierarchical Capability tree with rolled-up Applications and Cloud vs. OnPrem heatmap breakdown.",
					"mimeType":    "application/json",
				},
				{
					"uri":         "eam://adr-types",
					"name":        "Architecture Decision Record Types",
					"description": "Admin-configured ADR types with extra Markdown sections, custom fields, and allowed asset types.",
					"mimeType":    "application/json",
				},
			},
		}, nil

	case "resources/templates/list":
		return map[string]any{
			"resourceTemplates": []map[string]any{
				{
					"uriTemplate": "eam://components/{id}",
					"name":        "Fact Sheet Component",
					"description": "Component Fact Sheet details, custom attributes, version, relations, and owner subscriptions.",
					"mimeType":    "application/json",
				},
				{
					"uriTemplate": "eam://adrs/{id}",
					"name":        "Architecture Decision Record",
					"description": "Full ADR by UUID or code (e.g. ADR-0001) including core context/decision, extra sections, custom fields, and linked assets.",
					"mimeType":    "application/json",
				},
				{
					"uriTemplate": "eam://arm/product/{id}",
					"name":        "Product ARM Macro Architecture",
					"description": "Automatically generated Schwarz ARM Product diagram graph for an Application.",
					"mimeType":    "application/json",
				},
				{
					"uriTemplate": "eam://arm/domain/{id}",
					"name":        "Domain ARM Landscape",
					"description": "Automatically generated Schwarz ARM Domain diagram graph with intra- and cross-domain dependencies.",
					"mimeType":    "application/json",
				},
			},
		}, nil

	case "resources/read":
		return s.handleReadResource(ctx, params)

	case "tools/list":
		return map[string]any{"tools": s.toolDefinitions()}, nil

	case "tools/call":
		return s.handleCallTool(ctx, params)

	default:
		return nil, &rpcError{Code: -32601, Message: fmt.Sprintf("method not found: %s", method)}
	}
}

func (s *Server) handleReadResource(ctx context.Context, raw json.RawMessage) (any, *rpcError) {
	var p struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(raw, &p); err != nil || p.URI == "" {
		return nil, &rpcError{Code: -32602, Message: "uri parameter is required"}
	}

	var (
		payload any
		err     error
	)

	switch {
	case p.URI == "eam://metamodel":
		payload, err = s.repo.GetMetaModel(ctx)
	case p.URI == "eam://capabilities/map":
		payload, err = arm.GetCapabilityAnalytics(ctx, landscape.Today(s.repo), "", 0, "hosting_model", "", nil)
	case p.URI == "eam://adr-types":
		payload, err = s.repo.ListADRTypes(ctx)
	case strings.HasPrefix(p.URI, "eam://adrs/"):
		id := strings.TrimPrefix(p.URI, "eam://adrs/")
		payload, err = s.repo.GetADR(ctx, id)
	case strings.HasPrefix(p.URI, "eam://components/"):
		id := domain.ComponentID(strings.TrimPrefix(p.URI, "eam://components/"))
		comp, cErr := s.repo.GetComponent(ctx, id)
		if cErr != nil {
			err = cErr
		} else {
			rels, _ := s.repo.ListRelations(ctx, id)
			subs, _ := s.repo.ListSubscriptions(ctx, domain.SubscriptionFilter{ComponentID: id})
			payload = map[string]any{"component": comp, "relations": rels, "subscriptions": subs}
		}
	case strings.HasPrefix(p.URI, "eam://arm/product/"):
		id := domain.ComponentID(strings.TrimPrefix(p.URI, "eam://arm/product/"))
		payload, err = arm.GenerateDiagram(ctx, landscape.Today(s.repo), arm.GenerateOptions{
			Scope:            domain.DiagramScopeProduct,
			RootID:           id,
			Depth:            1,
			ShowData:         true,
			ShowCapabilities: true,
			ShowPlatforms:    true,
		})
	case strings.HasPrefix(p.URI, "eam://arm/domain/"):
		id := domain.ComponentID(strings.TrimPrefix(p.URI, "eam://arm/domain/"))
		payload, err = arm.GenerateDiagram(ctx, landscape.Today(s.repo), arm.GenerateOptions{
			Scope:         domain.DiagramScopeDomain,
			RootID:        id,
			ShowPlatforms: true,
		})
	default:
		return nil, &rpcError{Code: -32602, Message: fmt.Sprintf("unknown resource URI: %s", p.URI)}
	}

	if err != nil {
		return nil, &rpcError{Code: -32000, Message: err.Error()}
	}

	encoded, _ := json.MarshalIndent(payload, "", "  ")
	return map[string]any{
		"contents": []map[string]any{
			{
				"uri":      p.URI,
				"mimeType": "application/json",
				"text":     string(encoded),
			},
		},
	}, nil
}

func (s *Server) handleCallTool(ctx context.Context, raw json.RawMessage) (any, *rpcError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(raw, &p); err != nil || p.Name == "" {
		return nil, &rpcError{Code: -32602, Message: "tool name is required"}
	}

	principal, _ := auth.PrincipalFromContext(ctx)

	var (
		result any
		err    error
	)

	switch p.Name {
	case "search_components":
		var args struct {
			Query          string `json:"query"`
			Type           string `json:"type"`
			LifecyclePhase string `json:"lifecycle_phase"`
			Tag            string `json:"tag"`
			Limit          int    `json:"limit"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		result, err = s.repo.ListComponents(ctx, domain.ComponentFilter{
			Query:          args.Query,
			Type:           args.Type,
			LifecyclePhase: args.LifecyclePhase,
			Tag:            args.Tag,
			Limit:          args.Limit,
		})

	case "query_components":
		var args struct {
			Query      string              `json:"query"`
			Combinator string              `json:"combinator"`
			Rules      []domain.FilterRule `json:"rules"`
			Limit      int                 `json:"limit"`
			Offset     int                 `json:"offset"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		result, err = s.repo.QueryComponents(ctx, domain.ComponentQueryRequest{
			Query: args.Query,
			Filter: domain.AdvancedFilter{
				Combinator: args.Combinator,
				Rules:      args.Rules,
			},
			Limit:  args.Limit,
			Offset: args.Offset,
		})

	case "search_bom":
		var args struct {
			Name          string `json:"name"`
			VersionOp     string `json:"version_op"`
			Version       string `json:"version"`
			Vendor        string `json:"vendor"`
			ComponentType string `json:"component_type"`
			Limit         int    `json:"limit"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		rules := []domain.FilterRule{
			{
				Field:    "bom:package",
				Operator: "eq",
				Value: map[string]any{
					"name":       args.Name,
					"version_op": args.VersionOp,
					"version":    args.Version,
					"vendor":     args.Vendor,
				},
			},
		}
		if args.ComponentType != "" {
			rules = append(rules, domain.FilterRule{Field: "type", Operator: "eq", Value: args.ComponentType})
		}
		result, err = s.repo.QueryComponents(ctx, domain.ComponentQueryRequest{
			Filter: domain.AdvancedFilter{Combinator: "AND", Rules: rules},
			Limit:  args.Limit,
		})

	case "evaluate_kpis":
		var args struct {
			ScopeType         string `json:"scope_type"`
			ScopeID           string `json:"scope_id"`
			Category          string `json:"category"`
			IncludeViolations bool   `json:"include_violations"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		var sid *domain.ComponentID
		if strings.TrimSpace(args.ScopeID) != "" {
			cid := domain.ComponentID(strings.TrimSpace(args.ScopeID))
			sid = &cid
		}
		result, err = kpi.EvaluateAll(ctx, landscape.Today(s.repo), kpi.EvaluateOptions{
			ScopeType:         domain.KPIScopeType(args.ScopeType),
			ScopeID:           sid,
			Category:          args.Category,
			IncludeViolations: args.IncludeViolations,
		})

	case "get_kpi_trend":
		var args struct {
			KPIKey    string `json:"kpi_key"`
			ScopeType string `json:"scope_type"`
			ScopeID   string `json:"scope_id"`
			Limit     int    `json:"limit"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		def, kErr := s.repo.GetKPIByKey(ctx, args.KPIKey, false)
		if kErr != nil {
			err = kErr
		} else {
			var sid *domain.ComponentID
			if strings.TrimSpace(args.ScopeID) != "" {
				cid := domain.ComponentID(strings.TrimSpace(args.ScopeID))
				sid = &cid
			}
			snaps, sErr := s.repo.ListKPISnapshots(ctx, def.ID, domain.KPIScopeType(args.ScopeType), sid)
			if sErr != nil {
				err = sErr
			} else {
				if args.Limit > 0 && len(snaps) > args.Limit {
					snaps = snaps[:args.Limit]
				}
				result = map[string]any{"kpi": def, "snapshots": snaps}
			}
		}

	case "get_arm_context":
		var args struct {
			ApplicationID string `json:"application_id"`
			At            string `json:"at"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		var view store.Repository
		if view, err = s.landscape(ctx, principal, args.At); err != nil {
			break
		}
		result, err = arm.GenerateDiagram(ctx, view, arm.GenerateOptions{
			Scope:            domain.DiagramScopeProduct,
			RootID:           domain.ComponentID(args.ApplicationID),
			Depth:            1,
			ShowData:         true,
			ShowCapabilities: true,
			ShowPlatforms:    true,
		})

	case "generate_arm_diagram":
		var args struct {
			Scope            string `json:"scope"`
			At               string `json:"at"`
			RootID           string `json:"root_id"`
			ShowData         *bool  `json:"show_data"`
			ShowCapabilities *bool  `json:"show_capabilities"`
			ShowPlatforms    *bool  `json:"show_platforms"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		boolOrTrue := func(b *bool) bool {
			if b == nil {
				return true
			}
			return *b
		}
		var view store.Repository
		if view, err = s.landscape(ctx, principal, args.At); err != nil {
			break
		}
		result, err = arm.GenerateDiagram(ctx, view, arm.GenerateOptions{
			Scope:            domain.DiagramScope(args.Scope),
			RootID:           domain.ComponentID(args.RootID),
			Depth:            1,
			ShowData:         boolOrTrue(args.ShowData),
			ShowCapabilities: boolOrTrue(args.ShowCapabilities),
			ShowPlatforms:    boolOrTrue(args.ShowPlatforms),
		})

	case "query_capability_heatmap":
		var args struct {
			RootID   string `json:"root_id"`
			At       string `json:"at"`
			Metric   string `json:"metric"`
			MaxDepth int    `json:"max_depth"`
			Mine     bool   `json:"mine"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		var ownerID domain.UserID
		if args.Mine {
			ownerID = principal.UserID
		}
		var view store.Repository
		if view, err = s.landscape(ctx, principal, args.At); err != nil {
			break
		}
		result, err = arm.GetCapabilityAnalytics(ctx, view, domain.ComponentID(args.RootID), args.MaxDepth, args.Metric, ownerID, nil)

	case "get_impact_analysis":
		var args struct {
			ComponentID string `json:"component_id"`
			At          string `json:"at"`
			Depth       int    `json:"depth"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		var view store.Repository
		if view, err = s.landscape(ctx, principal, args.At); err != nil {
			break
		}
		result, err = arm.GetImpactAnalysis(ctx, view, domain.ComponentID(args.ComponentID), args.Depth)

	case "get_technology_risks":
		var args struct {
			Level        string `json:"level"`
			DomainID     string `json:"domain_id"`
			CapabilityID string `json:"capability_id"`
			TeamID       string `json:"team_id"`
			Until        string `json:"until"`
			Limit        int    `json:"limit"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		filter := tech.RiskFilter{Until: args.Until, Type: "Application"}
		if args.Level != "" {
			filter.Levels = []string{args.Level}
		}
		for _, id := range []string{args.DomainID, args.CapabilityID, args.TeamID} {
			if id != "" {
				filter.Within = append(filter.Within, domain.ComponentID(id))
			}
		}
		var risks []tech.AssetRisk
		if risks, err = s.tech.Risks(ctx, filter); err == nil {
			if args.Limit <= 0 || args.Limit > 200 {
				args.Limit = 50
			}
			result = map[string]any{"total": len(risks), "items": risks[:min(args.Limit, len(risks))]}
		}

	case "get_roadmap":
		var args struct {
			From         string `json:"from"`
			To           string `json:"to"`
			Type         string `json:"type"`
			Query        string `json:"query"`
			DomainID     string `json:"domain_id"`
			CapabilityID string `json:"capability_id"`
			InitiativeID string `json:"initiative_id"`
			Only         string `json:"only"`
			Limit        int    `json:"limit"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		if args.Limit <= 0 || args.Limit > 200 {
			args.Limit = 50
		}
		result, err = roadmap.NewService(s.repo).Roadmap(ctx, roadmap.Filter{
			From: args.From, To: args.To, Type: args.Type, Query: args.Query, Only: args.Only, Limit: args.Limit,
			Domain: domain.ComponentID(args.DomainID), Capability: domain.ComponentID(args.CapabilityID), Initiative: domain.ComponentID(args.InitiativeID),
		})

	case "list_my_tasks":
		var args struct {
			Status string `json:"status"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		if args.Status == "" {
			args.Status = "open"
		}
		var mine []tasks.View
		if mine, err = tasks.List(ctx, s.repo, tasks.Actor{ID: principal.UserID, Role: domain.RoleViewer}, tasks.Filter{Scope: "mine", Status: args.Status}, time.Now()); err == nil {
			result = map[string]any{"total": len(mine), "items": mine[:min(200, len(mine))]}
		}

	case "get_component_history":
		var args struct {
			ComponentID string `json:"component_id"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		result, err = s.repo.ListComponentVersions(ctx, domain.ComponentID(args.ComponentID))

	case "list_adr_types":
		result, err = s.repo.ListADRTypes(ctx)

	case "list_adrs":
		var args struct {
			ComponentID        string `json:"component_id"`
			IncludeDescendants bool   `json:"include_descendants"`
			Status             string `json:"status"`
			ADRTypeKey         string `json:"adr_type_key"`
			Query              string `json:"query"`
			Limit              int    `json:"limit"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		items, lErr := s.repo.ListADRs(ctx, domain.ADRFilter{
			Query:              args.Query,
			ComponentID:        domain.ComponentID(args.ComponentID),
			IncludeDescendants: args.IncludeDescendants,
			ADRTypeKey:         args.ADRTypeKey,
			Status:             domain.ADRStatus(args.Status),
			Limit:              args.Limit,
		})
		if lErr != nil {
			err = lErr
		} else {
			if args.Limit > 0 && len(items) > args.Limit {
				items = items[:args.Limit]
			}
			result = map[string]any{"items": items, "total": len(items)}
		}

	case "get_adr":
		var args struct {
			IDOrCode string `json:"id_or_code"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		result, err = s.repo.GetADR(ctx, args.IDOrCode)

	case "upsert_adr":
		if !principal.HasAnyRole(domain.RoleContributor, domain.RoleArchitect, domain.RoleAdmin) {
			return toolError("forbidden: Contributor, Architect, or Admin role required to write ADRs"), nil
		}
		var args struct {
			ID                  string            `json:"id"`
			ADRTypeID           string            `json:"adr_type_id"`
			ADRTypeKey          string            `json:"adr_type_key"`
			ComponentID         string            `json:"component_id"`
			RelatedComponentIDs []string          `json:"related_component_ids"`
			Title               string            `json:"title"`
			Status              string            `json:"status"`
			DecisionDate        *string           `json:"decision_date"`
			Deciders            string            `json:"deciders"`
			Context             string            `json:"context"`
			Decision            string            `json:"decision"`
			ExtraSectionsData   map[string]string `json:"extra_sections_data"`
			CustomFieldsData    map[string]any    `json:"custom_fields_data"`
			Tags                []string          `json:"tags"`
			ExpectedVersion     int64             `json:"expected_version"`
		}
		_ = json.Unmarshal(p.Arguments, &args)
		relIDs := make([]domain.ComponentID, len(args.RelatedComponentIDs))
		for i, r := range args.RelatedComponentIDs {
			relIDs[i] = domain.ComponentID(r)
		}
		deciders := args.Deciders
		if strings.TrimSpace(deciders) == "" {
			deciders = principal.DisplayName
		}
		adr := domain.ArchitectureDecision{
			ID:                  args.ID,
			ADRTypeID:           args.ADRTypeID,
			ADRTypeKey:          args.ADRTypeKey,
			ComponentID:         domain.ComponentID(args.ComponentID),
			RelatedComponentIDs: relIDs,
			Title:               args.Title,
			Status:              domain.ADRStatus(args.Status),
			DecisionDate:        args.DecisionDate,
			Deciders:            deciders,
			Context:             args.Context,
			Decision:            args.Decision,
			ExtraSectionsData:   args.ExtraSectionsData,
			CustomFieldsData:    args.CustomFieldsData,
			Tags:                args.Tags,
		}
		if args.ID == "" {
			result, err = s.repo.CreateADR(ctx, adr, principal.Email)
		} else {
			result, err = s.repo.UpdateADR(ctx, adr, args.ExpectedVersion, principal.Email)
		}

	case "upsert_component":
		if !principal.HasAnyRole(domain.RoleContributor, domain.RoleArchitect, domain.RoleAdmin) {
			return toolError("insufficient permissions: requires Contributor, Architect, or Admin role"), nil
		}
		var args struct {
			ID              string                `json:"id"`
			Type            string                `json:"type"`
			ElementTypeID   *string               `json:"element_type_id"`
			ParentID        *domain.ComponentID   `json:"parent_id"`
			OwnerUserID     *domain.UserID        `json:"owner_user_id"`
			Name            string                `json:"name"`
			Description     string                `json:"description"`
			LifecyclePhase  domain.LifecyclePhase `json:"lifecycle_phase"`
			Tags            []string              `json:"tags"`
			Attributes      map[string]any        `json:"attributes"`
			ExpectedVersion int64                 `json:"expected_version"`
			ChangeReason    string                `json:"change_reason"`
		}
		if uErr := json.Unmarshal(p.Arguments, &args); uErr != nil {
			return toolError("invalid arguments: " + uErr.Error()), nil
		}
		comp := domain.Component{
			ID:             domain.ComponentID(args.ID),
			Type:           args.Type,
			ElementTypeID:  args.ElementTypeID,
			ParentID:       args.ParentID,
			OwnerUserID:    args.OwnerUserID,
			Name:           args.Name,
			Description:    args.Description,
			LifecyclePhase: args.LifecyclePhase,
			Tags:           args.Tags,
			Attributes:     args.Attributes,
		}
		reason := args.ChangeReason
		if reason == "" {
			reason = "updated via MCP"
		}
		if args.ID == "" {
			result, err = s.repo.CreateComponent(ctx, comp, principal.Email, reason)
		} else {
			result, err = s.repo.UpdateComponent(ctx, comp, args.ExpectedVersion, principal.Email, reason)
		}

	case "confirm_quality_seal":
		if !principal.HasAnyRole(domain.RoleContributor, domain.RoleArchitect, domain.RoleAdmin) {
			return toolError("insufficient permissions: requires Contributor, Architect, or Admin role"), nil
		}
		var args struct {
			ComponentID string `json:"component_id"`
		}
		if uErr := json.Unmarshal(p.Arguments, &args); uErr != nil || strings.TrimSpace(args.ComponentID) == "" {
			return toolError("component_id is required"), nil
		}
		result, err = s.repo.ConfirmQualitySeal(ctx, domain.ComponentID(args.ComponentID), principal.UserID, principal.HasAnyRole(domain.RoleAdmin), principal.Email)

	case "create_relation":
		if !principal.HasAnyRole(domain.RoleContributor, domain.RoleArchitect, domain.RoleAdmin) {
			return toolError("insufficient permissions: requires Contributor, Architect, or Admin role"), nil
		}
		var args struct {
			SourceID     string         `json:"source_id"`
			TargetID     string         `json:"target_id"`
			RelationType string         `json:"relation_type"`
			Attributes   map[string]any `json:"attributes"`
			ChangeReason string         `json:"change_reason"`
		}
		if uErr := json.Unmarshal(p.Arguments, &args); uErr != nil {
			return toolError("invalid arguments: " + uErr.Error()), nil
		}
		reason := args.ChangeReason
		if reason == "" {
			reason = "created via MCP"
		}
		result, err = s.repo.CreateRelation(ctx, domain.Relation{
			SourceID:     domain.ComponentID(args.SourceID),
			TargetID:     domain.ComponentID(args.TargetID),
			RelationType: args.RelationType,
			Attributes:   args.Attributes,
		}, principal.Email, reason)

	default:
		return nil, &rpcError{Code: -32602, Message: fmt.Sprintf("unknown tool: %s", p.Name)}
	}

	if err != nil {
		return toolError(err.Error()), nil
	}

	encoded, _ := json.MarshalIndent(result, "", "  ")
	return map[string]any{
		"content": []map[string]any{
			{
				"type": "text",
				"text": string(encoded),
			},
		},
		"isError": false,
	}, nil
}

func toolError(msg string) map[string]any {
	return map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": msg},
		},
		"isError": true,
	}
}

func (s *Server) toolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "search_components",
			"description": "Search and filter Enterprise Architecture Fact Sheets (Capabilities, Products, Applications, Services, DataObjects, Domains, Teams, etc.).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":           map[string]any{"type": "string", "description": "Full-text search query"},
					"type":            map[string]any{"type": "string", "description": "Filter by meta_type (e.g. Application, Capability, Product, Domain)"},
					"lifecycle_phase": map[string]any{"type": "string", "enum": []string{"Plan", "PhaseIn", "Active", "PhaseOut", "EndOfLife"}},
					"tag":             map[string]any{"type": "string"},
					"limit":           map[string]any{"type": "integer", "minimum": 1, "maximum": 200},
				},
			},
		},
		{
			"name":        "query_components",
			"description": "Run an advanced boolean (AND/OR) filter query across fixed Fact Sheet fields (type, element_type_id, name, lifecycle_phase, tags) and custom attributes (attr:<key>).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":      map[string]any{"type": "string", "description": "Optional full-text query"},
					"combinator": map[string]any{"type": "string", "enum": []string{"AND", "OR"}, "default": "AND"},
					"rules": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":     "object",
							"required": []string{"field", "operator"},
							"properties": map[string]any{
								"field":    map[string]any{"type": "string", "description": "Fixed field (type, name, lifecycle_phase, tags, element_type_id) or attr:<key>"},
								"operator": map[string]any{"type": "string", "enum": []string{"eq", "neq", "in", "not_in", "contains", "not_contains", "gt", "gte", "lt", "lte", "is_empty", "is_not_empty"}},
								"value":    map[string]any{"description": "Comparison value (string, number, boolean, or array)"},
							},
						},
					},
					"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": 200},
					"offset": map[string]any{"type": "integer", "minimum": 0},
				},
			},
		},
		{
			"name":        "search_bom",
			"description": "Find Applications, Products, SoftwareComponents, or MicroComponents using a specific framework/library and SemVer version (rolling up child component BOMs).",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"name"},
				"properties": map[string]any{
					"name":           map[string]any{"type": "string", "description": "Framework or library name (e.g. spring-boot, pgx, vue)"},
					"version_op":     map[string]any{"type": "string", "enum": []string{"eq", "neq", "prefix", "lt", "lte", "gt", "gte"}, "default": "eq"},
					"version":        map[string]any{"type": "string", "description": "Version or SemVer bound (e.g. 1.5.19)"},
					"vendor":         map[string]any{"type": "string", "description": "Optional vendor/publisher filter"},
					"component_type": map[string]any{"type": "string", "description": "Optional meta_type filter (e.g. Application)"},
					"limit":          map[string]any{"type": "integer", "minimum": 1, "maximum": 200},
				},
			},
		},
		{
			"name":        "evaluate_kpis",
			"description": "Evaluate live EAM KPIs and target compliance (green/yellow/red/no_data) globally or for a specific capability, domain, or team, optionally listing violating components.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"scope_type":         map[string]any{"type": "string", "enum": []string{"global", "capability", "domain", "team"}, "default": "global"},
					"scope_id":           map[string]any{"type": "string", "description": "Component UUID of the scoped capability, domain, or team"},
					"category":           map[string]any{"type": "string", "description": "Optional category filter (strategy, lifecycle, portfolio, governance, arm, custom)"},
					"include_violations": map[string]any{"type": "boolean", "default": true},
				},
			},
		},
		{
			"name":        "get_kpi_trend",
			"description": "Retrieve historical snapshot trend series for a KPI by its machine key.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"kpi_key"},
				"properties": map[string]any{
					"kpi_key":    map[string]any{"type": "string", "description": "Stable KPI key (e.g. cloud_readiness_pct, eol_risk_pct)"},
					"scope_type": map[string]any{"type": "string", "enum": []string{"global", "capability", "domain", "team"}, "default": "global"},
					"scope_id":   map[string]any{"type": "string"},
					"limit":      map[string]any{"type": "integer", "minimum": 1, "maximum": 200},
				},
			},
		},
		{
			"name":        "get_arm_context",
			"description": "Retrieve the full Schwarz ARM Macro Architecture context for an Application (exposed Services, upstream/downstream Dependencies, owned DataObjects, realized Capabilities, and Platform).",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"application_id"},
				"properties": map[string]any{
					"at":             map[string]any{"type": "string", "format": "date", "description": "Show the planned landscape at this future day (YYYY-MM-DD), including all open initiatives. Default: today"},
					"application_id": map[string]any{"type": "string", "description": "UUID of the Application Fact Sheet"},
				},
			},
		},
		{
			"name":        "get_technology_risks",
			"description": "List Applications whose technology has no or soon ending vendor support, with level (high, medium, low, unknown), cause and support end date.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"level":         map[string]any{"type": "string", "enum": []string{"high", "medium", "low", "unknown"}},
					"domain_id":     map[string]any{"type": "string", "description": "Only Applications of this Domain"},
					"capability_id": map[string]any{"type": "string", "description": "Only Applications supporting this Capability"},
					"team_id":       map[string]any{"type": "string", "description": "Only Applications of this Team"},
					"until":         map[string]any{"type": "string", "format": "date", "description": "Support ends on or before this day (YYYY-MM-DD)"},
					"limit":         map[string]any{"type": "integer", "minimum": 1, "maximum": 200},
				},
			},
		},
		{
			"name":        "get_roadmap",
			"description": "Get the planned development of the landscape: lifecycle phases over time, planned changes, successors, initiatives, deviations from the plan and conflicts.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"from":          map[string]any{"type": "string", "format": "date"},
					"to":            map[string]any{"type": "string", "format": "date"},
					"type":          map[string]any{"type": "string", "description": "Only Fact Sheets of this type, e.g. Application"},
					"query":         map[string]any{"type": "string", "description": "Part of the name"},
					"domain_id":     map[string]any{"type": "string"},
					"capability_id": map[string]any{"type": "string"},
					"initiative_id": map[string]any{"type": "string"},
					"only":          map[string]any{"type": "string", "enum": []string{"changes", "deviations", "conflicts"}},
					"limit":         map[string]any{"type": "integer", "minimum": 1, "maximum": 200, "default": 50},
				},
			},
		},
		{
			"name":        "list_my_tasks",
			"description": "List the tasks assigned to the authenticated user, the most urgent first. Answers to surveys are not available through MCP.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"status": map[string]any{"type": "string", "enum": []string{"open", "overdue", "done"}, "default": "open"},
				},
			},
		},
		{
			"name":        "generate_arm_diagram",
			"description": "Generate an automatic ARM Diagram graph (nodes, edges, source versions) for either a Product/Application or a Domain.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"scope", "root_id"},
				"properties": map[string]any{
					"at":                map[string]any{"type": "string", "format": "date", "description": "Show the planned landscape at this future day (YYYY-MM-DD), including all open initiatives. Default: today"},
					"scope":             map[string]any{"type": "string", "enum": []string{"product", "domain"}},
					"root_id":           map[string]any{"type": "string", "description": "UUID of the Application (product scope) or Domain (domain scope)"},
					"show_data":         map[string]any{"type": "boolean", "default": true},
					"show_capabilities": map[string]any{"type": "boolean", "default": true},
					"show_platforms":    map[string]any{"type": "boolean", "default": true},
				},
			},
		},
		{
			"name":        "query_capability_heatmap",
			"description": "Query the hierarchical Capability Map with recursive Application rollups and Heatmap breakdown (e.g. Cloud vs. OnPrem, Lifecycle, Sourcing, or any heatmap-eligible custom attribute).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"at":        map[string]any{"type": "string", "format": "date", "description": "Show the planned landscape at this future day (YYYY-MM-DD), including all open initiatives. Default: today"},
					"root_id":   map[string]any{"type": "string", "description": "Optional Capability UUID to drill down into"},
					"metric":    map[string]any{"type": "string", "description": "Heatmap metric key (default: hosting_model; also lifecycle, sourcing, business_criticality, or custom attributes)"},
					"max_depth": map[string]any{"type": "integer", "minimum": 0},
					"mine":      map[string]any{"type": "boolean", "description": "When true, restricts results to Capabilities owned by the authenticated user"},
				},
			},
		},
		{
			"name":        "get_impact_analysis",
			"description": "Run a depth-bounded N-hop upstream and downstream dependency impact analysis starting from any Fact Sheet.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"component_id"},
				"properties": map[string]any{
					"at":           map[string]any{"type": "string", "format": "date", "description": "Show the planned landscape at this future day (YYYY-MM-DD), including all open initiatives. Default: today"},
					"component_id": map[string]any{"type": "string"},
					"depth":        map[string]any{"type": "integer", "minimum": 1, "maximum": 5, "default": 2},
				},
			},
		},
		{
			"name":        "get_component_history",
			"description": "Retrieve the immutable version history snapshots (who changed what and why) for a Fact Sheet.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"component_id"},
				"properties": map[string]any{
					"component_id": map[string]any{"type": "string"},
				},
			},
		},
		{
			"name":        "list_adr_types",
			"description": "List all admin-configured Architecture Decision Record (ADR) types including their required extra Markdown sections, custom fields, and allowed asset types.",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "list_adrs",
			"description": "Search and list Architecture Decision Records (ADRs), optionally scoped to a Fact Sheet asset and its hierarchy descendants (e.g. Domain or Product rollup).",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"component_id":        map[string]any{"type": "string", "description": "Filter by primary or related asset UUID"},
					"include_descendants": map[string]any{"type": "boolean", "default": false, "description": "Include ADRs of descendant assets in the hierarchy"},
					"status":              map[string]any{"type": "string", "enum": []string{"Draft", "Proposed", "Accepted", "Deprecated", "Rejected"}},
					"adr_type_key":        map[string]any{"type": "string", "description": "Filter by ADR type key (e.g. nygard_adr, madr, architecture_waiver)"},
					"query":               map[string]any{"type": "string", "description": "Full-text search across title, context, decision, and extra sections"},
					"limit":               map[string]any{"type": "integer", "minimum": 1, "maximum": 200},
				},
			},
		},
		{
			"name":        "get_adr",
			"description": "Retrieve a single Architecture Decision Record by UUID or human code (e.g. ADR-0001).",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"id_or_code"},
				"properties": map[string]any{
					"id_or_code": map[string]any{"type": "string", "description": "ADR UUID or code like ADR-0001"},
				},
			},
		},
		{
			"name":        "upsert_adr",
			"description": "Create (omit id) or update (provide id + expected_version) an Architecture Decision Record attached to an asset. Always call list_adr_types first to discover required extra_sections_data and custom_fields_data.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"component_id", "title", "context", "decision"},
				"properties": map[string]any{
					"id":                    map[string]any{"type": "string", "description": "Existing ADR UUID when updating"},
					"adr_type_key":          map[string]any{"type": "string", "description": "ADR type machine key (e.g. nygard_adr, madr, architecture_waiver)"},
					"adr_type_id":           map[string]any{"type": "string", "description": "Optional ADR type UUID (alternative to adr_type_key)"},
					"component_id":          map[string]any{"type": "string", "description": "Mandatory primary asset UUID (Application, Product, Capability, Domain, etc.)"},
					"related_component_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"title":                 map[string]any{"type": "string"},
					"status":                map[string]any{"type": "string", "enum": []string{"Draft", "Proposed", "Accepted", "Deprecated", "Rejected"}, "default": "Proposed"},
					"decision_date":         map[string]any{"type": "string", "description": "Optional YYYY-MM-DD"},
					"deciders":              map[string]any{"type": "string"},
					"context":               map[string]any{"type": "string", "description": "Mandatory core Markdown: Context & Problem Statement"},
					"decision":              map[string]any{"type": "string", "description": "Mandatory core Markdown: Decision / Outcome"},
					"extra_sections_data":   map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
					"custom_fields_data":    map[string]any{"type": "object"},
					"tags":                  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"expected_version":      map[string]any{"type": "integer"},
				},
			},
		},
		{
			"name":        "upsert_component",
			"description": "Create a new Fact Sheet (omit id) or update an existing Fact Sheet (provide id + expected_version). Requires Contributor, Architect, or Admin role.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"type", "name"},
				"properties": map[string]any{
					"id":               map[string]any{"type": "string"},
					"type":             map[string]any{"type": "string"},
					"element_type_id":  map[string]any{"type": "string"},
					"parent_id":        map[string]any{"type": "string"},
					"owner_user_id":    map[string]any{"type": "string"},
					"name":             map[string]any{"type": "string"},
					"description":      map[string]any{"type": "string"},
					"lifecycle_phase":  map[string]any{"type": "string", "enum": []string{"Plan", "PhaseIn", "Active", "PhaseOut", "EndOfLife"}},
					"tags":             map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"attributes":       map[string]any{"type": "object"},
					"expected_version": map[string]any{"type": "integer"},
					"change_reason":    map[string]any{"type": "string"},
				},
			},
		},
		{
			"name":        "confirm_quality_seal",
			"description": "Confirm the Quality Seal for an Application or higher Fact Sheet on behalf of the assigned Owner (or Admin). Requires Contributor, Architect, or Admin role.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"component_id"},
				"properties": map[string]any{
					"component_id": map[string]any{"type": "string"},
				},
			},
		},
		{
			"name":        "create_relation",
			"description": "Create a versioned directed relation between two Fact Sheets. Requires Contributor, Architect, or Admin role.",
			"inputSchema": map[string]any{
				"type":     "object",
				"required": []string{"source_id", "target_id", "relation_type"},
				"properties": map[string]any{
					"source_id":     map[string]any{"type": "string"},
					"target_id":     map[string]any{"type": "string"},
					"relation_type": map[string]any{"type": "string"},
					"attributes":    map[string]any{"type": "object"},
					"change_reason": map[string]any{"type": "string"},
				},
			},
		},
	}
}

func (s *Server) writeJSON(ctx context.Context, w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		s.logger.ErrorContext(ctx, "encoding mcp response", slog.String("error", err.Error()))
	}
}
