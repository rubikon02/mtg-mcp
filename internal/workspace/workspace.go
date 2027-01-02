// Package workspace reads and validates local Agent Workspace deck analysis directories (C:\dev\mtg).
package workspace

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// DefaultWorkspaceDir is the default local Agent Workspace directory shared with mtg-deck-optimizer.
const DefaultWorkspaceDir = `./workspaces`

var (
	validSlugRx = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	validIterRx = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

	errInvalidSlug = errors.New("invalid deck slug")
	errInvalidIter = errors.New("invalid iteration id")
	errDeckMissing = errors.New("workspace deck not found")
)

// Store provides safe access and schema validation over a local workspace root directory
// or a remote MTG Deck Optimizer HTTPS deployment.
type Store struct {
	rootDir string
	remote  RemoteConfig
	client  *http.Client
}

// NewStore creates a workspace store rooted at rootDir.
func NewStore(rootDir string) *Store {
	if strings.TrimSpace(rootDir) == "" {
		rootDir = DefaultWorkspaceDir
	}
	return &Store{rootDir: rootDir}
}

// RootDir returns the configured workspace root path.
func (s *Store) RootDir() string { return s.rootDir }

// DeckSummary summarizes one deck folder in the workspace.
type DeckSummary struct {
	Slug                 string
	DeckName             string
	Commander            string
	MoxfieldPublicID     string
	TargetBracket        *int
	Archetype            string
	UpdatedAt            string
	HasAnalysisJSON      bool
	HasAnalysisMD        bool
	HasSelection         bool
	CardItemCount        int
	IterationCount       int
	LatestIterationLabel string
}

// DeckPayload holds the contents of one workspace deck (and optional archived iteration).
type DeckPayload struct {
	Slug             string
	IterationID      string
	IsArchived       bool
	Iterations       []string
	AnalysisJSON     string
	ValidationErrors []string
	AnalysisMD       string
	SelectionJSON    string
	CardsCount       int
}

func isValidSlug(slug string) bool { return validSlugRx.MatchString(slug) }

func isValidIteration(id string) bool {
	return id == "latest" || validIterRx.MatchString(id)
}

func resolveContained(base, child string) (string, bool) {
	absBase, err := filepath.Abs(base)
	if err != nil {
		return "", false
	}
	absChild, err := filepath.Abs(filepath.Join(absBase, child))
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(absBase, absChild)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", false
	}
	return absChild, true
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

type minimalAnalysis struct {
	DeckName         string `json:"deckName"`
	Commander        string `json:"commander"`
	MoxfieldPublicID string `json:"moxfieldPublicId"`
	UpdatedAt        string `json:"updatedAt"`
	Iteration        *struct {
		Label string `json:"label"`
	} `json:"iteration"`
	Goal *struct {
		TargetBracket *int   `json:"targetBracket"`
		Archetype     string `json:"archetype"`
	} `json:"goal"`
	Sections []struct {
		Blocks []struct {
			Type  string            `json:"type"`
			Items []jsontext.Value `json:"items"`
		} `json:"blocks"`
	} `json:"sections"`
}

func countCardItems(a minimalAnalysis) int {
	total := 0
	for _, sec := range a.Sections {
		for _, blk := range sec.Blocks {
			if blk.Type == "card_group" {
				total += len(blk.Items)
			}
		}
	}
	return total
}

func listIterations(deckDir string) []string {
	iters := []string{"latest"}
	iterRoot := filepath.Join(deckDir, "iterations")
	entries, err := os.ReadDir(iterRoot)
	if err != nil {
		return iters
	}
	var archived []string
	for _, e := range entries {
		if e.IsDir() && isValidIteration(e.Name()) && e.Name() != "latest" {
			archived = append(archived, e.Name())
		}
	}
	slices.SortFunc(archived, func(a, b string) int { return strings.Compare(b, a) })
	return append(iters, archived...)
}

