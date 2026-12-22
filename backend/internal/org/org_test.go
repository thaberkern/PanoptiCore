package org_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/org"
)

const (
	teamA domain.ComponentID = "team-a"
	teamB domain.ComponentID = "team-b"
)

type fixture struct {
	t  *testing.T
	o  *domain.Organization
	id map[string]string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	o := domain.NewOrganization()
	o.Teams[teamA], o.Teams[teamB] = "Alpha", "Beta"
	return &fixture{t: t, o: o, id: map[string]string{}}
}

func (f *fixture) person(name string, patch org.EmployeePatch) string {
	f.t.Helper()
	patch.Name = org.Some(name)
	if !patch.Email.Set {
		patch.Email = org.Some(strings.ToLower(name) + "@example.org")
	}
	e, err := org.CreateEmployee(f.o, patch)
	require.NoError(f.t, err)
	f.id[name] = e.ID
	return e.ID
}

func (f *fixture) supervisor(name string) string {
	id, _ := org.Supervisor(f.o, f.o.Employees[f.id[name]])
	return f.o.Employees[id].Name
}

func teams(ids ...domain.ComponentID) org.Opt[[]domain.ComponentID] { return org.Some(ids) }

func TestSupervisorComesFromPersonThenHomeTeam(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.person("Lead", org.EmployeePatch{TeamIDs: teams(teamA)})
	f.person("Other", org.EmployeePatch{})
	f.person("Member", org.EmployeePatch{TeamIDs: teams(teamA, teamB)})
	f.person("Special", org.EmployeePatch{TeamIDs: teams(teamA), ManagerID: org.Some(f.id["Other"])})
	f.person("Guest", org.EmployeePatch{TeamIDs: teams(teamB, teamA)})

	members := []org.TeamMember{}
	for _, name := range []string{"Lead", "Member", "Special"} {
		members = append(members, org.TeamMember{EmployeeID: f.id[name], IsHome: true})
	}
	members = append(members, org.TeamMember{EmployeeID: f.id["Guest"]})
	require.NoError(t, org.SetTeam(f.o, teamA, f.id["Lead"], members))

	assert.Equal(t, "Lead", f.supervisor("Member"))
	assert.Equal(t, "Other", f.supervisor("Special"))
	assert.Empty(t, f.supervisor("Lead"), "a lead does not report to themselves")
	assert.Empty(t, f.supervisor("Guest"), "further members do not report to the lead")

	require.NoError(t, org.SetTeam(f.o, teamA, f.id["Other"], members))
	assert.Equal(t, "Other", f.supervisor("Member"), "a new lead moves the home members")
	assert.Equal(t, "Other", f.supervisor("Lead"))
}

func TestReportingCyclesAreRejected(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.person("Ann", org.EmployeePatch{})
	f.person("Ben", org.EmployeePatch{ManagerID: org.Some(f.id["Ann"])})
	f.person("Cem", org.EmployeePatch{ManagerID: org.Some(f.id["Ben"])})

	before := f.o.Clone()
	_, err := org.UpdateEmployee(f.o, f.id["Ann"], 0, org.EmployeePatch{ManagerID: org.Some(f.id["Cem"])})
	require.ErrorIs(t, err, domain.ErrReportingCycle)
	assert.Contains(t, err.Error(), "Ann → Cem → Ben → Ann")

	f.o = before.Clone()
	_, err = org.UpdateEmployee(f.o, f.id["Ann"], 0, org.EmployeePatch{ManagerID: org.Some(f.id["Ann"])})
	require.ErrorIs(t, err, domain.ErrReportingCycle)

	// The circle comes from the lead of the home team.
	f.o = before.Clone()
	_, err = org.UpdateEmployee(f.o, f.id["Ann"], 0, org.EmployeePatch{TeamIDs: teams(teamA)})
	require.NoError(t, err)
	err = org.SetTeam(f.o, teamA, f.id["Cem"], []org.TeamMember{{EmployeeID: f.id["Ann"], IsHome: true}})
	require.ErrorIs(t, err, domain.ErrReportingCycle)
}

