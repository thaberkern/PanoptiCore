// Package org contains the rules of the organization (SPEC-0024). All functions work on a snapshot,
// so form, bulk API and CSV import share one implementation for every store.
package org

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

const (
	maxNameLength = 200
	// listSeparator separates tags and teams in CSV files.
	listSeparator = "|"
)

// Opt distinguishes a missing JSON field from an explicit null or value.
type Opt[T any] struct {
	Set   bool
	Value T
}

// Some returns a set option.
func Some[T any](v T) Opt[T] { return Opt[T]{Set: true, Value: v} }

// UnmarshalJSON marks the field as set; null results in the zero value.
func (o *Opt[T]) UnmarshalJSON(raw []byte) error {
	o.Set = true
	var zero T
	o.Value = zero
	if string(raw) == "null" {
		return nil
	}
	return json.Unmarshal(raw, &o.Value)
}

// EmployeePatch holds the fields to change. References are IDs.
type EmployeePatch struct {
	Name       Opt[string]               `json:"name"`
	Email      Opt[string]               `json:"email"`
	ExternalID Opt[string]               `json:"external_id"`
	LocationID Opt[string]               `json:"location_id"`
	RoleID     Opt[string]               `json:"role_id"`
	ManagerID  Opt[string]               `json:"manager_id"`
	TagIDs     Opt[[]string]             `json:"tag_ids"`
	TeamIDs    Opt[[]domain.ComponentID] `json:"team_ids"`
	HomeTeamID Opt[domain.ComponentID]   `json:"home_team_id"`
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", domain.ErrValidation, fmt.Sprintf(format, args...))
}

// normalize is used to compare names regardless of case and surrounding spaces.
func normalize(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func validName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || utf8.RuneCountInString(name) > maxNameLength {
		return "", invalid("name must have 1 to %d characters", maxNameLength)
	}
	return name, nil
}

func validEmail(raw string) (string, bool) {
	email := strings.TrimSpace(raw)
	addr, err := mail.ParseAddress(email)
	return strings.ToLower(email), err == nil && addr.Address == email
}

func checkUniqueName[T any](items map[string]T, id, name string, nameOf func(T) string) error {
	for otherID, item := range items {
		if otherID != id && normalize(nameOf(item)) == normalize(name) {
			return fmt.Errorf("%w: %s", domain.ErrNameTaken, name)
		}
	}
	return nil
}

func ensureID(id string, exists bool) (string, error) {
	if id == "" {
		return uuid.NewString(), nil
	}
	if !exists {
		return "", domain.ErrNotFound
	}
	return id, nil
}

// SaveLocation creates a location without ID or changes an existing one.
func SaveLocation(o *domain.Organization, l domain.Location) (domain.Location, error) {
	_, exists := o.Locations[l.ID]
	var err error
	if l.ID, err = ensureID(l.ID, exists); err != nil {
		return l, err
	}
	if l.Name, err = validName(l.Name); err != nil {
		return l, err
	}
	l.City = strings.TrimSpace(l.City)
	if utf8.RuneCountInString(l.City) > maxNameLength {
		return l, invalid("city is too long")
	}
	l.CountryCode = strings.ToUpper(strings.TrimSpace(l.CountryCode))
	if !isCountry(l.CountryCode) {
		return l, invalid("country_code must be an ISO 3166-1 alpha-2 code")
	}
	if err := checkUniqueName(o.Locations, l.ID, l.Name, func(x domain.Location) string { return x.Name }); err != nil {
		return l, err
	}
	o.Locations[l.ID] = l
	return l, nil
}

// SaveTag creates a tag without ID or changes an existing one.
func SaveTag(o *domain.Organization, t domain.EmployeeTag) (domain.EmployeeTag, error) {
	_, exists := o.Tags[t.ID]
	var err error
	if t.ID, err = ensureID(t.ID, exists); err != nil {
		return t, err
	}
	if t.Name, err = validName(t.Name); err != nil {
		return t, err
	}
	if strings.Contains(t.Name, listSeparator) {
		return t, invalid("a tag must not contain %q", listSeparator)
	}
	if err := checkUniqueName(o.Tags, t.ID, t.Name, func(x domain.EmployeeTag) string { return x.Name }); err != nil {
		return t, err
	}
	o.Tags[t.ID] = t
	return t, nil
}

// SaveRole creates a role without ID or changes an existing one.
func SaveRole(o *domain.Organization, r domain.OrgRole) (domain.OrgRole, error) {
	_, exists := o.Roles[r.ID]
	var err error
	if r.ID, err = ensureID(r.ID, exists); err != nil {
		return r, err
	}
	if r.Name, err = validName(r.Name); err != nil {
		return r, err
	}
	if err := checkUniqueName(o.Roles, r.ID, r.Name, func(x domain.OrgRole) string { return x.Name }); err != nil {
		return r, err
	}
	o.Roles[r.ID] = r
	return r, nil
}

