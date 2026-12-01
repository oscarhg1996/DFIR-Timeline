package attack

import (
	"slices"
	"strings"
	"testing"
)

func TestEmbeddedCatalog(t *testing.T) {
	catalog, err := Load()

	if err != nil {
		t.Fatal(err)
	}

	if catalog.Version != CatalogVersion {
		t.Fatal("unexpected catalog version")
	}

	t.Logf(
		"Enterprise ATT&CK %s: %d techniques",
		catalog.Version,
		len(catalog.Techniques),
	)

	if !strings.Contains(License(), "MITRE") {
		t.Fatal("MITRE license missing")
	}
}

func TestTechniqueLookup(t *testing.T) {
	cases := map[string]string{
		"T1059":     "Command and Scripting Interpreter",
		"T1059.001": "PowerShell",
		"T1059.003": "Windows Command Shell",
	}

	for id, expected := range cases {
		technique, found := Lookup(id)

		if !found || technique.Name != expected {
			t.Fatalf("unexpected technique: %s", id)
		}

		if !slices.Contains(
			technique.Tactics, "execution",
		) {
			t.Fatalf("execution tactic missing: %s", id)
		}
	}
}

func TestInvalidTechniqueLookup(t *testing.T) {
	for _, id := range []string{
		"",
		"T9999.999",
		"../T1059",
		"t1059",
		"T1059 ",
		"T1059.1",
	} {
		if _, found := Lookup(id); found {
			t.Errorf("invalid lookup accepted: %q", id)
		}
	}
}

func TestCatalogIsolation(t *testing.T) {
	catalog, err := Load()

	if err != nil {
		t.Fatal(err)
	}

	original := catalog.Techniques[0]

	expectedTactic := original.Tactics[0]

	catalog.Techniques[0].Name = "Modified"
	catalog.Techniques[0].Tactics[0] = "modified"

	stored, found := Lookup(original.ID)

	if !found ||
		stored.Name != original.Name ||
		stored.Tactics[0] != expectedTactic {
		t.Fatal("catalog exposes mutable internal storage")
	}

	stored.Tactics[0] = "modified again"

	reloaded, found := Lookup(original.ID)

	if !found ||
		reloaded.Tactics[0] != expectedTactic {
		t.Fatal("lookup exposes mutable internal storage")
	}
}
