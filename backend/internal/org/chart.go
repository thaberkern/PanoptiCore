package org

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// NodeKind is the kind of a chart node.
type NodeKind string

const (
	KindEmployee   NodeKind = "employee"
	KindDomain     NodeKind = "domain"
	KindCapability NodeKind = "capability"
	KindProduct    NodeKind = "product"
	KindTeam       NodeKind = "team"
	KindGroup      NodeKind = "group"
)

// Groups collect entries that are not assigned.
const (
	groupNoSupervisor = "without_supervisor"
	groupNoDomain     = "without_domain"
	groupNoCapability = "without_capability"
	groupNoProduct    = "without_product"
)

// Owner is the responsible user of a Fact Sheet.
type Owner struct {
	UserID   domain.UserID `json:"user_id"`
	Name     string        `json:"name"`
	Email    string        `json:"email"`
	Inactive bool          `json:"inactive,omitempty"`
	// EmployeeID is empty if no employee has the email address of the user.
	EmployeeID string `json:"employee_id,omitempty"`
	Matches    bool   `json:"matches"`
}

// ChartApplication is an application within a product or group.
type ChartApplication struct {
	ID    domain.ComponentID `json:"id"`
	Name  string             `json:"name"`
	Owner *Owner             `json:"owner,omitempty"`
	// Team is only set if it differs from the team of the product.
	Team *Ref `json:"team,omitempty"`
}

// ChartNode is one box of the chart. The same person or team can appear in several nodes.
type ChartNode struct {
	ID       string   `json:"id"`
	ParentID string   `json:"parent_id,omitempty"`
	Kind     NodeKind `json:"kind"`
	// Group is the reason for a group node.
	Group    string `json:"group,omitempty"`
	EntityID string `json:"entity_id,omitempty"`
	Name     string `json:"name"`

	Employee *EmployeeView `json:"employee,omitempty"`
	// IsLead and IsHome describe an employee within a team of the product organization.
	IsLead bool `json:"is_lead,omitempty"`
	IsHome bool `json:"is_home,omitempty"`

	Owner        *Owner             `json:"owner,omitempty"`
	Lead         *Ref               `json:"lead,omitempty"`
	Applications []ChartApplication `json:"applications,omitempty"`
	MissingTeam  bool               `json:"missing_team,omitempty"`

	// Matches tells whether a person in this node matches the filter.
	Matches bool `json:"matches"`
	// PeopleBelow counts each matching person below this node once.
	PeopleBelow int `json:"people_below"`
}

// Chart is a forest. Parents come before their children.
type Chart struct {
	View   string      `json:"view"`
	Nodes  []ChartNode `json:"nodes"`
	People int         `json:"people"`
	// Filtered tells whether the chart only contains matches and their paths.
	Filtered bool `json:"filtered"`
}

// tree is a node under construction with the keys of all people directly in it.
type tree struct {
	node     ChartNode
	people   []string
	children []*tree
}

func (t *tree) add(children ...*tree) { t.children = append(t.children, children...) }

// flatten writes the tree in depth-first order and returns the matching people in it.
func (c *Chart) flatten(t *tree, parentID, path string) map[string]bool {
	t.node.ID = path
	t.node.ParentID = parentID
	t.node.Matches = len(t.people) > 0
	at := len(c.Nodes)
	c.Nodes = append(c.Nodes, t.node)

	people := map[string]bool{}
	for _, child := range t.children {
		key := child.node.EntityID
		if key == "" {
			key = child.node.Group
		}
		for id := range c.flatten(child, path, path+"/"+key) {
			people[id] = true
		}
	}
	c.Nodes[at].PeopleBelow = len(people)
	for _, id := range t.people {
		people[id] = true
	}
	if c.Filtered && len(people) == 0 {
		c.Nodes = c.Nodes[:at]
	}
	return people
}

func buildChart(view string, roots []*tree, f Filter) Chart {
	c := Chart{View: view, Nodes: []ChartNode{}, Filtered: f.active()}
	people := map[string]bool{}
	for _, root := range roots {
		key := root.node.EntityID
		if key == "" {
			key = root.node.Group
		}
		for id := range c.flatten(root, "", key) {
			people[id] = true
		}
	}
	c.People = len(people)
	return c
}

func employeeTree(o *domain.Organization, e domain.Employee, leads map[string][]Ref, f Filter) *tree {
	view := viewWith(o, e, leads)
	t := &tree{node: ChartNode{Kind: KindEmployee, EntityID: e.ID, Name: e.Name, Employee: &view}}
	if f.Matches(o, e) {
		t.people = []string{e.ID}
	}
	return t
}

