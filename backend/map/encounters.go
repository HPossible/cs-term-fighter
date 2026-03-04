package gamemap

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const defaultEncounterAssetPath = "assets/encounters.txt"

var defaultEncounterAssetCandidates = []string{
	defaultEncounterAssetPath,
	filepath.Join("..", defaultEncounterAssetPath),
	filepath.Join("..", "..", defaultEncounterAssetPath),
}

// EncounterTemplate represents one encounterable monster archetype loaded from assets.
type EncounterTemplate struct {
	Name  string
	Level int
	MaxHP int
	Power int
	Moves []string
}

func loadDefaultEncountersAndSpecies() ([]EncounterTemplate, []string) {
	templates := loadDefaultEncounterTemplates()
	return templates, speciesFromEncounterTemplates(templates)
}

func loadDefaultEncounterTemplates() []EncounterTemplate {
	for _, path := range defaultEncounterAssetCandidates {
		templates, err := loadEncounterTemplatesFromFile(path)
		if err == nil && len(templates) > 0 {
			return templates
		}
	}
	return nil
}

// loadEncounterTemplatesFromFile parses one encounter per non-empty, non-comment line and
// returns []EncounterTemplate (list of EncounterTemplate) in file order:
// EncounterTemplate type: {Name string, Level int, MaxHP int, Power int, Moves []string}.
func loadEncounterTemplatesFromFile(path string) ([]EncounterTemplate, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	templates, err := parseEncounterTemplates(string(data))
	if err != nil {
		return nil, fmt.Errorf("parse encounters file %q: %w", path, err)
	}
	return templates, nil
}

func parseEncounterTemplates(raw string) ([]EncounterTemplate, error) {
	scanner := bufio.NewScanner(strings.NewReader(raw))
	out := make([]EncounterTemplate, 0, 32)
	lineNo := 0

	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		parts := strings.SplitN(line, ",", 5)
		if len(parts) != 5 {
			return nil, fmt.Errorf("line %d: expected 5 fields (name,level,max_hp,power,moves)", lineNo)
		}

		name := strings.TrimSpace(parts[0])
		if name == "" {
			return nil, fmt.Errorf("line %d: name is required", lineNo)
		}

		level, err := parseEncounterPositiveInt(parts[1], "level", lineNo)
		if err != nil {
			return nil, err
		}
		maxHP, err := parseEncounterPositiveInt(parts[2], "max_hp", lineNo)
		if err != nil {
			return nil, err
		}
		power, err := parseEncounterPositiveInt(parts[3], "power", lineNo)
		if err != nil {
			return nil, err
		}

		moves := parseEncounterMoves(parts[4])
		if len(moves) == 0 {
			return nil, fmt.Errorf("line %d: at least one move is required", lineNo)
		}

		out = append(out, EncounterTemplate{
			Name:  name,
			Level: level,
			MaxHP: maxHP,
			Power: power,
			Moves: moves,
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("no encounters found")
	}
	return out, nil
}

func parseEncounterPositiveInt(raw, field string, lineNo int) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, fmt.Errorf("line %d: invalid %s", lineNo, field)
	}
	if value <= 0 {
		return 0, fmt.Errorf("line %d: %s must be > 0", lineNo, field)
	}
	return value, nil
}

func parseEncounterMoves(raw string) []string {
	parts := strings.Split(raw, "|")
	moves := make([]string, 0, len(parts))
	for _, part := range parts {
		move := strings.TrimSpace(part)
		if move == "" {
			continue
		}
		moves = append(moves, move)
	}
	return moves
}

func speciesFromEncounterTemplates(templates []EncounterTemplate) []string {
	if len(templates) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(templates))
	species := make([]string, 0, len(templates))
	for _, template := range templates {
		name := strings.TrimSpace(template.Name)
		if name == "" {
			continue
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		species = append(species, name)
	}
	return species
}
