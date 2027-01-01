package workspace

import (
	"strings"
	"testing"
)

func TestInspectAnalysisQuality_FlagsBareMarkdownDoc(t *testing.T) {
	t.Parallel()
	bare := `{
		"version": 1,
		"moxfieldPublicId": "abc123",
		"deckName": "Bare Deck",
		"commander": "Isshin",
		"updatedAt": "2027-01-01T00:00:00Z",
		"goal": { "archetype": "Exalted", "summary": "Attack alone" },
		"sections": [{
			"id": "overview",
			"title": "Notes",
			"blocks": [{
				"type": "markdown",
				"content": "Consider Boros Charm and Celestial Armor."
			}]
		}]
	}`

	warnings := InspectAnalysisQuality([]byte(bare))
	if len(warnings) != 3 {
		t.Fatalf("got %d warnings %v, want 3 (card_group, metrics, [[Card Name]])", len(warnings), warnings)
	}
	joined := strings.Join(warnings, "\n")
	for _, want := range []string{"card_group", "metrics", "[[Card Name]]"} {
		if !strings.Contains(joined, want) {
			t.Errorf("warnings missing %q: %s", want, joined)
		}
	}
}

func TestInspectAnalysisQuality_PassesRichDoc(t *testing.T) {
	t.Parallel()
	rich := `{
		"version": 1,
		"moxfieldPublicId": "abc123",
		"deckName": "Rich Deck",
		"commander": "Isshin",
		"updatedAt": "2027-01-01T00:00:00Z",
		"goal": { "archetype": "Exalted", "summary": "Attack alone" },
		"sections": [{
			"id": "overview",
			"title": "Audit",
			"blocks": [
				{
					"type": "metrics",
					"items": [{ "label": "Lands", "value": "36", "status": "good" }]
				},
				{
					"type": "callout",
					"tone": "info",
					"title": "Tip",
					"body": "Add [[Boros Charm]] for wipe protection."
				},
				{
					"type": "card_group",
					"id": "upgrades",
					"items": [{
						"id": "add-1",
						"action": "add",
						"priority": "must",
						"card": "Boros Charm",
						"reason": "Protects the board."
					}]
				}
			]
		}]
	}`

	if warnings := InspectAnalysisQuality([]byte(rich)); len(warnings) != 0 {
		t.Fatalf("expected 0 warnings for rich doc, got %v", warnings)
	}
}

func TestInspectAnalysisQuality_MalformedJSONReturnsNil(t *testing.T) {
	t.Parallel()
	if warnings := InspectAnalysisQuality([]byte("{not json")); len(warnings) != 0 {
		t.Fatalf("expected nil/empty warnings for invalid JSON, got %v", warnings)
	}
}
