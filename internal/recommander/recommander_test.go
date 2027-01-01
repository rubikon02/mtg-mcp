package recommander

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGetRecommendations_Success(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/api/decks/recommend/top" {
			t.Errorf("expected /api/decks/recommend/top, got %s", r.URL.Path)
		}

		var q Query
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Errorf("failed to decode request: %v", err)
		}

		if q.Commander != "Atraxa, Praetors' Voice" {
			t.Errorf("expected Atraxa, got %s", q.Commander)
		}

		resp := Response{
			ResultCode: "success",
			Data: &ResponseData{
				Recommendations: []Recommendation{
					{OracleID: "id-1", Name: "Command Tower", Score: 0.314},
					{OracleID: "id-2", Name: "Sol Ring", Score: 0.280},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := &Client{
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
	}

	recs, err := client.GetRecommendations(context.Background(), Query{
		Commander: "Atraxa, Praetors' Voice",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(recs) != 2 {
		t.Fatalf("expected 2 recs, got %d", len(recs))
	}
	if recs[0].Name != "Command Tower" {
		t.Errorf("expected Command Tower, got %s", recs[0].Name)
	}
}

func TestGetRecommendations_ApiError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		resp := Response{
			ResultCode: "error_invalid_cards",
			Error: &ResponseError{
				Messages: []string{"Unknown commander"},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := &Client{
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
	}

	_, err := client.GetRecommendations(context.Background(), Query{
		Commander: "Unknown Commander",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestFormatRecommendations(t *testing.T) {
	t.Parallel()

	recs := []Recommendation{
		{Name: "Card A", Score: 0.5},
		{Name: "Card B", Score: 0.4},
		{Name: "Card C", Score: 0.3},
	}

	out := FormatRecommendations("Commander A", "Partner B", 10, SourceSet, "fdn", recs, 2)
	if out == "" {
		t.Fatal("expected non-empty output")
	}
	if !testing.Verbose() {
		return
	}
}

