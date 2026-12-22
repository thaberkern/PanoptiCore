package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/auth"
	"github.com/panopticore/panopticore/backend/internal/csvimport"
	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/org"
	"github.com/panopticore/panopticore/backend/internal/store"
)

// logOrgChange logs IDs only, as names and email addresses are personal data.
func (h *apiHandler) logOrgChange(r *http.Request, action, targetID string, attrs ...any) {
	principal, _ := auth.PrincipalFromContext(r.Context())
	h.logger.InfoContext(r.Context(), "organization", append([]any{
		slog.String("action", action),
		slog.String("actor_id", string(principal.UserID)),
		slog.String("target_id", targetID),
	}, attrs...)...)
}

func (h *apiHandler) decodeBody(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(r.Body).Decode(into); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeProblem(r.Context(), h.logger, w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Payload Too Large", "request body is too large")
			return false
		}
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "invalid json payload")
		return false
	}
	return true
}

func (h *apiHandler) loadOrganization(w http.ResponseWriter, r *http.Request) (*domain.Organization, bool) {
	o, err := h.repo.LoadOrganization(r.Context())
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return nil, false
	}
	return o, true
}

// queryList accepts repeated and comma separated values.
func queryList(q url.Values, key string) []string {
	var out []string
	for _, value := range q[key] {
		for _, part := range strings.Split(value, ",") {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

func orgFilter(q url.Values) org.Filter {
	return org.Filter{
		Query:     q.Get("q"),
		Tags:      queryList(q, "tag"),
		Locations: queryList(q, "location"),
		Countries: queryList(q, "country"),
		Teams:     queryList(q, "team"),
	}
}

func (h *apiHandler) handleListEmployees(w http.ResponseWriter, r *http.Request) {
	o, ok := h.loadOrganization(w, r)
	if !ok {
		return
	}
	limit, offset := parsePagination(r)
	page := paginateSlice(org.List(o, orgFilter(r.URL.Query())), limit, offset)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, map[string]any{
		"items":  org.Views(o, page.Items),
		"total":  page.Total,
		"limit":  page.Limit,
		"offset": page.Offset,
	})
}

type ownedComponent struct {
	ID   domain.ComponentID `json:"id"`
	Name string             `json:"name"`
	Type string             `json:"type"`
}

type employeeUser struct {
	ID          domain.UserID `json:"id"`
	DisplayName string        `json:"display_name"`
	Inactive    bool          `json:"inactive,omitempty"`
}

type employeeDetail struct {
	org.EmployeeView
	Reports []org.Ref `json:"reports"`
	// User is the account with the same email address.
	User            *employeeUser    `json:"user,omitempty"`
	OwnedComponents []ownedComponent `json:"owned_components"`
}

func (h *apiHandler) handleGetEmployee(w http.ResponseWriter, r *http.Request) {
	o, ok := h.loadOrganization(w, r)
	if !ok {
		return
	}
	e, exists := o.Employees[r.PathValue("id")]
	if !exists {
		h.handleDomainError(r.Context(), w, domain.ErrNotFound)
		return
	}
	detail := employeeDetail{EmployeeView: org.View(o, e), Reports: org.Reports(o, e.ID), OwnedComponents: []ownedComponent{}}
	user, err := h.repo.GetUserByEmail(r.Context(), e.Email)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	if err == nil {
		detail.User = &employeeUser{ID: user.ID, DisplayName: user.DisplayName, Inactive: !user.IsActive}
		components, err := store.AllComponents(r.Context(), h.repo)
		if err != nil {
			h.handleDomainError(r.Context(), w, err)
			return
		}
		for _, c := range components {
			if c.OwnerUserID != nil && *c.OwnerUserID == user.ID {
				detail.OwnedComponents = append(detail.OwnedComponents, ownedComponent{ID: c.ID, Name: c.Name, Type: c.Type})
			}
		}
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, detail)
}

// changeEmployee runs a change and answers with the resulting employee.
func (h *apiHandler) changeEmployee(w http.ResponseWriter, r *http.Request, action string, status int,
	change func(*domain.Organization) (domain.Employee, error)) {
	var id string
	err := h.repo.ChangeOrganization(r.Context(), func(o *domain.Organization) error {
		e, err := change(o)
		id = e.ID
		return err
	})
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	h.logOrgChange(r, action, id)
	o, ok := h.loadOrganization(w, r)
	if !ok {
		return
	}
	e, exists := o.Employees[id]
	if !exists {
		h.handleDomainError(r.Context(), w, domain.ErrNotFound)
		return
	}
	writeJSON(r.Context(), h.logger, w, status, org.View(o, e))
}

func (h *apiHandler) handleCreateEmployee(w http.ResponseWriter, r *http.Request) {
	var patch org.EmployeePatch
	if !h.decodeBody(w, r, &patch) {
		return
	}
	h.changeEmployee(w, r, "employee_created", http.StatusCreated, func(o *domain.Organization) (domain.Employee, error) {
		return org.CreateEmployee(o, patch)
	})
}

func (h *apiHandler) handleUpdateEmployee(w http.ResponseWriter, r *http.Request) {
	var req struct {
		org.EmployeePatch
		Version int64 `json:"version"`
	}
	if !h.decodeBody(w, r, &req) {
		return
	}
	expected := parseExpectedVersion(r.Header.Get("If-Match"), req.Version)
	h.changeEmployee(w, r, "employee_updated", http.StatusOK, func(o *domain.Organization) (domain.Employee, error) {
		return org.UpdateEmployee(o, r.PathValue("id"), expected, req.EmployeePatch)
	})
}

// deleteEntry removes an employee or an entry of the admin lists.
func (h *apiHandler) deleteEntry(remove func(*domain.Organization, string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		err := h.repo.ChangeOrganization(r.Context(), func(o *domain.Organization) error { return remove(o, id) })
		if err != nil {
			h.handleDomainError(r.Context(), w, err)
			return
		}
		h.logOrgChange(r, "deleted", id, slog.String("path", r.Pattern))
		w.WriteHeader(http.StatusNoContent)
	}
}

// listAccess gives the generic handler access to one of the admin lists.
type listAccess[T any] struct {
	items func(*domain.Organization) map[string]T
	id    func(*T) *string
}

var (
	tagAccess = listAccess[domain.EmployeeTag]{
		items: func(o *domain.Organization) map[string]domain.EmployeeTag { return o.Tags },
		id:    func(t *domain.EmployeeTag) *string { return &t.ID },
	}
	locationAccess = listAccess[domain.Location]{
		items: func(o *domain.Organization) map[string]domain.Location { return o.Locations },
		id:    func(l *domain.Location) *string { return &l.ID },
	}
	roleAccess = listAccess[domain.OrgRole]{
		items: func(o *domain.Organization) map[string]domain.OrgRole { return o.Roles },
		id:    func(r *domain.OrgRole) *string { return &r.ID },
	}
)

// saveListEntry creates an entry (no ID in the path) or changes the given fields of an existing one.
func saveListEntry[T any](h *apiHandler, save func(*domain.Organization, T) (T, error), access listAccess[T]) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body json.RawMessage
		if !h.decodeBody(w, r, &body) {
			return
		}
		id := r.PathValue("id")
		var saved T
		err := h.repo.ChangeOrganization(r.Context(), func(o *domain.Organization) error {
			entry := access.items(o)[id]
			if err := json.Unmarshal(body, &entry); err != nil {
				return fmt.Errorf("%w: invalid json payload", domain.ErrValidation)
			}
			*access.id(&entry) = id
			var err error
			saved, err = save(o, entry)
			return err
		})
		if err != nil {
			h.handleDomainError(r.Context(), w, err)
			return
		}
		status := http.StatusOK
		if id == "" {
			status = http.StatusCreated
		}
		h.logOrgChange(r, "saved", *access.id(&saved), slog.String("path", r.Pattern))
		writeJSON(r.Context(), h.logger, w, status, saved)
	}
}

