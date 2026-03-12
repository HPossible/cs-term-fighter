package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeWildCatalogClient struct {
	species []string
	err     error
	calls   int
}

func (f *fakeWildCatalogClient) ListWildSpecies(_ context.Context) ([]string, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return append([]string(nil), f.species...), nil
}

func TestResolveWildSpeciesForStartup_EnvOverride(t *testing.T) {
	client := &fakeWildCatalogClient{
		species: []string{"React"},
	}

	species, source, err := resolveWildSpeciesForStartup(
		context.Background(),
		[]string{"Python", "python", "React"},
		client,
		[]string{"Fallback"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if source != "env override" {
		t.Fatalf("expected env override source, got %q", source)
	}
	if len(species) != 2 || species[0] != "Python" || species[1] != "React" {
		t.Fatalf("unexpected env species normalization: %#v", species)
	}
	if client.calls != 0 {
		t.Fatalf("expected backend client not to be called, got %d", client.calls)
	}
}

func TestResolveWildSpeciesForStartup_BackendCatalogPreferred(t *testing.T) {
	client := &fakeWildCatalogClient{
		species: []string{"React", "Claude"},
	}
	species, source, err := resolveWildSpeciesForStartup(
		context.Background(),
		nil,
		client,
		[]string{"Fallback"},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if source != "backend db catalog" {
		t.Fatalf("expected backend db catalog source, got %q", source)
	}
	if len(species) != 2 || species[0] != "React" || species[1] != "Claude" {
		t.Fatalf("unexpected backend species list: %#v", species)
	}
	if client.calls != 1 {
		t.Fatalf("expected one backend call, got %d", client.calls)
	}
}

func TestResolveWildSpeciesForStartup_FallbackOnBackendFailure(t *testing.T) {
	client := &fakeWildCatalogClient{
		err: errors.New("backend unavailable"),
	}
	species, source, err := resolveWildSpeciesForStartup(
		context.Background(),
		nil,
		client,
		[]string{"Fallback", "fallback", "React"},
	)
	if err == nil {
		t.Fatal("expected backend error to be returned for visibility")
	}
	if source != "encounters.txt fallback" {
		t.Fatalf("expected fallback source, got %q", source)
	}
	if len(species) != 2 || species[0] != "Fallback" || species[1] != "React" {
		t.Fatalf("unexpected fallback species list: %#v", species)
	}
}

func TestHTTPWildCatalogClient_ListWildSpecies(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/internal/wild-terms" {
			t.Fatalf("unexpected path %q", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"terms": []map[string]any{
				{"termKey": "react", "name": "React", "rarity": "COMMON"},
				{"termKey": "python", "name": "Python", "rarity": "RARE"},
				{"termKey": "python", "name": "Python", "rarity": "RARE"},
				{"termKey": "claude", "name": "", "rarity": "LEGENDARY"},
			},
		})
	}))
	defer server.Close()

	client := newHTTPWildCatalogClient(server.URL)
	species, err := client.ListWildSpecies(context.Background())
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if len(species) != 3 || species[0] != "React" || species[1] != "Python" || species[2] != "claude" {
		t.Fatalf("unexpected species payload: %#v", species)
	}
}
