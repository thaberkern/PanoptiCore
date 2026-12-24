package domain

import "time"

// Technology risk and end of support (SPEC-0026). The rows match the tables of migration 0017.

// TechLevel is the risk of a technology or an asset.
type TechLevel string

const (
	TechHigh    TechLevel = "high"
	TechMedium  TechLevel = "medium"
	TechLow     TechLevel = "low"
	TechUnknown TechLevel = "unknown"
)

// Rank orders levels by urgency. Unknown never outranks a known level.
func (l TechLevel) Rank() int {
	switch l {
	case TechHigh:
		return 3
	case TechMedium:
		return 2
	case TechLow:
		return 1
	default:
		return 0
	}
}

// SupportDate is a day (2027-06-30), "ended", "supported" or empty for unknown.
type SupportDate string

const (
	SupportEnded     SupportDate = "ended"
	SupportContinues SupportDate = "supported"
)

// EndsBy reports whether support has ended on a day at the latest. Unknown dates count as not ended.
func (d SupportDate) EndsBy(day string) bool {
	return d == SupportEnded || isDay(string(d)) && string(d) <= day
}

const (
	TechSourceCatalog = "catalog"
	TechSourceCustom  = "custom"
)

type TechProduct struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Vendor   string   `json:"vendor"`
	Category string   `json:"category"`
	Link     string   `json:"link"`
	Aliases  []string `json:"aliases"`
	PURLs    []string `json:"purls"`
	Source   string   `json:"source"`
}

func (TechProduct) Table() (string, []string) { return "tech_products", []string{"id"} }

type TechCycle struct {
	ProductID       string      `json:"product_id"`
	Cycle           string      `json:"cycle"`
	Source          string      `json:"source"`
	ReleasedOn      string      `json:"released_on"`
	ActiveSupport   SupportDate `json:"active_support"`
	SecuritySupport SupportDate `json:"security_support"`
	ExtendedSupport SupportDate `json:"extended_support"`
	LatestVersion   string      `json:"latest_version"`
	Note            string      `json:"note"`
}

func (TechCycle) Table() (string, []string) {
	return "tech_cycles", []string{"product_id", "cycle", "source"}
}

// TechAssignment connects all BOM entries with the same name, vendor and type to a product.
type TechAssignment struct {
	Name        string    `json:"name"`
	Vendor      string    `json:"vendor"`
	PackageType string    `json:"package_type"`
	ProductID   *string   `json:"product_id"` // nil: not relevant
	CreatedBy   string    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
}

func (TechAssignment) Table() (string, []string) {
	return "tech_assignments", []string{"name", "vendor", "package_type"}
}

// TechCause names the entry that determines the level of an asset.
type TechCause struct {
	Kind          string      `json:"kind"` // support | vulnerability
	ComponentID   ComponentID `json:"component_id"`
	ComponentName string      `json:"component_name"`
	Path          []string    `json:"path"`
	Package       string      `json:"package"`
	Version       string      `json:"version"`
	ProductID     string      `json:"product_id"`
	Product       string      `json:"product"`
	Cycle         string      `json:"cycle"`
	SupportEnd    SupportDate `json:"support_end,omitempty"`
	Vulnerability string      `json:"vulnerability,omitempty"`
}

// TechRisk is the calculated risk of an asset.
type TechRisk struct {
	ComponentID  ComponentID `json:"component_id"`
	Level        TechLevel   `json:"level"`
	Accepted     bool        `json:"accepted"`
	UnknownCount int         `json:"unknown_count"`
	// SupportEnd is the earliest end of support among the used technologies.
	SupportEnd   SupportDate `json:"support_end"`
	Products     []string    `json:"products"`
	Cause        *TechCause  `json:"cause"`
	NextChangeOn string      `json:"next_change_on"`
	CalculatedAt time.Time   `json:"calculated_at"`
}

func (TechRisk) Table() (string, []string) { return "tech_risks", []string{"component_id"} }

type TechAcceptance struct {
	ID          string      `json:"id"`
	ComponentID ComponentID `json:"component_id"`
	ProductID   string      `json:"product_id"`
	Cycle       string      `json:"cycle"`
	Reason      string      `json:"reason"`
	ValidUntil  string      `json:"valid_until"`
	CreatedBy   string      `json:"created_by"`
	CreatedAt   time.Time   `json:"created_at"`
}

func (TechAcceptance) Table() (string, []string) { return "tech_risk_acceptances", []string{"id"} }

const (
	TechSourceEndOfLife = "endoflife"
	TechSourceOSV       = "osv"
)

type TechSource struct {
	Key               string     `json:"key"`
	Enabled           bool       `json:"enabled"`
	LastAttemptAt     *time.Time `json:"last_attempt_at"`
	LastSuccessAt     *time.Time `json:"last_success_at"`
	LastError         string     `json:"last_error"`
	NeedsConfirmation bool       `json:"needs_confirmation"`
	CatalogHash       string     `json:"catalog_hash"`
	Entries           int        `json:"entries"`
}

func (TechSource) Table() (string, []string) { return "tech_sources", []string{"key"} }

type TechSettings struct {
	ID           string `json:"id"`
	MediumMonths int    `json:"medium_months"`
}

func (TechSettings) Table() (string, []string) { return "tech_settings", []string{"id"} }

// Vulnerability is a known finding for a package version.
type Vulnerability struct {
	ID        string   `json:"id"`
	Aliases   []string `json:"aliases"`
	Severity  string   `json:"severity"` // critical | high | medium | low | unknown
	Summary   string   `json:"summary"`
	FixedIn   string   `json:"fixed_in"`
	Modified  string   `json:"modified"`
	FirstSeen string   `json:"first_seen"`
}

type PackageVulnerabilities struct {
	Package   string          `json:"package"`
	CheckedAt time.Time       `json:"checked_at"`
	Findings  []Vulnerability `json:"findings"`
}

func (PackageVulnerabilities) Table() (string, []string) {
	return "bom_vulnerabilities", []string{"package"}
}

// Problem is an error with its own code for the API.
type Problem struct {
	Kind    error
	Code    string
	Message string
}

func (p *Problem) Error() string { return p.Message }
func (p *Problem) Unwrap() error { return p.Kind }
