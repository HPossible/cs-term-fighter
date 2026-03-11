package worldclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cs-term-fighter/backend/internal/battle"
)

type Client struct {
	baseURL    *url.URL
	httpClient *http.Client
}

type encounterResponse struct {
	ID        string `json:"id"`
	Species   string `json:"species"`
	Level     int    `json:"level"`
	PowerSeed int    `json:"powerSeed"`
	ImageURL  string `json:"imageUrl"`
}

func New(rawURL string) (*Client, error) {
	if strings.TrimSpace(rawURL) == "" {
		return nil, fmt.Errorf("WORLD_SERVER_URL is required")
	}
	parsed, err := url.Parse(strings.TrimRight(rawURL, "/"))
	if err != nil {
		return nil, fmt.Errorf("invalid WORLD_SERVER_URL: %w", err)
	}
	return &Client{
		baseURL: parsed,
		httpClient: &http.Client{
			Timeout: 3 * time.Second,
		},
	}, nil
}

func (c *Client) GetEncounter(ctx context.Context, encounterID string) (battle.WildEncounter, error) {
	if strings.TrimSpace(encounterID) == "" {
		return battle.WildEncounter{}, battle.NewError(http.StatusBadRequest, "encounterId is required")
	}
	ref := &url.URL{Path: "/api/encounters/" + url.PathEscape(encounterID)}
	endpoint := c.baseURL.ResolveReference(ref)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return battle.WildEncounter{}, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return battle.WildEncounter{}, battle.NewError(http.StatusBadGateway, "failed to reach world server")
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return battle.WildEncounter{}, battle.NewError(http.StatusNotFound, "encounter not found")
	}
	if resp.StatusCode != http.StatusOK {
		return battle.WildEncounter{}, battle.NewError(http.StatusBadGateway, "world server failed to validate encounter")
	}

	var payload encounterResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return battle.WildEncounter{}, battle.NewError(http.StatusBadGateway, "invalid encounter payload from world server")
	}

	return battle.WildEncounter{
		ID:      payload.ID,
		Species: payload.Species,
		Level:   payload.Level,
	}, nil
}
