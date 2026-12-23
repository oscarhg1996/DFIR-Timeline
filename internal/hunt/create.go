package hunt

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"
)

type CreateInput struct {
	Title        string
	CaseNumber   string
	Objective    string
	Scope        string
	Investigator string
}

func generateID() (string, error) {
	var value [16]byte

	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}

	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80

	encoded := hex.EncodeToString(value[:])

	return encoded[:8] + "-" +
		encoded[8:12] + "-" +
		encoded[12:16] + "-" +
		encoded[16:20] + "-" +
		encoded[20:], nil
}

func New(input CreateInput) (Hunt, error) {
	id, err := generateID()

	if err != nil {
		return Hunt{}, err
	}

	now := time.Now().UTC()

	record := Hunt{
		SchemaVersion: SchemaVersion,
		ID:            id,
		Revision:      1,
		Metadata: Metadata{
			Title:        strings.TrimSpace(input.Title),
			CaseNumber:   strings.TrimSpace(input.CaseNumber),
			Objective:    input.Objective,
			Scope:        input.Scope,
			Investigator: strings.TrimSpace(input.Investigator),
			Status:       StatusOpen,
		},
		Intelligence: Intelligence{
			ThreatActors:    []string{},
			Malware:         []string{},
			Vulnerabilities: []string{},
			Sources:         []Source{},
			IOCs:            []Indicator{},
			IOAs:            []Behavior{},
			TTPs:            []Technique{},
			Mitigations:     []Mitigation{},
		},
		Activities: []Activity{},
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	if err := record.Validate(); err != nil {
		return Hunt{}, err
	}

	return record, nil
}
