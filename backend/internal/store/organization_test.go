package store_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/org"
	"github.com/panopticore/panopticore/backend/internal/store"
)

// RunOrganizationContractSuite uses unique names, so it can run repeatedly on the same database.
func RunOrganizationContractSuite(t *testing.T, repo store.Repository) {
	t.Helper()
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	newTeam := func(name string) domain.Component {
		c, err := repo.CreateComponent(ctx, domain.Component{Type: "Team", Name: name + suffix}, "test", "test")
		require.NoError(t, err)
		return c
	}
	person := func(name string, patch org.EmployeePatch) domain.Employee {
		t.Helper()
		patch.Name, patch.Email = org.Some(name), org.Some(name+"."+suffix+"@example.org")
		var e domain.Employee
		require.NoError(t, repo.ChangeOrganization(ctx, func(o *domain.Organization) (err error) {
			e, err = org.CreateEmployee(o, patch)
			return err
		}))
		return e
	}
	load := func() *domain.Organization {
		o, err := repo.LoadOrganization(ctx)
		require.NoError(t, err)
		return o
	}
	first, second := newTeam("First"), newTeam("Second")

	var location domain.Location
	var tag domain.EmployeeTag
	var role domain.OrgRole
	require.NoError(t, repo.ChangeOrganization(ctx, func(o *domain.Organization) (err error) {
		if location, err = org.SaveLocation(o, domain.Location{Name: "Site " + suffix, City: "Ulm", CountryCode: "DE"}); err != nil {
			return err
		}
		if tag, err = org.SaveTag(o, domain.EmployeeTag{Name: "Tag " + suffix}); err != nil {
			return err
		}
		role, err = org.SaveRole(o, domain.OrgRole{Name: "Role " + suffix, SortOrder: 3})
		return err
	}))

	boss := person("boss", org.EmployeePatch{})
	member := person("member", org.EmployeePatch{
		LocationID: org.Some(location.ID), RoleID: org.Some(role.ID), ManagerID: org.Some(boss.ID),
		ExternalID: org.Some("ext-" + suffix), TagIDs: org.Some([]string{tag.ID}),
		TeamIDs: org.Some([]domain.ComponentID{second.ID, first.ID}),
	})
	require.NoError(t, repo.ChangeOrganization(ctx, func(o *domain.Organization) error {
		o.TeamLeads[second.ID] = boss.ID
		return nil
	}))
	o := load()
	assert.Equal(t, location, o.Locations[location.ID])
	assert.Equal(t, role, o.Roles[role.ID])
	assert.True(t, member.Equal(o.Employees[member.ID]), "%+v", o.Employees[member.ID])
	assert.Equal(t, int64(1), o.Employees[member.ID].Version)
	assert.Equal(t, second.ID, o.Employees[member.ID].HomeTeamID)
	assert.Equal(t, boss.ID, o.TeamLeads[second.ID])

	// Changes raise the version, unrelated changes do not.
	update := func(version int64) error {
		return repo.ChangeOrganization(ctx, func(o *domain.Organization) error {
			_, err := org.UpdateEmployee(o, member.ID, version, org.EmployeePatch{Name: org.Some("Renamed")})
			return err
		})
	}
	require.NoError(t, update(1))
	require.ErrorIs(t, update(1), domain.ErrVersionConflict)
	assert.Equal(t, int64(2), load().Employees[member.ID].Version)
	assert.Equal(t, int64(1), load().Employees[boss.ID].Version)

	// A failed change saves nothing.
	failure := errors.New("stop")
	require.ErrorIs(t, repo.ChangeOrganization(ctx, func(o *domain.Organization) error {
		o.Employees = map[string]domain.Employee{}
		return failure
	}), failure)
	assert.Contains(t, load().Employees, member.ID)

	// Two people can swap their addresses.
	require.NoError(t, repo.ChangeOrganization(ctx, func(o *domain.Organization) error {
		a, b := o.Employees[boss.ID], o.Employees[member.ID]
		a.Email, b.Email = b.Email, a.Email
		o.Employees[a.ID], o.Employees[b.ID] = a, b
		return nil
	}))
	assert.Equal(t, member.Email, load().Employees[boss.ID].Email)

	// Parallel changes never create a circle: only one of the two can win.
	a, b := person("a", org.EmployeePatch{}), person("b", org.EmployeePatch{})
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i, pair := range [][2]string{{a.ID, b.ID}, {b.ID, a.ID}} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = repo.ChangeOrganization(ctx, func(o *domain.Organization) error {
				_, err := org.UpdateEmployee(o, pair[0], 0, org.EmployeePatch{ManagerID: org.Some(pair[1])})
				return err
			})
		}()
	}
	wg.Wait()
	failed := slices.DeleteFunc(results, func(err error) bool { return err == nil })
	require.Len(t, failed, 1)
	require.ErrorIs(t, failed[0], domain.ErrReportingCycle)

	// Owner teams must be teams, their names are resolved.
	elementTypes, err := repo.ListElementTypes(ctx)
	require.NoError(t, err)
	digital := elementTypes[slices.IndexFunc(elementTypes, func(et domain.ElementType) bool { return et.MetaTypeKey == "Product" })].ID
	product, err := repo.CreateComponent(ctx, domain.Component{Type: "Product", ElementTypeID: &digital, Name: "Product " + suffix, OwnerTeamID: &second.ID}, "test", "test")
	require.NoError(t, err)
	assert.Equal(t, second.Name, product.OwnerTeamName)
	_, err = repo.CreateComponent(ctx, domain.Component{Type: "Product", ElementTypeID: &digital, Name: "Bad " + suffix, OwnerTeamID: &product.ID}, "test", "test")
	require.ErrorContains(t, err, "owner_team_id")
	domainSheet, err := repo.CreateComponent(ctx, domain.Component{Type: "Domain", Name: "Domain " + suffix}, "test", "test")
	require.NoError(t, err)
	_, err = repo.CreateRelation(ctx, domain.Relation{SourceID: product.ID, TargetID: domainSheet.ID, RelationType: "BELONGS_TO_DOMAIN"}, "test", "test")
	require.NoError(t, err, "a product can belong to a domain")

	// Deleting a team ends its memberships. Fact Sheets that name it can still be edited.
	require.NoError(t, repo.DeleteComponent(ctx, second.ID, 0, "test", "test"))
	o = load()
	assert.Equal(t, []domain.ComponentID{first.ID}, o.Employees[member.ID].TeamIDs)
	assert.Empty(t, o.Employees[member.ID].HomeTeamID)
	assert.NotContains(t, o.TeamLeads, second.ID)
	product.Description = "changed"
	product, err = repo.UpdateComponent(ctx, product, 0, "test", "test")
	require.NoError(t, err)
	assert.Empty(t, product.OwnerTeamName)

	// Deleting a person removes every trace.
	require.NoError(t, repo.ChangeOrganization(ctx, func(o *domain.Organization) error { return org.DeleteEmployee(o, boss.ID) }))
	o = load()
	assert.NotContains(t, o.Employees, boss.ID)
	assert.Empty(t, o.Employees[member.ID].ManagerID)

	all, err := store.AllComponents(ctx, repo)
	require.NoError(t, err)
	seen := map[domain.ComponentID]bool{}
	for _, c := range all {
		assert.False(t, seen[c.ID], "twice: %s", c.Name)
		seen[c.ID] = true
	}
	assert.True(t, seen[product.ID])
}

func TestMemoryStoreOrganization(t *testing.T) {
	t.Parallel()
	RunOrganizationContractSuite(t, store.NewMemoryStore())
}

func TestAllComponentsReadsEveryPage(t *testing.T) {
	t.Parallel()
	repo := store.NewMemoryStore()
	for i := range 450 {
		_, err := repo.CreateComponent(context.Background(), domain.Component{Type: "Team", Name: fmt.Sprintf("Team %d", i%10)}, "test", "test")
		require.NoError(t, err)
	}
	all, err := store.AllComponents(context.Background(), repo)
	require.NoError(t, err)
	ids := map[domain.ComponentID]bool{}
	for _, c := range all {
		ids[c.ID] = true
	}
	assert.Len(t, ids, 450)
}
