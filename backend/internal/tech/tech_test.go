package tech

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/log"
	"github.com/panopticore/panopticore/backend/internal/store"
)

func day(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(dayFormat, s)
	require.NoError(t, err)
	return d
}

func fixture(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/catalog.json")
	require.NoError(t, err)
	return raw
}

func TestCycleLevel(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		cycle domain.TechCycle
		level domain.TechLevel
		next  string
	}{
		"ended":                {domain.TechCycle{SecuritySupport: domain.SupportEnded}, domain.TechHigh, ""},
		"ends today":           {domain.TechCycle{SecuritySupport: "2027-01-15"}, domain.TechHigh, ""},
		"ends tomorrow":        {domain.TechCycle{SecuritySupport: "2027-01-16"}, domain.TechMedium, "2027-01-16"},
		"ends in 13 months":    {domain.TechCycle{SecuritySupport: "2028-02-15"}, domain.TechLow, "2027-02-15"},
		"no end":               {domain.TechCycle{SecuritySupport: domain.SupportContinues}, domain.TechLow, ""},
		"no date":              {domain.TechCycle{}, domain.TechUnknown, ""},
		"extended support":     {domain.TechCycle{SecuritySupport: "2026-01-01", ExtendedSupport: "2029-01-01"}, domain.TechMedium, "2029-01-01"},
		"extended support end": {domain.TechCycle{SecuritySupport: "2026-01-01", ExtendedSupport: "2026-06-01"}, domain.TechHigh, ""},
	} {
		level, next := CycleLevel(tc.cycle, day(t, "2027-01-15"), 12)
		assert.Equal(t, tc.level, level, name)
		assert.Equal(t, tc.next, next, name)
	}
}

func TestMatching(t *testing.T) {
	t.Parallel()
	products, cycles, err := ParseCatalog(fixture(t))
	require.NoError(t, err)
	cycles = append(cycles,
		domain.TechCycle{ProductID: "postgresql", Cycle: "1.1", Source: domain.TechSourceCatalog},
		domain.TechCycle{ProductID: "postgresql", Cycle: "16", Source: domain.TechSourceCustom, SecuritySupport: "2040-01-01"})
	c := NewCatalog(products, cycles, []domain.TechAssignment{{Name: "left-pad", PackageType: "library"}})

	find := func(name, packageType, purl string) string {
		if m := c.Match(domain.BOMEntry{Name: name, PackageType: packageType, PURL: purl}); m.Product != nil {
			return m.Product.ID
		}
		return ""
	}
	assert.Equal(t, "postgresql", find("PostgreSQL", "application", ""))
	assert.Equal(t, "postgresql", find("postgres", "application", ""), "alias")
	assert.Equal(t, "spring-boot", find("x", "library", "pkg:maven/org.springframework.boot/spring-boot@1.5.19?type=jar"))
	assert.Empty(t, find("postgresql", "library", "pkg:npm/postgresql@1.0.0"), "a driver is not the database")
	assert.Empty(t, find("ubuntu", "application", ""), "an application is not an operating system")
	assert.True(t, c.Match(domain.BOMEntry{Name: "Left-Pad", PackageType: "library"}).Ignored)

	assert.Nil(t, c.FindCycle("postgresql", "1.10"))
	assert.Equal(t, "1.1", c.FindCycle("postgresql", "1.1.7").Cycle)
	assert.Equal(t, domain.SupportDate("2040-01-01"), c.FindCycle("postgresql", "16.4").SecuritySupport, "own dates win")
	assert.Nil(t, c.FindCycle("postgresql", ""))
	assert.Equal(t, "postgresql", c.Suggest("PostgreSQL Server")[0].ID)
}

func TestParseCatalogRejectsUnexpectedData(t *testing.T) {
	t.Parallel()
	valid := string(fixture(t))
	for name, raw := range map[string]string{
		"no json":        "<html>",
		"other version":  strings.Replace(valid, `"schema_version": "1.`, `"schema_version": "2.`, 1),
		"empty":          `{"schema_version":"1.2.1","result":[]}`,
		"duplicate name": `{"schema_version":"1.2.1","result":[{"name":"a","label":"A"},{"name":"a","label":"B"}]}`,
		"broken date":    `{"schema_version":"1.2.1","result":[{"name":"a","label":"A","releases":[{"name":"1","isEol":true,"eolFrom":"soon"}]}]}`,
	} {
		_, _, err := ParseCatalog([]byte(raw))
		assert.ErrorIs(t, err, domain.ErrValidation, name)
	}
}