func deleteUnused[T any](o *domain.Organization, items map[string]T, id string, uses func(domain.Employee) bool) error {
	if _, ok := items[id]; !ok {
		return domain.ErrNotFound
	}
	if n := countEmployees(o, uses); n > 0 {
		return fmt.Errorf("%w: %d", domain.ErrInUse, n)
	}
	delete(items, id)
	return nil
}

func countEmployees(o *domain.Organization, match func(domain.Employee) bool) int {
	n := 0
	for _, e := range o.Employees {
		if match(e) {
			n++
		}
	}
	return n
}

// DeleteLocation removes an unused location.
func DeleteLocation(o *domain.Organization, id string) error {
	return deleteUnused(o, o.Locations, id, func(e domain.Employee) bool { return e.LocationID == id })
}

// DeleteTag removes an unused tag.
func DeleteTag(o *domain.Organization, id string) error {
	return deleteUnused(o, o.Tags, id, func(e domain.Employee) bool { return slices.Contains(e.TagIDs, id) })
}

// DeleteRole removes an unused role.
func DeleteRole(o *domain.Organization, id string) error {
	return deleteUnused(o, o.Roles, id, func(e domain.Employee) bool { return e.RoleID == id })
}

// CreateEmployee adds a new employee.
func CreateEmployee(o *domain.Organization, p EmployeePatch) (domain.Employee, error) {
	return saveEmployee(o, newEmployee(), p)
}

func newEmployee() domain.Employee {
	now := time.Now().UTC()
	return domain.Employee{ID: uuid.NewString(), Version: 1, CreatedAt: now, UpdatedAt: now}
}

// UpdateEmployee changes an employee. An expected version above 0 must match.
func UpdateEmployee(o *domain.Organization, id string, expectedVersion int64, p EmployeePatch) (domain.Employee, error) {
	e, ok := o.Employees[id]
	if !ok {
		return domain.Employee{}, domain.ErrNotFound
	}
	if expectedVersion > 0 && e.Version != expectedVersion {
		return domain.Employee{}, fmt.Errorf("%w: expected version %d, current is %d", domain.ErrVersionConflict, expectedVersion, e.Version)
	}
	return saveEmployee(o, e.Clone(), p)
}

func saveEmployee(o *domain.Organization, e domain.Employee, p EmployeePatch) (domain.Employee, error) {
	if err := applyPatch(o, &e, p); err != nil {
		return domain.Employee{}, err
	}
	for id, other := range o.Employees {
		if id == e.ID {
			continue
		}
		if other.Email == e.Email {
			return domain.Employee{}, domain.ErrEmailTaken
		}
		if e.ExternalID != "" && other.ExternalID == e.ExternalID {
			return domain.Employee{}, fmt.Errorf("%w: external_id %s", domain.ErrNameTaken, e.ExternalID)
		}
	}
	o.Employees[e.ID] = e
	if err := CheckReportingLine(o); err != nil {
		return domain.Employee{}, err
	}
	return e, nil
}

func applyPatch(o *domain.Organization, e *domain.Employee, p EmployeePatch) error {
	if p.Name.Set {
		e.Name = p.Name.Value
	}
	name, err := validName(e.Name)
	if err != nil {
		return err
	}
	e.Name = name
	if p.Email.Set {
		e.Email = p.Email.Value
	}
	email, ok := validEmail(e.Email)
	if !ok {
		return invalid("invalid email address")
	}
	e.Email = email
	if p.ExternalID.Set {
		e.ExternalID = strings.TrimSpace(p.ExternalID.Value)
		if utf8.RuneCountInString(e.ExternalID) > maxNameLength {
			return invalid("external_id is too long")
		}
	}
	if p.LocationID.Set {
		if _, ok := o.Locations[p.LocationID.Value]; !ok && p.LocationID.Value != "" {
			return invalid("location not found")
		}
		e.LocationID = p.LocationID.Value
	}
	if p.RoleID.Set {
		if _, ok := o.Roles[p.RoleID.Value]; !ok && p.RoleID.Value != "" {
			return invalid("role not found")
		}
		e.RoleID = p.RoleID.Value
	}
	if p.ManagerID.Set {
		if _, ok := o.Employees[p.ManagerID.Value]; !ok && p.ManagerID.Value != "" {
			return invalid("supervisor not found")
		}
		e.ManagerID = p.ManagerID.Value
	}
	if p.TagIDs.Set {
		for _, id := range p.TagIDs.Value {
			if _, ok := o.Tags[id]; !ok {
				return invalid("tag not found")
			}
		}
		e.TagIDs = slices.Compact(slices.Sorted(slices.Values(p.TagIDs.Value)))
	}
	if p.TeamIDs.Set || p.HomeTeamID.Set {
		teams := e.TeamIDs
		if p.TeamIDs.Set {
			teams = p.TeamIDs.Value
		}
		home := e.HomeTeamID
		if p.HomeTeamID.Set {
			home = p.HomeTeamID.Value
			if home != "" && !slices.Contains(teams, home) {
				teams = append(slices.Clone(teams), home)
			}
		}
		for _, id := range teams {
			if _, ok := o.Teams[id]; !ok {
				return invalid("team not found")
			}
		}
		setTeams(e, teams, home)
	}
	return nil
}

