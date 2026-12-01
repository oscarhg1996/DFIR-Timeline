package timeline

import (
	"errors"
	"regexp"
	"slices"

	"github.com/oscarhg1996/DFIR-Timeline/internal/attack"
)

const MaxAttackTechniquesPerEvent = 20

var ErrInvalidAttackTechnique = errors.New(
	"invalid ATT&CK classification",
)

var attackVersionPattern = regexp.MustCompile(
	`^[0-9]{1,4}\.[0-9]{1,4}$`,
)

type AttackTechnique struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	CatalogVersion string `json:"catalog_version"`
}

// ResolveAttackTechniques resolves investigator-selected IDs
// against the embedded catalog. Names are not client-controlled.
func ResolveAttackTechniques(
	identifiers []string,
) ([]AttackTechnique, error) {
	if identifiers == nil {
		return nil, nil
	}

	if len(identifiers) > MaxAttackTechniquesPerEvent {
		return nil, ErrInvalidAttackTechnique
	}

	result := make([]AttackTechnique, 0, len(identifiers))
	seen := make(map[string]bool)

	for _, id := range identifiers {
		if seen[id] {
			return nil, ErrInvalidAttackTechnique
		}

		technique, found := attack.Lookup(id)

		if !found {
			return nil, ErrInvalidAttackTechnique
		}

		result = append(result, AttackTechnique{
			ID:             technique.ID,
			Name:           technique.Name,
			CatalogVersion: attack.CatalogVersion,
		})

		seen[id] = true
	}

	return result, nil
}

// ValidateAttackTechniques validates historical snapshots
// independently of future catalog availability.
func ValidateAttackTechniques(
	values []AttackTechnique,
) error {
	if len(values) > MaxAttackTechniquesPerEvent {
		return ErrInvalidAttackTechnique
	}

	seen := make(map[string]bool)

	for _, value := range values {
		if !attack.ValidID(value.ID) ||
			!attack.ValidName(value.Name) ||
			!attackVersionPattern.MatchString(
				value.CatalogVersion,
			) ||
			seen[value.ID] {
			return ErrInvalidAttackTechnique
		}

		if value.CatalogVersion == attack.CatalogVersion {
			technique, found := attack.Lookup(value.ID)

			if !found || technique.Name != value.Name {
				return ErrInvalidAttackTechnique
			}
		}

		seen[value.ID] = true
	}

	return nil
}

func cloneAttackTechniques(
	values []AttackTechnique,
) []AttackTechnique {
	if len(values) == 0 {
		return nil
	}

	return slices.Clone(values)
}
