package mtgserver

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"

	"github.com/BlueMonday/go-scryfall"
	"github.com/mark3labs/mcp-go/mcp"
)

func (s *Server) handleCommanderRules(
	_ context.Context,
	request mcp.ReadResourceRequest,
) ([]mcp.ResourceContents, error) {
	// Summarises Comprehensive Rules 903 (Commander) and 103.5 (mulligans). Counts and dates
	// that go stale, such as the size of the banned list, belong to the live tools instead.
	rules := `# Commander Format Rules

## Overview
Commander is a multiplayer format for Magic: The Gathering, emphasizing social interactions, interesting games, and creative deck-building.

## Deck Construction
- **100 cards total**: exactly 100 cards, including the commander (rule 903.5a)
- **Singleton**: every card except basic lands must have a different English name (903.5b)
- **Commander**: a legendary creature, Vehicle, or Spacecraft with power/toughness, or a card whose text says it can be your commander (903.3)
- **Color Identity**: every card's color identity must be within the commander's color identity (903.5c)
- **Banned List**: use the get_banned_list tool or the commander://banned-list resource for the current list

## Gameplay Rules
- **Starting Life**: 40 life points (903.7)
- **Command Zone**: commanders start the game face up in the command zone (903.6)
- **Commander Tax**: casting a commander from the command zone costs {2} more for each previous time it was cast from there (903.8)
- **Commander Damage**: a player dealt 21 or more combat damage by the same commander loses the game (903.10a)
- **Mulligan**: London mulligan; in multiplayer games the first mulligan is free (103.5, 103.5c)

## Winning Conditions
- Reduce all opponents to 0 life
- 21 or more combat damage from a single commander
- Opponents drawing from an empty library
- Alternate win conditions (as printed on cards)

## Official Rules
- Commander is defined in section 903 of the Comprehensive Rules.
- Read the current text with the rules://comprehensive resource or the get_rule tool (e.g. rule "903").
`
	return []mcp.ResourceContents{
		&mcp.TextResourceContents{
			URI:      request.Params.URI,
			MIMEType: mimeTypeTextPlain,
			Text:     rules,
		},
	}, nil
}

func (s *Server) handleBannedListResource(
	ctx context.Context,
	request mcp.ReadResourceRequest,
) ([]mcp.ResourceContents, error) {
	result, err := s.scryfallClient.SearchCards(ctx, "banned:commander", scryfall.SearchCardsOptions{
		Order: cardSortOrderName,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch banned list: %w", err)
	}

	bannedCards := make([]map[string]string, len(result.Cards))
	for i, card := range result.Cards {
		bannedCards[i] = map[string]string{
			paramName:   card.Name,
			"type":      card.TypeLine,
			"mana_cost": card.ManaCost,
		}
	}

	// Deterministic sorts the map keys, matching the v1 MarshalIndent output this replaced.
	data, err := json.Marshal(map[string]any{
		"format":       defaultFormat,
		"total_banned": result.TotalCards,
		"cards":        bannedCards,
		"last_updated": "real-time",
	}, json.Deterministic(true), jsontext.WithIndent("  "))
	if err != nil {
		return nil, fmt.Errorf("encode banned list: %w", err)
	}

	return []mcp.ResourceContents{
		&mcp.TextResourceContents{
			URI:      request.Params.URI,
			MIMEType: "application/json",
			Text:     string(data),
		},
	}, nil
}

func (s *Server) handleDeckbuildingHeuristics(
	_ context.Context,
	request mcp.ReadResourceRequest,
) ([]mcp.ResourceContents, error) {
	text := `# Commander Deckbuilding Heuristics & Models

## 1. Frank Karsten Land Count Formula
` + "`Target Lands = 31.42 + 3.13 × avgMV - 0.28 × (Early Consistent Ramp/Draw)`" + `

> **Important Disclaimer:** This formula is ONLY a general directional guideline, NOT a rigid rule.
> Even in calculator mode with ideal inputs, a specific deck can legitimately want a completely different land count
> (Landfall, cantrip/loot shells, draw engines in the command zone, low-curve aggro/cEDH, mana-dork-heavy builds, etc.).
> Always judge for yourself which cards genuinely act as early, consistent ramp or card draw vs. conditional engines.

### MDFC Effective Land Weights
- Regular land / Ravnica bounceland: **1.00**
- Untapped MDFC (MH3 bolt lands, ZNR mythic 3-life lands): **0.74**
- Tapped MDFC: **0.38**

## 2. Karsten 90% Colored Source Requirements (99-Card Commander)
| Pips | Turn | Recommended Sources |
| --- | --- | --- |
| 1 | T1 | 23 |
| 1 | T2 | 20 |
| 2 | T2 | 33 |
| 1 | T3 | 16 |
| 2 | T3 | 27 |
| 3 | T3 | 37 |
| 1 | T4 | 14 |
| 2 | T4 | 22 |

## 3. WotC Commander Brackets (Dec 14, 2026 Update — 5 Tiers)
- **B1 Exhibition (~9t):** 0 Game Changers, no 2-card combos, no MLD.
- **B2 Battlecruiser (~8t):** 0 Game Changers, no 2-card combos, no MLD.
- **B3 Clash (~7t):** ≤3 Game Changers, **0 Permanent Fast Mana GC**, no 2-card combos, no MLD.
- **B4 High-Power (~5t):** ≤6 Game Changers (**≤3 Permanent Fast Mana GC**), 2-card combos & extra turns allowed, no MLD.
- **B5 Unlimited / cEDH (any turn):** Unrestricted (MLD, >6 GC, >3 Permanent Fast Mana GC).
- Official Game Changers list: **59 cards** (12 Permanent Fast Mana GC; Sol Ring excluded).

## 4. ML Model 12 Style Steering Axes (-2.0 to +2.0)
` + "`big_creatures`" + `, ` + "`ramp_density`" + `, ` + "`cheat_into_play`" + `, ` + "`graveyard_recursion`" + `, ` + "`tokens_go_wide`" + `, ` + "`spellslinger`" + `, ` + "`aristocrats_sacrifice`" + `, ` + "`aikido_defensive`" + `, ` + "`instant_interaction`" + `, ` + "`stax_hatebears`" + `, ` + "`counters_plus1`" + `, ` + "`voltron_combat`" + `
`
	return []mcp.ResourceContents{
		&mcp.TextResourceContents{
			URI:      request.Params.URI,
			MIMEType: mimeTypeTextPlain,
			Text:     text,
		},
	}, nil
}