func TestTeamsAndHomeTeam(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.person("Ann", org.EmployeePatch{TeamIDs: teams(teamB, teamA)})
	assert.Equal(t, teamB, f.o.Employees[id].HomeTeamID, "the first team becomes the home team")

	e, err := org.UpdateEmployee(f.o, id, 0, org.EmployeePatch{HomeTeamID: org.Some(teamA)})
	require.NoError(t, err)
	assert.Equal(t, []domain.ComponentID{teamA, teamB}, e.TeamIDs)

	e, err = org.UpdateEmployee(f.o, id, 0, org.EmployeePatch{TeamIDs: teams(teamB)})
	require.NoError(t, err)
	assert.Equal(t, teamB, e.HomeTeamID)

	require.NoError(t, org.SetTeam(f.o, teamB, "", nil))
	assert.Empty(t, f.o.Employees[id].TeamIDs)
	assert.Empty(t, f.o.Employees[id].HomeTeamID)

	_, err = org.UpdateEmployee(f.o, id, 0, org.EmployeePatch{TeamIDs: teams("missing")})
	require.ErrorIs(t, err, domain.ErrValidation)
}

func TestDeleteEmployeeClearsReferences(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.person("Lead", org.EmployeePatch{TeamIDs: teams(teamA)})
	f.person("Boss", org.EmployeePatch{TeamIDs: teams(teamB)})
	f.person("Member", org.EmployeePatch{TeamIDs: teams(teamA), ManagerID: org.Some(f.id["Boss"])})
	f.o.TeamLeads[teamA], f.o.TeamLeads[teamB] = f.id["Lead"], f.id["Boss"]

	require.NoError(t, org.DeleteEmployee(f.o, f.id["Boss"]))
	assert.Equal(t, "Lead", f.supervisor("Member"))
	assert.NotContains(t, f.o.TeamLeads, teamB)
	require.ErrorIs(t, org.DeleteEmployee(f.o, f.id["Boss"]), domain.ErrNotFound)
}

func TestListsAreUniqueAndProtected(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tag, err := org.SaveTag(f.o, domain.EmployeeTag{Name: " SoftwareEngineer "})
	require.NoError(t, err)
	assert.Equal(t, "SoftwareEngineer", tag.Name)
	_, err = org.SaveTag(f.o, domain.EmployeeTag{Name: "softwareengineer"})
	require.ErrorIs(t, err, domain.ErrNameTaken)
	_, err = org.SaveTag(f.o, domain.EmployeeTag{ID: tag.ID, Name: "softwareEngineer"})
	require.NoError(t, err, "the own name can be changed in case")

	_, err = org.SaveLocation(f.o, domain.Location{Name: "Nowhere", CountryCode: "XX"})
	require.ErrorIs(t, err, domain.ErrValidation)
	location, err := org.SaveLocation(f.o, domain.Location{Name: "Berlin", CountryCode: "de"})
	require.NoError(t, err)
	assert.Equal(t, "DE", location.CountryCode)

	f.person("Ann", org.EmployeePatch{TagIDs: org.Some([]string{tag.ID}), LocationID: org.Some(location.ID)})
	require.ErrorIs(t, org.DeleteTag(f.o, tag.ID), domain.ErrInUse)
	require.ErrorIs(t, org.DeleteLocation(f.o, location.ID), domain.ErrInUse)

	_, err = org.CreateEmployee(f.o, org.EmployeePatch{Name: org.Some("Copy"), Email: org.Some("ANN@example.org")})
	require.ErrorIs(t, err, domain.ErrEmailTaken)
}

func entry(row int, externalID, email, name string) org.BulkEntry {
	return org.BulkEntry{Row: row, ExternalID: org.Some(externalID), Email: org.Some(email), Name: org.Some(name)}
}

func TestSynchronize(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.person("Ann", org.EmployeePatch{ExternalID: org.Some("1"), TeamIDs: teams(teamA)})
	f.person("Manual", org.EmployeePatch{})
	f.person("Gone", org.EmployeePatch{ExternalID: org.Some("9")})

	entries := []org.BulkEntry{
		entry(1, "1", "ann.new@example.org", "Ann"),
		entry(2, "2", "ann@example.org", "Successor"), // takes over the old address
		entry(3, "3", "cem@example.org", "Cem"),
	}
	entries[1].Manager = org.Some("cem@example.org")
	entries[1].HomeTeam = org.Some("beta")
	entries[2].Manager = org.Some("1")

	report := org.Synchronize(f.o, entries, true)
	require.Empty(t, report.Errors)
	assert.Equal(t, []int{2, 1, 0, 1}, []int{report.Created, report.Updated, report.Unchanged, report.Removed})
	assert.Equal(t, "ann.new@example.org", f.o.Employees[f.id["Ann"]].Email)
	assert.Equal(t, teamA, f.o.Employees[f.id["Ann"]].HomeTeamID, "missing fields stay unchanged")
	assert.NotContains(t, f.o.Employees, f.id["Gone"])
	assert.Contains(t, f.o.Employees, f.id["Manual"], "people without external ID are never removed")

	again := org.Synchronize(f.o, entries, true)
	require.Empty(t, again.Errors)
	assert.Equal(t, []int{0, 0, 3, 0}, []int{again.Created, again.Updated, again.Unchanged, again.Removed})
}

