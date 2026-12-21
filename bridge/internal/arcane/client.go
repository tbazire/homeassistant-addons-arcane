// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 Tommy Bazire

// Package arcane is a minimal READ-ONLY client for Arcane's REST API.
// It only ever performs GET requests: the bridge must never mutate Arcane
// state (no scan triggers, no container actions). Authentication uses the
// X-Api-Key header; the recommended key belongs to a dedicated Monitor
// user, which upstream scopes to environments:list/read plus
// vulnerabilities:list/read — nothing else.
package arcane

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client talks to a single Arcane manager over loopback.
type Client struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

// New builds a client with a bounded timeout: a hung API must never hang
// the bridge.
func New(baseURL, apiKey string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		APIKey:  apiKey,
		HTTP:    &http.Client{Timeout: 20 * time.Second},
	}
}

// apiResponse mirrors Arcane's ApiResponse envelope. Unknown fields are
// ignored on purpose: the bridge only reads what it publishes.
type apiResponse[T any] struct {
	Data    T    `json:"data"`
	Success bool `json:"success"`
}

// Environment is the subset of the environment record the bridge needs.
type Environment struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Enabled bool   `json:"enabled"`
	Hidden  bool   `json:"hidden"`
}

// SeveritySummary mirrors upstream VulnerabilitySeveritySummary.
type SeveritySummary struct {
	Critical int `json:"critical"`
	High     int `json:"high"`
	Medium   int `json:"medium"`
	Low      int `json:"low"`
	Unknown  int `json:"unknown"`
	Total    int `json:"total"`
}

// EnvSummary mirrors upstream EnvironmentVulnerabilitySummary.
type EnvSummary struct {
	Summary         *SeveritySummary `json:"summary"`
	TotalImages     int              `json:"totalImages"`
	ScannedImages   int              `json:"scannedImages"`
	ActionableCount int              `json:"actionableCount"` // critical+high, not ignored
}

// Environments lists the active (enabled, not hidden) environments —
// the local one ("0") included; whether it actually answers is decided
// by Arcane at request time (the add-on's opt-in guard).
func (c *Client) Environments(ctx context.Context) ([]Environment, error) {
	var r apiResponse[[]Environment]
	if err := c.get(ctx, "/api/environments", &r); err != nil {
		return nil, err
	}
	kept := make([]Environment, 0, len(r.Data))
	for _, e := range r.Data {
		if e.Enabled && !e.Hidden {
			kept = append(kept, e)
		}
	}
	return kept, nil
}

// VulnerabilitySummary fetches the aggregated vulnerability counts of one
// environment (GET /api/agents/{id}/vulnerabilities/summary).
func (c *Client) VulnerabilitySummary(ctx context.Context, envID string) (*EnvSummary, error) {
	var r apiResponse[EnvSummary]
	path := "/api/agents/" + url.PathEscape(envID) + "/vulnerabilities/summary"
	if err := c.get(ctx, path, &r); err != nil {
		return nil, err
	}
	return &r.Data, nil
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return fmt.Errorf("build request %s: %w", path, err)
	}
	req.Header.Set("X-Api-Key", c.APIKey)
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("GET %s: %w", path, err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body) // allow connection reuse
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		// Deliberately terse: no response body echoed (it could contain
		// infrastructure details), only the status code.
		return fmt.Errorf("GET %s: HTTP %d", path, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("GET %s: decode: %w", path, err)
	}
	return nil
}