// LineChart shows who reports to whom.
func LineChart(o *domain.Organization, f Filter) Chart {
	leads := leadsByEmployee(o)
	people := sortedEmployees(o)
	rank := func(e domain.Employee) int {
		if r, ok := o.Roles[e.RoleID]; ok {
			return r.SortOrder
		}
		return math.MaxInt
	}
	slices.SortStableFunc(people, func(a, b domain.Employee) int { return cmp.Compare(rank(a), rank(b)) })

	nodes := make(map[string]*tree, len(people))
	for _, e := range people {
		nodes[e.ID] = employeeTree(o, e, leads, f)
	}
	var top []*tree
	for _, e := range people {
		if supervisor, _ := Supervisor(o, e); supervisor != "" {
			nodes[supervisor].add(nodes[e.ID])
		} else {
			top = append(top, nodes[e.ID])
		}
	}
	var roots []*tree
	unassigned := &tree{node: ChartNode{Kind: KindGroup, Group: groupNoSupervisor}}
	for _, t := range top {
		if len(t.children) > 0 {
			roots = append(roots, t)
		} else {
			unassigned.add(t)
		}
	}
	if len(unassigned.children) > 0 {
		roots = append(roots, unassigned)
	}
	return buildChart("line", roots, f)
}

type productChart struct {
	o       *domain.Organization
	f       Filter
	leads   map[string][]Ref
	byEmail map[string]domain.Employee
	comps   map[domain.ComponentID]domain.Component
	members map[domain.ComponentID][]domain.Employee
}

