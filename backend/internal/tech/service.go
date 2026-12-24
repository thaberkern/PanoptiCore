package tech

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/panopticore/panopticore/backend/internal/domain"
	"github.com/panopticore/panopticore/backend/internal/store"
)

const (
	catalogURL      = "https://endoflife.date/api/v1/products/full/"
	osvURL          = "https://api.osv.dev"
	maxCatalogBytes = 32 << 20
	refreshInterval = 24 * time.Hour
	retryInterval   = time.Hour
	// staleAfter is the age at which the catalog is reported as outdated.
	staleAfter = 14 * 24 * time.Hour

	lockCatalog = "tech-catalog"
	lockRisks   = "tech-risks"

	customPrefix = "custom-"
)

// Service keeps catalog, vulnerabilities and calculated risks up to date.
type Service struct {
	repo       store.Repository
	logger     *slog.Logger
	client     *http.Client
	catalogURL string
	osvURL     string
	dirty      chan struct{}
	scan       chan struct{}
	onChange   func()
	cached     atomic.Pointer[cachedEngine]
	now        func() time.Time
}

func NewService(repo store.Repository, logger *slog.Logger) *Service {
	return &Service{
		repo: repo, logger: logger, client: newClient(), catalogURL: catalogURL, osvURL: osvURL,
		dirty: make(chan struct{}, 1), scan: make(chan struct{}, 1), onChange: func() {}, now: func() time.Time { return time.Now().UTC() },
	}
}

// OnChange sets a function that runs after risks were stored.
func (s *Service) OnChange(fn func()) { s.onChange = fn }

// newClient follows redirects on the same host only and honours HTTPS_PROXY.
func newClient() *http.Client {
	return &http.Client{
		Timeout: 60 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 3 || req.URL.Host != via[0].URL.Host || req.URL.Scheme != via[0].URL.Scheme {
				return errors.New("redirect to another address refused")
			}
			return nil
		},
	}
}

// LoadCatalog reads products, cycles and assignments.
func LoadCatalog(ctx context.Context, repo store.Repository) (*Catalog, error) {
	products, err := store.Rows[domain.TechProduct](ctx, repo, nil)
	if err != nil {
		return nil, err
	}
	cycles, err := store.Rows[domain.TechCycle](ctx, repo, nil)
	if err != nil {
		return nil, err
	}
	assignments, err := store.Rows[domain.TechAssignment](ctx, repo, nil)
	if err != nil {
		return nil, err
	}
	return NewCatalog(products, cycles, assignments), nil
}

// LoadSettings returns the limits, with defaults if nothing is stored.
func LoadSettings(ctx context.Context, repo store.Repository) (domain.TechSettings, error) {
	s, err := store.FirstRow[domain.TechSettings](ctx, repo, nil)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.TechSettings{ID: "default", MediumMonths: DefaultMediumMonths}, nil
	}
	return s, err
}

// Load reads everything needed to evaluate technologies.
func (s *Service) Load(ctx context.Context, repo store.Repository) (*Engine, error) {
	in := Input{Today: s.now(), Vulnerabilities: map[string]domain.PackageVulnerabilities{}}
	var err error
	if in.Components, err = store.AllComponents(ctx, repo); err != nil {
		return nil, err
	}
	if in.Relations, err = repo.ListRelations(ctx, ""); err != nil {
		return nil, err
	}
	if in.BOM, err = repo.AllBOMEntries(ctx); err != nil {
		return nil, err
	}
	if in.Catalog, err = LoadCatalog(ctx, repo); err != nil {
		return nil, err
	}
	if in.Acceptances, err = store.Rows[domain.TechAcceptance](ctx, repo, nil); err != nil {
		return nil, err
	}
	settings, err := LoadSettings(ctx, repo)
	if err != nil {
		return nil, err
	}
	in.MediumMonths = settings.MediumMonths
	source, err := s.source(ctx, repo, domain.TechSourceOSV)
	if err != nil {
		return nil, err
	}
	if source.Enabled {
		found, err := store.Rows[domain.PackageVulnerabilities](ctx, repo, nil)
		if err != nil {
			return nil, err
		}
		for _, v := range found {
			in.Vulnerabilities[v.Package] = v
		}
	}
	return NewEngine(in), nil
}

