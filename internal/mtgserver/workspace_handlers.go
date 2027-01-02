package mtgserver

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"strings"
	"time"

	"github.com/BlueMonday/go-scryfall"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/nathanmartins/mtg-mcp/internal/workspace"
)

func (s *Server) checkReferencedCardTypos(ctx context.Context, rawJSON []byte) []string {
	if s.scryfallClient == nil {
		return nil
	}
	names := workspace.ExtractReferencedCardNames(rawJSON)
	if len(names) == 0 {
		return nil
	}
	if len(names) > 150 {
		names = names[:150]
	}

	checkCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	var missing []string
	const chunkSize = 75
	for i := 0; i < len(names); i += chunkSize {
		end := min(i+chunkSize, len(names))
		chunk := names[i:end]
		idents := make([]scryfall.CardIdentifier, 0, len(chunk))
		for _, n := range chunk {
			front := strings.TrimSpace(strings.Split(n, " // ")[0])
			idents = append(idents, scryfall.CardIdentifier{Name: front})
		}
		res, err := s.scryfallClient.GetCardsByIdentifiers(checkCtx, idents)
		if err != nil {
			// Non-blocking warning check: skip silently when offline/rate-limited
			return nil
		}
		for _, nf := range res.NotFound {
			if nf.Name != "" {
				missing = append(missing, nf.Name)
			}
		}
	}
	return missing
}

