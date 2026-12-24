package survey

import (
	"cmp"
	"context"
	"encoding/csv"
	"io"
	"slices"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
	"github.com/panopticore/panopticore/backend/internal/tasks"
)

const maxValues = 20

// Group is the progress of a domain, team or person.
type Group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Progress
}

// Count is how often a value was given.
type Count struct {
	Text  string `json:"text"`
	Count int    `json:"count"`
}

type QuestionResult struct {
	FormQuestion
	Answered int     `json:"answered"`
	Unknown  int     `json:"unknown"`
	Values   []Count `json:"values"`
	// More is the number of different values that are not listed.
	More int `json:"more"`
}

// AnswerView is an answer as text.
type AnswerView struct {
	Text          string `json:"text"`
	Previous      string `json:"previous"`
	UnknownReason string `json:"unknown_reason"`
	State         string `json:"state"`
}

// Entry is one Fact Sheet with its answers.
type Entry struct {
	ID         string                `json:"id"`
	Component  tasks.Asset           `json:"component"`
	Status     string                `json:"status"`
	Assignees  []EntryAssignee       `json:"assignees"`
	AnsweredBy *tasks.Person         `json:"answered_by"`
	AnsweredAt string                `json:"answered_at"`
	Answers    map[string]AnswerView `json:"answers"`
	domainID   domain.ComponentID
	teamID     domain.ComponentID
	component  domain.Component
}

type EntryAssignee struct {
	tasks.Person
	ForwardedBy *tasks.Person `json:"forwarded_by"`
	Note        string        `json:"note"`
}

// ProposalView is a value waiting for a decision.
type ProposalView struct {
	Proposal
	Component tasks.Asset   `json:"component"`
	Person    *tasks.Person `json:"person"`
	Question  string        `json:"question"`
	FieldKey  string        `json:"field_key"`
	Current   string        `json:"current"`
	Text      string        `json:"text"`
}

// Results is the evaluation of a survey.
type Results struct {
	Survey    Detail           `json:"survey"`
	Overdue   bool             `json:"overdue"`
	Domains   []Group          `json:"domains"`
	Teams     []Group          `json:"teams"`
	People    []Group          `json:"people"`
	Questions []QuestionResult `json:"questions"`
	Proposals []ProposalView   `json:"proposals"`
	Entries   []Entry          `json:"entries"`
	Total     int              `json:"total"`
}

func (s *Service) entries(ctx context.Context, id string) ([]Entry, []domain.SurveyAnswer, []domain.SurveyQuestion, *fieldSet, error) {
	fail := func(err error) ([]Entry, []domain.SurveyAnswer, []domain.SurveyQuestion, *fieldSet, error) {
		return nil, nil, nil, nil, err
	}
	bySurvey := store.Where{"survey_id": id}
	rows, err := store.Rows[domain.SurveyItem](ctx, s.repo, bySurvey)
	if err != nil {
		return fail(err)
	}
	assignees, err := store.Rows[domain.SurveyAssignee](ctx, s.repo, bySurvey)
	if err != nil {
		return fail(err)
	}
	answers, err := store.Rows[domain.SurveyAnswer](ctx, s.repo, bySurvey)
	if err != nil {
		return fail(err)
	}
	qs, err := questions(ctx, s.repo, id)
	if err != nil {
		return fail(err)
	}
	fields, err := loadFields(ctx, s.repo)
	if err != nil {
		return fail(err)
	}
	people, err := tasks.People(ctx, s.repo)
	if err != nil {
		return fail(err)
	}
	all, err := store.AllComponents(ctx, s.repo)
	if err != nil {
		return fail(err)
	}
	relations, err := s.repo.ListRelations(ctx, "")
	if err != nil {
		return fail(err)
	}
	components := map[domain.ComponentID]domain.Component{}
	for _, c := range all {
		components[c.ID] = c
	}
	domains := domainsOf(components, relations)

	index := make(map[string]int, len(rows))
	out := make([]Entry, len(rows))
	for i, r := range rows {
		c, exists := components[r.ComponentID]
		out[i] = Entry{
			ID: r.ID, Component: tasks.Asset{ID: r.ComponentID, Name: c.Name, Type: c.Type}, Status: r.Status, Assignees: []EntryAssignee{},
			AnsweredBy: tasks.PersonOf(people, r.AnsweredBy), AnsweredAt: isoTime(r.AnsweredAt), Answers: map[string]AnswerView{}, component: c,
		}
		if exists {
			out[i].domainID = domains(c)
			if c.OwnerTeamID != nil {
				out[i].teamID = *c.OwnerTeamID
			}
		}
		index[r.ID] = i
	}
	for _, a := range assignees {
		if p := tasks.PersonOf(people, &a.UserID); p != nil {
			e := &out[index[a.ItemID]]
			e.Assignees = append(e.Assignees, EntryAssignee{Person: *p, ForwardedBy: tasks.PersonOf(people, a.ForwardedBy), Note: a.Note})
		}
	}
	byID := map[string]domain.SurveyQuestion{}
	for _, q := range qs {
		byID[q.ID] = q
	}
	for _, a := range answers {
		q := byID[a.QuestionID]
		out[index[a.ItemID]].Answers[a.QuestionID] = AnswerView{
			Text: fields.text(q, a.Value), Previous: fields.text(q, a.PreviousValue), UnknownReason: a.UnknownReason, State: a.State,
		}
	}
	slices.SortFunc(out, func(a, b Entry) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Component.Name), strings.ToLower(b.Component.Name)), cmp.Compare(a.ID, b.ID))
	})
	return out, answers, qs, fields, nil
}