// ListDecks returns summaries of all valid deck directories in the workspace.
func (s *Store) ListDecks() ([]DeckSummary, error) {
	entries, err := os.ReadDir(s.rootDir)
	if err != nil {
		return nil, fmt.Errorf("read workspace directory %s: %w", s.rootDir, err)
	}
	var out []DeckSummary
	for _, e := range entries {
		if !e.IsDir() || !isValidSlug(e.Name()) {
			continue
		}
		deckDir, ok := resolveContained(s.rootDir, e.Name())
		if !ok {
			continue
		}
		aj := filepath.Join(deckDir, "analysis.json")
		am := filepath.Join(deckDir, "analysis.md")
		cj := filepath.Join(deckDir, "cards.json")
		sj := filepath.Join(deckDir, "user-selection.json")
		hasAJ, hasAM, hasCJ, hasSJ := fileExists(aj), fileExists(am), fileExists(cj), fileExists(sj)
		if !hasAJ && !hasAM && !hasCJ {
			continue
		}

		sum := DeckSummary{
			Slug:            e.Name(),
			DeckName:        e.Name(),
			HasAnalysisJSON: hasAJ,
			HasAnalysisMD:   hasAM,
			HasSelection:    hasSJ,
		}
		if hasAJ {
			if raw, rerr := os.ReadFile(aj); rerr == nil { //nolint:gosec // contained path
				var ma minimalAnalysis
				if json.Unmarshal(raw, &ma) == nil {
					if ma.DeckName != "" {
						sum.DeckName = ma.DeckName
					}
					sum.Commander = ma.Commander
					sum.MoxfieldPublicID = ma.MoxfieldPublicID
					sum.UpdatedAt = ma.UpdatedAt
					if ma.Goal != nil {
						sum.TargetBracket = ma.Goal.TargetBracket
						sum.Archetype = ma.Goal.Archetype
					}
					if ma.Iteration != nil {
						sum.LatestIterationLabel = ma.Iteration.Label
					}
					sum.CardItemCount = countCardItems(ma)
				}
			}
		}
		iters := listIterations(deckDir)
		sum.IterationCount = len(iters)
		out = append(out, sum)
	}
	slices.SortFunc(out, func(a, b DeckSummary) int { return strings.Compare(a.Slug, b.Slug) })
	return out, nil
}

// ReadDeck loads analysis.json, analysis.md, user-selection.json, and card count for slug.
func (s *Store) ReadDeck(slug, iteration string) (DeckPayload, error) {
	if !isValidSlug(slug) {
		return DeckPayload{}, fmt.Errorf("%w: %q", errInvalidSlug, slug)
	}
	if strings.TrimSpace(iteration) == "" {
		iteration = "latest"
	}
	if !isValidIteration(iteration) {
		return DeckPayload{}, fmt.Errorf("%w: %q", errInvalidIter, iteration)
	}
	deckDir, ok := resolveContained(s.rootDir, slug)
	if !ok {
		return DeckPayload{}, fmt.Errorf("%w: %q", errInvalidSlug, slug)
	}
	if st, err := os.Stat(deckDir); err != nil || !st.IsDir() {
		return DeckPayload{}, fmt.Errorf("%w: %q", errDeckMissing, slug)
	}

	targetDir := deckDir
	isArchived := iteration != "latest"
	if isArchived {
		iterDir, ok2 := resolveContained(filepath.Join(deckDir, "iterations"), iteration)
		if !ok2 {
			return DeckPayload{}, fmt.Errorf("%w: %q", errInvalidIter, iteration)
		}
		if st, err := os.Stat(iterDir); err != nil || !st.IsDir() {
			return DeckPayload{}, fmt.Errorf("%w: %q/%q", errDeckMissing, slug, iteration)
		}
		targetDir = iterDir
	}

	p := DeckPayload{
		Slug:        slug,
		IterationID: iteration,
		IsArchived:  isArchived,
		Iterations:  listIterations(deckDir),
	}
	if raw, err := os.ReadFile(filepath.Join(targetDir, "analysis.json")); err == nil { //nolint:gosec // contained path
		p.AnalysisJSON = string(raw)
		p.ValidationErrors = ValidateAnalysis(raw)
	}
	if raw, err := os.ReadFile(filepath.Join(targetDir, "analysis.md")); err == nil { //nolint:gosec // contained path
		p.AnalysisMD = string(raw)
	}
	if raw, err := os.ReadFile(filepath.Join(targetDir, "user-selection.json")); err == nil { //nolint:gosec // contained path
		p.SelectionJSON = string(raw)
	}
	if raw, err := os.ReadFile(filepath.Join(deckDir, "cards.json")); err == nil { //nolint:gosec // contained path
		var snap struct {
			Cards []jsontext.Value `json:"cards"`
		}
		if json.Unmarshal(raw, &snap) == nil {
			p.CardsCount = len(snap.Cards)
		}
	}
	return p, nil
}

