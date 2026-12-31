// Package mlmodel provides lazy-loaded, pure-Go 64D embedding inference for Commander
// discovery, similarity exploration, and style-steered card recommendations.
// It has zero runtime dependency on Python or the Next.js web application.
package mlmodel

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// DefaultArtifactsDir points to the pre-trained 64D artifacts directory produced by ml/train.py.
const DefaultArtifactsDir = `C:\dev\mtg-deck-optimizer\ml\artifacts`

// ErrArtifactsUnavailable is returned when the configured artifacts directory or files are missing.
var ErrArtifactsUnavailable = errors.New("ML artifacts unavailable")

// ErrCommanderNotFound is returned when a requested commander is absent from the embedding store.
var ErrCommanderNotFound = errors.New("commander not found in embeddings")

// CardMeta mirrors entries in card_metadata.json.
type CardMeta struct {
	Name string   `json:"name"`
	MV   float64  `json:"mv"`
	CI   []string `json:"ci"`
	USD  float64  `json:"usd"`
	EUR  float64  `json:"eur"`
	Tags []string `json:"tags"`
	Cmd  bool     `json:"cmd"`
}

// CommanderProjection mirrors entries in commander_projections_2d.json.
type CommanderProjection struct {
	Name          string   `json:"name"`
	Colors        []string `json:"colors"`
	ColorIdentity string   `json:"colorIdentity"`
	ColorGroup    string   `json:"colorGroup"`
	ManaValue     float64  `json:"manaValue"`
	Type          string   `json:"type"`
	Tags          []string `json:"tags"`
	USD           float64  `json:"usd"`
	EUR           float64  `json:"eur"`
}

// StyleAxes lists the 12 canonical style steering axes supported by the trained model.
func StyleAxes() []string {
	return []string{
		"big_creatures", "ramp_density", "cheat_into_play", "graveyard_recursion",
		"tokens_go_wide", "spellslinger", "aristocrats_sacrifice", "aikido_defensive",
		"instant_interaction", "stax_hatebears", "counters_plus1", "voltron_combat",
	}
}

// Store lazily loads ML artifact JSON files on first query.
type Store struct {
	artifactsDir string

	mu          sync.Mutex
	lightLoaded bool
	cardsLoaded bool

	cmdEmbeddings  map[string][]float32
	cardEmbeddings map[string][]float32
	styleVectors   map[string][]float32
	metadata       map[string]CardMeta
	projections    map[string]CommanderProjection
	cmdLowerIndex  map[string]string
	cmdFrontIndex  map[string]string
}

// NewStore creates a lazy-loading ML store rooted at artifactsDir.
func NewStore(artifactsDir string) *Store {
	if strings.TrimSpace(artifactsDir) == "" {
		artifactsDir = DefaultArtifactsDir
	}
	return &Store{artifactsDir: artifactsDir}
}

// ArtifactsDir returns the configured directory path.
func (s *Store) ArtifactsDir() string {
	return s.artifactsDir
}

func (s *Store) ensureLightLoaded() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lightLoaded {
		return nil
	}

	var styles map[string][]float32
	if err := readJSONFile(filepath.Join(s.artifactsDir, "style_vectors.json"), &styles); err != nil {
		return fmt.Errorf("%w (%s): %w — configure MTG_MCP_ML_ARTIFACTS_DIR or run `python ml/train.py`",
			ErrArtifactsUnavailable, s.artifactsDir, err)
	}
	var cmds map[string][]float32
	if err := readJSONFile(filepath.Join(s.artifactsDir, "commander_embeddings.json"), &cmds); err != nil {
		return fmt.Errorf("%w (%s): %w — configure MTG_MCP_ML_ARTIFACTS_DIR or run `python ml/train.py`",
			ErrArtifactsUnavailable, s.artifactsDir, err)
	}

	var meta map[string]CardMeta
	_ = readJSONFile(filepath.Join(s.artifactsDir, "card_metadata.json"), &meta)

	var projList []CommanderProjection
	_ = readJSONFile(filepath.Join(s.artifactsDir, "commander_projections_2d.json"), &projList)
	projMap := make(map[string]CommanderProjection, len(projList))
	for _, p := range projList {
		projMap[p.Name] = p
	}

	lowerIdx := make(map[string]string, len(cmds))
	frontIdx := make(map[string]string, len(cmds))
	for name := range cmds {
		lower := strings.ToLower(strings.TrimSpace(name))
		lowerIdx[lower] = name
		front, _, _ := strings.Cut(lower, " // ")
		frontIdx[strings.TrimSpace(front)] = name
	}

	s.styleVectors = styles
	s.cmdEmbeddings = cmds
	if meta == nil {
		meta = map[string]CardMeta{}
	}
	s.metadata = meta
	s.projections = projMap
	s.cmdLowerIndex = lowerIdx
	s.cmdFrontIndex = frontIdx
	s.lightLoaded = true
	return nil
}

