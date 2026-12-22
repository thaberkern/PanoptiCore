package org

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// Ref names an entry.
type Ref struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TeamRef is a team of an employee.
type TeamRef struct {
	ID     domain.ComponentID `json:"id"`
	Name   string             `json:"name"`
	IsHome bool               `json:"is_home"`
}

// SupervisorRef is the effective supervisor and where it comes from.
type SupervisorRef struct {
	ID     string           `json:"id"`
	Name   string           `json:"name"`
	Source SupervisorSource `json:"source"`
}

// EmployeeView is an employee with resolved names.
type EmployeeView struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Email      string           `json:"email"`
	ExternalID string           `json:"external_id,omitempty"`
	Location   *domain.Location `json:"location,omitempty"`
	Role       *domain.OrgRole  `json:"role,omitempty"`
	Tags       []Ref            `json:"tags"`
	Teams      []TeamRef        `json:"teams"`
	Leads      []Ref            `json:"leads"`
	// ManagerID is the supervisor set for this person.
	ManagerID  string         `json:"manager_id,omitempty"`
	Supervisor *SupervisorRef `json:"supervisor,omitempty"`
	Version    int64          `json:"version"`
	CreatedAt  time.Time      `json:"created_at"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

// View resolves the references of an employee.
func View(o *domain.Organization, e domain.Employee) EmployeeView {
	return viewWith(o, e, leadsByEmployee(o))
}

func leadsByEmployee(o *domain.Organization) map[string][]Ref {
	leads := make(map[string][]Ref, len(o.TeamLeads))
	for team, id := range o.TeamLeads {
		leads[id] = append(leads[id], Ref{ID: string(team), Name: o.Teams[team]})
	}
	for id := range leads {
		sortRefs(leads[id])
	}
	return leads
}

func sortRefs(refs []Ref) {
	slices.SortFunc(refs, func(a, b Ref) int {
		return cmp.Or(cmp.Compare(normalize(a.Name), normalize(b.Name)), cmp.Compare(a.ID, b.ID))
	})
}

func viewWith(o *domain.Organization, e domain.Employee, leads map[string][]Ref) EmployeeView {
	v := EmployeeView{
		ID: e.ID, Name: e.Name, Email: e.Email, ExternalID: e.ExternalID, ManagerID: e.ManagerID,
		Tags: []Ref{}, Teams: []TeamRef{}, Leads: []Ref{},
		Version: e.Version, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	}
	if l, ok := o.Locations[e.LocationID]; ok {
		v.Location = &l
	}
	if r, ok := o.Roles[e.RoleID]; ok {
		v.Role = &r
	}
	for _, id := range e.TagIDs {
		v.Tags = append(v.Tags, Ref{ID: id, Name: o.Tags[id].Name})
	}
	sortRefs(v.Tags)
	for _, id := range e.TeamIDs {
		v.Teams = append(v.Teams, TeamRef{ID: id, Name: o.Teams[id], IsHome: id == e.HomeTeamID})
	}
	if own := leads[e.ID]; own != nil {
		v.Leads = own
	}
	if id, source := Supervisor(o, e); id != "" {
		v.Supervisor = &SupervisorRef{ID: id, Name: o.Employees[id].Name, Source: source}
	}
	return v
}

// Views resolves several employees.
func Views(o *domain.Organization, employees []domain.Employee) []EmployeeView {
	leads := leadsByEmployee(o)
	out := make([]EmployeeView, 0, len(employees))
	for _, e := range employees {
		out = append(out, viewWith(o, e, leads))
	}
	return out
}

// Filter selects people. Values within a field are alternatives, the fields are combined.
type Filter struct {
	Query     string
	Tags      []string
	Locations []string
	Countries []string
	Teams     []string
}

func (f Filter) active() bool {
	return strings.TrimSpace(f.Query) != "" || f.needsRecord()
}

// needsRecord tells whether only people with an employee record can match.
func (f Filter) needsRecord() bool {
	return len(f.Tags)+len(f.Locations)+len(f.Countries)+len(f.Teams) > 0
}

// Matches checks an employee against the filter.
func (f Filter) Matches(o *domain.Organization, e domain.Employee) bool {
	if q := normalize(f.Query); q != "" && !strings.Contains(strings.ToLower(e.Name), q) && !strings.Contains(e.Email, q) {
		return false
	}
	if len(f.Tags) > 0 && !slices.ContainsFunc(f.Tags, func(id string) bool { return slices.Contains(e.TagIDs, id) }) {
		return false
	}
	if len(f.Locations) > 0 && !slices.Contains(f.Locations, e.LocationID) {
		return false
	}
	if len(f.Countries) > 0 {
		country := o.Locations[e.LocationID].CountryCode
		if country == "" || !slices.ContainsFunc(f.Countries, func(c string) bool { return strings.EqualFold(c, country) }) {
			return false
		}
	}
	if len(f.Teams) > 0 && !slices.ContainsFunc(f.Teams, func(id string) bool { return slices.Contains(e.TeamIDs, domain.ComponentID(id)) }) {
		return false
	}
	return true
}

// List returns the matching employees sorted by name.
func List(o *domain.Organization, f Filter) []domain.Employee {
	return slices.DeleteFunc(sortedEmployees(o), func(e domain.Employee) bool { return !f.Matches(o, e) })
}

// Reports returns the direct reports sorted by name.
func Reports(o *domain.Organization, id string) []Ref {
	out := []Ref{}
	for _, e := range sortedEmployees(o) {
		if supervisor, _ := Supervisor(o, e); supervisor == id {
			out = append(out, Ref{ID: e.ID, Name: e.Name})
		}
	}
	return out
}
