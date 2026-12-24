package tech

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// Catalog finds products and release cycles.
type Catalog struct {
	products    map[string]*domain.TechProduct
	byPURL      map[string]*domain.TechProduct
	byName      map[string][]*domain.TechProduct
	cycles      map[string][]domain.TechCycle
	assignments map[string]domain.TechAssignment
}

func entryKey(name, vendor, packageType string) string {
	return strings.ToLower(strings.TrimSpace(name) + "\x00" + strings.TrimSpace(vendor) + "\x00" + strings.TrimSpace(packageType))
}

func nameKey(s string) string {
	return strings.NewReplacer(" ", "", "-", "", "_", "", ".", "").Replace(strings.ToLower(s))
}

func NewCatalog(products []domain.TechProduct, cycles []domain.TechCycle, assignments []domain.TechAssignment) *Catalog {
	c := &Catalog{
		products:    make(map[string]*domain.TechProduct, len(products)),
		byPURL:      map[string]*domain.TechProduct{},
		byName:      map[string][]*domain.TechProduct{},
		cycles:      map[string][]domain.TechCycle{},
		assignments: make(map[string]domain.TechAssignment, len(assignments)),
	}
	// Own products are registered last and win.
	ordered := slices.Clone(products)
	slices.SortFunc(ordered, func(a, b domain.TechProduct) int {
		return cmp.Or(cmp.Compare(a.Source, b.Source), cmp.Compare(a.ID, b.ID))
	})
	for i := range ordered {
		p := &ordered[i]
		c.products[p.ID] = p
		for _, purl := range p.PURLs {
			c.byPURL[stripPURL(purl)] = p
		}
		names := map[string]bool{nameKey(p.Name): true, nameKey(p.ID): true}
		for _, alias := range p.Aliases {
			names[nameKey(alias)] = true
		}
		for name := range names {
			c.byName[name] = append([]*domain.TechProduct{p}, c.byName[name]...)
		}
	}
	for _, cy := range cycles {
		c.cycles[cy.ProductID] = append(c.cycles[cy.ProductID], cy)
	}
	for _, a := range assignments {
		c.assignments[entryKey(a.Name, a.Vendor, a.PackageType)] = a
	}
	return c
}

func (c *Catalog) Product(id string) *domain.TechProduct { return c.products[id] }

// stripPURL removes version, qualifiers and subpath of a package URL.
func stripPURL(purl string) string {
	purl, _, _ = strings.Cut(strings.TrimSpace(purl), "#")
	purl, _, _ = strings.Cut(purl, "?")
	if at := strings.LastIndex(purl, "@"); at > strings.LastIndex(purl, "/") {
		purl = purl[:at]
	}
	if decoded, err := url.PathUnescape(purl); err == nil {
		purl = decoded
	}
	return strings.ToLower(purl)
}

// PackageKey identifies the package version for vulnerabilities, empty without an exact one.
func PackageKey(e domain.BOMEntry) string {
	if e.PURL == "" || strings.TrimSpace(e.Version) == "" {
		return ""
	}
	purl, _, _ := strings.Cut(strings.TrimSpace(e.PURL), "#")
	purl, _, _ = strings.Cut(purl, "?")
	if at := strings.LastIndex(purl, "@"); at > strings.LastIndex(purl, "/") {
		return purl
	}
	return purl + "@" + strings.TrimSpace(e.Version)
}

func isLibrary(packageType string) bool {
	switch strings.ToLower(strings.TrimSpace(packageType)) {
	case "", "library", "file", "data":
		return true
	}
	return false
}

func isOS(packageType string) bool {
	t := strings.ToLower(packageType)
	return t == "os" || t == "operating-system"
}