type env struct {
	*Service
	t   *testing.T
	ctx context.Context
}

func newEnv(t *testing.T, today string) *env {
	t.Helper()
	repo := store.NewMemoryStore()
	s := NewService(repo, log.New())
	now := day(t, today)
	s.now = func() time.Time { return now }
	return &env{s, t, context.Background()}
}

func (e *env) add(typeKey, name string, bom ...domain.BOMEntry) domain.ComponentID {
	e.t.Helper()
	c := domain.Component{Type: typeKey, Name: name, LifecyclePhase: domain.LifecycleActive}
	types, err := e.repo.ListElementTypes(e.ctx)
	require.NoError(e.t, err)
	for _, et := range types {
		if et.MetaTypeKey == typeKey {
			c.ElementTypeID = &et.ID
		}
	}
	c, err = e.repo.CreateComponent(e.ctx, c, "test", "")
	require.NoError(e.t, err)
	for _, b := range bom {
		b.ComponentID = c.ID
		_, err := e.repo.AddBOMEntry(e.ctx, b)
		require.NoError(e.t, err)
	}
	return c.ID
}

func (e *env) relate(source, target domain.ComponentID, relationType string) {
	e.t.Helper()
	_, err := e.repo.CreateRelation(e.ctx, domain.Relation{SourceID: source, TargetID: target, RelationType: relationType}, "test", "")
	require.NoError(e.t, err)
}

func (e *env) risk(id domain.ComponentID) *domain.TechRisk {
	e.t.Helper()
	c, err := e.repo.GetComponent(e.ctx, id)
	require.NoError(e.t, err)
	return c.TechRisk
}

var (
	oldSpring = domain.BOMEntry{Name: "spring-boot", Version: "1.5.19", PackageType: "framework", PURL: "pkg:maven/org.springframework.boot/spring-boot@1.5.19"}
	postgres  = domain.BOMEntry{Name: "PostgreSQL", Version: "14.9", PackageType: "application"}
)

func TestRollUp(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "2026-06-01") // PostgreSQL 14 is supported until November 2026
	app, part := e.add("Application", "Shop"), e.add("SoftwareComponent", "Backend", oldSpring)
	e.relate(app, part, "CONTAINS_COMPONENT")
	hosted, server := e.add("Application", "CRM"), e.add("ITComponent", "Database", postgres)
	e.relate(hosted, server, "RUNS_ON")
	custom := e.add("Application", "Custom", domain.BOMEntry{Name: "House DB", Version: "1.10", PackageType: "application"})
	small := e.add("Application", "Small", domain.BOMEntry{Name: "left-pad", Version: "1", PackageType: "library"})
	require.NoError(t, e.ImportCatalog(e.ctx, fixture(t), false))

	risk := e.risk(app)
	require.NotNil(t, risk)
	assert.Equal(t, domain.TechHigh, risk.Level)
	assert.Equal(t, []string{"Shop", "Backend"}, risk.Cause.Path)
	assert.Equal(t, "1.5.19", risk.Cause.Version)
	assert.NotEmpty(t, risk.Cause.SupportEnd)

	risk = e.risk(hosted)
	assert.Equal(t, domain.TechMedium, risk.Level)
	assert.Equal(t, "Database", risk.Cause.ComponentName)
	assert.Equal(t, []string{"postgresql"}, risk.Products)

	risk = e.risk(custom)
	assert.Equal(t, domain.TechUnknown, risk.Level, "no match never counts as low")
	assert.Equal(t, 1, risk.UnknownCount)
	assert.Nil(t, e.risk(small), "libraries outside the catalog are not covered")

	// The level changes on the day of the support end without a change of data.
	nextDay := day(t, e.risk(hosted).NextChangeOn)
	e.now = func() time.Time { return nextDay }
	require.NoError(t, e.Recalculate(e.ctx))
	assert.Equal(t, domain.TechHigh, e.risk(hosted).Level)

	// Own products apply to all entries with the same name, also to later ones.
	product, err := e.SaveCustom(e.ctx, "", CustomInput{Name: ptr("House database"), Cycles: &[]domain.TechCycle{
		{Cycle: "1.1", SecuritySupport: domain.SupportContinues}, {Cycle: "1.10", SecuritySupport: domain.SupportEnded}}})
	require.NoError(t, err)
	require.NoError(t, e.Assign(e.ctx, []AssignmentInput{{Name: "house db", PackageType: "APPLICATION", ProductID: &product.ID}}, "test"))
	assert.Equal(t, domain.TechHigh, e.risk(custom).Level)
	later := e.add("Application", "Later", domain.BOMEntry{Name: "House DB", Version: "1.1.3", PackageType: "application"})
	require.NoError(t, e.Recalculate(e.ctx))
	assert.Equal(t, domain.TechLow, e.risk(later).Level)

	// Filter, KPI field and list agree.
	page, err := e.repo.QueryComponents(e.ctx, domain.ComponentQueryRequest{Limit: 50, Filter: domain.AdvancedFilter{Rules: []domain.FilterRule{
		{Field: "type", Operator: "eq", Value: "Application"}, {Field: "tech:risk", Operator: "eq", Value: "high"}}}})
	require.NoError(t, err)
	list, err := e.Risks(e.ctx, RiskFilter{Levels: []string{"high"}, Type: "Application"})
	require.NoError(t, err)
	assert.Equal(t, 3, page.Total)
	assert.Len(t, list, 3)
	page, err = e.repo.QueryComponents(e.ctx, domain.ComponentQueryRequest{Limit: 50, Filter: domain.AdvancedFilter{Rules: []domain.FilterRule{
		{Field: "tech:product", Operator: "eq", Value: "postgresql"}, {Field: "tech:support_ends_before", Operator: "eq", Value: "2027-01-01"}}}})
	require.NoError(t, err)
	assert.Equal(t, 2, page.Total, "the application and its database server")
}

