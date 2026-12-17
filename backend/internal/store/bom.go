package store

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

// ParseSBOMImport auto-detects CycloneDX JSON, SPDX JSON, or PanotpiCore Simple JSON.
func ParseSBOMImport(raw []byte) (format string, entries []domain.BOMEntry, err error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return "", nil, fmt.Errorf("%w: invalid SBOM JSON: %v", domain.ErrValidation, err)
	}

	// 1. CycloneDX JSON
	if rawFmt, ok := probe["bomFormat"]; ok {
		var fmtStr string
		_ = json.Unmarshal(rawFmt, &fmtStr)
		if strings.EqualFold(fmtStr, "CycloneDX") {
			var doc struct {
				Components []struct {
					Name      string `json:"name"`
					Version   string `json:"version"`
					Publisher string `json:"publisher"`
					Group     string `json:"group"`
					Type      string `json:"type"`
					PURL      string `json:"purl"`
					Licenses  []struct {
						Expression string `json:"expression"`
						License    *struct {
							ID   string `json:"id"`
							Name string `json:"name"`
						} `json:"license"`
					} `json:"licenses"`
				} `json:"components"`
			}
			if err := json.Unmarshal(raw, &doc); err != nil {
				return "", nil, fmt.Errorf("%w: invalid CycloneDX payload: %v", domain.ErrValidation, err)
			}
			out := make([]domain.BOMEntry, 0, len(doc.Components))
			for _, c := range doc.Components {
				if strings.TrimSpace(c.Name) == "" {
					continue
				}
				vendor := strings.TrimSpace(c.Publisher)
				if vendor == "" {
					vendor = strings.TrimSpace(c.Group)
				}
				lic := ""
				if len(c.Licenses) > 0 {
					if c.Licenses[0].Expression != "" {
						lic = c.Licenses[0].Expression
					} else if c.Licenses[0].License != nil {
						if c.Licenses[0].License.ID != "" {
							lic = c.Licenses[0].License.ID
						} else {
							lic = c.Licenses[0].License.Name
						}
					}
				}
				pkgType := strings.ToLower(strings.TrimSpace(c.Type))
				if pkgType == "" {
					pkgType = "library"
				}
				out = append(out, domain.BOMEntry{
					Name:        strings.TrimSpace(c.Name),
					Version:     strings.TrimSpace(c.Version),
					Vendor:      vendor,
					PackageType: pkgType,
					PURL:        strings.TrimSpace(c.PURL),
					License:     lic,
					Source:      "cyclonedx",
				})
			}
			return "cyclonedx", out, nil
		}
	}

	// 2. SPDX JSON
	if _, ok := probe["spdxVersion"]; ok {
		var doc struct {
			Packages []struct {
				Name             string `json:"name"`
				VersionInfo      string `json:"versionInfo"`
				Supplier         string `json:"supplier"`
				Originator       string `json:"originator"`
				LicenseConcluded string `json:"licenseConcluded"`
				LicenseDeclared  string `json:"licenseDeclared"`
				ExternalRefs     []struct {
					ReferenceType    string `json:"referenceType"`
					ReferenceLocator string `json:"referenceLocator"`
				} `json:"externalRefs"`
			} `json:"packages"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return "", nil, fmt.Errorf("%w: invalid SPDX payload: %v", domain.ErrValidation, err)
		}
		out := make([]domain.BOMEntry, 0, len(doc.Packages))
		for _, p := range doc.Packages {
			if strings.TrimSpace(p.Name) == "" {
				continue
			}
			vendor := cleanSPDXParty(p.Supplier)
			if vendor == "" {
				vendor = cleanSPDXParty(p.Originator)
			}
			lic := p.LicenseConcluded
			if lic == "" || lic == "NOASSERTION" {
				lic = p.LicenseDeclared
			}
			if lic == "NOASSERTION" {
				lic = ""
			}
			purl := ""
			for _, ref := range p.ExternalRefs {
				if ref.ReferenceType == "purl" {
					purl = ref.ReferenceLocator
					break
				}
			}
			out = append(out, domain.BOMEntry{
				Name:        strings.TrimSpace(p.Name),
				Version:     strings.TrimSpace(p.VersionInfo),
				Vendor:      vendor,
				PackageType: "library",
				PURL:        purl,
				License:     lic,
				Source:      "spdx",
			})
		}
		return "spdx", out, nil
	}

	// 3. PanotpiCore Simple JSON ({ "entries": [...] })
	var simple struct {
		Entries []domain.BOMEntry `json:"entries"`
	}
	if err := json.Unmarshal(raw, &simple); err != nil || len(simple.Entries) == 0 {
		return "", nil, fmt.Errorf("%w: unrecognized SBOM format (expected CycloneDX, SPDX, or {entries:[...]})", domain.ErrValidation)
	}
	for i := range simple.Entries {
		if simple.Entries[i].PackageType == "" {
			simple.Entries[i].PackageType = "library"
		}
		if simple.Entries[i].Source == "" {
			simple.Entries[i].Source = "manual"
		}
	}
	return "simple", simple.Entries, nil
}

func cleanSPDXParty(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "NOASSERTION" {
		return ""
	}
	s = strings.TrimPrefix(s, "Organization: ")
	s = strings.TrimPrefix(s, "Person: ")
	return strings.TrimSpace(s)
}

// CompareSemVer compares two version strings numerically (major.minor.patch), ignoring leading "v".
func CompareSemVer(a, b string) int {
	pa := parseSemVerParts(a)
	pb := parseSemVerParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	return strings.Compare(strings.TrimPrefix(strings.ToLower(a), "v"), strings.TrimPrefix(strings.ToLower(b), "v"))
}

func parseSemVerParts(v string) [3]int {
	cleaned := strings.TrimPrefix(strings.TrimSpace(strings.ToLower(v)), "v")
	if idx := strings.IndexAny(cleaned, "-+"); idx >= 0 {
		cleaned = cleaned[:idx]
	}
	parts := strings.Split(cleaned, ".")
	var out [3]int
	for i := 0; i < 3 && i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err == nil {
			out[i] = n
		}
	}
	return out
}

// MatchVersion evaluates a version string against an operator (eq, neq, prefix, contains, lt, lte, gt, gte).
func MatchVersion(actual, op, expected string) bool {
	a := strings.TrimSpace(actual)
	e := strings.TrimSpace(expected)
	switch strings.ToLower(op) {
	case "", "eq":
		return strings.EqualFold(strings.TrimPrefix(a, "v"), strings.TrimPrefix(e, "v"))
	case "neq":
		return !strings.EqualFold(strings.TrimPrefix(a, "v"), strings.TrimPrefix(e, "v"))
	case "prefix":
		return strings.HasPrefix(strings.ToLower(strings.TrimPrefix(a, "v")), strings.ToLower(strings.TrimPrefix(e, "v")))
	case "contains":
		return strings.Contains(strings.ToLower(a), strings.ToLower(e))
	case "not_contains":
		return !strings.Contains(strings.ToLower(a), strings.ToLower(e))
	case "lt":
		return a != "" && CompareSemVer(a, e) < 0
	case "lte":
		return a != "" && CompareSemVer(a, e) <= 0
	case "gt":
		return a != "" && CompareSemVer(a, e) > 0
	case "gte":
		return a != "" && CompareSemVer(a, e) >= 0
	default:
		return strings.EqualFold(a, e)
	}
}

// HasBOMRules returns true if any rule in the AdvancedFilter targets a bom:* field.
func HasBOMRules(f domain.AdvancedFilter) bool {
	for _, r := range f.Rules {
		if strings.HasPrefix(r.Field, "bom:") {
			return true
		}
	}
	return false
}

// MatchesFilterWithBOM evaluates an AdvancedFilter including bom:* rules with rolled-up BOM entries.
func MatchesFilterWithBOM(c domain.Component, f domain.AdvancedFilter, bomEntries []domain.BOMEntry) bool {
	if len(f.Rules) == 0 {
		return true
	}
	isOr := strings.EqualFold(f.Combinator, "OR")
	for _, rule := range f.Rules {
		var matched bool
		if strings.HasPrefix(rule.Field, "bom:") {
			matched = evalBOMRule(bomEntries, rule)
		} else {
			matched = evalRule(c, rule)
		}
		if isOr && matched {
			return true
		}
		if !isOr && !matched {
			return false
		}
	}
	return !isOr
}

func evalBOMRule(entries []domain.BOMEntry, rule domain.FilterRule) bool {
	op := strings.ToLower(rule.Operator)
	if op == "is_empty" {
		return len(entries) == 0
	}
	if op == "is_not_empty" {
		return len(entries) > 0
	}

	switch rule.Field {
	case "bom:package":
		// Correlated match on a SINGLE BOM entry: { name, version_op?, version?, vendor? }
		m, ok := rule.Value.(map[string]any)
		if !ok {
			// Fallback string format "name@version"
			raw := strings.TrimSpace(fmt.Sprintf("%v", rule.Value))
			name, ver, hasVer := strings.Cut(raw, "@")
			m = map[string]any{"name": name}
			if hasVer {
				m["version"] = ver
				m["version_op"] = "eq"
			}
		}
		wantName := strings.ToLower(strings.TrimSpace(fmt.Sprintf("%v", valueOrEmpty(m["name"]))))
		wantVer := strings.TrimSpace(fmt.Sprintf("%v", valueOrEmpty(m["version"])))
		wantVerOp := strings.TrimSpace(fmt.Sprintf("%v", valueOrEmpty(m["version_op"])))
		if wantVerOp == "" {
			wantVerOp = "eq"
		}
		wantVendor := strings.ToLower(strings.TrimSpace(fmt.Sprintf("%v", valueOrEmpty(m["vendor"]))))

		for _, e := range entries {
			if wantName != "" && !strings.Contains(strings.ToLower(e.Name), wantName) {
				continue
			}
			if wantVendor != "" && !strings.Contains(strings.ToLower(e.Vendor), wantVendor) {
				continue
			}
			if wantVer != "" && !MatchVersion(e.Version, wantVerOp, wantVer) {
				continue
			}
			return true
		}
		return false

	case "bom:name":
		want := strings.ToLower(strings.TrimSpace(fmt.Sprintf("%v", rule.Value)))
		for _, e := range entries {
			if op == "eq" && strings.EqualFold(e.Name, want) {
				return true
			}
			if op == "contains" && strings.Contains(strings.ToLower(e.Name), want) {
				return true
			}
		}
		if op == "neq" || op == "not_contains" {
			for _, e := range entries {
				if (op == "neq" && strings.EqualFold(e.Name, want)) || (op == "not_contains" && strings.Contains(strings.ToLower(e.Name), want)) {
					return false
				}
			}
			return true
		}
		return false

	case "bom:version":
		want := strings.TrimSpace(fmt.Sprintf("%v", rule.Value))
		for _, e := range entries {
			if MatchVersion(e.Version, op, want) {
				return true
			}
		}
		return false

	case "bom:vendor":
		want := strings.ToLower(strings.TrimSpace(fmt.Sprintf("%v", rule.Value)))
		for _, e := range entries {
			if (op == "eq" && strings.EqualFold(e.Vendor, want)) || (op != "eq" && strings.Contains(strings.ToLower(e.Vendor), want)) {
				return true
			}
		}
		return false

	case "bom:license":
		want := strings.ToLower(strings.TrimSpace(fmt.Sprintf("%v", rule.Value)))
		for _, e := range entries {
			if (op == "eq" && strings.EqualFold(e.License, want)) || (op != "eq" && strings.Contains(strings.ToLower(e.License), want)) {
				return true
			}
		}
		return false
	}
	return false
}

func valueOrEmpty(v any) any {
	if v == nil {
		return ""
	}
	return v
}

// CollectRolledUpBOMs gathers direct + descendant BOM entries for every component using BuildHierarchyChildren.
func CollectRolledUpBOMs(
	comps []domain.Component,
	rels []domain.Relation,
	directByComp map[domain.ComponentID][]domain.BOMEntry,
) map[domain.ComponentID][]domain.BOMEntry {
	childrenMap, _ := BuildHierarchyChildren(comps, rels)
	compByID := make(map[domain.ComponentID]domain.Component, len(comps))
	for _, c := range comps {
		compByID[c.ID] = c
	}

	out := make(map[domain.ComponentID][]domain.BOMEntry, len(comps))
	var gather func(id domain.ComponentID, visited map[domain.ComponentID]bool) []domain.BOMEntry
	gather = func(id domain.ComponentID, visited map[domain.ComponentID]bool) []domain.BOMEntry {
		if visited[id] {
			return nil
		}
		visited[id] = true
		list := make([]domain.BOMEntry, 0, len(directByComp[id]))
		cName := compByID[id].Name
		for _, e := range directByComp[id] {
			e.SourceComponentID = id
			e.SourceComponentName = cName
			list = append(list, e)
		}
		for _, kidID := range childrenMap[id] {
			kid := compByID[kidID]
			// Roll up technical child components (Application under Product, SoftwareComponent/MicroComponent under Application)
			if kid.Type == "Application" || kid.Type == "SoftwareComponent" || kid.Type == "MicroComponent" {
				list = append(list, gather(kidID, visited)...)
			}
		}
		return list
	}

	for _, c := range comps {
		out[c.ID] = gather(c.ID, map[domain.ComponentID]bool{})
	}
	return out
}