// ValidateAnalysis validates an analysis.json document against the mtg-deck-optimizer schema rules.
// It returns nil when valid, or a slice of human-readable validation error strings.
func ValidateAnalysis(raw []byte) []string {
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return []string{fmt.Sprintf("root: invalid JSON (%v)", err)}
	}
	var errs []string
	if v, ok := root["version"].(float64); !ok || v != 1 {
		errs = append(errs, fmt.Sprintf("version: expected 1, got %v", root["version"]))
	}
	for _, field := range []string{"moxfieldPublicId", "deckName", "commander", "updatedAt"} {
		if !isNonEmptyStr(root[field]) {
			errs = append(errs, field+": expected non-empty string")
		}
	}
	goal, ok := root["goal"].(map[string]any)
	if !ok {
		errs = append(errs, "goal: expected object")
	} else {
		if !isNonEmptyStr(goal["archetype"]) {
			errs = append(errs, "goal.archetype: expected non-empty string")
		}
		if !isNonEmptyStr(goal["summary"]) {
			errs = append(errs, "goal.summary: expected non-empty string")
		}
		if tb, exists := goal["targetBracket"]; exists && tb != nil {
			if n, isNum := tb.(float64); !isNum || n < 1 || n > 5 || n != float64(int(n)) {
				errs = append(errs, fmt.Sprintf("goal.targetBracket: expected integer 1-5, got %v", tb))
			}
		}
	}

	if tb, exists := root["metricsSnapshot"]; exists && tb != nil {
		ms, ok := tb.(map[string]any)
		if !ok {
			errs = append(errs, "metricsSnapshot: expected object")
		} else {
			for _, nf := range []string{"cardCount", "lands", "effectiveLands", "avgMv", "effectiveAvgMv"} {
				if v, isNum := ms[nf].(float64); !isNum || v < 0 {
					errs = append(errs, "metricsSnapshot."+nf+": expected non-negative number")
				}
			}
			if b, hasB := ms["bracket"]; hasB && b != nil {
				if n, isNum := b.(float64); !isNum || n < 1 || n > 5 || n != float64(int(n)) {
					errs = append(errs, fmt.Sprintf("metricsSnapshot.bracket: expected integer 1-5, got %v", b))
				}
			}
		}
	}

	sections, ok := root["sections"].([]any)
	if !ok || len(sections) == 0 {
		errs = append(errs, "sections: expected non-empty array")
		return errs
	}

	allowedIcons := map[string]bool{
		"target": true, "layers": true, "zap": true, "shield": true, "scale": true,
		"search": true, "sparkles": true, "alert": true, "check": true, "book": true,
		"compass": true, "flame": true, "crown": true, "swords": true, "coins": true,
	}
	allowedBlockTypes := map[string]bool{
		"markdown": true, "metrics": true, "callout": true, "qa": true, "table": true, "card_group": true,
	}
	allowedStatus := map[string]bool{"good": true, "warn": true, "bad": true, "info": true}
	allowedTones := map[string]bool{"info": true, "success": true, "warning": true, "danger": true, "tip": true}
	allowedActions := map[string]bool{"add": true, "cut": true, "swap": true, "keep": true, "explore": true, "trap": true}
	allowedPrios := map[string]bool{"must": true, "recommended": true, "optional": true, "situational": true, "avoid": true}

	seenSec := make(map[string]bool)
	seenItem := make(map[string]bool)

	for sIdx, rawSec := range sections {
		sp := fmt.Sprintf("sections[%d]", sIdx)
		sec, ok := rawSec.(map[string]any)
		if !ok {
			errs = append(errs, sp+": expected object")
			continue
		}
		if id, _ := sec["id"].(string); !isNonEmptyStr(id) {
			errs = append(errs, sp+".id: expected non-empty string")
		} else if seenSec[id] {
			errs = append(errs, fmt.Sprintf("%s.id: duplicate section id %q", sp, id))
		} else {
			seenSec[id] = true
		}
		if !isNonEmptyStr(sec["title"]) {
			errs = append(errs, sp+".title: expected non-empty string")
		}
		if icon, exists := sec["icon"]; exists && icon != nil {
			if s, _ := icon.(string); !allowedIcons[s] {
				errs = append(errs, fmt.Sprintf("%s.icon: invalid value %v", sp, icon))
			}
		}
		blocks, ok := sec["blocks"].([]any)
		if !ok {
			errs = append(errs, sp+".blocks: expected array")
			continue
		}
		for bIdx, rawBlk := range blocks {
			bp := fmt.Sprintf("%s.blocks[%d]", sp, bIdx)
			blk, ok := rawBlk.(map[string]any)
			if !ok {
				errs = append(errs, bp+": expected object")
				continue
			}
			bt, _ := blk["type"].(string)
			if !allowedBlockTypes[bt] {
				errs = append(errs, fmt.Sprintf("%s.type: invalid value %v", bp, blk["type"]))
				continue
			}
			switch bt {
			case "markdown":
				if !isNonEmptyStr(blk["content"]) {
					errs = append(errs, bp+".content: expected non-empty string")
				}
			case "metrics":
				items, ok := blk["items"].([]any)
				if !ok {
					errs = append(errs, bp+".items: expected array")
					continue
				}
				for i, ri := range items {
					mp := fmt.Sprintf("%s.items[%d]", bp, i)
					m, ok := ri.(map[string]any)
					if !ok {
						errs = append(errs, mp+": expected object")
						continue
					}
					if !isNonEmptyStr(m["label"]) {
						errs = append(errs, mp+".label: expected non-empty string")
					}
					if !isNonEmptyStr(m["value"]) {
						errs = append(errs, mp+".value: expected non-empty string")
					}
					if st, _ := m["status"].(string); !allowedStatus[st] {
						errs = append(errs, fmt.Sprintf("%s.status: invalid value %v", mp, m["status"]))
					}
				}
			case "callout":
				if tn, _ := blk["tone"].(string); !allowedTones[tn] {
					errs = append(errs, fmt.Sprintf("%s.tone: invalid value %v", bp, blk["tone"]))
				}
				if !isNonEmptyStr(blk["title"]) {
					errs = append(errs, bp+".title: expected non-empty string")
				}
				if !isNonEmptyStr(blk["body"]) {
					errs = append(errs, bp+".body: expected non-empty string")
				}
			case "card_group":
				if !isNonEmptyStr(blk["id"]) {
					errs = append(errs, bp+".id: expected non-empty string")
				}
				items, ok := blk["items"].([]any)
				if !ok {
					errs = append(errs, bp+".items: expected array")
					continue
				}
				for i, ri := range items {
					ip := fmt.Sprintf("%s.items[%d]", bp, i)
					it, ok := ri.(map[string]any)
					if !ok {
						errs = append(errs, ip+": expected object")
						continue
					}
					if id, _ := it["id"].(string); !isNonEmptyStr(id) {
						errs = append(errs, ip+".id: expected non-empty string")
					} else if seenItem[id] {
						errs = append(errs, fmt.Sprintf("%s.id: duplicate item id %q", ip, id))
					} else {
						seenItem[id] = true
					}
					act, _ := it["action"].(string)
					if !allowedActions[act] {
						errs = append(errs, fmt.Sprintf("%s.action: invalid value %v", ip, it["action"]))
					}
					if prio, _ := it["priority"].(string); !allowedPrios[prio] {
						errs = append(errs, fmt.Sprintf("%s.priority: invalid value %v", ip, it["priority"]))
					}
					if !isNonEmptyStr(it["card"]) {
						errs = append(errs, ip+".card: expected non-empty string")
					}
					if act == "swap" && !isNonEmptyStr(it["cutCard"]) {
						errs = append(errs, ip+".cutCard: required when action is swap")
					}
					if !isNonEmptyStr(it["reason"]) {
						errs = append(errs, ip+".reason: expected non-empty string")
					}
				}
			}
		}
	}
	return errs
}

