package domain

import (
	"errors"
	"maps"
	"slices"
	"time"
)

// Sentinel errors of the organization (SPEC-0024).
var (
	ErrNameTaken      = errors.New("name is already in use")
	ErrInUse          = errors.New("entry is still in use")
	ErrReportingCycle = errors.New("reporting line would form a circle")
)

// Location is a site where employees work.
type Location struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	City        string `json:"city"`
	CountryCode string `json:"country_code"`
}

// EmployeeTag describes a skill or function, e.g. SoftwareEngineer.
type EmployeeTag struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// OrgRole is a freely named role in the line organization. It grants no permissions.
type OrgRole struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
}

// Employee is a person in the organization, with or without a user account.
// Empty strings mean that a reference is not set.
type Employee struct {
	ID         string
	Name       string
	Email      string
	LocationID string
	RoleID     string
	// ManagerID is the supervisor set for this person, not the one derived from the home team.
	ManagerID  string
	ExternalID string
	// TagIDs are sorted. TeamIDs start with the home team, the others are sorted.
	TagIDs     []string
	TeamIDs    []ComponentID
	HomeTeamID ComponentID
	Version    int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Clone returns a copy that shares no slices.
func (e Employee) Clone() Employee {
	e.TagIDs = slices.Clone(e.TagIDs)
	e.TeamIDs = slices.Clone(e.TeamIDs)
	return e
}

// Equal compares everything except version and timestamps.
func (e Employee) Equal(other Employee) bool {
	return e.ID == other.ID && e.Name == other.Name && e.Email == other.Email &&
		e.LocationID == other.LocationID && e.RoleID == other.RoleID &&
		e.ManagerID == other.ManagerID && e.ExternalID == other.ExternalID &&
		e.HomeTeamID == other.HomeTeamID &&
		slices.Equal(e.TagIDs, other.TagIDs) && slices.Equal(e.TeamIDs, other.TeamIDs)
}

// Organization is a snapshot of all people and their assignments.
type Organization struct {
	Locations map[string]Location
	Tags      map[string]EmployeeTag
	Roles     map[string]OrgRole
	Employees map[string]Employee
	TeamLeads map[ComponentID]string
	// Teams holds the names of all existing Team Fact Sheets. Changes to it are not saved.
	Teams map[ComponentID]string
}

// NewOrganization returns an empty organization.
func NewOrganization() *Organization {
	return &Organization{
		Locations: map[string]Location{},
		Tags:      map[string]EmployeeTag{},
		Roles:     map[string]OrgRole{},
		Employees: map[string]Employee{},
		TeamLeads: map[ComponentID]string{},
		Teams:     map[ComponentID]string{},
	}
}

// Clone returns an independent copy.
func (o *Organization) Clone() *Organization {
	c := &Organization{
		Locations: maps.Clone(o.Locations),
		Tags:      maps.Clone(o.Tags),
		Roles:     maps.Clone(o.Roles),
		Employees: make(map[string]Employee, len(o.Employees)),
		TeamLeads: maps.Clone(o.TeamLeads),
		Teams:     maps.Clone(o.Teams),
	}
	for id, e := range o.Employees {
		c.Employees[id] = e.Clone()
	}
	return c
}