func ptr[T any](v T) *T { return &v }

func TestAcceptance(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "2026-06-01")
	app := e.add("Application", "Shop", oldSpring)
	require.NoError(t, e.ImportCatalog(e.ctx, fixture(t), false))
	cycle := e.risk(app).Cause.Cycle

	_, err := e.Accept(e.ctx, app, domain.TechAcceptance{ProductID: "spring-boot", Cycle: cycle, Reason: "x", ValidUntil: "2027-06-02"}, "test")
	require.ErrorIs(t, err, domain.ErrValidation, "at most 12 months")
	_, err = e.Accept(e.ctx, app, domain.TechAcceptance{ProductID: "spring-boot", Cycle: cycle, Reason: "Replaced in July", ValidUntil: "2026-07-31"}, "test")
	require.NoError(t, err)
	risk := e.risk(app)
	assert.Equal(t, domain.TechHigh, risk.Level, "the level stays visible")
	assert.True(t, risk.Accepted)
	assert.Equal(t, "2026-08-01", risk.NextChangeOn)

	e.now = func() time.Time { return day(t, "2026-08-01") }
	require.NoError(t, e.Recalculate(e.ctx))
	assert.False(t, e.risk(app).Accepted, "the acceptance has ended")
}

func TestNoConnectionWhileSwitchedOff(t *testing.T) {
	t.Parallel()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		_, _ = w.Write(fixture(t))
	}))
	defer srv.Close()
	e := newEnv(t, "2026-06-01")
	e.catalogURL, e.osvURL = srv.URL, srv.URL
	e.add("Application", "Shop", oldSpring)

	e.daily(e.ctx)
	require.Error(t, e.RefreshCatalog(e.ctx, false))
	require.Error(t, e.RefreshVulnerabilities(e.ctx))
	assert.Zero(t, calls)

	require.NoError(t, e.SetEnabled(e.ctx, domain.TechSourceEndOfLife, true))
	e.daily(e.ctx)
	e.daily(e.ctx)
	assert.Equal(t, 1, calls, "once per day")
}

func TestFaultyCatalogKeepsTheOldOne(t *testing.T) {
	t.Parallel()
	e := newEnv(t, "2026-06-01")
	app := e.add("Application", "Shop", oldSpring)
	require.NoError(t, e.ImportCatalog(e.ctx, fixture(t), false))
	require.Error(t, e.ImportCatalog(e.ctx, []byte(`{"schema_version":"1.0"`), false))

	var doc map[string]any
	require.NoError(t, json.Unmarshal(fixture(t), &doc))
	var rest []any
	for _, p := range doc["result"].([]any) {
		if p.(map[string]any)["name"] != "spring-boot" {
			rest = append(rest, p)
		}
	}
	doc["result"] = rest
	smaller, err := json.Marshal(doc)
	require.NoError(t, err)

	err = e.ImportCatalog(e.ctx, smaller, false)
	var problem *domain.Problem
	require.True(t, errors.As(err, &problem))
	assert.Equal(t, "CATALOG_SHRINKS", problem.Code)
	assert.Equal(t, domain.TechHigh, e.risk(app).Level)
	sources, err := e.Sources(e.ctx)
	require.NoError(t, err)
	assert.True(t, sources[0].NeedsConfirmation)
	assert.NotEmpty(t, sources[0].LastError)

	require.NoError(t, e.ImportCatalog(e.ctx, smaller, true))
	assert.Equal(t, domain.TechUnknown, e.risk(app).Level)
}

