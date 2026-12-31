package mtgserver

import (
	"context"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/nathanmartins/mtg-mcp/internal/deckmath"
)

func (s *Server) handleEvaluateDeckBracket(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	deck, err := s.loadDeckForAnalysis(ctx, args, "")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	declared := deck.DeclaredBracket
	if _, ok := args["declared_bracket"]; ok && args["declared_bracket"] != nil {
		if n, err := cappedIntArg(args, "declared_bracket", 0, 1, 5); err == nil {
			declared = &n
		}
	}

	var comboTuples [][]string
	if boolArg(args, "check_combos", true) && len(deck.ColorIdentity) > 0 && s.edhrec != nil {
		colors := strings.ToLower(strings.Join(deck.ColorIdentity, ""))
		if data, cerr := s.edhrec.GetCombosForColors(ctx, colors); cerr == nil && data != nil {
			for _, cl := range data.CardLists {
				if cl.Combo != nil && len(cl.Combo.Cards) >= 2 {
					comboTuples = append(comboTuples, cl.Combo.Cards)
				} else if len(cl.CardViews) >= 2 {
					names := make([]string, 0, len(cl.CardViews))
					for _, cv := range cl.CardViews {
						if cv.Name != "" {
							names = append(names, cv.Name)
						}
					}
					if len(names) >= 2 {
						comboTuples = append(comboTuples, names)
					}
				}
			}
		}
	}

	res := deckmath.EvaluateDeckBracket(deck.Cards, comboTuples, declared)
	return mcp.NewToolResultText(deckmath.FormatBracketEvaluation(deck.Title, res)), nil
}

func (s *Server) handleCalculateDeckSalt(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	deck, err := s.loadDeckForAnalysis(ctx, args, "")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	res := deckmath.CalculateDeckSaltScore(deck.Cards)
	return mcp.NewToolResultText(deckmath.FormatDeckSalt(deck.Title, res)), nil
}

func (s *Server) handleCompareDecks(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	deckA, err := s.loadDeckForAnalysis(ctx, args, "deck_a_")
	if err != nil {
		return mcp.NewToolResultError("deck A: " + err.Error()), nil
	}
	deckB, err := s.loadDeckForAnalysis(ctx, args, "deck_b_")
	if err != nil {
		return mcp.NewToolResultError("deck B: " + err.Error()), nil
	}
	includeCons := boolArg(args, "include_considering", false)
	res := deckmath.CompareDecks(deckA.Title, deckA.Cards, deckA.Primer, deckB.Title, deckB.Cards, deckB.Primer, includeCons)
	return mcp.NewToolResultText(deckmath.FormatDeckComparison(res)), nil
}