func TestSynchronizeReportsErrors(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.o.Teams["team-c"] = "alpha"
	f.person("Ann", org.EmployeePatch{})

	bad := entry(3, "", "no address", "")
	bad.Location, bad.Role = org.Some("Atlantis"), org.Some("Wizard")
	bad.Tags, bad.Teams = org.Some([]string{"Typo"}), org.Some([]string{"Alpha"})
	bad.Manager = org.Some("nobody@example.org")
	report := org.Synchronize(f.o, []org.BulkEntry{
		entry(1, "7", "x@example.org", "X"), entry(2, "7", "x@example.org", "Y"), bad,
	}, false)
	got := []string{}
	for _, e := range report.Errors {
		got = append(got, fmt.Sprintf("%d %s %s", e.Row, e.Field, e.Code))
	}
	assert.ElementsMatch(t, []string{
		"2 email DUPLICATE", "2 external_id DUPLICATE", "3 name REQUIRED", "3 email INVALID", "3 location UNKNOWN",
		"3 role UNKNOWN", "3 tags UNKNOWN", "3 teams AMBIGUOUS", "3 manager UNKNOWN",
	}, got)

	a, b := entry(1, "", "a@example.org", "A"), entry(2, "", "b@example.org", "B")
	a.Manager, b.Manager = org.Some("b@example.org"), org.Some("a@example.org")
	report = org.Synchronize(newFixture(t).o, []org.BulkEntry{a, b}, false)
	require.Len(t, report.Errors, 1)
	assert.Equal(t, "REPORTING_CYCLE", report.Errors[0].Code)
	assert.Equal(t, "A → B → A", report.Errors[0].Value)
}

func TestEntriesFromCSV(t *testing.T) {
	t.Parallel()
	headers := []string{"E-Mail", "Name", "Tags", "home team", "Location"}
	mapping := org.CSVMapping(headers, map[string]string{"email": "E-Mail", "location": ""})
	assert.Equal(t, map[string]string{"email": "E-Mail", "name": "Name", "tags": "Tags", "home_team": "home team"}, mapping)

	entries, err := org.EntriesFromCSV(headers, [][]string{{"a@example.org", "'=SUM", "X|Y", "", "Berlin"}}, []int{4}, mapping)
	require.NoError(t, err)
	assert.Equal(t, 4, entries[0].Row)
	assert.Equal(t, "=SUM", entries[0].Name.Value)
	assert.Equal(t, []string{"X", "Y"}, entries[0].Tags.Value)
	assert.True(t, entries[0].HomeTeam.Set, "an empty cell clears the field")
	assert.False(t, entries[0].Location.Set, "a deselected column is ignored")

	_, err = org.EntriesFromCSV([]string{"Name"}, nil, nil, map[string]string{"name": "Name"})
	require.ErrorIs(t, err, org.ErrNoIdentity)
}

func findNode(c org.Chart, kind org.NodeKind, name string) *org.ChartNode {
	for i, n := range c.Nodes {
		if n.Kind == kind && (n.Name == name || n.Group == name) {
			return &c.Nodes[i]
		}
	}
	return nil
}

func TestLineChart(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tag, err := org.SaveTag(f.o, domain.EmployeeTag{Name: "Engineer"})
	require.NoError(t, err)
	f.person("Top", org.EmployeePatch{})
	f.person("Mid", org.EmployeePatch{ManagerID: org.Some(f.id["Top"])})
	f.person("Low", org.EmployeePatch{ManagerID: org.Some(f.id["Mid"]), TagIDs: org.Some([]string{tag.ID})})
	f.person("Side", org.EmployeePatch{ManagerID: org.Some(f.id["Top"])})
	f.person("Alone", org.EmployeePatch{})

	all := org.LineChart(f.o, org.Filter{})
	assert.Equal(t, 5, all.People)
	assert.False(t, all.Filtered)
	assert.Equal(t, 3, findNode(all, org.KindEmployee, "Top").PeopleBelow)
	assert.Equal(t, "without_supervisor", findNode(all, org.KindEmployee, "Alone").ParentID)

	filtered := org.LineChart(f.o, org.Filter{Tags: []string{tag.ID}})
	assert.Equal(t, 1, filtered.People)
	require.Len(t, filtered.Nodes, 3, "only the match and its path")
	assert.False(t, findNode(filtered, org.KindEmployee, "Top").Matches)
	assert.True(t, findNode(filtered, org.KindEmployee, "Low").Matches)
}