// Recalculate updates the stored risks and writes only what changed.
func (s *Service) Recalculate(ctx context.Context) error {
	s.cached.Store(nil)
	defer func() { s.onChange() }()
	return s.repo.InTx(ctx, lockRisks, func(repo store.Repository) error {
		engine, err := s.Load(ctx, repo)
		if err != nil {
			return err
		}
		stored, err := store.Rows[domain.TechRisk](ctx, repo, nil)
		if err != nil {
			return err
		}
		before := make(map[domain.ComponentID]domain.TechRisk, len(stored))
		for _, r := range stored {
			before[r.ComponentID] = r
		}
		var changed []domain.TechRisk
		for _, r := range engine.All() {
			old, exists := before[r.ComponentID]
			delete(before, r.ComponentID)
			r.CalculatedAt = old.CalculatedAt
			if !exists || !reflect.DeepEqual(old, r) {
				r.CalculatedAt = s.now()
				changed = append(changed, r)
			}
		}
		if err := store.PutRows(ctx, repo, changed...); err != nil {
			return err
		}
		if len(before) == 0 {
			return nil
		}
		gone := make([]domain.ComponentID, 0, len(before))
		for id := range before {
			gone = append(gone, id)
		}
		_, err = store.RemoveRows[domain.TechRisk](ctx, repo, store.Where{"component_id": gone})
		return err
	})
}

// Trigger asks the background worker for a recalculation.
func (s *Service) Trigger() {
	s.cached.Store(nil)
	select {
	case s.dirty <- struct{}{}:
	default:
	}
}

// Start runs the background worker: recalculation after changes, daily updates of the sources.
func (s *Service) Start(ctx context.Context) {
	go func() {
		s.daily(ctx)
		ticker := time.NewTicker(retryInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.daily(ctx)
			case <-s.scan:
				s.report(ctx, "updating vulnerabilities", s.RefreshVulnerabilities(ctx))
			case <-s.dirty:
				// Several changes in a row, such as an import, cause one calculation.
				select {
				case <-ctx.Done():
					return
				case <-time.After(500 * time.Millisecond):
				}
				select {
				case <-s.dirty:
				default:
				}
				s.report(ctx, "calculating technology risks", s.Recalculate(ctx))
			}
		}
	}()
}

func (s *Service) report(ctx context.Context, what string, err error) {
	if err != nil && ctx.Err() == nil {
		s.logger.WarnContext(ctx, what, slog.String("error", err.Error()))
	}
}

// daily updates the sources and applies levels that change with the date.
func (s *Service) daily(ctx context.Context) {
	s.report(ctx, "updating support dates", s.refreshIfDue(ctx, domain.TechSourceEndOfLife, func() error {
		return s.RefreshCatalog(ctx, false)
	}))
	s.report(ctx, "updating vulnerabilities", s.refreshIfDue(ctx, domain.TechSourceOSV, func() error {
		return s.RefreshVulnerabilities(ctx)
	}))
	s.report(ctx, "calculating technology risks", s.Recalculate(ctx))
}

func (s *Service) source(ctx context.Context, repo store.Repository, key string) (domain.TechSource, error) {
	source, err := store.FirstRow[domain.TechSource](ctx, repo, store.Where{"key": key})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.TechSource{Key: key}, nil
	}
	return source, err
}

