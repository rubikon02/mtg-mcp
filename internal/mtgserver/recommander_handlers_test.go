package mtgserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/nathanmartins/mtg-mcp/internal/moxfield"
	"github.com/nathanmartins/mtg-mcp/internal/recommander"
)

func TestHandleGetRecommanderRecommendations_MissingCommander(t *testing.T) {
	t.Parallel()

	s := &Server{
		recommander: recommander.NewClient(),
		moxfield:    moxfield.NewClient(),
	}

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name:      "get_recommander_recommendations",
			Arguments: map[string]any{},
		},
	}

	res, err := s.handleGetRecommanderRecommendations(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected handler error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected error result when commander is missing")
	}
}

func TestHandleGetRecommanderRecommendations_Success(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		resp := recommander.Response{
			ResultCode: "success",
			Data: &recommander.ResponseData{
				Recommendations: []recommander.Recommendation{
					{OracleID: "1", Name: "Sol Ring", Score: 0.95},
					{OracleID: "2", Name: "Arcane Signet", Score: 0.90},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	recClient := &recommander.Client{
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
	}

	s := &Server{
		recommander: recClient,
		moxfield:    moxfield.NewClient(),
	}

	req := mcp.CallToolRequest{
		Params: mcp.CallToolParams{
			Name: "get_recommander_recommendations",
			Arguments: map[string]any{
				paramCommander: "Atraxa, Praetors' Voice",
				"limit":        float64(5),
				"deck":         []any{"Island", "Swamp"},
			},
		},
	}

	res, err := s.handleGetRecommanderRecommendations(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected handler error: %v", err)
	}
	if res.IsError {
		t.Fatalf("unexpected error response: %v", res)
	}

	textContent := res.Content[0].(mcp.TextContent).Text
	if textContent == "" {
		t.Fatal("expected non-empty text content")
	}
}