func (s *Store) ensureCardsLoaded() error {
	if err := s.ensureLightLoaded(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cardsLoaded {
		return nil
	}
	var cards map[string][]float32
	if err := readJSONFile(filepath.Join(s.artifactsDir, "card_embeddings.json"), &cards); err != nil {
		return fmt.Errorf("%w (%s): %w — configure MTG_MCP_ML_ARTIFACTS_DIR or run `python ml/train.py`",
			ErrArtifactsUnavailable, s.artifactsDir, err)
	}
	s.cardEmbeddings = cards
	s.cardsLoaded = true
	return nil
}

func readJSONFile(path string, dst any) error {
	data, err := os.ReadFile(path) //nolint:gosec // user-configured artifact directory
	if err != nil {
		return fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}
	return nil
}

func (s *Store) resolveCommanderName(name string) (string, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	if exact, ok := s.cmdLowerIndex[key]; ok {
		return exact, true
	}
	front, _, _ := strings.Cut(key, " // ")
	if exact, ok := s.cmdFrontIndex[strings.TrimSpace(front)]; ok {
		return exact, true
	}
	return "", false
}

func cosineSimilarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		fa, fb := float64(a[i]), float64(b[i])
		dot += fa * fb
		na += fa * fa
		nb += fb * fb
	}
	denom := math.Sqrt(na) * math.Sqrt(nb)
	if denom < 1e-9 {
		return 0
	}
	return dot / denom
}

func gaussianBracketFit(val, target, sigma float64) float64 {
	d := val - target
	return math.Exp(-(d * d) / (2.0 * sigma * sigma))
}

func (s *Store) computeSteeringVector(steering map[string]float64) []float32 {
	if len(steering) == 0 || len(s.styleVectors) == 0 {
		return nil
	}
	var dim int
	for _, v := range s.styleVectors {
		dim = len(v)
		break
	}
	if dim == 0 {
		return nil
	}
	out := make([]float64, dim)
	hasAny := false
	for axis, weight := range steering {
		vec, ok := s.styleVectors[strings.ToLower(strings.TrimSpace(axis))]
		if !ok || math.Abs(weight) < 1e-4 || len(vec) != dim {
			continue
		}
		for i := range dim {
			out[i] += weight * float64(vec[i])
		}
		hasAny = true
	}
	if !hasAny {
		return nil
	}
	var normSq float64
	for _, x := range out {
		normSq += x * x
	}
	norm := math.Sqrt(normSq)
	res := make([]float32, dim)
	if norm > 1e-9 {
		for i := range dim {
			res[i] = float32(out[i] / norm)
		}
	}
	return res
}

func normalizeColors(cols []string) []string {
	set := make(map[string]bool)
	for _, c := range cols {
		u := strings.ToUpper(strings.TrimSpace(c))
		if u == "W" || u == "U" || u == "B" || u == "R" || u == "G" {
			set[u] = true
		}
	}
	order := []string{"W", "U", "B", "R", "G"}
	out := make([]string, 0, len(set))
	for _, c := range order {
		if set[c] {
			out = append(out, c)
		}
	}
	return out
}

