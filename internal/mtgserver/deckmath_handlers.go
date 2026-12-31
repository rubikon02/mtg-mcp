package mtgserver

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/nathanmartins/mtg-mcp/internal/deckmath"
)

func floatArg(args map[string]any, key string) (float64, bool, error) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return 0, false, nil
	}
	v, isFloat := raw.(float64)
	if !isFloat {
		return 0, false, fmt.Errorf("%w %s: expected a number, got %T", errInvalid, key, raw)
	}
	return v, true, nil
}

func boolArg(args map[string]any, key string, fallback bool) bool {
	raw, ok := args[key]
	if !ok || raw == nil {
		return fallback
	}
	if b, ok := raw.(bool); ok {
		return b
	}
	return fallback
}

func stringSliceArg(args map[string]any, key string) []string {
	raw, ok := args[key]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case string:
		parts := strings.Split(v, ",")
		var out []string
		for _, p := range parts {
			if t := strings.TrimSpace(p); t != "" {
				out = append(out, t)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(v))
		for _, it := range v {
			if s, ok := it.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	default:
		return nil
	}
}

func intSliceArg(args map[string]any, key string) []int {
	raw, ok := args[key]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case string:
		var out []int
		for _, p := range strings.Split(v, ",") {
			if n, err := strconv.Atoi(strings.TrimSpace(p)); err == nil {
				out = append(out, n)
			}
		}
		return out
	case []any:
		var out []int
		for _, it := range v {
			if f, ok := it.(float64); ok {
				out = append(out, int(f))
			}
		}
		return out
	default:
		return nil
	}
}

func (s *Server) handleCalculateKarstenLands(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	avgMV, hasAvgMV, err := floatArg(args, "avg_mv")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	cheapRD, hasRD, err := floatArg(args, "cheap_ramp_draw_count")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	hasDeck := stringArg(args, "moxfield_deck_id", "") != "" ||
		stringArg(args, "archidekt_deck_id", "") != "" ||
		stringArg(args, "decklist", "") != ""

	if !hasDeck {
		if !hasAvgMV || !hasRD {
			return mcp.NewToolResultError("provide either a deck source (moxfield_deck_id, archidekt_deck_id, decklist) or both avg_mv and cheap_ramp_draw_count"), nil
		}
		reg, err := cappedIntArg(args, "regular_lands", 0, 0, 100)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		untapped, err := cappedIntArg(args, "untapped_mdfc_count", 0, 0, 50)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		tapped, err := cappedIntArg(args, "tapped_mdfc_count", 0, 0, 50)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		bounce, err := cappedIntArg(args, "bounceland_count", 0, 0, 20)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText(deckmath.FormatKarstenCalculator(avgMV, cheapRD, reg, untapped, tapped, bounce)), nil
	}

	deck, err := s.loadDeckForAnalysis(ctx, args, "")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	useEff := boolArg(args, "use_effective_mv", true)
	var customOverrides map[string]float64
	if rawOv := stringArg(args, "effective_mv_overrides", ""); rawOv != "" {
		var tmp map[string]float64
		if err := json.Unmarshal([]byte(rawOv), &tmp); err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("invalid effective_mv_overrides JSON: %v", err)), nil
		}
		customOverrides = make(map[string]float64, len(tmp))
		for k, v := range tmp {
			customOverrides[deckmath.NormalizedKey(k)] = v
		}
	}
	var customRD *float64
	if hasRD {
		customRD = &cheapRD
	}
	res := deckmath.AnalyzeKarstenDeck(deck.Cards, useEff, customOverrides, customRD)
	return mcp.NewToolResultText(deckmath.FormatKarstenDeck(deck.Title, res, useEff)), nil
}

func (s *Server) handleAnalyzeManaBase(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	deck, err := s.loadDeckForAnalysis(ctx, args, "")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	explicitColors := stringSliceArg(args, "colors")
	if len(explicitColors) == 0 {
		explicitColors = deck.ColorIdentity
	}
	res := deckmath.AnalyzeManaBase(deck.Cards, explicitColors)
	return mcp.NewToolResultText(deckmath.FormatManaBase(deck.Title, res)), nil
}

func (s *Server) handleCalculateHypergeometric(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	pop, err := cappedIntArg(args, "population", 99, 1, 250)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	succ, err := cappedIntArg(args, "successes", 0, 0, pop)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	sample, err := cappedIntArg(args, "sample_size", 7, 0, pop)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	targetK, err := cappedIntArg(args, "k", 1, 0, sample)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	var landsPtr, rampPtr, drawPtr *int
	if _, ok := args["lands_count"]; ok {
		v, err := cappedIntArg(args, "lands_count", 0, 0, pop)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		landsPtr = &v
	}
	if _, ok := args["ramp_count"]; ok {
		v, err := cappedIntArg(args, "ramp_count", 0, 0, pop)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		rampPtr = &v
	}
	if _, ok := args["draw_count"]; ok {
		v, err := cappedIntArg(args, "draw_count", 0, 0, pop)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		drawPtr = &v
	}

	densityCounts := intSliceArg(args, "density_counts")
	densityTurns := intSliceArg(args, "density_turns")
	if len(densityCounts) > 0 && len(densityTurns) == 0 {
		densityTurns = []int{1, 2, 3, 4, 5}
	}
	return mcp.NewToolResultText(deckmath.FormatHypergeometric(pop, succ, sample, targetK, landsPtr, rampPtr, drawPtr, densityCounts, densityTurns)), nil
}

func (s *Server) handleSimulateOpeningHands(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	deck, err := s.loadDeckForAnalysis(ctx, args, "")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	preset := stringArg(args, "preset", "midrange")
	cfg := deckmath.GetStrategyPreset(preset)
	if v, ok := args["min_lands"]; ok && v != nil {
		if n, err := cappedIntArg(args, "min_lands", cfg.MinLands, 0, 7); err == nil {
			cfg.MinLands = n
		}
	}
	if v, ok := args["max_lands"]; ok && v != nil {
		if n, err := cappedIntArg(args, "max_lands", cfg.MaxLands, 0, 7); err == nil {
			cfg.MaxLands = n
		}
	}
	if v, ok := args["min_ramp"]; ok && v != nil {
		if n, err := cappedIntArg(args, "min_ramp", cfg.MinRamp, 0, 7); err == nil {
			cfg.MinRamp = n
		}
	}
	if v, ok := args["min_draw"]; ok && v != nil {
		if n, err := cappedIntArg(args, "min_draw", cfg.MinDraw, 0, 7); err == nil {
			cfg.MinDraw = n
		}
	}
	if v, ok := args["min_interaction"]; ok && v != nil {
		if n, err := cappedIntArg(args, "min_interaction", cfg.MinInteraction, 0, 7); err == nil {
			cfg.MinInteraction = n
		}
	}
	iters, err := cappedIntArg(args, "iterations", 10000, 100, 50000)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	seedInt, err := cappedIntArg(args, "seed", 0, 0, 1_000_000_000)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	res := deckmath.RunOpeningHandMonteCarlo(deck.Cards, deck.ColorIdentity, cfg, iters, uint64(seedInt)) //nolint:gosec // bounded >= 0
	return mcp.NewToolResultText(deckmath.FormatOpeningHandMonteCarlo(deck.Title, res)), nil
}