// domainsOf finds the domain of a Fact Sheet through its own relation, its parents or its team.
func domainsOf(components map[domain.ComponentID]domain.Component, relations []domain.Relation) func(domain.Component) domain.ComponentID {
	direct := map[domain.ComponentID]domain.ComponentID{}
	for _, r := range relations {
		if r.RelationType == "BELONGS_TO_DOMAIN" {
			direct[r.SourceID] = r.TargetID
		}
	}
	var find func(c domain.Component, depth int) domain.ComponentID
	find = func(c domain.Component, depth int) domain.ComponentID {
		if c.Type == "Domain" {
			return c.ID
		}
		if id := direct[c.ID]; id != "" {
			return id
		}
		for _, next := range []*domain.ComponentID{c.ParentID, c.OwnerTeamID} {
			if next != nil && depth < 10 {
				if id := find(components[*next], depth+1); id != "" {
					return id
				}
			}
		}
		return ""
	}
	return func(c domain.Component) domain.ComponentID { return find(c, 0) }
}

// Results evaluates a survey. Entries are limited to one page and optionally one status.
func (s *Service) Results(ctx context.Context, actor tasks.Actor, id, status string, limit, offset int) (Results, error) {
	row, err := load(ctx, s.repo, actor, id)
	if err != nil {
		return Results{}, err
	}
	out := Results{Overdue: row.Status == domain.SurveyRunning && row.DueOn < tasks.Day(s.now()), Proposals: []ProposalView{}}
	if out.Survey, err = s.detail(ctx, row); err != nil {
		return out, err
	}
	entries, answers, qs, fields, err := s.entries(ctx, id)
	if err != nil {
		return out, err
	}
	out.Domains = groups(entries, func(e Entry) []Group { return []Group{{ID: string(e.domainID)}} })
	out.Teams = groups(entries, func(e Entry) []Group { return []Group{{ID: string(e.teamID), Name: fields.names[string(e.teamID)]}} })
	out.People = groups(entries, func(e Entry) []Group {
		list := make([]Group, len(e.Assignees))
		for i, a := range e.Assignees {
			list[i] = Group{ID: string(a.ID), Name: a.Name}
		}
		return list
	})
	for i, d := range out.Domains {
		if c, err := s.repo.GetComponent(ctx, domain.ComponentID(d.ID)); d.ID != "" && err == nil {
			out.Domains[i].Name = c.Name
		}
	}
	for _, q := range formQuestions(fields, qs) {
		result, counts := QuestionResult{FormQuestion: q}, map[string]int{}
		for _, e := range entries {
			a, ok := e.Answers[q.ID]
			switch {
			case !ok:
			case a.UnknownReason != "":
				result.Unknown++
			default:
				result.Answered++
				counts[a.Text]++
			}
		}
		result.Values = make([]Count, 0, len(counts))
		for text, n := range counts {
			result.Values = append(result.Values, Count{Text: text, Count: n})
		}
		slices.SortFunc(result.Values, func(a, b Count) int { return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Text, b.Text)) })
		if len(result.Values) > maxValues {
			result.More = len(result.Values) - maxValues
			result.Values = result.Values[:maxValues]
		}
		out.Questions = append(out.Questions, result)
	}
	byItem := make(map[string]Entry, len(entries))
	for _, e := range entries {
		byItem[e.ID] = e
	}
	for _, a := range answers {
		if a.State != domain.AnswerProposed {
			continue
		}
		e := byItem[a.ItemID]
		q := qs[slices.IndexFunc(qs, func(q domain.SurveyQuestion) bool { return q.ID == a.QuestionID })]
		out.Proposals = append(out.Proposals, ProposalView{
			Proposal: Proposal{ItemID: a.ItemID, QuestionID: a.QuestionID}, Component: e.Component, Person: e.AnsweredBy,
			Question: cmp.Or(q.Label, fields.byKey[strings.TrimPrefix(q.FieldKey, attrPrefix)].Label), FieldKey: q.FieldKey,
			Current: fields.text(q, valueOf(e.component, q.FieldKey)), Text: fields.text(q, a.Value),
		})
	}
	slices.SortFunc(out.Proposals, func(a, b ProposalView) int {
		return cmp.Or(cmp.Compare(a.Component.Name, b.Component.Name), cmp.Compare(a.Question, b.Question))
	})
	if status != "" {
		entries = slices.DeleteFunc(entries, func(e Entry) bool { return e.Status != status })
	}
	out.Total = len(entries)
	entries = entries[min(offset, len(entries)):]
	out.Entries = entries[:min(limit, len(entries))]
	return out, nil
}