func colorSubset(sub, super []string) bool {
	allowed := make(map[string]bool, len(super))
	for _, c := range super {
		allowed[strings.ToUpper(c)] = true
	}
	for _, c := range sub {
		if !allowed[strings.ToUpper(c)] {
			return false
		}
	}
	return true
}

func sameColors(a, b []string) bool {
	na := normalizeColors(a)
	nb := normalizeColors(b)
	return slices.Equal(na, nb)
}

// NextCommanderRequest configures recommend_next_commanders scoring.
type NextCommanderRequest struct {
	CurrentCommanders []string
	StyleSteering     map[string]float64
	NoveltyWeight     float64
	TargetBracket     *float64
	ColorMode         string // any, different_colors, exact_colors, include_colors
	Colors            []string
	AllowProxies      bool
	Limit             int
}

// CommanderResult represents a recommended or similar commander.
type CommanderResult struct {
	Name       string
	Score      float64
	Similarity float64
	Colors     []string
	ColorGroup string
	ManaValue  float64
	Type       string
	USD        float64
	EUR        float64
	Tags       []string
}

// RecommendNextCommanders scores all 3700+ commanders in 64D space.
func (s *Store) RecommendNextCommanders(req NextCommanderRequest) ([]CommanderResult, error) {
	if err := s.ensureLightLoaded(); err != nil {
		return nil, err
	}
	if req.Limit <= 0 {
		req.Limit = 10
	}
	if req.Limit > 50 {
		req.Limit = 50
	}
	steerVec := s.computeSteeringVector(req.StyleSteering)

	excluded := make(map[string]bool, len(req.CurrentCommanders))
	currentColorSet := make(map[string]bool)
	var portfolioVec []float64
	portfolioCount := 0
	for _, raw := range req.CurrentCommanders {
		if exact, ok := s.resolveCommanderName(raw); ok {
			excluded[exact] = true
			vec := s.cmdEmbeddings[exact]
			if portfolioVec == nil {
				portfolioVec = make([]float64, len(vec))
			}
			for i := range vec {
				portfolioVec[i] += float64(vec[i])
			}
			portfolioCount++
			for _, c := range s.metadata[exact].CI {
				currentColorSet[strings.ToUpper(c)] = true
			}
		} else {
			excluded[strings.TrimSpace(raw)] = true
		}
	}
	var portfolioF32 []float32
	if portfolioCount > 0 {
		portfolioF32 = make([]float32, len(portfolioVec))
		for i := range portfolioVec {
			portfolioF32[i] = float32(portfolioVec[i] / float64(portfolioCount))
		}
	}

	targetBracket := 2.5
	if req.TargetBracket != nil {
		targetBracket = *req.TargetBracket
	}
	targetColors := normalizeColors(req.Colors)
	colorMode := strings.ToLower(strings.TrimSpace(req.ColorMode))

	results := make([]CommanderResult, 0, len(s.cmdEmbeddings))
	for name, vec := range s.cmdEmbeddings {
		if excluded[name] {
			continue
		}
		meta := s.metadata[name]
		proj := s.projections[name]
		ci := normalizeColors(meta.CI)
		if len(ci) == 0 && len(proj.Colors) > 0 {
			ci = normalizeColors(proj.Colors)
		}

		// Apply color filters strictly for exact/include modes.
		switch colorMode {
		case "exact_colors":
			if len(targetColors) > 0 && !sameColors(ci, targetColors) {
				continue
			}
		case "include_colors":
			if len(targetColors) > 0 && !colorSubset(targetColors, ci) {
				continue
			}
		}

		score := 0.5
		if steerVec != nil {
			score += 0.35 * cosineSimilarity(vec, steerVec)
		}
		if portfolioF32 != nil {
			sim := cosineSimilarity(vec, portfolioF32)
			score += req.NoveltyWeight * (1.0 - sim)
		}
		if colorMode == "different_colors" && len(currentColorSet) > 0 {
			overlap := 0
			for _, c := range ci {
				if currentColorSet[c] {
					overlap++
				}
			}
			switch {
			case overlap == 0:
				score += 0.15
			case overlap < len(ci):
				score += 0.05
			default:
				score -= 0.10
			}
		}
		cmdBracket := 2.5 + 0.3*float64(len(ci))
		bFit := gaussianBracketFit(cmdBracket, targetBracket, 0.6)
		score *= 0.7 + 0.3*bFit

		usd := meta.USD
		eur := meta.EUR
		if usd == 0 {
			usd = proj.USD
		}
		if eur == 0 {
			eur = proj.EUR
		}
		if !req.AllowProxies && usd > 50.0 {
			penalty := math.Max(0.4, 1.0-(usd-50.0)/200.0)
			score *= penalty
		}

		tags := meta.Tags
		if len(tags) == 0 {
			tags = proj.Tags
		}
		results = append(results, CommanderResult{
			Name:       name,
			Score:      math.Round(score*10000) / 10000,
			Colors:     ci,
			ColorGroup: proj.ColorGroup,
			ManaValue:  meta.MV,
			Type:       proj.Type,
			USD:        usd,
			EUR:        eur,
			Tags:       tags,
		})
	}

	slices.SortFunc(results, func(a, b CommanderResult) int {
		if b.Score > a.Score {
			return 1
		}
		if b.Score < a.Score {
			return -1
		}
		return strings.Compare(a.Name, b.Name)
	})
	if len(results) > req.Limit {
		results = results[:req.Limit]
	}
	return results, nil
}

