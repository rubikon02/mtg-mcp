package mtgserver

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/nathanmartins/mtg-mcp/internal/deckmath"
	"github.com/nathanmartins/mtg-mcp/internal/mlmodel"
)

func parseStyleSteering(args map[string]any) (map[string]float64, error) {
	raw, ok := args["style_steering"]
	if !ok || raw == nil {
		return nil, nil
	}
	switch v := raw.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return nil, nil
		}
		var m map[string]float64
		if err := json.Unmarshal([]byte(v), &m); err != nil {
			return nil, fmt.Errorf("invalid style_steering JSON: %w", err)
		}
		return m, nil
	case map[string]any:
		m := make(map[string]float64, len(v))
		for k, val := range v {
			if f, ok := val.(float64); ok {
				m[k] = f
			}
		}
		return m, nil
	default:
		return nil, fmt.Errorf("%w style_steering: expected JSON object or string", errInvalid)
	}
}

func (s *Server) handleRecommendNextCommanders(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	steering, err := parseStyleSteering(args)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	novelty := 0.4
	if f, ok, err := floatArg(args, "novelty_weight"); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	} else if ok {
		novelty = f
	}
	var targetBracket *float64
	if f, ok, err := floatArg(args, "target_bracket"); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	} else if ok {
		targetBracket = &f
	}
	limit, err := cappedIntArg(args, "limit", 10, 1, 50)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	recs, err := s.mlModel.RecommendNextCommanders(mlmodel.NextCommanderRequest{
		CurrentCommanders: stringSliceArg(args, "current_commanders"),
		StyleSteering:     steering,
		NoveltyWeight:     novelty,
		TargetBracket:     targetBracket,
		ColorMode:         stringArg(args, "color_mode", "any"),
		Colors:            stringSliceArg(args, "colors"),
		AllowProxies:      boolArg(args, "allow_proxies", false),
		Limit:             limit,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# Next Commander Recommendations (%d)\n\n", len(recs))
	b.WriteString("_64D latent embedding inference (lazy-loaded, standalone Go)._\n\n")
	for i, r := range recs {
		fmt.Fprintf(&b, "%d. **%s** (`%s`, score %.3f, MV %.0f, EUR %.2f / USD %.2f)\n",
			i+1, r.Name, strings.Join(r.Colors, ""), r.Score, r.ManaValue, r.EUR, r.USD)
		if len(r.Tags) > 0 {
			fmt.Fprintf(&b, "   - Tags: %s\n", strings.Join(r.Tags, ", "))
		}
	}
	return mcp.NewToolResultText(b.String()), nil
}

func (s *Server) handleFindSimilarCommanders(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	cmd := stringArg(args, paramCommander, "")
	if cmd == "" {
		return mcp.NewToolResultError("commander is required"), nil
	}
	mode := stringArg(args, "mode", "similar")
	limit, err := cappedIntArg(args, "limit", 10, 1, 50)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	target, neighbors, err := s.mlModel.FindSimilarCommanders(mlmodel.SimilarCommandersRequest{
		Commander: cmd,
		Mode:      mode,
		Colors:    stringSliceArg(args, "colors"),
		Limit:     limit,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	heading := "Similar Commanders"
	if strings.EqualFold(mode, "contrast") {
		heading = "Most Contrasting Commanders"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s to %s\n\n", heading, target.Name)
	fmt.Fprintf(&b, "- **Target:** `%s` (%s) | Tags: %s\n\n",
		strings.Join(target.Colors, ""), target.ColorGroup, strings.Join(target.Tags, ", "))
	for i, r := range neighbors {
		fmt.Fprintf(&b, "%d. **%s** (`%s`, cosine %.3f, score %.3f, EUR %.2f)\n",
			i+1, r.Name, strings.Join(r.Colors, ""), r.Similarity, r.Score, r.EUR)
		if len(r.Tags) > 0 {
			fmt.Fprintf(&b, "   - Tags: %s\n", strings.Join(r.Tags, ", "))
		}
	}
	return mcp.NewToolResultText(b.String()), nil
}

func (s *Server) handleRecommendCardsSteerable(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	steering, err := parseStyleSteering(args)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	var targetBracket *float64
	if f, ok, err := floatArg(args, "target_bracket"); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	} else if ok {
		targetBracket = &f
	}
	limit, err := cappedIntArg(args, "limit", 20, 1, 100)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	cmdName := stringArg(args, paramCommander, "")
	currentCards := stringSliceArg(args, "current_cards")
	if rawDeck := stringArg(args, "decklist", ""); rawDeck != "" {
		currentCards = append(currentCards, parseDecklistString(rawDeck)...)
	}
	if moxID := stringArg(args, "moxfield_deck_id", ""); moxID != "" {
		deck, derr := s.loadFromMoxfield(ctx, moxID)
		if derr != nil {
			return mcp.NewToolResultError(derr.Error()), nil
		}
		for _, c := range deck.Cards {
			if c.IsCommander && cmdName == "" {
				cmdName = c.Name
			} else if !c.IsCommander && c.Board == "mainboard" {
				currentCards = append(currentCards, c.Name)
			}
		}
	}

	recs, err := s.mlModel.RecommendCardsSteerable(mlmodel.CardRecommendRequest{
		Commander:     cmdName,
		Colors:        stringSliceArg(args, "colors"),
		CurrentCards:  currentCards,
		StyleSteering: steering,
		TargetBracket: targetBracket,
		AllowProxies:  boolArg(args, "allow_proxies", false),
		Limit:         limit,
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# Style-Steered Card Recommendations (%d)\n\n", len(recs))
	if cmdName != "" {
		fmt.Fprintf(&b, "- **Commander:** %s\n", cmdName)
	}
	b.WriteString("\n")
	for i, r := range recs {
		fmt.Fprintf(&b, "%d. **%s** (score %.3f, MV %.0f, EUR %.2f / USD %.2f)\n",
			i+1, r.Name, r.Score, r.MV, r.EUR, r.USD)
		if len(r.Tags) > 0 {
			fmt.Fprintf(&b, "   - Tags: %s\n", strings.Join(r.Tags, ", "))
		}
	}
	return mcp.NewToolResultText(b.String()), nil
}

func (s *Server) handleAnalyzeDeckStrategyDNA(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	deck, err := s.loadDeckForAnalysis(ctx, args, "")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	res := deckmath.AnalyzeStrategyDNA(deck.Cards)
	return mcp.NewToolResultText(deckmath.FormatStrategyDNA(deck.Title, res)), nil
}
