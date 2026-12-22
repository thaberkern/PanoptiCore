package store

import (
	"context"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/org"
)

// seedOrganization adds fictitious employees for the demo teams (SPEC-0024).
func seedOrganization(ctx context.Context, repo Repository, catalogTeam, checkoutTeam domain.ComponentID) error {
	return repo.ChangeOrganization(ctx, func(o *domain.Organization) error {
		locations := map[string]string{}
		for _, l := range []domain.Location{
			{Name: "Neckarsulm", City: "Neckarsulm", CountryCode: "DE"},
			{Name: "Berlin", City: "Berlin", CountryCode: "DE"},
			{Name: "Barcelona", City: "Barcelona", CountryCode: "ES"},
		} {
			saved, err := org.SaveLocation(o, l)
			if err != nil {
				return err
			}
			locations[l.Name] = saved.ID
		}
		tags := map[string]string{}
		for _, name := range []string{"Architect", "DataEngineer", "ProductOwner", "QualityEngineer", "SoftwareEngineer"} {
			saved, err := org.SaveTag(o, domain.EmployeeTag{Name: name})
			if err != nil {
				return err
			}
			tags[name] = saved.ID
		}
		roles := map[string]string{}
		for i, name := range []string{"Head of Department", "Team Lead", "Principal Expert", "Expert"} {
			saved, err := org.SaveRole(o, domain.OrgRole{Name: name, SortOrder: (i + 1) * 10})
			if err != nil {
				return err
			}
			roles[name] = saved.ID
		}

		ids := map[string]string{}
		for _, p := range []struct {
			name, email, location, role, manager string
			tags                                 []string
			teams                                []domain.ComponentID
		}{
			{"Amira Lindqvist", "amira.lindqvist", "Neckarsulm", "Head of Department", "", []string{"Architect"}, nil},
			{"Bruno Castell", "bruno.castell", "Neckarsulm", "Team Lead", "Amira Lindqvist", []string{"SoftwareEngineer"}, []domain.ComponentID{catalogTeam}},
			{"Celia Moreau", "celia.moreau", "Barcelona", "Team Lead", "Amira Lindqvist", []string{"ProductOwner"}, []domain.ComponentID{checkoutTeam}},
			{"Dario Petrov", "dario.petrov", "Berlin", "Principal Expert", "", []string{"Architect", "SoftwareEngineer"}, []domain.ComponentID{catalogTeam, checkoutTeam}},
			{"Edda Winterfeld", "edda.winterfeld", "Neckarsulm", "Expert", "", []string{"SoftwareEngineer"}, []domain.ComponentID{catalogTeam}},
			{"Farid Nassar", "farid.nassar", "Berlin", "Expert", "Dario Petrov", []string{"DataEngineer"}, []domain.ComponentID{catalogTeam}},
			{"Greta Solheim", "greta.solheim", "Barcelona", "Expert", "", []string{"SoftwareEngineer"}, []domain.ComponentID{checkoutTeam}},
			{"Hugo Valera", "hugo.valera", "Barcelona", "Expert", "", []string{"QualityEngineer"}, []domain.ComponentID{checkoutTeam}},
			{"Ines Okafor", "ines.okafor", "Berlin", "", "", []string{"ProductOwner"}, nil},
		} {
			tagIDs := make([]string, 0, len(p.tags))
			for _, name := range p.tags {
				tagIDs = append(tagIDs, tags[name])
			}
			e, err := org.CreateEmployee(o, org.EmployeePatch{
				Name:       org.Some(p.name),
				Email:      org.Some(p.email + "@example.org"),
				LocationID: org.Some(locations[p.location]),
				RoleID:     org.Some(roles[p.role]),
				ManagerID:  org.Some(ids[p.manager]),
				TagIDs:     org.Some(tagIDs),
				TeamIDs:    org.Some(p.teams),
			})
			if err != nil {
				return err
			}
			ids[p.name] = e.ID
		}
		o.TeamLeads[catalogTeam] = ids["Bruno Castell"]
		o.TeamLeads[checkoutTeam] = ids["Celia Moreau"]
		return org.CheckReportingLine(o)
	})
}
