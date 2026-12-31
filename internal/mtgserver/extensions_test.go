package mtgserver

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/nathanmartins/mtg-mcp/internal/mlmodel"
	"github.com/nathanmartins/mtg-mcp/internal/workspace"
)

func TestNewToolsAndHeuristicsResource(t *testing.T) {
	t.Parallel()
	mlDir := t.TempDir()
	wsDir := t.TempDir()

	writeJSON := func(dir, name string, v any) {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON(mlDir, "style_vectors.json", map[string][]float32{"spellslinger": {1, 0}})
	writeJSON(mlDir, "commander_embeddings.json", map[string][]float32{
		"Octavia, Living Thesis": {0.9, 0.1},
		"Ghalta, Primal Hunger":  {0.1, 0.9},
	})
	writeJSON(mlDir, "card_embeddings.json", map[string][]float32{
		"Opt": {0.95, 0.05},
	})
	writeJSON(mlDir, "card_metadata.json", map[string]mlmodel.CardMeta{
		"Octavia, Living Thesis": {Name: "Octavia, Living Thesis", MV: 10, CI: []string{"U"}, EUR: 1.5, Cmd: true},
		"Ghalta, Primal Hunger":  {Name: "Ghalta, Primal Hunger", MV: 12, CI: []string{"G"}, EUR: 3.0, Cmd: true},
		"Opt":                    {Name: "Opt", MV: 1, CI: []string{"U"}, EUR: 0.1, Tags: []string{"spellslinger"}},
	})
	writeJSON(mlDir, "commander_projections_2d.json", []mlmodel.CommanderProjection{
		{Name: "Octavia, Living Thesis", Colors: []string{"U"}, ColorGroup: "Mono Blue", Tags: []string{"spellslinger"}, EUR: 1.5},
	})

	deckDir := filepath.Join(wsDir, "sample-deck")
	if err := os.MkdirAll(deckDir, 0o700); err != nil {
		t.Fatal(err)
	}
	validAnalysis := `{"version":1,"moxfieldPublicId":"abc","deckName":"Sample","commander":"Octavia","updatedAt":"2026-01-01","goal":{"archetype":"Spellslinger","summary":"Test","targetBracket":2},"sections":[{"id":"s1","title":"Main","blocks":[{"type":"markdown","content":"hello"}]}]}`
	if err := os.WriteFile(filepath.Join(deckDir, "analysis.json"), []byte(validAnalysis), 0o600); err != nil {
		t.Fatal(err)
	}

	s := &Server{
		mlModel:   mlmodel.NewStore(mlDir),
		workspace: workspace.NewStore(wsDir),
	}

	// Karsten calculator mode with disclaimer.
	res, err := s.handleCalculateKarstenLands(t.Context(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Arguments: map[string]any{
			"avg_mv": 3.0, "cheap_ramp_draw_count": 10.0, "regular_lands": 34.0, "untapped_mdfc_count": 2.0,
		}},
	})
	if err != nil || res.IsError {
		t.Fatalf("handleCalculateKarstenLands failed: %v / %v", err, res)
	}
	if txt := resultText(t, res); !strings.Contains(txt, "ONLY a general directional guideline") || !strings.Contains(txt, "38.01") {
		t.Errorf("unexpected Karsten text:\n%s", txt)
	}

	// Hypergeometric.
	hRes, err := s.handleCalculateHypergeometric(t.Context(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Arguments: map[string]any{
			"population": 99.0, "successes": 10.0, "sample_size": 7.0, "k": 1.0,
			"lands_count": 36.0, "ramp_count": 10.0, "draw_count": 10.0,
			"density_counts": "8,10,12",
		}},
	})
	if err != nil || hRes.IsError || !strings.Contains(resultText(t, hRes), "Opening Hand Profile") {
		t.Fatalf("handleCalculateHypergeometric failed: %v", hRes)
	}

	// ML tools.
	ncRes, err := s.handleRecommendNextCommanders(t.Context(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Arguments: map[string]any{
			"style_steering": `{"spellslinger": 1.5}`, "limit": 2.0,
		}},
	})
	if err != nil || ncRes.IsError || !strings.Contains(resultText(t, ncRes), "Octavia, Living Thesis") {
		t.Fatalf("handleRecommendNextCommanders failed: %v / %s", err, resultText(t, ncRes))
	}

	simRes, err := s.handleFindSimilarCommanders(t.Context(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Arguments: map[string]any{"commander": "Octavia, Living Thesis", "limit": 1.0}},
	})
	if err != nil || simRes.IsError || !strings.Contains(resultText(t, simRes), "Ghalta, Primal Hunger") {
		t.Fatalf("handleFindSimilarCommanders failed: %v", simRes)
	}

	cardRes, err := s.handleRecommendCardsSteerable(t.Context(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Arguments: map[string]any{"commander": "Octavia, Living Thesis", "limit": 5.0}},
	})
	if err != nil || cardRes.IsError || !strings.Contains(resultText(t, cardRes), "Opt") {
		t.Fatalf("handleRecommendCardsSteerable failed: %v", cardRes)
	}

	// Eval tools (with nil Scryfall client -> pure local fallback).
	bRes, err := s.handleEvaluateDeckBracket(t.Context(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Arguments: map[string]any{
			"decklist": "1 Ancient Tomb\n1 Armageddon", "check_combos": false,
		}},
	})
	if err != nil || bRes.IsError || !strings.Contains(resultText(t, bRes), "Bracket 5: Unlimited") {
		t.Fatalf("handleEvaluateDeckBracket failed: %s", resultText(t, bRes))
	}

	saltRes, err := s.handleCalculateDeckSalt(t.Context(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Arguments: map[string]any{"decklist": "1 Armageddon\n1 Sol Ring"}},
	})
	if err != nil || saltRes.IsError || !strings.Contains(resultText(t, saltRes), "toxic") {
		t.Fatalf("handleCalculateDeckSalt failed: %s", resultText(t, saltRes))
	}

	diffRes, err := s.handleCompareDecks(t.Context(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Arguments: map[string]any{
			"deck_a_decklist": "1 Sol Ring\n1 Opt", "deck_b_decklist": "1 Sol Ring\n1 Ponder",
		}},
	})
	if err != nil || diffRes.IsError || !strings.Contains(resultText(t, diffRes), "50%") {
		t.Fatalf("handleCompareDecks failed: %s", resultText(t, diffRes))
	}

	// Workspace tools.
	lwRes, err := s.handleListWorkspaceDecks(t.Context(), mcp.CallToolRequest{})
	if err != nil || lwRes.IsError || !strings.Contains(resultText(t, lwRes), "sample-deck") {
		t.Fatalf("handleListWorkspaceDecks failed: %s", resultText(t, lwRes))
	}
	gwRes, err := s.handleGetWorkspaceDeck(t.Context(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Arguments: map[string]any{"slug": "sample-deck"}},
	})
	if err != nil || gwRes.IsError || !strings.Contains(resultText(t, gwRes), "Octavia") {
		t.Fatalf("handleGetWorkspaceDeck failed: %s", resultText(t, gwRes))
	}
	valRes, err := s.handleValidateWorkspaceAnalysis(t.Context(), mcp.CallToolRequest{
		Params: mcp.CallToolParams{Arguments: map[string]any{"json": validAnalysis}},
	})
	if err != nil || valRes.IsError || !strings.Contains(resultText(t, valRes), "VALID") {
		t.Fatalf("handleValidateWorkspaceAnalysis failed: %s", resultText(t, valRes))
	}

	// Resource.
	contents, err := s.handleDeckbuildingHeuristics(t.Context(), mcp.ReadResourceRequest{
		Params: mcp.ReadResourceParams{URI: heuristicsResourceURI},
	})
	if err != nil || len(contents) != 1 {
		t.Fatalf("handleDeckbuildingHeuristics failed: %v", err)
	}
	txtContent, ok := contents[0].(*mcp.TextResourceContents)
	if !ok || !strings.Contains(txtContent.Text, "Frank Karsten Land Count Formula") ||
		!strings.Contains(txtContent.Text, "59 cards") {
		t.Fatalf("unexpected heuristics resource content")
	}
}
