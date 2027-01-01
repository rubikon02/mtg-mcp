// Package recommander is a client for the Recommander API (https://recommander.cards/api/),
// providing ML-backed Commander card recommendations.
package recommander

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/nathanmartins/mtg-mcp/internal/httpx"
)

// DefaultBaseURL is the public release API endpoint.
const DefaultBaseURL = "https://api.recommander.cards/public-release"

// DefaultLimit is the default number of recommendations to display.
const DefaultLimit = 20

// MaxLimit is the maximum number of recommendations allowed.
const MaxLimit = 200

// Card format constants.
const (
	CardFormatName               = "name"
	CardFormatOracleID           = "oracle_id"
	CardFormatScryfallID         = "scryfall_id"
	CardFormatSetCollectorNumber = "set_collector_number"
)

// Candidate source constants.
const (
	SourceColorIdentity = "color_identity"
	SourceAll           = "all"
	SourceExplicit      = "explicit"
	SourceSet           = "set"
)

// CandidateStep configures candidate filtering.
type CandidateStep struct {
	Source     string   `json:"source"`
	Parameters []string `json:"parameters,omitempty"`
}

// Query is the request body sent to /api/decks/recommend/top.
type Query struct {
	CardFormat    string             `json:"card_format"`
	Commander     string             `json:"commander"`
	Partner       *string            `json:"partner,omitempty"`
	Deck          []string           `json:"deck,omitempty"`
	WeightedDeck  map[string]float64 `json:"weighted_deck,omitempty"`
	CandidateStep *CandidateStep     `json:"candidate_step,omitempty"`
}

// Recommendation is a single card recommendation.
type Recommendation struct {
	OracleID string  `json:"oracle_id"`
	Name     string  `json:"name"`
	Score    float64 `json:"score"`
}

// ResponseData wraps the recommendations slice.
type ResponseData struct {
	Recommendations []Recommendation `json:"recommendations"`
}

// ResponseError contains error messages returned by the API.
type ResponseError struct {
	Messages []string `json:"messages"`
}

// Response represents the standard envelope.
type Response struct {
	ResultCode string         `json:"result_code"`
	Data       *ResponseData  `json:"data"`
	Error      *ResponseError `json:"error"`
}

// Client talks to the Recommander API.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

// NewClient returns a Client pointed at the production Recommander API.
func NewClient() *Client {
	return &Client{
		BaseURL:    DefaultBaseURL,
		HTTPClient: httpx.APIClient(),
	}
}

// GetRecommendations sends a query to the Recommander API and returns the recommendations.
func (c *Client) GetRecommendations(ctx context.Context, q Query) ([]Recommendation, error) {
	if strings.TrimSpace(q.Commander) == "" {
		return nil, errors.New("commander is required")
	}
	if q.CardFormat == "" {
		q.CardFormat = CardFormatName
	}

	reqURL, err := url.JoinPath(c.BaseURL, "api/decks/recommend/top")
	if err != nil {
		return nil, fmt.Errorf("build URL: %w", err)
	}

	bodyBytes, err := json.Marshal(q)
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, reqURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("User-Agent", "MTG-Commander-MCP-Server/1.0")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")

	client := c.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("recommander request failed: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}

	var apiResp Response
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return nil, fmt.Errorf("decode response (HTTP %d): %w", resp.StatusCode, err)
	}

	if apiResp.ResultCode != "success" {
		if apiResp.Error != nil && len(apiResp.Error.Messages) > 0 {
			return nil, fmt.Errorf("recommander error (%s): %s", apiResp.ResultCode, strings.Join(apiResp.Error.Messages, "; "))
		}
		return nil, fmt.Errorf("recommander error code: %s (HTTP %d)", apiResp.ResultCode, resp.StatusCode)
	}

	if apiResp.Data == nil {
		return nil, nil
	}

	return apiResp.Data.Recommendations, nil
}

// FormatRecommendations formats recommendations as markdown for the user.
func FormatRecommendations(commander string, partner string, deckCount int, source string, sourceParam string, recs []Recommendation, limit int) string {
	var sb strings.Builder

	header := fmt.Sprintf("# Recommander Recommendations for %s", commander)
	if partner != "" {
		header += fmt.Sprintf(" & %s", partner)
	}
	sb.WriteString(header)
	sb.WriteString("\n\n")

	sb.WriteString("*Source: [Recommander](https://recommander.cards) (Machine-learning matrix factorization recommendations)*\n\n")

	if deckCount > 0 {
		sb.WriteString(fmt.Sprintf("**Context Deck:** %d cards provided\n", deckCount))
	}
	if source != "" && source != SourceColorIdentity {
		sb.WriteString(fmt.Sprintf("**Candidate Source:** %s", source))
		if sourceParam != "" {
			sb.WriteString(fmt.Sprintf(" (%s)", sourceParam))
		}
		sb.WriteString("\n")
	}

	if len(recs) == 0 {
		sb.WriteString("\nNo recommendations found for this query.\n")
		return sb.String()
	}

	shown := len(recs)
	if limit > 0 && limit < shown {
		shown = limit
	}

	sb.WriteString(fmt.Sprintf("\n## Top %d Recommendations\n\n", shown))
	for i := 0; i < shown; i++ {
		r := recs[i]
		sb.WriteString(fmt.Sprintf("%d. **%s** (Score: %.3f)\n", i+1, r.Name, r.Score))
	}

	if shown < len(recs) {
		sb.WriteString(fmt.Sprintf("\n*(Showing top %d of %d recommendations)*\n", shown, len(recs)))
	}

	return sb.String()
}

