package tech

import (
	"context"
	"errors"
	"maps"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

const (
	osvBatchSize = 500
	osvWorkers   = 4
	osvMaxPages  = 20
)

type osvPackage struct {
	Package struct {
		PURL string `json:"purl"`
	} `json:"package"`
	PageToken string `json:"page_token,omitempty"`
}

type osvBatch struct {
	Results []struct {
		Vulns []struct {
			ID       string `json:"id"`
			Modified string `json:"modified"`
		} `json:"vulns"`
		NextPageToken string `json:"next_page_token"`
	} `json:"results"`
}

type osvDetail struct {
	ID        string   `json:"id"`
	Summary   string   `json:"summary"`
	Aliases   []string `json:"aliases"`
	Withdrawn string   `json:"withdrawn"`
	Severity  []struct {
		Type  string `json:"type"`
		Score string `json:"score"`
	} `json:"severity"`
	DatabaseSpecific struct {
		Severity string `json:"severity"`
	} `json:"database_specific"`
	Affected []struct {
		Package struct {
			PURL string `json:"purl"`
		} `json:"package"`
		Ranges []struct {
			Events []struct {
				Fixed string `json:"fixed"`
			} `json:"events"`
		} `json:"ranges"`
	} `json:"affected"`
}

// RefreshVulnerabilities asks OSV about all package URLs with a version.
// It sends the names of the used packages and therefore runs only while the source is enabled.
func (s *Service) RefreshVulnerabilities(ctx context.Context) error {
	source, err := s.source(ctx, s.repo, domain.TechSourceOSV)
	if err != nil {
		return err
	}
	if !source.Enabled {
		return errSourceDisabled
	}
	found, err := s.queryVulnerabilities(ctx)
	if err != nil {
		return s.failed(ctx, domain.TechSourceOSV, err)
	}
	err = s.repo.InTx(ctx, lockCatalog, func(repo store.Repository) error {
		if _, err := store.RemoveRows[domain.PackageVulnerabilities](ctx, repo, nil); err != nil {
			return err
		}
		if err := store.PutRows(ctx, repo, found...); err != nil {
			return err
		}
		current, err := s.source(ctx, repo, domain.TechSourceOSV)
		if err != nil {
			return err
		}
		now := s.now()
		current.LastSuccessAt, current.LastError, current.Entries = &now, "", len(found)
		return store.PutRows(ctx, repo, current)
	})
	if err != nil {
		return err
	}
	return s.Recalculate(ctx)
}

// RequestVulnerabilities lets the background worker check the packages now.
func (s *Service) RequestVulnerabilities(ctx context.Context) error {
	source, err := s.source(ctx, s.repo, domain.TechSourceOSV)
	if err != nil {
		return err
	}
	if !source.Enabled {
		return errSourceDisabled
	}
	select {
	case s.scan <- struct{}{}:
	default:
	}
	return nil
}

var errSourceDisabled = &domain.Problem{Kind: domain.ErrValidation, Code: "SOURCE_DISABLED", Message: "the source is switched off"}

func (s *Service) queryVulnerabilities(ctx context.Context) ([]domain.PackageVulnerabilities, error) {
	bom, err := s.repo.AllBOMEntries(ctx)
	if err != nil {
		return nil, err
	}
	packages := map[string]bool{}
	for _, entries := range bom {
		for _, e := range entries {
			if key := PackageKey(e); key != "" {
				packages[key] = true
			}
		}
	}
	keys := slices.Sorted(maps.Keys(packages))

	known := map[string]domain.Vulnerability{}
	previous, err := store.Rows[domain.PackageVulnerabilities](ctx, s.repo, nil)
	if err != nil {
		return nil, err
	}
	firstSeen := map[string]string{}
	for _, p := range previous {
		for _, v := range p.Findings {
			firstSeen[p.Package+"\x00"+v.ID] = v.FirstSeen
			known[p.Package+"\x00"+v.ID] = v
		}
	}

	type hit struct{ id, modified string }
	hits := map[string][]hit{}
	for batch := range slices.Chunk(keys, osvBatchSize) {
		pending := make([]osvPackage, len(batch))
		for i, key := range batch {
			pending[i].Package.PURL = key
		}
		for range osvMaxPages {
			if len(pending) == 0 {
				break
			}
			var answer osvBatch
			if err := s.fetch(ctx, http.MethodPost, s.osvURL+"/v1/querybatch", map[string]any{"queries": pending}, &answer); err != nil {
				return nil, err
			}
			if len(answer.Results) != len(pending) {
				return nil, errors.Join(domain.ErrValidation, errors.New("unexpected number of results"))
			}
			var next []osvPackage
			for i, r := range answer.Results {
				key := pending[i].Package.PURL
				for _, v := range r.Vulns {
					hits[key] = append(hits[key], hit{v.ID, v.Modified})
				}
				if r.NextPageToken != "" {
					more := pending[i]
					more.PageToken = r.NextPageToken
					next = append(next, more)
				}
			}
			pending = next
		}
	}

	needed := map[string]bool{}
	for key, list := range hits {
		for _, h := range list {
			if known[key+"\x00"+h.id].Modified != h.modified {
				needed[h.id] = true
			}
		}
	}
	details, err := s.vulnerabilityDetails(ctx, slices.Sorted(maps.Keys(needed)))
	if err != nil {
		return nil, err
	}

	now := s.now()
	out := make([]domain.PackageVulnerabilities, 0, len(keys))
	for _, key := range keys {
		p := domain.PackageVulnerabilities{Package: key, CheckedAt: now, Findings: []domain.Vulnerability{}}
		for _, h := range hits[key] {
			v := known[key+"\x00"+h.id]
			if d, ok := details[h.id]; ok {
				if d.Withdrawn != "" {
					continue
				}
				v = d.finding(key)
				v.Modified = h.modified
			}
			if v.FirstSeen = firstSeen[key+"\x00"+h.id]; v.FirstSeen == "" {
				v.FirstSeen = now.Format(dayFormat)
			}
			p.Findings = append(p.Findings, v)
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *Service) vulnerabilityDetails(ctx context.Context, ids []string) (map[string]osvDetail, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var (
		mu   sync.Mutex
		wg   sync.WaitGroup
		jobs = make(chan string)
		out  = make(map[string]osvDetail, len(ids))
	)
	for range osvWorkers {
		wg.Go(func() {
			for id := range jobs {
				var d osvDetail
				if err := s.fetch(ctx, http.MethodGet, s.osvURL+"/v1/vulns/"+url.PathEscape(id), nil, &d); err != nil {
					cancel(err)
					continue
				}
				mu.Lock()
				out[id] = d
				mu.Unlock()
			}
		})
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		jobs <- id
	}
	close(jobs)
	wg.Wait()
	return out, context.Cause(ctx)
}

func (d osvDetail) finding(packageKey string) domain.Vulnerability {
	v := domain.Vulnerability{ID: d.ID, Aliases: d.Aliases, Summary: d.Summary, Severity: "unknown"}
	if v.Aliases == nil {
		v.Aliases = []string{}
	}
	switch strings.ToLower(d.DatabaseSpecific.Severity) {
	case "critical", "high", "medium", "low":
		v.Severity = strings.ToLower(d.DatabaseSpecific.Severity)
	case "moderate":
		v.Severity = "medium"
	default:
		for _, s := range d.Severity {
			if s.Type == "CVSS_V3" {
				v.Severity = cvssSeverity(cvss3(s.Score))
			}
		}
	}
	version := packageKey[strings.LastIndex(packageKey, "@")+1:]
	for _, a := range d.Affected {
		if a.Package.PURL != "" && stripPURL(a.Package.PURL) != stripPURL(packageKey) {
			continue
		}
		for _, r := range a.Ranges {
			for _, e := range r.Events {
				// The lowest fix above the used version is the smallest upgrade.
				if e.Fixed != "" && store.CompareSemVer(e.Fixed, version) > 0 && (v.FixedIn == "" || store.CompareSemVer(e.Fixed, v.FixedIn) < 0) {
					v.FixedIn = e.Fixed
				}
			}
		}
	}
	return v
}

func cvssSeverity(score float64) string {
	switch {
	case score >= 9:
		return "critical"
	case score >= 7:
		return "high"
	case score >= 4:
		return "medium"
	case score > 0:
		return "low"
	}
	return "unknown"
}

// cvss3 calculates the base score of a CVSS 3 vector, 0 if it is incomplete.
func cvss3(vector string) float64 {
	metrics := map[string]string{}
	for _, part := range strings.Split(vector, "/") {
		if name, value, ok := strings.Cut(part, ":"); ok {
			metrics[name] = value
		}
	}
	weights := map[string]map[string]float64{
		"AV": {"N": 0.85, "A": 0.62, "L": 0.55, "P": 0.2},
		"AC": {"L": 0.77, "H": 0.44},
		"PR": {"N": 0.85, "L": 0.62, "H": 0.27},
		"UI": {"N": 0.85, "R": 0.62},
		"C":  {"H": 0.56, "L": 0.22, "N": 0},
		"I":  {"H": 0.56, "L": 0.22, "N": 0},
		"A":  {"H": 0.56, "L": 0.22, "N": 0},
	}
	changed := metrics["S"] == "C"
	if changed {
		weights["PR"] = map[string]float64{"N": 0.85, "L": 0.68, "H": 0.5}
	}
	value := map[string]float64{}
	for name, options := range weights {
		weight, ok := options[metrics[name]]
		if !ok {
			return 0
		}
		value[name] = weight
	}
	iss := 1 - (1-value["C"])*(1-value["I"])*(1-value["A"])
	impact := 6.42 * iss
	if changed {
		impact = 7.52*(iss-0.029) - 3.25*math.Pow(iss-0.02, 15)
	}
	if impact <= 0 {
		return 0
	}
	score := impact + 8.22*value["AV"]*value["AC"]*value["PR"]*value["UI"]
	if changed {
		score *= 1.08
	}
	// Round up to one decimal as defined by CVSS 3.1.
	scaled := math.Round(min(score, 10) * 100000)
	return math.Ceil(scaled/10000) / 10
}
