package hunt

import (
	"slices"
	"strings"
)

func mergeText(existing, incoming string) string {
	if strings.TrimSpace(incoming) == "" {
		return existing
	}

	if strings.TrimSpace(existing) == "" {
		return incoming
	}

	if strings.Contains(
		"\n\n"+existing+"\n\n",
		"\n\n"+incoming+"\n\n",
	) {
		return existing
	}

	return existing + "\n\n" + incoming
}

func mergeStrings(existing, incoming []string) []string {
	result := slices.Clone(existing)

	for _, value := range incoming {
		if !slices.Contains(result, value) {
			result = append(result, value)
		}
	}

	return result
}

func remapReferences(
	references []string,
	mapping map[string]string,
) []string {
	result := make([]string, 0, len(references))

	for _, reference := range references {
		if mapped, ok := mapping[reference]; ok {
			if !slices.Contains(result, mapped) {
				result = append(result, mapped)
			}
		}
	}

	return result
}

func mergeEntries[T any, K comparable](
	existing []T,
	incoming []T,
	key func(T) K,
	identifier func(*T) *string,
	references func(*T) *[]string,
	combine func(*T, T),
	mapping map[string]string,
) ([]T, error) {
	result := slices.Clone(existing)

	indexes := make(map[K]int)

	for index, entry := range result {
		k := key(entry)

		if _, found := indexes[k]; !found {
			indexes[k] = index
		}
	}

	for _, entry := range incoming {
		refs := references(&entry)

		*refs = remapReferences(*refs, mapping)

		k := key(entry)

		if index, found := indexes[k]; found {
			current := &result[index]

			currentRefs := references(current)

			*currentRefs = mergeStrings(
				*currentRefs,
				*refs,
			)

			if combine != nil {
				combine(current, entry)
			}

			continue
		}

		id, err := generateID()

		if err != nil {
			return nil, err
		}

		*identifier(&entry) = id

		indexes[k] = len(result)
		result = append(result, entry)
	}

	return result, nil
}

// MergeIntelligence combines independently validated intelligence
// without modifying investigation activities or assessments.
func MergeIntelligence(
	existing Intelligence,
	incoming Intelligence,
) (Intelligence, error) {
	if err := existing.Validate(); err != nil {
		return Intelligence{}, err
	}

	if err := incoming.Validate(); err != nil {
		return Intelligence{}, err
	}

	result := existing

	result.Summary = mergeText(
		existing.Summary,
		incoming.Summary,
	)

	result.ThreatActors = mergeStrings(
		existing.ThreatActors,
		incoming.ThreatActors,
	)

	result.Malware = mergeStrings(
		existing.Malware,
		incoming.Malware,
	)

	result.Vulnerabilities = mergeStrings(
		existing.Vulnerabilities,
		incoming.Vulnerabilities,
	)

	result.Sources = slices.Clone(existing.Sources)

	sourceMap := make(map[string]string)

	for _, source := range incoming.Sources {
		originalID := source.ID

		matched := false

		for _, current := range result.Sources {
			if current.URL == source.URL &&
				current.Title == source.Title &&
				current.Publisher == source.Publisher &&
				current.PublishedAt == source.PublishedAt {

				sourceMap[originalID] = current.ID
				matched = true
				break
			}
		}

		if matched {
			continue
		}

		id, err := generateID()

		if err != nil {
			return Intelligence{}, err
		}

		source.ID = id

		sourceMap[originalID] = id

		result.Sources = append(
			result.Sources,
			source,
		)
	}

	var err error

	result.IOCs, err = mergeEntries(
		existing.IOCs,
		incoming.IOCs,
		func(v Indicator) [2]string {
			return [2]string{
				strings.ToLower(strings.TrimSpace(v.Type)),
				v.Value,
			}
		},
		func(v *Indicator) *string {
			return &v.ID
		},
		func(v *Indicator) *[]string {
			return &v.SourceIDs
		},
		func(current *Indicator, incoming Indicator) {
			current.Description = mergeText(
				current.Description,
				incoming.Description,
			)
		},
		sourceMap,
	)

	if err != nil {
		return Intelligence{}, err
	}

	result.IOAs, err = mergeEntries(
		existing.IOAs,
		incoming.IOAs,
		func(v Behavior) [2]string {
			return [2]string{v.Name, v.Description}
		},
		func(v *Behavior) *string {
			return &v.ID
		},
		func(v *Behavior) *[]string {
			return &v.SourceIDs
		},
		nil,
		sourceMap,
	)

	if err != nil {
		return Intelligence{}, err
	}

	result.TTPs, err = mergeEntries(
		existing.TTPs,
		incoming.TTPs,
		func(v Technique) [3]string {
			return [3]string{
				v.TechniqueID,
				v.Name,
				v.Description,
			}
		},
		func(v *Technique) *string {
			return &v.ID
		},
		func(v *Technique) *[]string {
			return &v.SourceIDs
		},
		nil,
		sourceMap,
	)

	if err != nil {
		return Intelligence{}, err
	}

	result.Mitigations, err = mergeEntries(
		existing.Mitigations,
		incoming.Mitigations,
		func(v Mitigation) string {
			return v.Description
		},
		func(v *Mitigation) *string {
			return &v.ID
		},
		func(v *Mitigation) *[]string {
			return &v.SourceIDs
		},
		nil,
		sourceMap,
	)

	if err != nil {
		return Intelligence{}, err
	}

	if err := result.Validate(); err != nil {
		return Intelligence{}, err
	}

	return result, nil
}