// ProductChart shows who is responsible for domains or capabilities, products and applications.
func ProductChart(o *domain.Organization, components []domain.Component, relations []domain.Relation, byCapability bool, f Filter) Chart {
	p := &productChart{
		o: o, f: f, leads: leadsByEmployee(o),
		byEmail: make(map[string]domain.Employee, len(o.Employees)),
		comps:   make(map[domain.ComponentID]domain.Component, len(components)),
		members: map[domain.ComponentID][]domain.Employee{},
	}
	for _, e := range sortedEmployees(o) {
		p.byEmail[e.Email] = e
		for _, team := range e.TeamIDs {
			p.members[team] = append(p.members[team], e)
		}
	}
	sorted := slices.Clone(components)
	slices.SortFunc(sorted, func(a, b domain.Component) int {
		return cmp.Or(cmp.Compare(normalize(a.Name), normalize(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	for _, c := range sorted {
		p.comps[c.ID] = c
	}

	domainsOf := map[domain.ComponentID][]domain.ComponentID{}
	capabilitiesOf := map[domain.ComponentID][]domain.ComponentID{}
	appsOf := map[domain.ComponentID][]domain.ComponentID{}
	parentOf := map[domain.ComponentID]domain.ComponentID{}
	teamOf := map[domain.ComponentID]domain.ComponentID{}
	inProduct := map[domain.ComponentID]bool{}
	for _, r := range relations {
		src, okSrc := p.comps[r.SourceID]
		if _, ok := p.comps[r.TargetID]; !ok || !okSrc {
			continue
		}
		switch r.RelationType {
		case "BELONGS_TO_DOMAIN":
			domainsOf[r.SourceID] = append(domainsOf[r.SourceID], r.TargetID)
		case "SUPPORTS_CAPABILITY":
			capabilitiesOf[r.SourceID] = append(capabilitiesOf[r.SourceID], r.TargetID)
		case "PART_OF_CAPABILITY":
			parentOf[r.SourceID] = r.TargetID
		case "CONTAINS_APPLICATION":
			if src.Type == "Product" {
				appsOf[r.SourceID] = append(appsOf[r.SourceID], r.TargetID)
				inProduct[r.TargetID] = true
			}
		case "OWNS_APP":
			teamOf[r.TargetID] = r.SourceID
		}
	}
	hasProduct := map[domain.ComponentID]bool{}
	for _, c := range sorted {
		if c.ParentID != nil && *c.ParentID != "" {
			parentOf[c.ID] = *c.ParentID
		}
		if c.OwnerTeamID != nil {
			if _, exists := o.Teams[*c.OwnerTeamID]; exists {
				teamOf[c.ID] = *c.OwnerTeamID
				if c.Type == "Product" {
					hasProduct[*c.OwnerTeamID] = true
				}
			}
		}
	}
	domainsWithTeam := func(id domain.ComponentID) []domain.ComponentID {
		if own := domainsOf[id]; len(own) > 0 {
			return own
		}
		return domainsOf[teamOf[id]]
	}

	// place puts an entry below each of the given parents, or in the group of entries without one.
	below := map[domain.ComponentID][]domain.ComponentID{}
	loose := map[domain.ComponentID][]domain.ComponentID{}
	place := func(target map[domain.ComponentID][]domain.ComponentID, parents []domain.ComponentID, id domain.ComponentID) {
		if len(parents) == 0 {
			parents = []domain.ComponentID{""}
		}
		for _, parent := range parents {
			if !slices.Contains(target[parent], id) {
				target[parent] = append(target[parent], id)
			}
		}
	}
	for _, c := range sorted {
		switch {
		case c.Type == "Product" && byCapability:
			place(below, capabilitiesOf[c.ID], c.ID)
		case c.Type == "Product":
			place(below, domainsWithTeam(c.ID), c.ID)
		case c.Type == "Application" && !inProduct[c.ID], c.Type == "Team" && !hasProduct[c.ID]:
			domains := domainsWithTeam(c.ID)
			if byCapability {
				domains = nil
			}
			place(loose, domains, c.ID)
		}
	}

	fill := func(t *tree, id domain.ComponentID) {
		for _, product := range below[id] {
			t.add(p.product(p.comps[product], appsOf[product], teamOf))
		}
		if group := p.looseGroup(loose[id], teamOf); group != nil {
			t.add(group)
		}
	}

	var roots []*tree
	fallback := &tree{node: ChartNode{Kind: KindGroup, Group: groupNoDomain}}
	if byCapability {
		fallback.node.Group = groupNoCapability
		roots = p.capabilities(sorted, parentOf, below, fill)
	} else {
		for _, c := range sorted {
			if c.Type == "Domain" {
				t := p.factSheet(KindDomain, c)
				fill(t, c.ID)
				roots = append(roots, t)
			}
		}
	}
	fill(fallback, "")
	if len(fallback.children) > 0 {
		roots = append(roots, fallback)
	}
	return buildChart("product", roots, f)
}

// capabilities builds the hierarchy. Business functions are only shown if a product supports them.
func (p *productChart) capabilities(
	sorted []domain.Component,
	parentOf map[domain.ComponentID]domain.ComponentID,
	below map[domain.ComponentID][]domain.ComponentID,
	fill func(*tree, domain.ComponentID),
) []*tree {
	children := map[domain.ComponentID][]domain.Component{}
	for _, c := range sorted {
		if c.Type != "Capability" && (c.Type != "BusinessFunction" || len(below[c.ID]) == 0) {
			continue
		}
		parent := parentOf[c.ID]
		if p.comps[parent].Type != "Capability" {
			parent = ""
		}
		children[parent] = append(children[parent], c)
	}
	seen := map[domain.ComponentID]bool{}
	var build func(c domain.Component) *tree
	build = func(c domain.Component) *tree {
		seen[c.ID] = true
		t := p.factSheet(KindCapability, c)
		for _, child := range children[c.ID] {
			if !seen[child.ID] {
				t.add(build(child))
			}
		}
		fill(t, c.ID)
		return t
	}
	var roots []*tree
	for _, c := range children[""] {
		roots = append(roots, build(c))
	}
	// Capabilities whose parents form a circle would otherwise be missing.
	for _, c := range sorted {
		if c.Type == "Capability" && !seen[c.ID] {
			roots = append(roots, build(c))
		}
	}
	return roots
}

func (p *productChart) factSheet(kind NodeKind, c domain.Component) *tree {
	t := &tree{node: ChartNode{Kind: kind, EntityID: string(c.ID), Name: c.Name}}
	t.node.Owner = p.owner(t, c)
	return t
}

// owner returns the owner of a Fact Sheet and counts the person in the node if the filter matches.
func (p *productChart) owner(t *tree, c domain.Component) *Owner {
	if c.OwnerUser == nil {
		return nil
	}
	u := c.OwnerUser
	owner := &Owner{UserID: u.ID, Name: u.DisplayName, Email: u.Email, Inactive: u.Inactive}
	key := "user:" + string(u.ID)
	if e, ok := p.byEmail[normalize(u.Email)]; ok {
		owner.EmployeeID = e.ID
		owner.Name = e.Name
		key = e.ID
		owner.Matches = p.f.Matches(p.o, e)
	} else {
		q := normalize(p.f.Query)
		owner.Matches = !p.f.needsRecord() &&
			(strings.Contains(strings.ToLower(u.DisplayName), q) || strings.Contains(strings.ToLower(u.Email), q))
	}
	if owner.Matches {
		t.people = append(t.people, key)
	}
	return owner
}

func (p *productChart) application(t *tree, app domain.Component, team, productTeam domain.ComponentID) {
	a := ChartApplication{ID: app.ID, Name: app.Name, Owner: p.owner(t, app)}
	if team != "" && team != productTeam {
		a.Team = &Ref{ID: string(team), Name: p.o.Teams[team]}
	}
	t.node.Applications = append(t.node.Applications, a)
}

func (p *productChart) product(c domain.Component, apps []domain.ComponentID, teamOf map[domain.ComponentID]domain.ComponentID) *tree {
	t := p.factSheet(KindProduct, c)
	team := teamOf[c.ID]
	apps = slices.Clone(apps)
	slices.SortFunc(apps, func(a, b domain.ComponentID) int {
		return cmp.Or(cmp.Compare(normalize(p.comps[a].Name), normalize(p.comps[b].Name)), cmp.Compare(a, b))
	})
	for _, id := range slices.Compact(apps) {
		p.application(t, p.comps[id], teamOf[id], team)
	}
	if team == "" {
		t.node.MissingTeam = true
	} else {
		t.add(p.team(team))
	}
	return t
}

func (p *productChart) team(id domain.ComponentID) *tree {
	t := &tree{node: ChartNode{Kind: KindTeam, EntityID: string(id), Name: p.o.Teams[id]}}
	leadID := p.o.TeamLeads[id]
	if lead, ok := p.o.Employees[leadID]; ok {
		t.node.Lead = &Ref{ID: leadID, Name: lead.Name}
		if p.f.Matches(p.o, lead) {
			t.people = append(t.people, leadID)
		}
	}
	for _, e := range p.members[id] {
		child := employeeTree(p.o, e, p.leads, p.f)
		child.node.IsLead = e.ID == leadID
		child.node.IsHome = e.HomeTeamID == id
		t.add(child)
	}
	return t
}

// looseGroup holds the applications and teams without a product.
func (p *productChart) looseGroup(ids []domain.ComponentID, teamOf map[domain.ComponentID]domain.ComponentID) *tree {
	if len(ids) == 0 {
		return nil
	}
	t := &tree{node: ChartNode{Kind: KindGroup, Group: groupNoProduct}}
	for _, id := range ids {
		if c := p.comps[id]; c.Type == "Team" {
			t.add(p.team(id))
		} else {
			p.application(t, c, teamOf[id], "")
		}
	}
	return t
}

// TeamOverview is a row of the team list.
type TeamOverview struct {
	ID           domain.ComponentID `json:"id"`
	Name         string             `json:"name"`
	Lead         *Ref               `json:"lead,omitempty"`
	HomeMembers  int                `json:"home_members"`
	OtherMembers int                `json:"other_members"`
	Products     []Ref              `json:"products"`
	Domains      []Ref              `json:"domains"`
}

// Teams lists all teams with lead, number of members, products and domains.
func Teams(o *domain.Organization, components []domain.Component, relations []domain.Relation) []TeamOverview {
	names := make(map[domain.ComponentID]domain.Component, len(components))
	products := map[domain.ComponentID][]Ref{}
	domains := map[domain.ComponentID][]Ref{}
	for _, c := range components {
		names[c.ID] = c
		if c.Type == "Product" && c.OwnerTeamID != nil {
			products[*c.OwnerTeamID] = append(products[*c.OwnerTeamID], Ref{ID: string(c.ID), Name: c.Name})
		}
	}
	for _, r := range relations {
		if c, ok := names[r.TargetID]; ok && r.RelationType == "BELONGS_TO_DOMAIN" {
			domains[r.SourceID] = append(domains[r.SourceID], Ref{ID: string(c.ID), Name: c.Name})
		}
	}
	out := make([]TeamOverview, 0, len(o.Teams))
	for id, name := range o.Teams {
		t := TeamOverview{ID: id, Name: name, Products: append([]Ref{}, products[id]...), Domains: append([]Ref{}, domains[id]...)}
		sortRefs(t.Products)
		sortRefs(t.Domains)
		if lead, ok := o.Employees[o.TeamLeads[id]]; ok {
			t.Lead = &Ref{ID: lead.ID, Name: lead.Name}
		}
		t.HomeMembers = countEmployees(o, func(e domain.Employee) bool { return e.HomeTeamID == id })
		t.OtherMembers = countEmployees(o, func(e domain.Employee) bool {
			return e.HomeTeamID != id && slices.Contains(e.TeamIDs, id)
		})
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b TeamOverview) int {
		return cmp.Or(cmp.Compare(normalize(a.Name), normalize(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return out
}
