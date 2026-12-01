package timeline

import (
	"errors"
	"slices"
	"testing"
)

func TestAttackClassificationResolution(t *testing.T) {
	values, err := ResolveAttackTechniques([]string{
		"T1059.001",
		"T1566",
	})

	if err != nil {
		t.Fatal(err)
	}

	if len(values) != 2 ||
		values[0].Name != "PowerShell" ||
		values[1].Name != "Phishing" ||
		values[0].CatalogVersion != "20.1" {
		t.Fatal("incorrect classification resolution")
	}

	if err := ValidateAttackTechniques(values); err != nil {
		t.Fatal(err)
	}
}

func TestAttackClassificationInvalidIDs(t *testing.T) {
	cases := [][]string{
		{"T9999.999"},
		{"T1059", "T1059"},
		{"t1059"},
		{"T1059 "},
		{"../T1059"},
		make([]string, MaxAttackTechniquesPerEvent+1),
	}

	for _, input := range cases {
		if _, err := ResolveAttackTechniques(input); !errors.Is(err, ErrInvalidAttackTechnique) {
			t.Errorf("invalid classification accepted: %v", input)
		}
	}
}

func TestAttackClassificationEmptySemantics(t *testing.T) {
	omitted, err := ResolveAttackTechniques(nil)

	if err != nil || omitted != nil {
		t.Fatal("omitted classifications not preserved")
	}

	empty, err := ResolveAttackTechniques([]string{})

	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatal("explicit empty classifications not preserved")
	}
}

func TestAttackClassificationSnapshot(t *testing.T) {
	historical := []AttackTechnique{
		{
			ID:             "T1059.001",
			Name:           "Historical technique name",
			CatalogVersion: "19.1",
		},
	}

	if err := ValidateAttackTechniques(historical); err != nil {
		t.Fatal("historical snapshot rejected", err)
	}

	modified := cloneAttackTechniques(historical)

	if !slices.Equal(modified, historical) {
		t.Fatal("snapshot cloning failed")
	}

	modified[0].Name = "Modified"

	if historical[0].Name != "Historical technique name" {
		t.Fatal("snapshot exposes shared storage")
	}

	modified[0].CatalogVersion = "20.1"

	if err := ValidateAttackTechniques(modified); !errors.Is(err, ErrInvalidAttackTechnique) {
		t.Fatal("incorrect current catalog name accepted")
	}
}

func TestAttackClassificationDuplicateSnapshots(t *testing.T) {
	values, err := ResolveAttackTechniques(
		[]string{"T1059"},
	)

	if err != nil {
		t.Fatal(err)
	}

	values = append(values, values[0])

	if err := ValidateAttackTechniques(values); !errors.Is(err, ErrInvalidAttackTechnique) {
		t.Fatal("duplicate classification accepted")
	}
}
