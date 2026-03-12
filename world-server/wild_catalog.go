package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const wildCatalogFetchTimeout = 4 * time.Second

type wildCatalogClient interface {
	ListWildSpecies(ctx context.Context) ([]string, error)
}

type httpWildCatalogClient struct {
	baseURL string
	client  *http.Client
}

type wildCatalogTermPayload struct {
	TermKey string `json:"termKey"`
	Name    string `json:"name"`
	Rarity  string `json:"rarity"`
}

func newHTTPWildCatalogClient(baseURL string) wildCatalogClient {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		baseURL = defaultBattleAPIBaseURL
	}
	return &httpWildCatalogClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		client: &http.Client{
			Timeout: wildCatalogFetchTimeout,
		},
	}
}

func (c *httpWildCatalogClient) ListWildSpecies(ctx context.Context) ([]string, error) {
	if c == nil {
		return nil, errors.New("wild catalog client is nil")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/internal/wild-terms", nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var errPayload struct {
			Error string `json:"error"`
		}
		if unmarshalErr := json.Unmarshal(body, &errPayload); unmarshalErr == nil && strings.TrimSpace(errPayload.Error) != "" {
			return nil, errors.New(errPayload.Error)
		}
		return nil, fmt.Errorf("wild catalog fetch failed with status %d", resp.StatusCode)
	}

	var payload struct {
		Terms []wildCatalogTermPayload `json:"terms"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode wild catalog payload: %w", err)
	}

	rawSpecies := make([]string, 0, len(payload.Terms))
	for _, term := range payload.Terms {
		name := strings.TrimSpace(term.Name)
		if name == "" {
			name = strings.TrimSpace(term.TermKey)
		}
		if name == "" {
			continue
		}
		rawSpecies = append(rawSpecies, name)
	}
	return normalizeSpeciesList(rawSpecies), nil
}

func normalizeSpeciesList(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, value := range raw {
		item := strings.TrimSpace(value)
		if item == "" {
			continue
		}
		key := strings.ToLower(item)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, item)
	}
	return out
}

func resolveWildSpeciesForStartup(
	ctx context.Context,
	envSpecies []string,
	backendClient wildCatalogClient,
	fallbackSpecies []string,
) ([]string, string, error) {
	normalizedEnv := normalizeSpeciesList(envSpecies)
	if len(normalizedEnv) > 0 {
		return normalizedEnv, "env override", nil
	}

	var backendErr error
	if backendClient != nil {
		backendSpecies, err := backendClient.ListWildSpecies(ctx)
		if err != nil {
			backendErr = err
		} else if len(backendSpecies) > 0 {
			return backendSpecies, "backend db catalog", nil
		} else {
			backendErr = errors.New("backend db catalog returned empty species list")
		}
	} else {
		backendErr = errors.New("backend db catalog client is unavailable")
	}

	normalizedFallback := normalizeSpeciesList(fallbackSpecies)
	if len(normalizedFallback) > 0 {
		return normalizedFallback, "encounters.txt fallback", backendErr
	}

	if backendErr != nil {
		return nil, "none", backendErr
	}
	return nil, "none", errors.New("no wild species available from any source")
}