func formatSelectionFeedbackSummary(selectionJSON string) string {
	var sel struct {
		Dismissed        []string          `json:"dismissed"`
		DismissedReasons map[string]string `json:"dismissedReasons"`
		PlaytestLogs     []struct {
			Date      string   `json:"date"`
			Result    string   `json:"result"`
			TurnEnded *int     `json:"turnEnded"`
			MvpCards  []string `json:"mvpCards"`
			DeadCards []string `json:"deadCards"`
			Notes     string   `json:"notes"`
		} `json:"playtestLogs"`
	}
	if err := json.Unmarshal([]byte(selectionJSON), &sel); err != nil {
		return ""
	}
	var b strings.Builder
	if len(sel.DismissedReasons) > 0 {
		b.WriteString("\n### Negative Memory (`dismissedReasons` — DO NOT re-suggest)\n")
		for card, reason := range sel.DismissedReasons {
			fmt.Fprintf(&b, "- **%s**: %s\n", card, reason)
		}
	}
	if len(sel.PlaytestLogs) > 0 {
		fmt.Fprintf(&b, "\n### Playtest Logs (%d game(s))\n", len(sel.PlaytestLogs))
		for _, l := range sel.PlaytestLogs {
			turn := ""
			if l.TurnEnded != nil {
				turn = fmt.Sprintf(" T%d", *l.TurnEnded)
			}
			fmt.Fprintf(&b, "- **%s** (%s%s)", l.Date, l.Result, turn)
			if len(l.MvpCards) > 0 {
				fmt.Fprintf(&b, " | MVP: %s", strings.Join(l.MvpCards, ", "))
			}
			if len(l.DeadCards) > 0 {
				fmt.Fprintf(&b, " | Dead: %s", strings.Join(l.DeadCards, ", "))
			}
			if strings.TrimSpace(l.Notes) != "" {
				fmt.Fprintf(&b, " — %s", strings.TrimSpace(l.Notes))
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func (s *Server) handleWorkspaceGuide(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText(workspace.AnalysisAuthoringGuide), nil
}

func (s *Server) handleListWorkspaceDecks(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	decks, err := s.workspace.ListDecksCtx(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	mode := "local"
	if s.workspace.IsRemote() {
		mode = "remote"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Agent Workspace Decks (%d, mode: %s)\n\n", len(decks), mode)
	if !s.workspace.IsRemote() {
		fmt.Fprintf(&b, "- **Root:** `%s`\n\n", s.workspace.RootDir())
	} else if s.workspace.MirrorDir() != "" {
		fmt.Fprintf(&b, "- **Local mirror:** `%s`\n\n", s.workspace.MirrorDir())
	} else {
		b.WriteString("\n")
	}
	if len(decks) == 0 {
		b.WriteString("No decks found in workspace.\n")
		return mcp.NewToolResultText(b.String()), nil
	}
	for _, d := range decks {
		bracketStr := "unset"
		if d.TargetBracket != nil {
			bracketStr = fmt.Sprintf("B%d", *d.TargetBracket)
		}
		fmt.Fprintf(&b, "- **`%s`** — %s (Commander: %s, %s, items: %d, iterations: %d)\n",
			d.Slug, d.DeckName, d.Commander, bracketStr, d.CardItemCount, d.IterationCount)
	}
	return mcp.NewToolResultText(b.String()), nil
}

func (s *Server) handleGetWorkspaceDeck(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	slug := stringArg(args, "slug", "")
	if slug == "" {
		return mcp.NewToolResultError("slug is required"), nil
	}
	iter := stringArg(args, "iteration", "latest")
	payload, err := s.workspace.ReadDeckCtx(ctx, slug, iter)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Workspace Deck: `%s` (iteration: `%s`)\n\n", payload.Slug, payload.IterationID)
	fmt.Fprintf(&b, "- **Available iterations:** %s\n", strings.Join(payload.Iterations, ", "))
	fmt.Fprintf(&b, "- **Cards snapshot count:** %d\n", payload.CardsCount)
	if len(payload.ValidationErrors) > 0 {
		fmt.Fprintf(&b, "- **Schema warnings (%d):** %s\n", len(payload.ValidationErrors), strings.Join(payload.ValidationErrors, "; "))
	}
	if payload.SelectionJSON != "" {
		if summary := formatSelectionFeedbackSummary(payload.SelectionJSON); summary != "" {
			b.WriteString(summary)
		}
		fmt.Fprintf(&b, "\n## user-selection.json\n```json\n%s\n```\n", payload.SelectionJSON)
	}
	if payload.AnalysisJSON != "" {
		fmt.Fprintf(&b, "\n## analysis.json\n```json\n%s\n```\n", payload.AnalysisJSON)
	} else if payload.AnalysisMD != "" {
		fmt.Fprintf(&b, "\n## analysis.md\n%s\n", payload.AnalysisMD)
	}
	return mcp.NewToolResultText(b.String()), nil
}

func (s *Server) handleSaveWorkspaceAnalysis(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	slug := stringArg(args, "slug", "")
	if slug == "" {
		return mcp.NewToolResultError("slug is required"), nil
	}
	analysisJSON := stringArg(args, "analysis_json", "")
	if strings.TrimSpace(analysisJSON) == "" {
		return mcp.NewToolResultError("analysis_json is required"), nil
	}
	analysisMD := stringArg(args, "analysis_md", "")

	if err := s.workspace.SaveAnalysis(ctx, slug, analysisJSON, analysisMD); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	mode := "local"
	if s.workspace.IsRemote() {
		mode = "remote"
		if s.workspace.MirrorDir() != "" {
			mode = "remote+mirror"
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Saved analysis for `%s` (mode: %s).", slug, mode)
	var qWarnings []string
	qWarnings = append(qWarnings, workspace.InspectAnalysisQuality([]byte(analysisJSON))...)
	if unknownCards := s.checkReferencedCardTypos(ctx, []byte(analysisJSON)); len(unknownCards) > 0 {
		qWarnings = append(qWarnings,
			fmt.Sprintf("Unrecognized card name(s) on Scryfall (check for typos; safe to ignore for brand-new spoilers): %s", strings.Join(unknownCards, ", ")))
	}
	if len(qWarnings) > 0 {
		b.WriteString("\n\n## Quality Warnings (Recommended Fixes)\n")
		b.WriteString("Call `optimizer_workspace_guide` and upgrade this analysis to address:\n")
		for _, w := range qWarnings {
			fmt.Fprintf(&b, "- %s\n", w)
		}
	}
	return mcp.NewToolResultText(b.String()), nil
}

func (s *Server) handleValidateWorkspaceAnalysis(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	raw := stringArg(req.GetArguments(), "json", "")
	if strings.TrimSpace(raw) == "" {
		return mcp.NewToolResultError("json is required"), nil
	}
	errs := workspace.ValidateAnalysis([]byte(raw))
	if len(errs) == 0 {
		var b strings.Builder
		b.WriteString("VALID: analysis.json passed all schema checks.")
		var qWarnings []string
		qWarnings = append(qWarnings, workspace.InspectAnalysisQuality([]byte(raw))...)
		if unknownCards := s.checkReferencedCardTypos(ctx, []byte(raw)); len(unknownCards) > 0 {
			qWarnings = append(qWarnings,
				fmt.Sprintf("Unrecognized card name(s) on Scryfall (check for typos; safe to ignore for brand-new spoilers): %s", strings.Join(unknownCards, ", ")))
		}
		if len(qWarnings) > 0 {
			b.WriteString("\n\n## Quality Warnings (Recommended Fixes)\n")
			b.WriteString("Call `optimizer_workspace_guide` and upgrade this analysis to address:\n")
			for _, w := range qWarnings {
				fmt.Fprintf(&b, "- %s\n", w)
			}
		}
		return mcp.NewToolResultText(b.String()), nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "INVALID: %d schema error(s) found:\n", len(errs))
	for _, e := range errs {
		fmt.Fprintf(&b, "- %s\n", e)
	}
	return mcp.NewToolResultText(b.String()), nil
}