// SimilarCommandersRequest configures find_similar_commanders.
type SimilarCommandersRequest struct {
	Commander string
	Mode      string // "similar" (default) or "contrast"
	Colors    []string
	Limit     int
}

// FindSimilarCommanders returns nearest or most contrasting commanders in 64D space.
func (s *Store) FindSimilarCommanders(req SimilarCommandersRequest) (CommanderResult, []CommanderResult, error) {
	if err := s.ensureLightLoaded(); err != nil {
		return CommanderResult{}, nil, err
	}
	if req.Limit <= 0 {
		req.Limit = 10
	}
	if req.Limit > 50 {
		req.Limit = 50
	}
	exact, ok := s.resolveCommanderName(req.Commander)
	if !ok {
		return CommanderResult{}, nil, fmt.Errorf("%w: %q", ErrCommanderNotFound, req.Commander)
	}
	targetVec := s.cmdEmbeddings[exact]
	targetMeta := s.metadata[exact]
	targetProj := s.projections[exact]
	targetInfo := CommanderResult{
		Name:       exact,
		Colors:     normalizeColors(targetMeta.CI),
		ColorGroup: targetProj.ColorGroup,
		ManaValue:  targetMeta.MV,
		Type:       targetProj.Type,
		USD:        targetMeta.USD,
		EUR:        targetMeta.EUR,
		Tags:       targetProj.Tags,
	}
	filterColors := normalizeColors(req.Colors)
	contrast := strings.EqualFold(req.Mode, "contrast")

	var out []CommanderResult
	for name, vec := range s.cmdEmbeddings {
		if name == exact {
			continue
		}
		meta := s.metadata[name]
		proj := s.projections[name]
		ci := normalizeColors(meta.CI)
		if len(filterColors) > 0 && !sameColors(ci, filterColors) {
			continue
		}
		sim := cosineSimilarity(targetVec, vec)
		score := sim
		if contrast {
			score = 1.0 - sim
		}
		out = append(out, CommanderResult{
			Name:       name,
			Score:      math.Round(score*10000) / 10000,
			Similarity: math.Round(sim*10000) / 10000,
			Colors:     ci,
			ColorGroup: proj.ColorGroup,
			ManaValue:  meta.MV,
			Type:       proj.Type,
			USD:        meta.USD,
			EUR:        meta.EUR,
			Tags:       proj.Tags,
		})
	}
	slices.SortFunc(out, func(a, b CommanderResult) int {
		if b.Score > a.Score {
			return 1
		}
		if b.Score < a.Score {
			return -1
		}
		return strings.Compare(a.Name, b.Name)
	})
	if len(out) > req.Limit {
		out = out[:req.Limit]
	}
	return targetInfo, out, nil
}