// compatible prevents matches by name between different kinds, such as the
// npm package "pg" and the database PostgreSQL.
func compatible(e domain.BOMEntry, p *domain.TechProduct) bool {
	if p.Source == domain.TechSourceCustom {
		return true
	}
	if isOS(e.PackageType) || p.Category == "os" {
		return isOS(e.PackageType) && p.Category == "os" || strings.EqualFold(e.PackageType, "container")
	}
	if strings.EqualFold(e.PackageType, "framework") {
		return p.Category == "framework"
	}
	if isLibrary(e.PackageType) {
		// A package URL of a language ecosystem is exact, the name adds nothing to it.
		ecosystem, _, _ := strings.Cut(strings.TrimPrefix(e.PURL, "pkg:"), "/")
		return p.Category == "framework" && (ecosystem == "" || ecosystem == "generic")
	}
	return p.Category != "device" && p.Category != "standard"
}

// Match is the product of a BOM entry.
type Match struct {
	Product *domain.TechProduct
	Ignored bool
}

func (c *Catalog) Match(e domain.BOMEntry) Match {
	if a, ok := c.assignments[entryKey(e.Name, e.Vendor, e.PackageType)]; ok {
		if a.ProductID == nil {
			return Match{Ignored: true}
		}
		// The product may have been removed from the catalog.
		if p := c.products[*a.ProductID]; p != nil {
			return Match{Product: p}
		}
	}
	if e.PURL != "" {
		if p := c.byPURL[stripPURL(e.PURL)]; p != nil {
			return Match{Product: p}
		}
	}
	for _, p := range c.byName[nameKey(e.Name)] {
		if compatible(e, p) {
			return Match{Product: p}
		}
	}
	return Match{}
}

// FindCycle returns the longest cycle that is a prefix of the version. Own entries win.
func (c *Catalog) FindCycle(productID, version string) *domain.TechCycle {
	v := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(version)), "v")
	if rest := strings.TrimPrefix(v, "go"); rest != v && rest != "" && rest[0] >= '0' && rest[0] <= '9' {
		v = rest
	}
	var best *domain.TechCycle
	for i := range c.cycles[productID] {
		cy := &c.cycles[productID][i]
		name := strings.ToLower(cy.Cycle)
		if name == "" || !strings.HasPrefix(v, name) || (len(v) > len(name) && !strings.ContainsRune(".-+_~ ", rune(v[len(name)]))) {
			continue
		}
		if best == nil || len(name) > len(best.Cycle) || (len(name) == len(best.Cycle) && cy.Source == domain.TechSourceCustom) {
			best = cy
		}
	}
	return best
}

// Suggest returns up to three products with a similar name.
func (c *Catalog) Suggest(name string) []domain.TechProduct {
	want := nameKey(name)
	if len(want) < 2 {
		return []domain.TechProduct{}
	}
	scores := map[*domain.TechProduct]int{}
	for key, products := range c.byName {
		if len(key) < 3 && key != want {
			continue
		}
		score := 0
		switch {
		case key == want:
			score = 1000
		case strings.HasPrefix(want, key):
			score = 500 + len(key)
		case strings.HasPrefix(key, want):
			score = 400 - len(key)
		case len(key) > 3 && strings.Contains(want, key):
			score = 200 + len(key)
		}
		if score > 0 {
			for _, p := range products {
				scores[p] = max(scores[p], score)
			}
		}
	}
	found := make([]*domain.TechProduct, 0, len(scores))
	for p := range scores {
		found = append(found, p)
	}
	slices.SortFunc(found, func(a, b *domain.TechProduct) int {
		return cmp.Or(cmp.Compare(scores[b], scores[a]), cmp.Compare(a.ID, b.ID))
	})
	out := []domain.TechProduct{}
	for _, p := range found[:min(3, len(found))] {
		out = append(out, *p)
	}
	return out
}

