package workspace

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// RemoteConfig configures optional HTTPS sync to a deployed MTG Deck Optimizer instance,
// plus an optional local mirror directory for backup copies of saved analyses.
type RemoteConfig struct {
	AppURL    string
	SyncToken string
	MirrorDir string
}

// IsRemote reports whether both AppURL and SyncToken are configured for remote workspace mode.
func (s *Store) IsRemote() bool {
	return strings.TrimSpace(s.remote.AppURL) != "" && strings.TrimSpace(s.remote.SyncToken) != ""
}

// MirrorDir returns the optional local backup directory used in remote mode.
func (s *Store) MirrorDir() string {
	return s.remote.MirrorDir
}

func (s *Store) httpClient() *http.Client {
	if s.client != nil {
		return s.client
	}
	return &http.Client{Timeout: 20 * time.Second}
}

// NewRemoteStore creates a Store backed by a remote MTG Deck Optimizer deployment.
func NewRemoteStore(localRootDir string, cfg RemoteConfig) *Store {
	if strings.TrimSpace(localRootDir) == "" {
		localRootDir = DefaultWorkspaceDir
	}
	cfg.AppURL = strings.TrimRight(strings.TrimSpace(cfg.AppURL), "/")
	cfg.SyncToken = strings.TrimSpace(cfg.SyncToken)
	cfg.MirrorDir = strings.TrimSpace(cfg.MirrorDir)
	return &Store{
		rootDir: localRootDir,
		remote:  cfg,
	}
}

type remoteListResp struct {
	Success bool `json:"success"`
	Error   string `json:"error"`
	Decks   []struct {
		Slug                 string `json:"slug"`
		DeckName             string `json:"deckName"`
		Commander            string `json:"commander"`
		MoxfieldPublicID     string `json:"moxfieldPublicId"`
		TargetBracket        *int   `json:"targetBracket"`
		Archetype            string `json:"archetype"`
		UpdatedAt            string `json:"updatedAt"`
		HasAnalysisJSON      bool   `json:"hasAnalysisJson"`
		HasAnalysisMD        bool   `json:"hasAnalysisMd"`
		HasSelection         bool   `json:"hasSelection"`
		CardItemCount        int    `json:"cardItemCount"`
		IterationCount       int    `json:"iterationCount"`
		LatestIterationLabel string `json:"latestIterationLabel"`
	} `json:"decks"`
}

type remoteReadResp struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
	Data    *struct {
		Slug             string   `json:"slug"`
		ActiveIteration  string   `json:"activeIterationId"`
		IsArchived       bool     `json:"isArchived"`
		ValidationErrors []string `json:"validationErrors"`
		Markdown         *string  `json:"markdown"`
		Iterations       []struct {
			ID string `json:"id"`
		} `json:"iterations"`
		Analysis  any `json:"analysis"`
		Selection any `json:"selection"`
	} `json:"data"`
}

func (s *Store) doRemoteJSON(ctx context.Context, method, endpoint string, body any, out any) error {
	var bodyReader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.remote.SyncToken)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := s.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("remote workspace request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return fmt.Errorf("read remote response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("remote workspace HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rawResp)))
	}
	if out != nil {
		if err := json.Unmarshal(rawResp, out); err != nil {
			return fmt.Errorf("decode remote response: %w", err)
		}
	}
	return nil
}

// ListDecksCtx lists workspace decks using remote HTTPS mode when configured, else local filesystem.
func (s *Store) ListDecksCtx(ctx context.Context) ([]DeckSummary, error) {
	if !s.IsRemote() {
		return s.ListDecks()
	}
	var resp remoteListResp
	if err := s.doRemoteJSON(ctx, http.MethodGet, s.remote.AppURL+"/api/workspace", nil, &resp); err != nil {
		return nil, err
	}
	if !resp.Success {
		return nil, fmt.Errorf("remote list failed: %s", resp.Error)
	}
	out := make([]DeckSummary, 0, len(resp.Decks))
	for _, d := range resp.Decks {
		out = append(out, DeckSummary{
			Slug:                 d.Slug,
			DeckName:             d.DeckName,
			Commander:            d.Commander,
			MoxfieldPublicID:     d.MoxfieldPublicID,
			TargetBracket:        d.TargetBracket,
			Archetype:            d.Archetype,
			UpdatedAt:            d.UpdatedAt,
			HasAnalysisJSON:      d.HasAnalysisJSON,
			HasAnalysisMD:        d.HasAnalysisMD,
			HasSelection:         d.HasSelection,
			CardItemCount:        d.CardItemCount,
			IterationCount:       d.IterationCount,
			LatestIterationLabel: d.LatestIterationLabel,
		})
	}
	return out, nil
}