func TestVulnerabilities(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/vulns/GHSA-1" {
			_, _ = w.Write([]byte(`{"id":"GHSA-1","summary":"Remote code execution","aliases":["CVE-2026-1"],"database_specific":{"severity":"CRITICAL"},
				"affected":[{"package":{"purl":"pkg:npm/tiny"},"ranges":[{"events":[{"introduced":"0"},{"fixed":"1.2.4"}]},{"events":[{"fixed":"2.0.1"}]}]}]}`))
			return
		}
		var req struct {
			Queries []osvPackage `json:"queries"`
		}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Len(t, req.Queries, 1, "only entries with package URL and version")
		_, _ = w.Write([]byte(`{"results":[{"vulns":[{"id":"GHSA-1","modified":"2026-05-01T00:00:00Z"}]}]}`))
	}))
	defer srv.Close()
	e := newEnv(t, "2026-06-01")
	e.osvURL = srv.URL
	app := e.add("Application", "Shop",
		domain.BOMEntry{Name: "tiny", Version: "1.2.3", PackageType: "library", PURL: "pkg:npm/tiny@1.2.3"},
		domain.BOMEntry{Name: "internal", Version: "1", PackageType: "library"})
	require.NoError(t, e.SetEnabled(e.ctx, domain.TechSourceOSV, true))
	require.NoError(t, e.RefreshVulnerabilities(e.ctx))

	risk := e.risk(app)
	require.NotNil(t, risk)
	assert.Equal(t, domain.TechHigh, risk.Level)
	assert.Equal(t, "GHSA-1", risk.Cause.Vulnerability)
	view, err := e.Component(e.ctx, app)
	require.NoError(t, err)
	var finding domain.Vulnerability
	for _, entry := range view.Entries {
		if entry.Checked != nil {
			finding = entry.Checked.Findings[0]
		}
	}
	assert.Equal(t, "1.2.4", finding.FixedIn)
	assert.Equal(t, "2026-06-01", finding.FirstSeen)

	require.NoError(t, e.SetEnabled(e.ctx, domain.TechSourceOSV, false))
	require.NoError(t, e.Recalculate(e.ctx))
	assert.Nil(t, e.risk(app))
}

func TestCVSS(t *testing.T) {
	t.Parallel()
	assert.InDelta(t, 9.8, cvss3("CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H"), 0.01)
	assert.InDelta(t, 6.1, cvss3("CVSS:3.1/AV:N/AC:L/PR:N/UI:R/S:C/C:L/I:L/A:N"), 0.01)
	assert.Zero(t, cvss3("CVSS:3.1/AV:N"))
}

func TestRedirectsStayOnTheHost(t *testing.T) {
	t.Parallel()
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("must not be called") }))
	defer other.Close()
	srv := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer srv.Close()
	e := newEnv(t, "2026-06-01")
	e.catalogURL = srv.URL
	require.NoError(t, e.SetEnabled(e.ctx, domain.TechSourceEndOfLife, true))
	require.ErrorIs(t, e.RefreshCatalog(e.ctx, false), ErrUnreachable)
}

// The spec allows five minutes for this size, reading and writing included.
func TestLargeInventory(t *testing.T) {
	products, cycles, err := ParseCatalog(fixture(t))
	require.NoError(t, err)
	const apps = 30_000
	in := Input{Catalog: NewCatalog(products, cycles, nil), BOM: map[domain.ComponentID][]domain.BOMEntry{}, Today: day(t, "2026-06-01")}
	for i := range apps {
		id := domain.ComponentID(fmt.Sprint(i))
		in.Components = append(in.Components, domain.Component{ID: id, Name: "App", Type: "Application"})
		for j := range 10 {
			entry := domain.BOMEntry{Name: fmt.Sprint("lib", j), Version: "1.0", PackageType: "library"}
			if j == 0 {
				entry = oldSpring
			}
			in.BOM[id] = append(in.BOM[id], entry)
		}
	}
	start := time.Now()
	assert.Len(t, NewEngine(in).All(), apps)
	assert.Less(t, time.Since(start), 30*time.Second)
}