// setTeams stores the teams without duplicates. Without a valid home team, the first one takes its place.
func setTeams(e *domain.Employee, teams []domain.ComponentID, home domain.ComponentID) {
	unique := make([]domain.ComponentID, 0, len(teams))
	for _, id := range teams {
		if !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	if !slices.Contains(unique, home) {
		home = ""
		if len(unique) > 0 {
			home = unique[0]
		}
	}
	slices.SortFunc(unique, func(a, b domain.ComponentID) int {
		if (a == home) != (b == home) {
			if a == home {
				return -1
			}
			return 1
		}
		return cmp.Compare(a, b)
	})
	e.TeamIDs, e.HomeTeamID = unique, home
}

// DeleteEmployee removes an employee together with all references.
func DeleteEmployee(o *domain.Organization, id string) error {
	if _, ok := o.Employees[id]; !ok {
		return domain.ErrNotFound
	}
	removeEmployee(o, id)
	return CheckReportingLine(o)
}

func removeEmployee(o *domain.Organization, id string) {
	delete(o.Employees, id)
	for otherID, e := range o.Employees {
		if e.ManagerID == id {
			e.ManagerID = ""
			o.Employees[otherID] = e
		}
	}
	for team, lead := range o.TeamLeads {
		if lead == id {
			delete(o.TeamLeads, team)
		}
	}
}

// TeamMember assigns an employee to a team.
type TeamMember struct {
	EmployeeID string `json:"employee_id"`
	IsHome     bool   `json:"is_home"`
}

// SetTeam replaces lead and members of a team.
func SetTeam(o *domain.Organization, team domain.ComponentID, leadID string, members []TeamMember) error {
	if _, ok := o.Teams[team]; !ok {
		return domain.ErrNotFound
	}
	if leadID != "" {
		if _, ok := o.Employees[leadID]; !ok {
			return invalid("team lead not found")
		}
		o.TeamLeads[team] = leadID
	} else {
		delete(o.TeamLeads, team)
	}

	wanted := make(map[string]bool, len(members))
	for _, m := range members {
		if _, ok := o.Employees[m.EmployeeID]; !ok {
			return invalid("employee not found")
		}
		wanted[m.EmployeeID] = m.IsHome
	}
	for id, e := range o.Employees {
		isHome, member := wanted[id]
		teams := slices.Clone(e.TeamIDs)
		home := e.HomeTeamID
		switch {
		case member && isHome:
			teams, home = append(teams, team), team
		case member:
			teams = append(teams, team)
			if home == team {
				// Another team becomes the home team, if there is one.
				if i := slices.IndexFunc(e.TeamIDs, func(t domain.ComponentID) bool { return t != team }); i >= 0 {
					home = e.TeamIDs[i]
				}
			}
		case slices.Contains(e.TeamIDs, team):
			teams = slices.DeleteFunc(teams, func(t domain.ComponentID) bool { return t == team })
		default:
			continue
		}
		setTeams(&e, teams, home)
		o.Employees[id] = e
	}
	return CheckReportingLine(o)
}

// SupervisorSource tells where the effective supervisor comes from.
type SupervisorSource string

const (
	SupervisorManual SupervisorSource = "manual"
	SupervisorTeam   SupervisorSource = "team"
)

// Supervisor returns the effective supervisor, or "" if there is none.
func Supervisor(o *domain.Organization, e domain.Employee) (string, SupervisorSource) {
	if e.ManagerID != "" {
		return e.ManagerID, SupervisorManual
	}
	if lead := o.TeamLeads[e.HomeTeamID]; lead != "" && lead != e.ID {
		return lead, SupervisorTeam
	}
	return "", ""
}

// CheckReportingLine fails with the names involved if people report to each other in a circle.
func CheckReportingLine(o *domain.Organization) error {
	done := make(map[string]bool, len(o.Employees))
	for _, start := range sortedEmployees(o) {
		position := map[string]int{}
		var path []string
		for id := start.ID; id != "" && !done[id]; {
			if at, seen := position[id]; seen {
				names := make([]string, 0, len(path)-at+1)
				for _, member := range append(path[at:], id) {
					names = append(names, o.Employees[member].Name)
				}
				return fmt.Errorf("%w: %s", domain.ErrReportingCycle, strings.Join(names, " → "))
			}
			position[id] = len(path)
			path = append(path, id)
			id, _ = Supervisor(o, o.Employees[id])
		}
		for _, id := range path {
			done[id] = true
		}
	}
	return nil
}

func sortedEmployees(o *domain.Organization) []domain.Employee {
	out := make([]domain.Employee, 0, len(o.Employees))
	for _, e := range o.Employees {
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b domain.Employee) int {
		return cmp.Or(cmp.Compare(normalize(a.Name), normalize(b.Name)), cmp.Compare(a.Email, b.Email))
	})
	return out
}
