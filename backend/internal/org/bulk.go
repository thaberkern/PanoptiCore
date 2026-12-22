package org

import (
	"errors"
	"slices"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// MaxBulkEntries limits a synchronization request.
const MaxBulkEntries = 5000

// BulkEntry describes an employee by names instead of internal IDs. Fields that are not set stay unchanged.
type BulkEntry struct {
	ExternalID Opt[string]   `json:"external_id"`
	Email      Opt[string]   `json:"email"`
	Name       Opt[string]   `json:"name"`
	Location   Opt[string]   `json:"location"`
	Role       Opt[string]   `json:"role"`
	Tags       Opt[[]string] `json:"tags"`
	// HomeTeam and Teams accept team names or IDs.
	HomeTeam Opt[string]   `json:"home_team"`
	Teams    Opt[[]string] `json:"teams"`
	// Manager is the email address or external ID of the supervisor.
	Manager Opt[string] `json:"manager"`

	// Row is the number shown in messages: the line of a CSV file or the position in the request.
	Row int `json:"-"`
}

// BulkAction is what happens to an employee.
type BulkAction string

const (
	BulkCreated   BulkAction = "created"
	BulkUpdated   BulkAction = "updated"
	BulkUnchanged BulkAction = "unchanged"
	BulkRemoved   BulkAction = "removed"
)

// BulkIssue is an error in an entry. Row 0 refers to the whole request.
type BulkIssue struct {
	Row     int    `json:"row"`
	Field   string `json:"field,omitempty"`
	Code    string `json:"code"`
	Value   string `json:"value,omitempty"`
	Message string `json:"message"`
}

// BulkChange is a new, changed or removed employee.
type BulkChange struct {
	Row    int        `json:"row,omitempty"`
	ID     string     `json:"id,omitempty"`
	Action BulkAction `json:"action"`
	Name   string     `json:"name"`
	Email  string     `json:"email"`
}

// BulkReport describes the result of a synchronization.
type BulkReport struct {
	DryRun    bool         `json:"dry_run"`
	Created   int          `json:"created"`
	Updated   int          `json:"updated"`
	Unchanged int          `json:"unchanged"`
	Removed   int          `json:"removed"`
	Changes   []BulkChange `json:"changes"`
	Errors    []BulkIssue  `json:"errors"`
}

type issueCode string

const (
	issueRequired  issueCode = "REQUIRED"
	issueInvalid   issueCode = "INVALID"
	issueUnknown   issueCode = "UNKNOWN"
	issueAmbiguous issueCode = "AMBIGUOUS"
	issueDuplicate issueCode = "DUPLICATE"
	issueCycle     issueCode = "REPORTING_CYCLE"
)

var issueText = map[issueCode]string{
	issueRequired:  "value is required",
	issueInvalid:   "value is not valid",
	issueUnknown:   "no matching entry",
	issueAmbiguous: "several entries have this name",
	issueDuplicate: "value is used more than once",
	issueCycle:     "reporting line would form a circle",
}

type bulk struct {
	o      *domain.Organization
	report *BulkReport
}

func (b *bulk) fail(row int, field string, code issueCode, value string) {
	b.report.Errors = append(b.report.Errors, BulkIssue{
		Row: row, Field: field, Code: string(code), Value: value, Message: issueText[code],
	})
}

// Synchronize applies all entries to the organization. The caller must only save the result
// if the report has no errors.
func Synchronize(o *domain.Organization, entries []BulkEntry, removeMissing bool) BulkReport {
	report := BulkReport{Changes: []BulkChange{}, Errors: []BulkIssue{}}
	b := &bulk{o: o, report: &report}
	before := o.Clone()

	ids := matchEntries(o, entries)
	if removeMissing {
		for _, e := range sortedEmployees(before) {
			if e.ExternalID != "" && !slices.Contains(ids, e.ID) {
				removeEmployee(o, e.ID)
				report.Removed++
				report.Changes = append(report.Changes, BulkChange{ID: e.ID, Action: BulkRemoved, Name: e.Name, Email: e.Email})
			}
		}
	}

	for i, entry := range entries {
		e, ok := o.Employees[ids[i]]
		if !ok {
			e = newEmployee()
			e.ID = ids[i]
		}
		b.applyIdentity(&e, entry)
		o.Employees[e.ID] = e
	}
	people := b.indexPeople(entries, ids)
	names := indexNames(o)
	for i, entry := range entries {
		e := o.Employees[ids[i]]
		b.applyReferences(&e, entry, names, people)
		o.Employees[e.ID] = e
	}

	// Circles are only meaningful if all references are known.
	if len(report.Errors) == 0 {
		if err := CheckReportingLine(o); err != nil {
			_, people, _ := strings.Cut(err.Error(), ": ")
			b.fail(0, "manager", issueCycle, people)
		}
	}

	for i, entry := range entries {
		e := o.Employees[ids[i]]
		old, existed := before.Employees[e.ID]
		change := BulkChange{Row: entry.Row, ID: e.ID, Name: e.Name, Email: e.Email}
		switch {
		case !existed:
			change.Action, change.ID = BulkCreated, ""
			report.Created++
		case old.Equal(e):
			report.Unchanged++
			continue
		default:
			change.Action = BulkUpdated
			report.Updated++
		}
		report.Changes = append(report.Changes, change)
	}
	return report
}

// matchEntries returns the employee ID for every entry: first by external ID, then by email.
// Entries without a match get a new ID. No employee is matched twice.
func matchEntries(o *domain.Organization, entries []BulkEntry) []string {
	byExternalID := make(map[string]string, len(o.Employees))
	byEmail := make(map[string]string, len(o.Employees))
	for id, e := range o.Employees {
		byEmail[e.Email] = id
		if e.ExternalID != "" {
			byExternalID[e.ExternalID] = id
		}
	}
	ids := make([]string, len(entries))
	claimed := make(map[string]bool, len(entries))
	claim := func(i int, id string) {
		if ids[i] == "" && id != "" && !claimed[id] {
			ids[i] = id
			claimed[id] = true
		}
	}
	for i, entry := range entries {
		claim(i, byExternalID[strings.TrimSpace(entry.ExternalID.Value)])
	}
	for i, entry := range entries {
		claim(i, byEmail[normalize(entry.Email.Value)])
	}
	for i := range ids {
		if ids[i] == "" {
			ids[i] = newEmployee().ID
		}
	}
	return ids
}

func (b *bulk) applyIdentity(e *domain.Employee, entry BulkEntry) {
	if entry.ExternalID.Set {
		e.ExternalID = strings.TrimSpace(entry.ExternalID.Value)
		if len([]rune(e.ExternalID)) > maxNameLength {
			b.fail(entry.Row, "external_id", issueInvalid, e.ExternalID)
		}
	}
	if entry.Name.Set {
		e.Name = strings.TrimSpace(entry.Name.Value)
	}
	if e.Name == "" {
		b.fail(entry.Row, "name", issueRequired, "")
	} else if _, err := validName(e.Name); err != nil {
		b.fail(entry.Row, "name", issueInvalid, e.Name)
	}
	if entry.Email.Set {
		e.Email = strings.TrimSpace(entry.Email.Value)
	}
	if e.Email == "" {
		b.fail(entry.Row, "email", issueRequired, "")
	} else if email, ok := validEmail(e.Email); ok {
		e.Email = email
	} else {
		b.fail(entry.Row, "email", issueInvalid, e.Email)
	}
}

// indexPeople maps email addresses and external IDs to employees and reports duplicates.
func (b *bulk) indexPeople(entries []BulkEntry, ids []string) map[string]string {
	rows := make(map[string]int, len(ids))
	for i, id := range ids {
		rows[id] = entries[i].Row
	}
	emails := make(map[string]string, len(b.o.Employees))
	externalIDs := map[string]string{}
	add := func(index map[string]string, field, key, id string) {
		if key == "" {
			return
		}
		if _, exists := index[key]; exists {
			b.fail(rows[id], field, issueDuplicate, key)
			return
		}
		index[key] = id
	}
	// Employees outside the request first, then in the order of the request, so the later row is reported.
	for _, e := range sortedEmployees(b.o) {
		if _, inRequest := rows[e.ID]; !inRequest {
			add(emails, "email", e.Email, e.ID)
			add(externalIDs, "external_id", e.ExternalID, e.ID)
		}
	}
	for _, id := range ids {
		e := b.o.Employees[id]
		add(emails, "email", e.Email, id)
		add(externalIDs, "external_id", e.ExternalID, id)
	}
	// An email address wins if an external ID looks the same.
	for key, id := range externalIDs {
		if _, exists := emails[key]; !exists {
			emails[key] = id
		}
	}
	return emails
}

type nameIndex struct {
	locations, roles, tags, teams map[string][]string
}

func indexNames(o *domain.Organization) nameIndex {
	n := nameIndex{map[string][]string{}, map[string][]string{}, map[string][]string{}, map[string][]string{}}
	add := func(index map[string][]string, id, name string) {
		index[normalize(name)] = append(index[normalize(name)], id)
	}
	for id, l := range o.Locations {
		add(n.locations, id, l.Name)
	}
	for id, r := range o.Roles {
		add(n.roles, id, r.Name)
	}
	for id, t := range o.Tags {
		add(n.tags, id, t.Name)
	}
	for id, name := range o.Teams {
		add(n.teams, string(id), name)
		n.teams[normalize(string(id))] = []string{string(id)}
	}
	return n
}

// lookup returns the ID for a name, or "" for an empty name or after reporting an error.
func (b *bulk) lookup(row int, field string, index map[string][]string, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	switch found := index[normalize(name)]; len(found) {
	case 0:
		b.fail(row, field, issueUnknown, name)
		return ""
	case 1:
		return found[0]
	default:
		b.fail(row, field, issueAmbiguous, name)
		return ""
	}
}

func (b *bulk) applyReferences(e *domain.Employee, entry BulkEntry, names nameIndex, people map[string]string) {
	if entry.Location.Set {
		e.LocationID = b.lookup(entry.Row, "location", names.locations, entry.Location.Value)
	}
	if entry.Role.Set {
		e.RoleID = b.lookup(entry.Row, "role", names.roles, entry.Role.Value)
	}
	if entry.Tags.Set {
		e.TagIDs = nil
		for _, name := range entry.Tags.Value {
			if id := b.lookup(entry.Row, "tags", names.tags, name); id != "" {
				e.TagIDs = append(e.TagIDs, id)
			}
		}
		slices.Sort(e.TagIDs)
		e.TagIDs = slices.Compact(e.TagIDs)
	}
	if entry.Teams.Set || entry.HomeTeam.Set {
		teams, home := slices.Clone(e.TeamIDs), e.HomeTeamID
		if entry.Teams.Set {
			teams = nil
			for _, name := range entry.Teams.Value {
				if id := b.lookup(entry.Row, "teams", names.teams, name); id != "" {
					teams = append(teams, domain.ComponentID(id))
				}
			}
		}
		if entry.HomeTeam.Set {
			home = domain.ComponentID(b.lookup(entry.Row, "home_team", names.teams, entry.HomeTeam.Value))
			if home != "" {
				teams = append(teams, home)
			}
		}
		setTeams(e, teams, home)
	}
	if entry.Manager.Set {
		e.ManagerID = ""
		if key := strings.TrimSpace(entry.Manager.Value); key != "" {
			id, ok := people[strings.ToLower(key)]
			if !ok {
				id, ok = people[key]
			}
			if !ok {
				b.fail(entry.Row, "manager", issueUnknown, key)
			}
			e.ManagerID = id
		}
	}
}

// CSVColumns are the columns of the import and export format.
var CSVColumns = []string{"email", "name", "external_id", "location", "role", "tags", "home_team", "teams", "manager_email"}

// ErrNoIdentity is returned if a CSV file has no column that identifies employees.
var ErrNoIdentity = errors.New("email or external_id column is required")

// CSVMapping completes a mapping from column to header. Columns without entry are matched by name.
func CSVMapping(headers []string, mapping map[string]string) map[string]string {
	out := make(map[string]string, len(CSVColumns))
	for _, column := range CSVColumns {
		if header, ok := mapping[column]; ok {
			if slices.Contains(headers, header) {
				out[column] = header
			}
			continue
		}
		for _, header := range headers {
			if strings.ReplaceAll(normalize(header), " ", "_") == column {
				out[column] = header
				break
			}
		}
	}
	return out
}

// EntriesFromCSV converts rows to entries. An empty cell of a mapped column clears the field.
func EntriesFromCSV(headers []string, rows [][]string, lines []int, mapping map[string]string) ([]BulkEntry, error) {
	if mapping["email"] == "" && mapping["external_id"] == "" {
		return nil, ErrNoIdentity
	}
	entries := make([]BulkEntry, 0, len(rows))
	for i, row := range rows {
		cell := func(column string) Opt[string] {
			header, mapped := mapping[column]
			if !mapped {
				return Opt[string]{}
			}
			return Some(unescapeCell(row[slices.Index(headers, header)]))
		}
		list := func(column string) Opt[[]string] {
			value := cell(column)
			if !value.Set {
				return Opt[[]string]{}
			}
			return Some(strings.Split(value.Value, listSeparator))
		}
		entries = append(entries, BulkEntry{
			ExternalID: cell("external_id"),
			Email:      cell("email"),
			Name:       cell("name"),
			Location:   cell("location"),
			Role:       cell("role"),
			Tags:       list("tags"),
			HomeTeam:   cell("home_team"),
			Teams:      list("teams"),
			Manager:    cell("manager_email"),
			Row:        lines[i],
		})
	}
	return entries, nil
}

// unescapeCell removes the quote that the export puts before cells a spreadsheet would run as a formula.
func unescapeCell(cell string) string {
	if len(cell) > 1 && cell[0] == '\'' && strings.ContainsRune("=+-@", rune(cell[1])) {
		return cell[1:]
	}
	return cell
}
