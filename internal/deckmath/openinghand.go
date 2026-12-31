package deckmath

import (
	"fmt"
	"math"
	"math/rand/v2"
	"regexp"
	"strings"
)

// StrategyConfig configures opening hand evaluation thresholds.
type StrategyConfig struct {
	Preset         string // control, midrange, aggro, combo, custom
	MinLands       int
	MaxLands       int
	IdealLands     []int
	MinRamp        int
	MinDraw        int
	MinInteraction int
}

// GetStrategyPreset returns the built-in opening hand preset configuration.
func GetStrategyPreset(preset string) StrategyConfig {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "control", "marchesa-aikido":
		return StrategyConfig{Preset: "control", MinLands: 2, MaxLands: 4, IdealLands: []int{3, 4}, MinRamp: 1, MinDraw: 1, MinInteraction: 1}
	case "aggro":
		return StrategyConfig{Preset: "aggro", MinLands: 2, MaxLands: 3, IdealLands: []int{2, 3}}
	case "combo":
		return StrategyConfig{Preset: "combo", MinLands: 2, MaxLands: 4, IdealLands: []int{2, 3}, MinRamp: 1, MinDraw: 1}
	case "custom":
		return StrategyConfig{Preset: "custom", MinLands: 2, MaxLands: 4, IdealLands: []int{3}}
	default:
		return StrategyConfig{Preset: "midrange", MinLands: 2, MaxLands: 4, IdealLands: []int{3, 4}, MinRamp: 1}
	}
}

// TacticalRole flags a card's opening-hand tactical role.
type TacticalRole struct {
	IsLand        bool
	IsRamp        bool
	IsDraw        bool
	IsPillowfort  bool
	IsRattlesnake bool
	IsRemoval     bool
	IsProtection  bool
}

var (
	ohTreasureRx   = regexp.MustCompile(`(?i)(?:create|creates)\s+(?:a|two|three|\d+)?\s*(?:tapped\s+)?(?:treasure|gold)\s*tokens?`)
	ohRampAddRx    = regexp.MustCompile(`(?i)\badd\s+(?:\{[wubrgc0-9]\}+|one|two|three|mana of any|any color)`)
	ohDrawRx       = regexp.MustCompile(`(?i)(?:draw|draws)\s+(?:a|two|three|\d+)\s+cards?`)
	ohPillowfortRx = regexp.MustCompile(`(?i)can't attack you|attacks you(?:\s+or\s+a\s+planeswalker)?\s+costs|prevent all damage that would be dealt to you|creatures can't attack`)
	ohRattleRx     = regexp.MustCompile(`(?i)prevent that damage.*deals damage|whenever a creature deals damage to you.*destroy`)
	ohRemovalRx    = regexp.MustCompile(`(?i)(?:destroy|exile)\s+target\s+(?:creature|permanent|nonland|artifact|enchantment)`)
	ohProtectRx    = regexp.MustCompile(`(?i)gain(?:s)?\s+(?:hexproof|indestructible|protection)|phase\s+out|counter\s+target\s+spell`)
)

// ClassifyTacticalRole detects opening-hand tactical roles for a card.
func ClassifyTacticalRole(card Card) TacticalRole {
	tl := strings.ToLower(card.FrontTypeLine())
	oracle := strings.ToLower(card.CombinedOracle())
	key := NormalizedKey(card.Name)
	mv := card.ManaValue
	if card.EffectiveMV != nil {
		mv = *card.EffectiveMV
	}
	isLand := card.IsLand || strings.HasPrefix(tl, "land") || tl == "land" || ClassifyMDFC(card) != ""
	isTreasure := ohTreasureRx.MatchString(oracle) || key == "generous plunderer" || key == "curse of opulence"
	isRamp := (strings.EqualFold(card.Category, "Ramp") && mv <= 3) ||
		(!isLand && mv <= 3 && isTreasure) ||
		(!isLand && mv <= 2 && ohRampAddRx.MatchString(oracle))
	isDraw := strings.EqualFold(card.Category, "Card Draw") || (!isLand && mv <= 3 && ohDrawRx.MatchString(oracle))
	isPillow := ohPillowfortRx.MatchString(oracle) ||
		toSet("ghostly prison", "solitary confinement", "sphere of safety", "crawlspace", "propaganda", "island sanctuary")[key]
	isRattle := ohRattleRx.MatchString(oracle) ||
		toSet("inkshield", "deflecting palm", "comeuppance", "brash taunter", "dauthi voidwalker", "no mercy", "boros reckoner", "stuffy doll")[key]
	isRemoval := strings.EqualFold(card.Category, "Targeted Removal") || strings.EqualFold(card.Category, "Board Wipe") || ohRemovalRx.MatchString(oracle)
	isProt := strings.EqualFold(card.Category, "Protection") || ohProtectRx.MatchString(oracle) ||
		toSet("teferi's protection", "flawless maneuver", "boros charm", "deflecting swat")[key]
	return TacticalRole{
		IsLand: isLand, IsRamp: isRamp, IsDraw: isDraw, IsPillowfort: isPillow,
		IsRattlesnake: isRattle, IsRemoval: isRemoval, IsProtection: isProt,
	}
}

