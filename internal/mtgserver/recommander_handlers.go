package mtgserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/nathanmartins/mtg-mcp/internal/logging"
	"github.com/nathanmartins/mtg-mcp/internal/moxfield"
	"github.com/nathanmartins/mtg-mcp/internal/recommander"
)

func (s *Server) handleGetRecommanderRecommendations(
	ctx context.Context,
	request mcp.CallToolRequest,
) (*mcp.CallToolResult, error) {
	args := request.GetArguments()

	commander := stringArg(args, paramCommander, "")
	partner := stringArg(args, "partner", "")
	moxfieldID := stringArg(args, "moxfield_deck_id", "")
	source := stringArg(args, "source", "")
	sourceParam := stringArg(args, "source_param", "")

	limit, err := cappedIntArg(args, "limit", recommander.DefaultLimit, 1, recommander.MaxLimit)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	var deckCards []string

	// If a Moxfield deck ID/URL is provided, load the deck from Moxfield
	if moxfieldID != "" {
		publicID := moxfield.ExtractPublicID(moxfieldID)
		logging.Get().Info().
			Str("tool", "get_recommander_recommendations").
			Str("moxfield_deck_id", publicID).
			Msg("Loading deck from Moxfield for Recommander")

		moxDeck, err := s.moxfield.GetDeck(ctx, publicID)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Failed to load Moxfield deck %q: %v", publicID, err)), nil
		}

		if commander == "" {
			for _, entry := range moxDeck.Commanders {
				if entry.Card.Name != "" {
					if commander == "" {
						commander = entry.Card.Name
					} else if partner == "" {
						partner = entry.Card.Name
					}
				}
			}
		}

		for _, entry := range moxDeck.Mainboard {
			if entry.Card.Name != "" {
				deckCards = append(deckCards, entry.Card.Name)
			}
		}
	}

	// If deck argument is provided directly, parse it
	if rawDeck, exists := args["deck"]; exists && rawDeck != nil {
		switch v := rawDeck.(type) {
		case string:
			if strings.TrimSpace(v) != "" {
				deckCards = append(deckCards, parseDecklistString(v)...)
			}
		case []any:
			for _, item := range v {
				if str, ok := item.(string); ok && strings.TrimSpace(str) != "" {
					deckCards = append(deckCards, strings.TrimSpace(str))
				}
			}
		}
	}

	if commander == "" {
		return mcp.NewToolResultError("commander is required (or provide a valid moxfield_deck_id)"), nil
	}

	query := recommander.Query{
		CardFormat: recommander.CardFormatName,
		Commander:  commander,
		Deck:       deckCards,
	}
	if partner != "" {
		query.Partner = &partner
	}

	if source != "" {
		var params []string
		if sourceParam != "" {
			params = []string{sourceParam}
		}
		query.CandidateStep = &recommander.CandidateStep{
			Source:     source,
			Parameters: params,
		}
	}

	logging.Get().Info().
		Str("tool", "get_recommander_recommendations").
		Str("commander", commander).
		Str("partner", partner).
		Int("deck_count", len(deckCards)).
		Int("limit", limit).
		Msg("Fetching Recommander recommendations")

	recs, err := s.recommander.GetRecommendations(ctx, query)
	if err != nil {
		logging.Get().Error().
			Err(err).
			Str("tool", "get_recommander_recommendations").
			Str("commander", commander).
			Msg("Failed to fetch Recommander recommendations")
		return mcp.NewToolResultError(fmt.Sprintf("Recommander error: %v", err)), nil
	}

	output := recommander.FormatRecommendations(commander, partner, len(deckCards), source, sourceParam, recs, limit)
	return mcp.NewToolResultText(output), nil
}