// ParseCatalog reads the format of https://endoflife.date/api/v1/products/full/ (schema 1.x).
func ParseCatalog(raw []byte) ([]domain.TechProduct, []domain.TechCycle, error) {
	var doc struct {
		SchemaVersion string `json:"schema_version"`
		Result        []struct {
			Name        string   `json:"name"`
			Label       string   `json:"label"`
			Category    string   `json:"category"`
			Aliases     []string `json:"aliases"`
			Identifiers []struct {
				Type string `json:"type"`
				ID   string `json:"id"`
			} `json:"identifiers"`
			Links struct {
				HTML string `json:"html"`
			} `json:"links"`
			Releases []struct {
				Name        string  `json:"name"`
				ReleaseDate string  `json:"releaseDate"`
				IsEOL       *bool   `json:"isEol"`
				EOLFrom     *string `json:"eolFrom"`
				IsEOAS      *bool   `json:"isEoas"`
				EOASFrom    *string `json:"eoasFrom"`
				IsEOES      *bool   `json:"isEoes"`
				EOESFrom    *string `json:"eoesFrom"`
				Latest      *struct {
					Name string `json:"name"`
				} `json:"latest"`
			} `json:"releases"`
		} `json:"result"`
	}
	invalid := func(format string, args ...any) error {
		return fmt.Errorf("%w: catalog: "+format, append([]any{domain.ErrValidation}, args...)...)
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, nil, invalid("unexpected format: %v", err)
	}
	if !strings.HasPrefix(doc.SchemaVersion, "1.") {
		return nil, nil, invalid("unsupported schema version %q", doc.SchemaVersion)
	}
	if len(doc.Result) == 0 {
		return nil, nil, invalid("no products")
	}
	support := func(ended *bool, from *string) (domain.SupportDate, error) {
		switch {
		case from != nil:
			d := domain.SupportDate(*from)
			if _, ok := dateOf(d); !ok {
				return "", invalid("invalid date %q", *from)
			}
			return d, nil
		case ended == nil:
			return "", nil
		case *ended:
			return domain.SupportEnded, nil
		default:
			return domain.SupportContinues, nil
		}
	}
	var (
		products []domain.TechProduct
		cycles   []domain.TechCycle
		seen     = map[string]bool{}
	)
	for _, p := range doc.Result {
		if p.Name == "" || p.Label == "" || seen[p.Name] || strings.HasPrefix(p.Name, customPrefix) {
			return nil, nil, invalid("missing or duplicate product %q", p.Name)
		}
		seen[p.Name] = true
		product := domain.TechProduct{
			ID: p.Name, Name: p.Label, Category: p.Category, Aliases: p.Aliases, PURLs: []string{}, Source: domain.TechSourceCatalog,
		}
		if product.Aliases == nil {
			product.Aliases = []string{}
		}
		if strings.HasPrefix(p.Links.HTML, "https://") {
			product.Link = p.Links.HTML
		}
		for _, id := range p.Identifiers {
			if id.Type == "purl" {
				product.PURLs = append(product.PURLs, id.ID)
			}
		}
		products = append(products, product)
		names := map[string]bool{}
		for _, r := range p.Releases {
			if r.Name == "" || names[r.Name] {
				return nil, nil, invalid("missing or duplicate release of %q", p.Name)
			}
			names[r.Name] = true
			cy := domain.TechCycle{ProductID: p.Name, Cycle: r.Name, Source: domain.TechSourceCatalog, ReleasedOn: r.ReleaseDate}
			var err error
			if cy.SecuritySupport, err = support(r.IsEOL, r.EOLFrom); err != nil {
				return nil, nil, err
			}
			if cy.ActiveSupport, err = support(r.IsEOAS, r.EOASFrom); err != nil {
				return nil, nil, err
			}
			if cy.ExtendedSupport, err = support(r.IsEOES, r.EOESFrom); err != nil {
				return nil, nil, err
			}
			if r.Latest != nil {
				cy.LatestVersion = r.Latest.Name
			}
			cycles = append(cycles, cy)
		}
	}
	return products, cycles, nil
}