// CardRecommendRequest configures recommend_cards_steerable.
type CardRecommendRequest struct {
	Commander     string
	Colors        []string
	CurrentCards  []string
	StyleSteering map[string]float64
	TargetBracket *float64
	AllowProxies  bool
	Limit         int
}

// CardResult represents a style-steered card recommendation.
type CardResult struct {
	Name  string
	Score float64
	MV    float64
	CI    []string
	USD   float64
	EUR   float64
	Tags  []string
}

// RecommendCardsSteerable ranks Commander-legal cards using 64D embeddings + style steering.
func (s *Store) RecommendCardsSteerable(req CardRecommendRequest) ([]CardResult, error) {
	if err := s.ensureCardsLoaded(); err != nil {
		return nil, err
	}
	if req.Limit <= 0 {
		req.Limit = 20
	}
	if req.Limit > 100 {
		req.Limit = 100
	}

	var cmdVec []float32
	var allowedColors []string
	excluded := make(map[string]bool, len(req.CurrentCards)+1)
	for _, c := range req.CurrentCards {
		excluded[strings.ToLower(strings.TrimSpace(c))] = true
		front, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(c)), " // ")
		excluded[strings.TrimSpace(front)] = true
	}

	if req.Commander != "" {
		if exact, ok := s.resolveCommanderName(req.Commander); ok {
			cmdVec = s.cmdEmbeddings[exact]
			allowedColors = normalizeColors(s.metadata[exact].CI)
			excluded[strings.ToLower(exact)] = true
		} else {
			return nil, fmt.Errorf("%w: %q", ErrCommanderNotFound, req.Commander)
		}
	}
	if len(req.Colors) > 0 {
		allowedColors = normalizeColors(req.Colors)
	}
	steerVec := s.computeSteeringVector(req.StyleSteering)
	targetBracket := 2.5
	if req.TargetBracket != nil {
		targetBracket = *req.TargetBracket
	}

	var out []CardResult
	for name, vec := range s.cardEmbeddings {
		low := strings.ToLower(strings.TrimSpace(name))
		front, _, _ := strings.Cut(low, " // ")
		if excluded[low] || excluded[strings.TrimSpace(front)] {
			continue
		}
		meta := s.metadata[name]
		if len(allowedColors) > 0 || req.Commander != "" {
			if !colorSubset(meta.CI, allowedColors) {
				continue
			}
		}
		score := 0.5
		if cmdVec != nil {
			score += 0.3 * cosineSimilarity(vec, cmdVec)
		}
		if steerVec != nil {
			score += 0.4 * cosineSimilarity(vec, steerVec)
		}
		if targetBracket >= 3.0 {
			if slices.Contains(meta.Tags, "instant_interaction") || slices.Contains(meta.Tags, "spellslinger") {
				score += 0.15
			}
		}
		if !req.AllowProxies && meta.USD > 30.0 {
			penalty := math.Max(0.5, 1.0-(meta.USD-30.0)/150.0)
			score *= penalty
		}
		out = append(out, CardResult{
			Name:  name,
			Score: math.Round(score*10000) / 10000,
			MV:    meta.MV,
			CI:    meta.CI,
			USD:   meta.USD,
			EUR:   meta.EUR,
			Tags:  meta.Tags,
		})
	}
	slices.SortFunc(out, func(a, b CardResult) int {
		if b.Score > a.Score {
			return 1
		}
		if b.Score < a.Score {
			return -1
		}
		return strings.Compare(a.Name, b.Name)
	})
	if len(out) > req.Limit {
		out = out[:req.Limit]
	}
	return out, nil
}
