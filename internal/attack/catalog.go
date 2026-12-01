package attack

import (
	_ "embed"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/oscarhg1996/DFIR-Timeline/internal/strictjson"
)

//go:embed catalog.json
var catalogData []byte

//go:embed LICENSE.txt
var licenseText string

const (
	SchemaVersion  = 1
	CatalogVersion = "20.1"
)

var ErrInvalidCatalog = errors.New(
	"invalid embedded ATT&CK catalog",
)

var techniquePattern = regexp.MustCompile(
	`^T[0-9]{4}(\.[0-9]{3})?$`,
)

var hashPattern = regexp.MustCompile(
	`^[0-9a-f]{64}$`,
)

var tacticPattern = regexp.MustCompile(
	`^[a-z]+(-[a-z]+)*$`,
)

type Technique struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Tactics      []string `json:"tactics"`
	Subtechnique bool     `json:"subtechnique"`
}

type Catalog struct {
	SchemaVersion int         `json:"schema_version"`
	Domain        string      `json:"domain"`
	Version       string      `json:"version"`
	SourceURL     string      `json:"source_url"`
	SourceSHA256  string      `json:"source_sha256"`
	Techniques    []Technique `json:"techniques"`
}

var (
	loadOnce sync.Once
	embedded Catalog
	loadErr  error
)

func ValidID(value string) bool {
	return techniquePattern.MatchString(value)
}

func ValidName(value string) bool {
	if !utf8.ValidString(value) ||
		value == "" ||
		strings.TrimSpace(value) != value ||
		utf8.RuneCountInString(value) > 250 {
		return false
	}

	for _, character := range value {
		if unicode.IsControl(character) ||
			unicode.Is(unicode.Cf, character) ||
			character == unicode.ReplacementChar {
			return false
		}
	}

	return true
}

func validate(catalog Catalog) error {
	const sourceURL = "https://raw.githubusercontent.com/" +
		"mitre-attack/attack-stix-data/master/" +
		"enterprise-attack/enterprise-attack-20.1.json"

	if catalog.SchemaVersion != SchemaVersion ||
		catalog.Domain != "enterprise-attack" ||
		catalog.Version != CatalogVersion ||
		catalog.SourceURL != sourceURL ||
		!hashPattern.MatchString(catalog.SourceSHA256) ||
		len(catalog.Techniques) < 500 ||
		len(catalog.Techniques) > 2000 {
		return ErrInvalidCatalog
	}

	seen := make(map[string]bool)

	previous := ""

	for _, technique := range catalog.Techniques {
		if !ValidID(technique.ID) ||
			!ValidName(technique.Name) ||
			seen[technique.ID] ||
			technique.ID <= previous ||
			technique.Subtechnique !=
				strings.Contains(technique.ID, ".") ||
			len(technique.Tactics) == 0 ||
			len(technique.Tactics) > 32 {
			return ErrInvalidCatalog
		}

		tactics := make(map[string]bool)

		for _, tactic := range technique.Tactics {
			if len(tactic) > 64 ||
				!tacticPattern.MatchString(tactic) ||
				tactics[tactic] {
				return ErrInvalidCatalog
			}

			tactics[tactic] = true
		}

		seen[technique.ID] = true
		previous = technique.ID
	}

	for _, technique := range catalog.Techniques {
		if technique.Subtechnique {
			parent := strings.SplitN(technique.ID, ".", 2)[0]

			if !seen[parent] {
				return ErrInvalidCatalog
			}
		}
	}

	return nil
}

func load() {
	if len(catalogData) == 0 ||
		len(catalogData) > 2*1024*1024 ||
		strictjson.Validate(catalogData) != nil {
		loadErr = ErrInvalidCatalog
		return
	}

	if err := json.Unmarshal(
		catalogData, &embedded,
	); err != nil {
		loadErr = ErrInvalidCatalog
		return
	}

	loadErr = validate(embedded)
}

func cloneTechnique(value Technique) Technique {
	value.Tactics = slices.Clone(value.Tactics)
	return value
}

func Load() (Catalog, error) {
	loadOnce.Do(load)

	if loadErr != nil {
		return Catalog{}, loadErr
	}

	result := embedded

	result.Techniques = make(
		[]Technique, len(embedded.Techniques),
	)

	for i, technique := range embedded.Techniques {
		result.Techniques[i] = cloneTechnique(technique)
	}

	return result, nil
}

func Lookup(id string) (Technique, bool) {
	loadOnce.Do(load)

	if loadErr != nil || !ValidID(id) {
		return Technique{}, false
	}

	index, found := slices.BinarySearchFunc(
		embedded.Techniques,
		id,
		func(technique Technique, id string) int {
			return strings.Compare(technique.ID, id)
		},
	)

	if !found {
		return Technique{}, false
	}

	return cloneTechnique(
		embedded.Techniques[index],
	), true
}

func License() string {
	return licenseText
}