type simCard struct {
	card     Card
	role     TacticalRole
	mv       float64
	produces []string
}

func evaluateSimHand(hand []simCard, identity []string, cfg StrategyConfig) (string, int, bool) {
	lands, ramp, draw, pillow, rattle, removal, prot, t1, t2, t3 := 0, 0, 0, 0, 0, 0, 0, 0, 0, 0
	colors := make(map[string]bool)
	for _, sc := range hand {
		if sc.role.IsLand {
			lands++
			for _, col := range sc.produces {
				colors[col] = true
			}
		} else {
			if sc.mv <= 1 {
				t1++
			}
			if sc.mv <= 2 {
				t2++
			}
			if sc.mv <= 3 {
				t3++
			}
		}
		if sc.role.IsRamp {
			ramp++
			for _, col := range sc.produces {
				colors[col] = true
			}
		}
		if sc.role.IsDraw {
			draw++
		}
		if sc.role.IsPillowfort {
			pillow++
		}
		if sc.role.IsRattlesnake {
			rattle++
		}
		if sc.role.IsRemoval {
			removal++
		}
		if sc.role.IsProtection {
			prot++
		}
	}

	tier := "playable"
	switch cfg.Preset {
	case "control":
		switch {
		case lands <= 1 || lands >= 6 || t3 == 0:
			tier = "mulligan"
		case lands == 3 && ramp >= 1 && (draw >= 1 || pillow >= 1 || rattle >= 1 || removal >= 1):
			tier = "ideal"
		case lands == 2 && ramp >= 1 && (t2 >= 2 || draw >= 1):
			tier = "ideal"
		case (lands == 2 && ramp == 0) || lands == 5:
			tier = "risky"
		}
	case "aggro":
		switch {
		case lands < 2 || lands >= 5 || (t1 == 0 && t2 == 0):
			tier = "mulligan"
		case lands <= 3 && t1 >= 1 && t2 >= 1:
			tier = "ideal"
		}
	case "combo":
		switch {
		case lands < 2 || lands > 4:
			tier = "mulligan"
		case ramp == 0 && draw == 0:
			tier = "risky"
		case t2 >= 1 && (ramp >= 1 || draw >= 1):
			tier = "ideal"
		}
	case "custom":
		inter := removal + prot
		switch {
		case lands < cfg.MinLands || lands > cfg.MaxLands:
			tier = "mulligan"
		case ramp < cfg.MinRamp || draw < cfg.MinDraw || inter < cfg.MinInteraction || t3 == 0:
			tier = "risky"
		default:
			tier = "ideal"
		}
	default: // midrange
		isIdeal := false
		for _, il := range cfg.IdealLands {
			if lands == il {
				isIdeal = true
				break
			}
		}
		switch {
		case lands < cfg.MinLands || lands > cfg.MaxLands || t3 == 0:
			tier = "mulligan"
		case isIdeal && ramp >= cfg.MinRamp && draw >= cfg.MinDraw:
			tier = "ideal"
		case lands == 2 && ramp == 0:
			tier = "risky"
		}
	}

	hasAll := true
	for _, col := range identity {
		if !colors[col] {
			hasAll = false
			break
		}
	}
	if !hasAll && len(identity) > 1 && tier == "ideal" {
		tier = "playable"
	}
	return tier, lands, hasAll
}

// MonteCarloResult summarizes opening hand simulation statistics.
type MonteCarloResult struct {
	Preset                        string
	Iterations                    int
	DeckLibrarySize               int
	IdealPct                      float64
	PlayablePct                   float64
	RiskyPct                      float64
	MulliganPct                   float64
	KeepableInitialPct            float64
	KeepableWithFreeMulliganPct   float64
	AllCommanderColorsInHandPct   float64
	AvgLandsInHand                float64
}