// ReadDeckCtx reads a workspace deck using remote HTTPS mode when configured, else local filesystem.
func (s *Store) ReadDeckCtx(ctx context.Context, slug, iteration string) (DeckPayload, error) {
	if !s.IsRemote() {
		return s.ReadDeck(slug, iteration)
	}
	if !isValidSlug(slug) {
		return DeckPayload{}, fmt.Errorf("%w: %q", errInvalidSlug, slug)
	}
	if strings.TrimSpace(iteration) == "" {
		iteration = "latest"
	}
	if !isValidIteration(iteration) {
		return DeckPayload{}, fmt.Errorf("%w: %q", errInvalidIter, iteration)
	}
	endpoint := fmt.Sprintf("%s/api/workspace/%s", s.remote.AppURL, url.PathEscape(slug))
	if iteration != "latest" {
		endpoint += "?iter=" + url.QueryEscape(iteration)
	}
	var resp remoteReadResp
	if err := s.doRemoteJSON(ctx, http.MethodGet, endpoint, nil, &resp); err != nil {
		return DeckPayload{}, err
	}
	if !resp.Success || resp.Data == nil {
		return DeckPayload{}, fmt.Errorf("remote read failed: %s", resp.Error)
	}
	d := resp.Data
	iters := make([]string, 0, len(d.Iterations))
	for _, it := range d.Iterations {
		iters = append(iters, it.ID)
	}
	p := DeckPayload{
		Slug:             d.Slug,
		IterationID:      d.ActiveIteration,
		IsArchived:       d.IsArchived,
		Iterations:       iters,
		ValidationErrors: d.ValidationErrors,
	}
	if d.Analysis != nil {
		if raw, err := json.Marshal(d.Analysis); err == nil {
			p.AnalysisJSON = string(raw)
		}
	}
	if d.Selection != nil {
		if raw, err := json.Marshal(d.Selection); err == nil {
			p.SelectionJSON = string(raw)
		}
	}
	if d.Markdown != nil {
		p.AnalysisMD = *d.Markdown
	}
	return p, nil
}

func writeLocalAnalysisFiles(baseRoot, slug, analysisJSON, analysisMD string) error {
	deckDir, ok := resolveContained(baseRoot, slug)
	if !ok {
		return fmt.Errorf("%w: %q", errInvalidSlug, slug)
	}
	if err := os.MkdirAll(deckDir, 0o750); err != nil {
		return fmt.Errorf("create deck dir: %w", err)
	}

	// Auto-archive previous iteration when iteration.id changes
	prevPath := filepath.Join(deckDir, "analysis.json")
	if prevRaw, err := os.ReadFile(prevPath); err == nil { //nolint:gosec // contained path
		var prevMeta, nextMeta struct {
			Iteration *struct {
				ID string `json:"id"`
			} `json:"iteration"`
		}
		_ = json.Unmarshal(prevRaw, &prevMeta)
		_ = json.Unmarshal([]byte(analysisJSON), &nextMeta)
		if prevMeta.Iteration != nil && nextMeta.Iteration != nil {
			prevID := strings.TrimSpace(prevMeta.Iteration.ID)
			nextID := strings.TrimSpace(nextMeta.Iteration.ID)
			if prevID != "" && nextID != "" && prevID != nextID && prevID != "latest" && isValidIteration(prevID) {
				archDir := filepath.Join(deckDir, "iterations", prevID)
				if mkErr := os.MkdirAll(archDir, 0o750); mkErr == nil {
					_ = os.WriteFile(filepath.Join(archDir, "analysis.json"), prevRaw, 0o600)
					if mdRaw, mdErr := os.ReadFile(filepath.Join(deckDir, "analysis.md")); mdErr == nil { //nolint:gosec // contained path
						_ = os.WriteFile(filepath.Join(archDir, "analysis.md"), mdRaw, 0o600)
					}
					selPath := filepath.Join(deckDir, "user-selection.json")
					if selRaw, selErr := os.ReadFile(selPath); selErr == nil { //nolint:gosec // contained path
						_ = os.WriteFile(filepath.Join(archDir, "user-selection.json"), selRaw, 0o600)
						_ = os.Remove(selPath)
					}
				}
			}
		}
	}

	if err := os.WriteFile(prevPath, []byte(strings.TrimSpace(analysisJSON)+"\n"), 0o600); err != nil {
		return fmt.Errorf("write analysis.json: %w", err)
	}
	if strings.TrimSpace(analysisMD) != "" {
		if err := os.WriteFile(filepath.Join(deckDir, "analysis.md"), []byte(analysisMD), 0o600); err != nil {
			return fmt.Errorf("write analysis.md: %w", err)
		}
	}
	return nil
}

// SaveAnalysis validates and writes an analysis.json (plus optional analysis.md).
// In remote mode, it pushes via HTTPS Bearer auth AND mirrors locally if MTG_MIRROR_DIR is set.
func (s *Store) SaveAnalysis(ctx context.Context, slug, analysisJSON, analysisMD string) error {
	if !isValidSlug(slug) {
		return fmt.Errorf("%w: %q", errInvalidSlug, slug)
	}
	if errs := ValidateAnalysis([]byte(analysisJSON)); len(errs) > 0 {
		return fmt.Errorf("invalid analysis.json (%d error(s)): %s", len(errs), strings.Join(errs, "; "))
	}

	if s.IsRemote() {
		var parsed any
		if err := json.Unmarshal([]byte(analysisJSON), &parsed); err != nil {
			return fmt.Errorf("invalid JSON: %w", err)
		}
		payload := map[string]any{"analysis": parsed}
		if strings.TrimSpace(analysisMD) != "" {
			payload["markdown"] = analysisMD
		}
		endpoint := fmt.Sprintf("%s/api/workspace/%s", s.remote.AppURL, url.PathEscape(slug))
		if err := s.doRemoteJSON(ctx, http.MethodPut, endpoint, payload, nil); err != nil {
			return err
		}
		if s.remote.MirrorDir != "" {
			return writeLocalAnalysisFiles(s.remote.MirrorDir, slug, analysisJSON, analysisMD)
		}
		return nil
	}

	return writeLocalAnalysisFiles(s.rootDir, slug, analysisJSON, analysisMD)
}