func TestProductChart(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	de, err := org.SaveLocation(f.o, domain.Location{Name: "Berlin", CountryCode: "DE"})
	require.NoError(t, err)
	f.person("Ann", org.EmployeePatch{TeamIDs: teams(teamA, teamB), LocationID: org.Some(de.ID)})
	f.person("Ben", org.EmployeePatch{TeamIDs: teams(teamB)})
	f.o.TeamLeads[teamA] = f.id["Ann"]

	ref := func(id domain.ComponentID) *domain.ComponentID { return &id }
	ann := &domain.UserSummary{ID: "u1", DisplayName: "Ann Account", Email: "Ann@example.org"}
	ext := &domain.UserSummary{ID: "u2", DisplayName: "External", Email: "external@example.org"}
	components := []domain.Component{
		{ID: "d1", Type: "Domain", Name: "Sales", OwnerUser: ext},
		{ID: "c1", Type: "Capability", Name: "Commerce"},
		{ID: "c2", Type: "Capability", Name: "Basket", ParentID: ref("c1")},
		{ID: "p1", Type: "Product", Name: "Shop", OwnerTeamID: ref(teamA), OwnerUser: ann},
		{ID: "p2", Type: "Product", Name: "Orphan"},
		{ID: "a1", Type: "Application", Name: "Cart", OwnerTeamID: ref(teamB)},
		{ID: "a2", Type: "Application", Name: "Loose"},
		{ID: teamA, Type: "Team", Name: "Alpha"},
		{ID: teamB, Type: "Team", Name: "Beta"},
	}
	relations := []domain.Relation{
		{SourceID: teamA, TargetID: "d1", RelationType: "BELONGS_TO_DOMAIN"},
		{SourceID: "a2", TargetID: "d1", RelationType: "BELONGS_TO_DOMAIN"},
		{SourceID: "p1", TargetID: "a1", RelationType: "CONTAINS_APPLICATION"},
		{SourceID: "p1", TargetID: "c2", RelationType: "SUPPORTS_CAPABILITY"},
	}

	chart := org.ProductChart(f.o, components, relations, false, org.Filter{})
	shop := findNode(chart, org.KindProduct, "Shop")
	require.NotNil(t, shop)
	assert.Equal(t, "d1", shop.ParentID, "the domain comes from the team")
	assert.Equal(t, f.id["Ann"], shop.Owner.EmployeeID)
	assert.Equal(t, "Beta", shop.Applications[0].Team.Name)
	orphan := findNode(chart, org.KindProduct, "Orphan")
	assert.Equal(t, "without_domain", orphan.ParentID)
	assert.True(t, orphan.MissingTeam)
	assert.Equal(t, "Loose", findNode(chart, org.KindGroup, "without_product").Applications[0].Name)
	assert.Equal(t, 3, chart.People, "Ann appears twice but counts once, plus Ben and the external owner")

	german := org.ProductChart(f.o, components, relations, false, org.Filter{Countries: []string{"DE"}})
	assert.Equal(t, 1, german.People)
	assert.Nil(t, findNode(german, org.KindProduct, "Orphan"))
	assert.False(t, findNode(german, org.KindDomain, "Sales").Matches, "owners without employee record do not match")

	byCapability := org.ProductChart(f.o, components, relations, true, org.Filter{})
	assert.Equal(t, "c1/c2", findNode(byCapability, org.KindProduct, "Shop").ParentID)
	assert.Equal(t, "without_capability", findNode(byCapability, org.KindProduct, "Orphan").ParentID)

	overview := org.Teams(f.o, components, relations)
	require.Len(t, overview, 2)
	assert.Equal(t, "Shop", overview[0].Products[0].Name)
	assert.Equal(t, []int{1, 0}, []int{overview[0].HomeMembers, overview[0].OtherMembers})
	assert.Equal(t, []int{1, 1}, []int{overview[1].HomeMembers, overview[1].OtherMembers})
}

func TestLargeOrganizationIsFast(t *testing.T) {
	f := newFixture(t)
	entries := make([]org.BulkEntry, org.MaxBulkEntries)
	for i := range entries {
		entries[i] = entry(i+1, fmt.Sprint(i), fmt.Sprintf("p%d@example.org", i), fmt.Sprintf("Person %d", i))
		if i > 0 {
			entries[i].Manager = org.Some(fmt.Sprint((i - 1) / 8))
		}
	}
	start := time.Now()
	report := org.Synchronize(f.o, entries, true)
	require.Empty(t, report.Errors)
	chart := org.LineChart(f.o, org.Filter{})
	assert.Equal(t, org.MaxBulkEntries, chart.People)
	assert.Less(t, time.Since(start), 3*time.Second)
}
