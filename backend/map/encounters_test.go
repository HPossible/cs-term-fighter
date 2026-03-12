package gamemap

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadEncounterTemplatesFromFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "encounters.txt")
	writeTextFile(t, path, `
# name,level,max_hp,power,moves
Python,12,45,31,Indent Strike|Snake Coil|Lambda Pulse
Git,18,60,47,Branch Slash|Rebase Wave|Cherry-Pick
`)

	templates, err := loadEncounterTemplatesFromFile(path)
	if err != nil {
		t.Fatalf("load encounter templates: %v", err)
	}
	if len(templates) != 2 {
		t.Fatalf("expected 2 templates, got %d", len(templates))
	}

	first := templates[0]
	if first.Name != "Python" || first.Level != 12 || first.MaxHP != 45 || first.Power != 31 {
		t.Fatalf("unexpected first template: %+v", first)
	}
	if len(first.Moves) != 3 || first.Moves[0] != "Indent Strike" {
		t.Fatalf("unexpected first moves: %+v", first.Moves)
	}
}

func TestLoadEncounterTemplatesFromFile_NameOnlyFallback(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "encounters.txt")
	writeTextFile(t, path, `
# species-only fallback
Python
React
`)

	templates, err := loadEncounterTemplatesFromFile(path)
	if err != nil {
		t.Fatalf("load encounter templates: %v", err)
	}
	if len(templates) != 2 {
		t.Fatalf("expected 2 templates, got %d", len(templates))
	}
	if templates[0].Name != "Python" || templates[1].Name != "React" {
		t.Fatalf("unexpected names: %+v", templates)
	}
	if templates[0].Level != 1 || templates[0].MaxHP != 1 || templates[0].Power != 1 {
		t.Fatalf("unexpected defaults for name-only fallback: %+v", templates[0])
	}
	if len(templates[0].Moves) != 1 || templates[0].Moves[0] == "" {
		t.Fatalf("expected default fallback move, got %+v", templates[0].Moves)
	}
}

func TestDynamicMap_EncountersReturnsCopy(t *testing.T) {
	t.Parallel()

	m := NewDynamicMap(time.Now())
	if len(m.encounters) == 0 {
		m.encounters = []EncounterTemplate{
			{Name: "Fallback", Level: 5, MaxHP: 20, Power: 10, Moves: []string{"Hit"}},
		}
	}

	got := m.Encounters()
	if len(got) == 0 {
		t.Fatal("expected encounters")
	}

	got[0].Name = "Mutated"
	got[0].Moves[0] = "Mutated Move"

	if m.encounters[0].Name == "Mutated" {
		t.Fatal("encounter name should be copied")
	}
	if m.encounters[0].Moves[0] == "Mutated Move" {
		t.Fatal("encounter moves should be deep-copied")
	}
}

func writeTextFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write file %s: %v", path, err)
	}
}
