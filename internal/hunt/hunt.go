package hunt

import "time"

const SchemaVersion = 1

type Status string

const (
	StatusOpen       Status = "open"
	StatusInProgress Status = "in_progress"
	StatusOnHold     Status = "on_hold"
	StatusClosed     Status = "closed"
)

type Metadata struct {
	Title        string `json:"title"`
	CaseNumber   string `json:"case_number"`
	Objective    string `json:"objective"`
	Scope        string `json:"scope"`
	Investigator string `json:"investigator"`
	Status       Status `json:"status"`
}

type Source struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Publisher   string `json:"publisher"`
	URL         string `json:"url"`
	PublishedAt string `json:"published_at"`
}

type Indicator struct {
	ID          string   `json:"id"`
	Type        string   `json:"type"`
	Value       string   `json:"value"`
	Description string   `json:"description"`
	SourceIDs   []string `json:"source_ids"`
}

type Behavior struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	SourceIDs   []string `json:"source_ids"`
}

type Technique struct {
	ID          string   `json:"id"`
	TechniqueID string   `json:"technique_id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	SourceIDs   []string `json:"source_ids"`
}

type Mitigation struct {
	ID          string   `json:"id"`
	Description string   `json:"description"`
	SourceIDs   []string `json:"source_ids"`
}

type Intelligence struct {
	Summary         string       `json:"summary"`
	ThreatActors    []string     `json:"threat_actors"`
	Malware         []string     `json:"malware"`
	Vulnerabilities []string     `json:"vulnerabilities"`
	Sources         []Source     `json:"sources"`
	IOCs            []Indicator  `json:"iocs"`
	IOAs            []Behavior   `json:"ioas"`
	TTPs            []Technique  `json:"ttps"`
	Mitigations     []Mitigation `json:"mitigations"`
}

type ActivityStatus string

const (
	ActivityPending    ActivityStatus = "pending"
	ActivityInProgress ActivityStatus = "in_progress"
	ActivityCompleted  ActivityStatus = "completed"
)

type Disposition string

const (
	DispositionNotAssessed   Disposition = "not_assessed"
	DispositionNoMatches     Disposition = "no_matches"
	DispositionBenign        Disposition = "benign"
	DispositionSuspicious    Disposition = "suspicious"
	DispositionMalicious     Disposition = "malicious"
	DispositionInconclusive  Disposition = "inconclusive"
	DispositionVisibilityGap Disposition = "visibility_gap"
	DispositionNotApplicable Disposition = "not_applicable"
)

type Activity struct {
	ID            string         `json:"id"`
	Title         string         `json:"title"`
	Category      string         `json:"category"`
	Platform      string         `json:"platform"`
	Description   string         `json:"description"`
	QueryLanguage string         `json:"query_language"`
	Query         string         `json:"query"`
	Status        ActivityStatus `json:"status"`
	Disposition   Disposition    `json:"disposition"`
	SearchStart   *time.Time     `json:"search_start,omitempty"`
	SearchEnd     *time.Time     `json:"search_end,omitempty"`
	ExecutedAt    *time.Time     `json:"executed_at,omitempty"`
	ResultCount   *uint64        `json:"result_count,omitempty"`
	Evidence      []Evidence     `json:"evidence,omitempty"`
	Findings      string         `json:"findings"`
	Limitations   string         `json:"limitations"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

type Assessment struct {
	ExecutiveSummary string `json:"executive_summary"`
	Conclusion       string `json:"conclusion"`
	Limitations      string `json:"limitations"`
	Recommendations  string `json:"recommendations"`
}

type Hunt struct {
	SchemaVersion int          `json:"schema_version"`
	ID            string       `json:"hunt_id"`
	Revision      uint64       `json:"revision"`
	Metadata      Metadata     `json:"metadata"`
	Intelligence  Intelligence `json:"intelligence"`
	Activities    []Activity   `json:"activities"`
	Assessment    Assessment   `json:"assessment"`
	CreatedAt     time.Time    `json:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at"`
}

func DefaultCategories() []string {
	return []string{
		"WAF",
		"Perimeter",
		"Network",
		"Process",
		"File",
		"Registry",
		"Email",
		"Identity",
		"Cloud",
		"Application",
		"Other",
	}
}
