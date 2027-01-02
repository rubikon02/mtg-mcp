package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceListReadAndValidate(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	deckDir := filepath.Join(root, "octavia-test")
	if err := os.MkdirAll(filepath.Join(deckDir, "iterations", "v1"), 0o700); err != nil {
		t.Fatal(err)
	}
	validDoc := `{
		"version": 1,
		"moxfieldPublicId": "abc123",
		"deckName": "Octavia Test",
		"commander": "Octavia, Living Thesis",
		"updatedAt": "2026-12-01T00:00:00Z",
		"goal": { "archetype": "Spellslinger", "summary": "Cast cantrips", "targetBracket": 2 },
		"sections": [{
			"id": "sec-1",
			"title": "Overview",
			"blocks": [{
				"type": "card_group",
				"id": "cg-1",
				"items": [{
					"id": "item-1",
					"action": "add",
					"priority": "must",
					"card": "Opt",
					"reason": "Cheap cantrip"
				}]
			}]
		}]
	}`
	if err := os.WriteFile(filepath.Join(deckDir, "analysis.json"), []byte(validDoc), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deckDir, "analysis.md"), []byte("# Octavia"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deckDir, "iterations", "v1", "analysis.md"), []byte("# v1"), 0o600); err != nil {
		t.Fatal(err)
	}

	store := NewStore(root)
	decks, err := store.ListDecks()
	if err != nil {
		t.Fatalf("ListDecks error = %v", err)
	}
	if len(decks) != 1 || decks[0].Slug != "octavia-test" || decks[0].CardItemCount != 1 || decks[0].IterationCount != 2 {
		t.Fatalf("unexpected decks: %+v", decks)
	}

	payload, err := store.ReadDeck("octavia-test", "latest")
	if err != nil {
		t.Fatalf("ReadDeck error = %v", err)
	}
	if len(payload.ValidationErrors) != 0 {
		t.Errorf("expected no validation errors, got %v", payload.ValidationErrors)
	}

	if _, err := store.ReadDeck("../escape", "latest"); err == nil {
		t.Error("expected path traversal rejection")
	}

	invalid := `{"version": 2, "goal": {}, "sections": []}`
	if errs := ValidateAnalysis([]byte(invalid)); len(errs) == 0 {
		t.Error("expected validation errors for invalid doc")
	}

	withSnapshot := `{
		"version": 1,
		"moxfieldPublicId": "abc123",
		"deckName": "Snap Deck",
		"commander": "Octavia",
		"updatedAt": "2027-01-02T00:00:00Z",
		"metricsSnapshot": { "cardCount": 100, "lands": 36, "effectiveLands": 35.4, "avgMv": 2.4, "effectiveAvgMv": 2.1, "bracket": 3 },
		"goal": { "archetype": "Control", "summary": "Cast [[Opt|draw]]" },
		"sections": [{
			"id": "s1",
			"title": "Overview",
			"blocks": [
				{ "type": "markdown", "content": "Try [[Brainstorm]] and [[Ponder|cantrip]]." },
				{ "type": "card_group", "id": "cg", "items": [{ "id": "i1", "action": "swap", "priority": "must", "card": "Sol Ring", "cutCard": "Temple of Deceit", "reason": "Upgrade" }] }
			]
		}]
	}`
	if errs := ValidateAnalysis([]byte(withSnapshot)); len(errs) != 0 {
		t.Errorf("expected valid metricsSnapshot doc, got %v", errs)
	}
	names := ExtractReferencedCardNames([]byte(withSnapshot))
	if len(names) != 4 {
		t.Errorf("expected 4 extracted card names (Brainstorm, Ponder, Sol Ring, Temple of Deceit), got %v", names)
	}
}