func countUses(o *domain.Organization, uses func(domain.Employee) []string) map[string]int {
	counts := map[string]int{}
	for _, e := range o.Employees {
		for _, id := range uses(e) {
			counts[id]++
		}
	}
	return counts
}

func (h *apiHandler) handleListEmployeeTags(w http.ResponseWriter, r *http.Request) {
	o, ok := h.loadOrganization(w, r)
	if !ok {
		return
	}
	type item struct {
		domain.EmployeeTag
		Employees int `json:"employees"`
	}
	counts := countUses(o, func(e domain.Employee) []string { return e.TagIDs })
	items := make([]item, 0, len(o.Tags))
	for id, t := range o.Tags {
		items = append(items, item{t, counts[id]})
	}
	slices.SortFunc(items, func(a, b item) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	writeJSON(r.Context(), h.logger, w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (h *apiHandler) handleListLocations(w http.ResponseWriter, r *http.Request) {
	o, ok := h.loadOrganization(w, r)
	if !ok {
		return
	}
	type item struct {
		domain.Location
		Employees int `json:"employees"`
	}
	counts := countUses(o, func(e domain.Employee) []string { return []string{e.LocationID} })
	items := make([]item, 0, len(o.Locations))
	for id, l := range o.Locations {
		items = append(items, item{l, counts[id]})
	}
	slices.SortFunc(items, func(a, b item) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	writeJSON(r.Context(), h.logger, w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (h *apiHandler) handleListOrgRoles(w http.ResponseWriter, r *http.Request) {
	o, ok := h.loadOrganization(w, r)
	if !ok {
		return
	}
	type item struct {
		domain.OrgRole
		Employees int `json:"employees"`
	}
	counts := countUses(o, func(e domain.Employee) []string { return []string{e.RoleID} })
	items := make([]item, 0, len(o.Roles))
	for id, role := range o.Roles {
		items = append(items, item{role, counts[id]})
	}
	slices.SortFunc(items, func(a, b item) int {
		if a.SortOrder != b.SortOrder {
			return a.SortOrder - b.SortOrder
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	writeJSON(r.Context(), h.logger, w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

type teamMembersResponse struct {
	TeamID domain.ComponentID `json:"team_id"`
	Name   string             `json:"name"`
	// Revision changes with lead or members and protects against overwriting.
	Revision string             `json:"revision"`
	Lead     *org.Ref           `json:"lead,omitempty"`
	Members  []org.EmployeeView `json:"members"`
}

func teamMembers(o *domain.Organization, id domain.ComponentID) teamMembersResponse {
	res := teamMembersResponse{TeamID: id, Name: o.Teams[id]}
	members := org.List(o, org.Filter{Teams: []string{string(id)}})
	res.Members = org.Views(o, members)
	leadID := o.TeamLeads[id]
	if lead, ok := o.Employees[leadID]; ok {
		res.Lead = &org.Ref{ID: lead.ID, Name: lead.Name}
	}
	keys := []string{}
	for _, e := range members {
		keys = append(keys, e.ID+strconv.FormatBool(e.HomeTeamID == id))
	}
	slices.Sort(keys)
	sum := fnv.New64a()
	_, _ = io.WriteString(sum, leadID+"|"+strings.Join(keys, ","))
	res.Revision = strconv.FormatUint(sum.Sum64(), 16)
	return res
}

func (h *apiHandler) handleGetTeamMembers(w http.ResponseWriter, r *http.Request) {
	o, ok := h.loadOrganization(w, r)
	if !ok {
		return
	}
	id := domain.ComponentID(r.PathValue("id"))
	if _, exists := o.Teams[id]; !exists {
		h.handleDomainError(r.Context(), w, domain.ErrNotFound)
		return
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, teamMembers(o, id))
}

func (h *apiHandler) handleSetTeamMembers(w http.ResponseWriter, r *http.Request) {
	var req struct {
		LeadID   *string           `json:"lead_id"`
		Members  *[]org.TeamMember `json:"members"`
		Revision string            `json:"revision"`
	}
	if !h.decodeBody(w, r, &req) {
		return
	}
	if req.Members == nil {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "members is required")
		return
	}
	lead := ""
	if req.LeadID != nil {
		lead = *req.LeadID
	}
	id := domain.ComponentID(r.PathValue("id"))
	var res teamMembersResponse
	err := h.repo.ChangeOrganization(r.Context(), func(o *domain.Organization) error {
		if _, exists := o.Teams[id]; exists && req.Revision != "" && req.Revision != teamMembers(o, id).Revision {
			return fmt.Errorf("%w: the team was changed in the meantime", domain.ErrVersionConflict)
		}
		if err := org.SetTeam(o, id, lead, *req.Members); err != nil {
			return err
		}
		res = teamMembers(o, id)
		return nil
	})
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	h.logOrgChange(r, "team_members_set", string(id))
	writeJSON(r.Context(), h.logger, w, http.StatusOK, res)
}

// loadLandscape returns the organization with all Fact Sheets and relations.
func (h *apiHandler) loadLandscape(w http.ResponseWriter, r *http.Request) (*domain.Organization, []domain.Component, []domain.Relation, bool) {
	o, ok := h.loadOrganization(w, r)
	if !ok {
		return nil, nil, nil, false
	}
	components, err := store.AllComponents(r.Context(), h.repo)
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return nil, nil, nil, false
	}
	relations, err := h.repo.ListRelations(r.Context(), "")
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return nil, nil, nil, false
	}
	return o, components, relations, true
}

func (h *apiHandler) handleListOrgTeams(w http.ResponseWriter, r *http.Request) {
	o, components, relations, ok := h.loadLandscape(w, r)
	if !ok {
		return
	}
	teams := org.Teams(o, components, relations)
	writeJSON(r.Context(), h.logger, w, http.StatusOK, map[string]any{"items": teams, "total": len(teams)})
}

func (h *apiHandler) handleOrgChart(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	view, top := q.Get("view"), q.Get("top")
	if (view != "" && view != "line" && view != "product") || (top != "" && top != "domain" && top != "capability") {
		writeError(r.Context(), h.logger, w, http.StatusBadRequest, "view must be line or product, top must be domain or capability")
		return
	}
	if view != "product" {
		if o, ok := h.loadOrganization(w, r); ok {
			writeJSON(r.Context(), h.logger, w, http.StatusOK, org.LineChart(o, orgFilter(q)))
		}
		return
	}
	if o, components, relations, ok := h.loadLandscape(w, r); ok {
		writeJSON(r.Context(), h.logger, w, http.StatusOK,
			org.ProductChart(o, components, relations, top == "capability", orgFilter(q)))
	}
}

// errDryRun stops a change after the report is complete.
var errDryRun = errors.New("dry run")

type synchronizeOptions struct {
	DryRun        bool `json:"dry_run"`
	RemoveMissing bool `json:"remove_missing"`
}

// synchronize saves all entries or none. It returns false after writing an error.
func (h *apiHandler) synchronize(w http.ResponseWriter, r *http.Request, entries []org.BulkEntry, opts synchronizeOptions) (org.BulkReport, bool) {
	principal, _ := auth.PrincipalFromContext(r.Context())
	if opts.RemoveMissing && !principal.HasAnyRole(domain.RoleArchitect, domain.RoleAdmin) {
		h.handleDomainError(r.Context(), w, fmt.Errorf("%w: remove_missing requires the role Architect", domain.ErrForbidden))
		return org.BulkReport{}, false
	}
	if len(entries) == 0 || len(entries) > org.MaxBulkEntries {
		h.handleDomainError(r.Context(), w, fmt.Errorf("%w: 1 to %d employees are allowed", domain.ErrValidation, org.MaxBulkEntries))
		return org.BulkReport{}, false
	}
	var report org.BulkReport
	err := h.repo.ChangeOrganization(r.Context(), func(o *domain.Organization) error {
		report = org.Synchronize(o, entries, opts.RemoveMissing)
		if opts.DryRun || len(report.Errors) > 0 {
			return errDryRun
		}
		return nil
	})
	if err != nil && !errors.Is(err, errDryRun) {
		h.handleDomainError(r.Context(), w, err)
		return report, false
	}
	report.DryRun = opts.DryRun
	if !opts.DryRun && len(report.Errors) > 0 {
		fields := make([]FieldError, 0, len(report.Errors))
		for _, issue := range report.Errors {
			fields = append(fields, FieldError{
				Field:   fmt.Sprintf("row %d: %s", issue.Row, issue.Field),
				Message: strings.TrimSpace(issue.Message + " " + issue.Value),
			})
		}
		writeProblem(r.Context(), h.logger, w, http.StatusBadRequest, "VALIDATION_ERROR", "Validation Failed",
			fmt.Sprintf("nothing was saved, %d errors", len(fields)), fields...)
		return report, false
	}
	if !opts.DryRun {
		h.logOrgChange(r, "synchronized", "", slog.Int("created", report.Created),
			slog.Int("updated", report.Updated), slog.Int("removed", report.Removed))
	}
	return report, true
}

func (h *apiHandler) handleBulkEmployees(w http.ResponseWriter, r *http.Request) {
	var req struct {
		synchronizeOptions
		Employees []org.BulkEntry `json:"employees"`
	}
	if !h.decodeBody(w, r, &req) {
		return
	}
	for i := range req.Employees {
		req.Employees[i].Row = i + 1
	}
	if report, ok := h.synchronize(w, r, req.Employees, req.synchronizeOptions); ok {
		writeJSON(r.Context(), h.logger, w, http.StatusOK, report)
	}
}

func (h *apiHandler) handleImportEmployees(w http.ResponseWriter, r *http.Request) {
	var req struct {
		synchronizeOptions
		Content string            `json:"content"`
		Mapping map[string]string `json:"mapping"`
	}
	if !h.decodeBody(w, r, &req) {
		return
	}
	table, err := csvimport.Parse([]byte(req.Content))
	if err != nil {
		h.handleDomainError(r.Context(), w, err)
		return
	}
	res := struct {
		org.BulkReport
		Headers []string          `json:"headers"`
		Mapping map[string]string `json:"mapping"`
	}{Headers: table.Headers, Mapping: org.CSVMapping(table.Headers, req.Mapping)}

	entries, err := org.EntriesFromCSV(table.Headers, table.Rows, table.Lines, res.Mapping)
	switch {
	case err != nil && req.DryRun:
		// The dialog needs the headers to let the user choose the columns.
		res.BulkReport = org.BulkReport{DryRun: true, Changes: []org.BulkChange{}, Errors: []org.BulkIssue{{
			Field: "email", Code: "COLUMN_MISSING", Message: err.Error(),
		}}}
	case err != nil:
		h.handleDomainError(r.Context(), w, fmt.Errorf("%w: %v", domain.ErrValidation, err))
		return
	default:
		report, ok := h.synchronize(w, r, entries, req.synchronizeOptions)
		if !ok {
			return
		}
		res.BulkReport = report
	}
	writeJSON(r.Context(), h.logger, w, http.StatusOK, res)
}