// RunOpeningHandMonteCarlo runs a Monte Carlo simulation of 7-card opening hands.
// When seed is non-zero, the simulation is deterministic.
func RunOpeningHandMonteCarlo(cards []Card, explicitIdentity []string, cfg StrategyConfig, iterations int, seed uint64) MonteCarloResult {
	if iterations <= 0 {
		iterations = 10000
	}
	if iterations > 50000 {
		iterations = 50000
	}
	identity := UniqueColorIdentity(cards, explicitIdentity)

	var pool []simCard
	for _, c := range cards {
		if c.IsCommander || strings.EqualFold(c.Board, "commanders") ||
			strings.EqualFold(c.Board, "maybeboard") || strings.EqualFold(c.Board, "sideboard") {
			continue
		}
		role := ClassifyTacticalRole(c)
		mv := c.ManaValue
		if c.EffectiveMV != nil {
			mv = *c.EffectiveMV
		}
		sc := simCard{
			card:     c,
			role:     role,
			mv:       mv,
			produces: GetCardProducedColors(c, identity),
		}
		for range c.Qty() {
			pool = append(pool, sc)
		}
	}
	if len(pool) < 7 {
		return MonteCarloResult{Preset: cfg.Preset, Iterations: 0, DeckLibrarySize: len(pool)}
	}

	var rng *rand.Rand
	if seed != 0 {
		rng = rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)) //nolint:gosec // non-crypto Monte Carlo PRNG
	} else {
		rng = rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())) //nolint:gosec // non-crypto Monte Carlo PRNG
	}

	buf := make([]simCard, len(pool))
	copy(buf, pool)
	ideal, playable, risky, mull, allCol, totalLands := 0, 0, 0, 0, 0, 0
	for range iterations {
		// Partial Fisher-Yates for the first 7 cards.
		for i := range 7 {
			j := i + rng.IntN(len(buf)-i)
			buf[i], buf[j] = buf[j], buf[i]
		}
		tier, lands, hasAll := evaluateSimHand(buf[:7], identity, cfg)
		switch tier {
		case "ideal":
			ideal++
		case "playable":
			playable++
		case "risky":
			risky++
		default:
			mull++
		}
		if hasAll {
			allCol++
		}
		totalLands += lands
	}

	n := float64(iterations)
	mullProb := float64(mull) / n
	keepFree := (1.0 - mullProb*mullProb) * 100.0
	return MonteCarloResult{
		Preset:                      cfg.Preset,
		Iterations:                  iterations,
		DeckLibrarySize:             len(pool),
		IdealPct:                    round1(float64(ideal) / n * 100),
		PlayablePct:                 round1(float64(playable) / n * 100),
		RiskyPct:                    round1(float64(risky) / n * 100),
		MulliganPct:                 round1(mullProb * 100),
		KeepableInitialPct:          round1(float64(ideal+playable) / n * 100),
		KeepableWithFreeMulliganPct: round1(keepFree),
		AllCommanderColorsInHandPct: round1(float64(allCol) / n * 100),
		AvgLandsInHand:              round2(float64(totalLands) / n),
	}
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// FormatOpeningHandMonteCarlo formats Monte Carlo simulation results as Markdown.
func FormatOpeningHandMonteCarlo(title string, r MonteCarloResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Opening Hand Monte Carlo Simulation: %s\n\n", title)
	fmt.Fprintf(&b, "- **Preset:** `%s` | **Iterations:** %d | **Library Size:** %d\n", r.Preset, r.Iterations, r.DeckLibrarySize)
	fmt.Fprintf(&b, "- **Keepable (Initial 7):** **%.1f%%** (Ideal %.1f%% + Playable %.1f%%)\n",
		r.KeepableInitialPct, r.IdealPct, r.PlayablePct)
	fmt.Fprintf(&b, "- **Keepable (w/ 1 Free London Mulligan):** **%.1f%%**\n", r.KeepableWithFreeMulliganPct)
	fmt.Fprintf(&b, "- **Risky:** %.1f%% | **Mulligan:** %.1f%%\n", r.RiskyPct, r.MulliganPct)
	fmt.Fprintf(&b, "- **Avg Lands in Opening 7:** %.2f\n", r.AvgLandsInHand)
	fmt.Fprintf(&b, "- **All Commander Colors in Hand:** %.1f%%\n", r.AllCommanderColorsInHandPct)
	return b.String()
}