func groups(entries []Entry, keys func(Entry) []Group) []Group {
	byID := map[string]*Group{}
	for _, e := range entries {
		for _, key := range keys(e) {
			if byID[key.ID] == nil {
				byID[key.ID] = &key
			}
			byID[key.ID].add(e.Status)
		}
	}
	out := make([]Group, 0, len(byID))
	for _, g := range byID {
		out = append(out, *g)
	}
	slices.SortFunc(out, func(a, b Group) int {
		return cmp.Or(cmp.Compare(b.Open, a.Open), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// safeCell keeps spreadsheets from running a value as a formula.
func safeCell(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

// WriteCSV exports one line per Fact Sheet.
func (s *Service) WriteCSV(ctx context.Context, actor tasks.Actor, id string, w io.Writer) error {
	if _, err := load(ctx, s.repo, actor, id); err != nil {
		return err
	}
	entries, _, qs, fields, err := s.entries(ctx, id)
	if err != nil {
		return err
	}
	header := []string{"fact_sheet_id", "fact_sheet", "type", "status", "answered_by", "answered_at"}
	for _, q := range qs {
		label := cmp.Or(q.Label, fields.byKey[strings.TrimPrefix(q.FieldKey, attrPrefix)].Label, q.FieldKey)
		header = append(header, safeCell(label), safeCell(label)+" (unknown because)", safeCell(label)+" (state)")
	}
	if _, err := io.WriteString(w, "\uFEFF"); err != nil {
		return err
	}
	out := csv.NewWriter(w)
	if err := out.Write(header); err != nil {
		return err
	}
	for _, e := range entries {
		by := ""
		if e.AnsweredBy != nil {
			by = e.AnsweredBy.Name
		}
		line := []string{string(e.Component.ID), safeCell(e.Component.Name), e.Component.Type, e.Status, safeCell(by), e.AnsweredAt}
		for _, q := range qs {
			a := e.Answers[q.ID]
			line = append(line, safeCell(a.Text), safeCell(a.UnknownReason), a.State)
		}
		if err := out.Write(line); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}