// refreshIfDue claims the update in the database, so only one instance runs it.
func (s *Service) refreshIfDue(ctx context.Context, key string, refresh func() error) error {
	due := false
	err := s.repo.InTx(ctx, lockCatalog, func(repo store.Repository) error {
		source, err := s.source(ctx, repo, key)
		if err != nil {
			return err
		}
		now := s.now()
		recent := func(at *time.Time, within time.Duration) bool { return at != nil && now.Sub(*at) < within }
		due = source.Enabled && !source.NeedsConfirmation &&
			!recent(source.LastSuccessAt, refreshInterval) && !recent(source.LastAttemptAt, retryInterval)
		if !due {
			return nil
		}
		source.LastAttemptAt = &now
		return store.PutRows(ctx, repo, source)
	})
	if err != nil || !due {
		return err
	}
	return refresh()
}

// setSource applies change to the state of a source.
func (s *Service) setSource(ctx context.Context, key string, change func(*domain.TechSource)) error {
	return s.repo.InTx(ctx, lockCatalog, func(repo store.Repository) error {
		source, err := s.source(ctx, repo, key)
		if err != nil {
			return err
		}
		change(&source)
		return store.PutRows(ctx, repo, source)
	})
}

// failed records an error of a source and returns it.
func (s *Service) failed(ctx context.Context, key string, err error) error {
	message := err.Error()
	if errors.Is(err, domain.ErrValidation) {
		message = strings.TrimPrefix(message, domain.ErrValidation.Error()+": ")
	}
	return errors.Join(err, s.setSource(ctx, key, func(source *domain.TechSource) { source.LastError = message }))
}

// ErrUnreachable is returned when a source does not answer.
var ErrUnreachable = &domain.Problem{Kind: errors.New("source unreachable"), Code: "SOURCE_UNAVAILABLE", Message: "the source could not be reached"}

func (s *Service) fetch(ctx context.Context, method, url string, body any, into any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "PanoptiCore")
	req.Header.Set("Accept", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		s.logger.WarnContext(ctx, "technology source", slog.String("error", err.Error()))
		return ErrUnreachable
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		s.logger.WarnContext(ctx, "technology source", slog.String("host", req.URL.Host), slog.Int("status", resp.StatusCode))
		return ErrUnreachable
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxCatalogBytes+1))
	if err != nil {
		return ErrUnreachable
	}
	if len(raw) > maxCatalogBytes {
		return fmt.Errorf("%w: response is too large", domain.ErrValidation)
	}
	if target, ok := into.(*[]byte); ok {
		*target = raw
		return nil
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("%w: unexpected response: %v", domain.ErrValidation, err)
	}
	return nil
}

// RefreshCatalog downloads the support dates. It does nothing while the source is switched off.
func (s *Service) RefreshCatalog(ctx context.Context, confirmed bool) error {
	source, err := s.source(ctx, s.repo, domain.TechSourceEndOfLife)
	if err != nil {
		return err
	}
	if !source.Enabled {
		return errSourceDisabled
	}
	var raw []byte
	if err := s.fetch(ctx, http.MethodGet, s.catalogURL, nil, &raw); err != nil {
		return s.failed(ctx, domain.TechSourceEndOfLife, err)
	}
	return s.ImportCatalog(ctx, raw, confirmed)
}