func isNonEmptyStr(v any) bool {
	s, ok := v.(string)
	return ok && strings.TrimSpace(s) != ""
}

var cardMentionRx = regexp.MustCompile(`\[\[([^\]|]+)(?:\|[^\]]+)?\]\]`)

// ExtractReferencedCardNames collects unique card names from card_group items
// (card, cutCard, alternativeCard) and [[Card Name]] prose mentions.
func ExtractReferencedCardNames(rawJSON []byte) []string {
	var doc struct {
		Sections []struct {
			Blocks []struct {
				Type    string `json:"type"`
				Content string `json:"content"`
				Body    string `json:"body"`
				Items   []struct {
					Card            string `json:"card"`
					CutCard         string `json:"cutCard"`
					AlternativeCard string `json:"alternativeCard"`
					Answer          string `json:"answer"`
					Reason          string `json:"reason"`
				} `json:"items"`
			} `json:"blocks"`
		} `json:"sections"`
	}
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		return nil
	}

	seen := make(map[string]bool)
	var out []string
	add := func(name string) {
		n := strings.TrimSpace(name)
		if n == "" || strings.Contains(n, "<") || strings.Contains(n, ">") {
			return
		}
		key := strings.ToLower(n)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, n)
	}
	scanText := func(text string) {
		for _, m := range cardMentionRx.FindAllStringSubmatch(text, -1) {
			if len(m) > 1 {
				add(m[1])
			}
		}
	}

	for _, sec := range doc.Sections {
		for _, blk := range sec.Blocks {
			switch blk.Type {
			case "card_group":
				for _, it := range blk.Items {
					add(it.Card)
					add(it.CutCard)
					add(it.AlternativeCard)
					scanText(it.Reason)
				}
			case "markdown":
				scanText(blk.Content)
			case "callout":
				scanText(blk.Body)
			case "qa":
				for _, qa := range blk.Items {
					scanText(qa.Answer)
				}
			}
		}
	}
	return out
}
