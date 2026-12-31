package mlmodel

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeFixture(t *testing.T, dir, name string, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal %s: %v", name, err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func TestMLStoreLazyLoadAndInference(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFixture(t, dir, "style_vectors.json", map[string][]float32{
		"spellslinger": {1, 0, 0},
		"big_creatures": {0, 1, 0},
	})
	writeFixture(t, dir, "commander_embeddings.json", map[string][]float32{
		"Octavia, Living Thesis": {0.95, 0.05, 0},
		"Ghalta, Primal Hunger":  {0.05, 0.95, 0},
		"Queen Marchesa":         {0.2, 0.2, 0.9},
	})
	writeFixture(t, dir, "card_embeddings.json", map[string][]float32{
		"Opt":          {0.98, 0, 0},
		"Craterhoof":   {0, 0.98, 0},
		"Thoughtseize": {0.99, 0, 0},
	})
	writeFixture(t, dir, "card_metadata.json", map[string]CardMeta{
		"Octavia, Living Thesis": {Name: "Octavia, Living Thesis", MV: 10, CI: []string{"U"}, USD: 2.0, EUR: 1.5, Cmd: true},
		"Ghalta, Primal Hunger":  {Name: "Ghalta, Primal Hunger", MV: 12, CI: []string{"G"}, USD: 4.0, EUR: 3.0, Cmd: true},
		"Queen Marchesa":         {Name: "Queen Marchesa", MV: 4, CI: []string{"W", "B", "R"}, USD: 5.0, EUR: 4.0, Cmd: true},
		"Opt":                    {Name: "Opt", MV: 1, CI: []string{"U"}, USD: 0.2, EUR: 0.1, Tags: []string{"spellslinger"}},
		"Craterhoof":             {Name: "Craterhoof", MV: 8, CI: []string{"G"}, USD: 40.0, EUR: 30.0, Tags: []string{"big_creatures"}},
		"Thoughtseize":           {Name: "Thoughtseize", MV: 1, CI: []string{"B"}, USD: 15.0, EUR: 12.0},
	})
	writeFixture(t, dir, "commander_projections_2d.json", []CommanderProjection{
		{Name: "Octavia, Living Thesis", Colors: []string{"U"}, ColorGroup: "Mono Blue", Type: "Legendary Creature", Tags: []string{"spellslinger"}, EUR: 1.5},
	})

	store := NewStore(dir)
	recs, err := store.RecommendNextCommanders(NextCommanderRequest{
		CurrentCommanders: []string{"Queen Marchesa"},
		StyleSteering:     map[string]float64{"spellslinger": 2.0},
		NoveltyWeight:     0.4,
		Limit:             5,
	})
	if err != nil {
		t.Fatalf("RecommendNextCommanders error = %v", err)
	}
	if len(recs) != 2 || recs[0].Name != "Octavia, Living Thesis" {
		t.Fatalf("unexpected recs: %+v", recs)
	}

	target, sim, err := store.FindSimilarCommanders(SimilarCommandersRequest{
		Commander: "Octavia, Living Thesis",
		Mode:      "contrast",
		Limit:     5,
	})
	if err != nil {
		t.Fatalf("FindSimilarCommanders error = %v", err)
	}
	if target.Name != "Octavia, Living Thesis" || len(sim) != 2 {
		t.Fatalf("unexpected similar output: %+v / %+v", target, sim)
	}

	cards, err := store.RecommendCardsSteerable(CardRecommendRequest{
		Commander:     "Octavia, Living Thesis",
		StyleSteering: map[string]float64{"spellslinger": 1.5},
		Limit:         10,
	})
	if err != nil {
		t.Fatalf("RecommendCardsSteerable error = %v", err)
	}
	// Only Opt is legal in Mono Blue (Thoughtseize is B, Craterhoof is G).
	if len(cards) != 1 || cards[0].Name != "Opt" {
		t.Fatalf("unexpected cards: %+v", cards)
	}
}

func TestMLStoreMissingArtifacts(t *testing.T) {
	t.Parallel()
	store := NewStore(filepath.Join(t.TempDir(), "does-not-exist"))
	_, err := store.RecommendNextCommanders(NextCommanderRequest{Limit: 3})
	if !errors.Is(err, ErrArtifactsUnavailable) {
		t.Fatalf("err = %v, want ErrArtifactsUnavailable", err)
	}
}