// ImportCatalog replaces the public part of the catalog completely or not at all.
func (s *Service) ImportCatalog(ctx context.Context, raw []byte, confirmed bool) error {
	products, cycles, err := ParseCatalog(raw)
	if err != nil {
		return s.failed(ctx, domain.TechSourceEndOfLife, err)
	}
	sum := sha256.Sum256(raw)
	err = s.repo.InTx(ctx, lockCatalog, func(repo store.Repository) error {
		old, err := store.Rows[domain.TechProduct](ctx, repo, store.Where{"source": domain.TechSourceCatalog})
		if err != nil {
			return err
		}
		keep := make(map[string]bool, len(products))
		for _, p := range products {
			keep[p.ID] = true
		}
		var gone []string
		for _, p := range old {
			if !keep[p.ID] {
				gone = append(gone, p.ID)
			}
		}
		used, err := usedProducts(ctx, repo)
		if err != nil {
			return err
		}
		lost := 0
		for _, id := range gone {
			if used[id] {
				lost++
			}
		}
		if !confirmed && lost*10 > len(used) {
			return &domain.Problem{
				Kind: domain.ErrVersionConflict, Code: "CATALOG_SHRINKS",
				Message: fmt.Sprintf("%d of %d used technologies are missing in the new catalog", lost, len(used)),
			}
		}
		own, err := store.Rows[domain.TechCycle](ctx, repo, store.Where{"source": domain.TechSourceCustom})
		if err != nil {
			return err
		}
		// Products with own dates stay, even if the catalog no longer lists them.
		gone = slices.DeleteFunc(gone, func(id string) bool {
			return slices.ContainsFunc(own, func(c domain.TechCycle) bool { return c.ProductID == id })
		})
		if _, err := store.RemoveRows[domain.TechCycle](ctx, repo, store.Where{"source": domain.TechSourceCatalog}); err != nil {
			return err
		}
		if len(gone) > 0 {
			if _, err := store.RemoveRows[domain.TechProduct](ctx, repo, store.Where{"id": gone}); err != nil {
				return err
			}
		}
		if err := store.PutRows(ctx, repo, products...); err != nil {
			return err
		}
		if err := store.PutRows(ctx, repo, cycles...); err != nil {
			return err
		}
		source, err := s.source(ctx, repo, domain.TechSourceEndOfLife)
		if err != nil {
			return err
		}
		now := s.now()
		source.LastSuccessAt, source.LastError, source.NeedsConfirmation = &now, "", false
		source.CatalogHash, source.Entries = hex.EncodeToString(sum[:]), len(products)
		return store.PutRows(ctx, repo, source)
	})
	var problem *domain.Problem
	if errors.As(err, &problem) && problem.Code == "CATALOG_SHRINKS" {
		return errors.Join(err, s.setSource(ctx, domain.TechSourceEndOfLife, func(source *domain.TechSource) {
			source.LastError, source.NeedsConfirmation = problem.Message, true
		}))
	}
	if err != nil {
		return err
	}
	return s.Recalculate(ctx)
}

func usedProducts(ctx context.Context, repo store.Repository) (map[string]bool, error) {
	catalog, err := LoadCatalog(ctx, repo)
	if err != nil {
		return nil, err
	}
	bom, err := repo.AllBOMEntries(ctx)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for _, entries := range bom {
		for _, e := range entries {
			if m := catalog.Match(e); m.Product != nil && m.Product.Source == domain.TechSourceCatalog {
				used[m.Product.ID] = true
			}
		}
	}
	return used, nil
}

// SourceView adds derived information for the admin page.
type SourceView struct {
	domain.TechSource
	Outdated bool `json:"outdated"`
}

// Sources returns the state of both sources.
func (s *Service) Sources(ctx context.Context) ([]SourceView, error) {
	out := make([]SourceView, 0, 2)
	for _, key := range []string{domain.TechSourceEndOfLife, domain.TechSourceOSV} {
		source, err := s.source(ctx, s.repo, key)
		if err != nil {
			return nil, err
		}
		out = append(out, SourceView{source, source.Enabled && source.LastSuccessAt != nil && s.now().Sub(*source.LastSuccessAt) > staleAfter})
	}
	return out, nil
}

// SetEnabled switches a source on or off.
func (s *Service) SetEnabled(ctx context.Context, key string, enabled bool) error {
	if key != domain.TechSourceEndOfLife && key != domain.TechSourceOSV {
		return fmt.Errorf("%w: unknown source %q", domain.ErrValidation, key)
	}
	return s.setSource(ctx, key, func(source *domain.TechSource) {
		source.Enabled = enabled
		source.LastAttemptAt = nil
	})
}
