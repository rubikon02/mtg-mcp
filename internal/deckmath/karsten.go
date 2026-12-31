package deckmath

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

// Frank Karsten Commander land formula constants:
// Target Lands = 31.42 + 3.13 * avgMV - 0.28 * (Early Consistent Ramp/Draw).
const (
	KarstenBase          = 31.42
	KarstenMVCoeff       = 3.13
	KarstenRampDrawCoeff = 0.28
	UntappedMDFCWeight   = 0.74
	TappedMDFCWeight     = 0.38
	BouncelandWeight     = 1.0
)

// KarstenDisclaimer is attached to every Karsten tool description and output.
const KarstenDisclaimer = "IMPORTANT DISCLAIMER: Frank Karsten's formula is ONLY a general directional guideline, " +
	"NOT a rigid target. Even in calculator mode with perfectly chosen inputs, a specific deck can legitimately " +
	"want a completely different land count (e.g., Landfall, cantrip/loot engines, draw in the command zone, " +
	"low-curve aggro/cEDH, mana-dork-heavy builds, or high-risk treasure strategies). You must evaluate for " +
	"yourself which cards truly act as early, consistent ramp or card draw (and which are conditional, " +
	"commander-dependent, or cast via reduced effective mana value) rather than trusting the heuristic counts blindly."

func knownEffectiveMVOverrides() map[string]float64 {
	return map[string]float64{
		// Delve & board-state staples
		"blasphemous act":          1,
		"dig through time":         2,
		"treasure cruise":          1,
		"temporal trespass":        3,
		"murktide regent":          2,
		"tasigur, the golden fang": 1,
		"gurmag angler":            1,
		"hooting mandrills":        1,
		"tombscourer":              2,
		"logic knot":               2,
		"become immense":           1,
		"vanquish the horde":       2,
		"the great henge":          4,
		"scion of draco":           2,
		"ghalta, primal hunger":    2,
		"avatar of woe":            2,
		"emrakul, the promised end": 6,
		"into the story":           4,
		// Free / pitch spells
		"force of will":       0,
		"force of negation":   0,
		"fierce guardianship": 0,
		"deflecting swat":     0,
		"deadly rollick":      0,
		"flawless maneuver":   0,
		"obscuring haze":      0,
		"submerge":            0,
		"misdirection":        0,
		"mindbreak trap":      0,
		"snuff out":           0,
		"gush":                0,
		"invigorate":          0,
		"commandeer":          0,
		"pact of negation":    0,
		"summoner's pact":     0,
		"slaughter pact":      0,
		"intervention pact":   0,
		"pact of the titan":   0,
		// Evoke / MH2 Incarnation cycle
		"solitude":  0,
		"fury":      0,
		"grief":     0,
		"subtlety":  0,
		"endurance": 0,
		// Affinity & Convoke
		"thoughtcast":           1,
		"thought monitor":       1,
		"frogmite":              0,
		"myr enforcer":          1,
		"sojourner's companion": 1,
		"kappa cannoneer":       2,
		"chord of calling":      3,
		"clever concealment":    2,
		"stoke the flames":      0,
	}
}

func conditionalEngineNames() map[string]bool {
	return map[string]bool{
		"generous plunderer":       true,
		"curse of opulence":        true,
		"lotho, corrupt shirriff":  true,
		"skullclamp":               true,
		"flumph":                   true,
		"queen marchesa":           true,
		"smothering tithe":         true,
		"trouble in pairs":         true,
		"esper sentinel":           true,
		"morbid opportunist":       true,
		"kain, traitorous dragoon": true,
		"gleaming splendor":        true,
		"rhystic study":            true,
		"mystic remora":            true,
		"phyrexian arena":          true,
		"black market connections": true,
		"sylvan library":           true,
		"monologue tax":            true,
		"smuggler's share":         true,
		"dark confidant":           true,
		"ledger shredder":          true,
		"faerie mastermind":        true,
		"ragavan, nimble pilferer": true,
		"professional face-breaker": true,
		"grim hireling":            true,
		"captain lannery storm":    true,
	}
}

func untappedMDFCNames() map[string]bool {
	return map[string]bool{
		// MH3 bolt-land cycle
		"fell the profane":        true,
		"witch enchanter":         true,
		"sink into stupor":        true,
		"sundering eruption":      true,
		"disciple of freyalise":   true,
		"hydroelectric specimen":  true,
		"pinnacle monk":           true,
		"boggart trawler":         true,
		// Zendikar Rising mythic 3-life cycle
		"emeria's call":        true,
		"sea gate restoration": true,
		"agadeem's awakening":  true,
		"shatterskull smashing": true,
		"turntimber symbiosis": true,
	}
}

func tappedMDFCNames() map[string]bool {
	return map[string]bool{
		// Zendikar Rising
		"kabira takedown": true, "makindi stampede": true, "sejiri shelter": true, "skyclave cleric": true,
		"beyeen veil": true, "jwari disruption": true, "silundi vision": true, "umara wizard": true,
		"blackbloom rogue": true, "hagra mauling": true, "malakir rebirth": true, "pelakka predation": true,
		"zof consumption": true, "akoum warrior": true, "kazuul's fury": true, "song-mad treachery": true,
		"spikefield hazard": true, "valakut awakening": true, "bala ged recovery": true, "khalni ambush": true,
		"tangled florahedron": true, "vastwood surge": true,
		// MH3
		"razorgrass ambush": true, "waterlogged teachings": true, "revitalizing repast": true,
		"bridgeworks rapid": true, "stump stomp": true, "strength of the harvest": true,
		"dichotomous tutor": true, "legion leadership": true, "bloodsoaked insight": true,
		"rush of inspiration": true, "glasswing grace": true, "suppression ray": true,
		"revitalizing repast // reserve pool": true, "drowner of truth": true, "revitalizing": true,
		"razorgrass ambush // razorgrass field": true, "revitalizing repast // old": true,
		"vitality flood": true,
	}
}

// GetEffectiveMVOverride returns the known effective MV override for a card name, if any.
func GetEffectiveMVOverride(name string) (float64, bool) {
	v, ok := knownEffectiveMVOverrides()[NormalizedKey(name)]
	return v, ok
}

// IsSpellLandMDFC reports whether card is a modal double-faced card with a non-land front and land back.
func IsSpellLandMDFC(card Card) bool {
	if card.MDFCType == "untapped" || card.MDFCType == "tapped" {
		return true
	}
	frontKey := NormalizedKey(card.Name)
	if untappedMDFCNames()[frontKey] || tappedMDFCNames()[frontKey] {
		return true
	}
	frontType := strings.ToLower(card.FrontTypeLine())
	backType := strings.ToLower(card.BackTypeLine())
	if backType != "" && !strings.Contains(frontType, "land") && strings.Contains(backType, "land") {
		return true
	}
	return false
}

// ClassifyMDFC classifies a spell-land MDFC as "untapped", "tapped", or "" (not a spell-land MDFC).
func ClassifyMDFC(card Card) string {
	if card.MDFCType == "untapped" || card.MDFCType == "tapped" {
		return card.MDFCType
	}
	frontKey := NormalizedKey(card.Name)
	if untappedMDFCNames()[frontKey] {
		return "untapped"
	}
	if tappedMDFCNames()[frontKey] {
		return "tapped"
	}
	if !IsSpellLandMDFC(card) {
		return ""
	}
	oracle := strings.ToLower(card.BackOracle())
	if oracle == "" {
		oracle = strings.ToLower(card.CombinedOracle())
	}
	if strings.Contains(oracle, "pay 3 life") {
		return "untapped"
	}
	if strings.Contains(oracle, "enters tapped") || strings.Contains(oracle, "enters the battlefield tapped") {
		return "tapped"
	}
	return "tapped"
}

// IsNonLandCard reports whether card counts toward non-land average MV.
// Spell-land MDFCs with mana value > 0 count as non-land spells.
func IsNonLandCard(card Card) bool {
	if IsSpellLandMDFC(card) && card.ManaValue > 0 {
		return true
	}
	if card.IsLand {
		return false
	}
	tl := strings.ToLower(strings.TrimSpace(card.FrontTypeLine()))
	if strings.HasPrefix(tl, "land") || tl == "land" || strings.Contains(tl, "basic land") || strings.Contains(tl, "basic snow land") {
		return false
	}
	return true
}

// ComputeKarstenLandTarget returns 31.42 + 3.13*avgMV - 0.28*cheapRampDrawCount, rounded to 2 decimals.
func ComputeKarstenLandTarget(avgMV, cheapRampDrawCount float64) float64 {
	raw := KarstenBase + KarstenMVCoeff*avgMV - KarstenRampDrawCoeff*cheapRampDrawCount
	return round2(raw)
}

// ComputeEffectiveLands computes effective land count including MDFCs and bouncelands.
func ComputeEffectiveLands(regularLands, untappedMDFCs, tappedMDFCs, bouncelands int) float64 {
	eff := float64(regularLands) +
		float64(bouncelands)*BouncelandWeight +
		float64(untappedMDFCs)*UntappedMDFCWeight +
		float64(tappedMDFCs)*TappedMDFCWeight
	return round2(eff)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// KarstenCandidate records a card detected heuristically as cheap ramp, cheap draw, or conditional engine.
type KarstenCandidate struct {
	Name        string
	ManaValue   float64
	EffectiveMV float64
	Reason      string
}

// KarstenDeckResult summarizes Karsten land math for a full decklist.
type KarstenDeckResult struct {
	RawAvgMV            float64
	EffectiveAvgMV      float64
	UsedAvgMV           float64
	RegularLands        int
	Bouncelands         int
	UntappedMDFCs       int
	TappedMDFCs         int
	AuthorTaggedLands   []string
	EffectiveLands      float64
	NonLandCount        int
	HeuristicRampDraw   []KarstenCandidate
	ConditionalEngines  []KarstenCandidate
	EffectiveMVApplied  []string
	TargetWithHeuristic float64
	TargetWithAll       float64
	TargetCustom        *float64
	CustomRampDraw      *float64
	Delta               float64
	Disclaimer          string
}

var (
	rampOracleRx = regexp.MustCompile(`(?i)\badd\s+(?:\{[wubrgc0-9]+\}|one mana|two mana|three mana|mana of any|any color)|search your library for (?:a|up to two|up to \w+)?\s*(?:basic\s+)?(?:land|plains|island|swamp|mountain|forest)`)
	drawOracleRx = regexp.MustCompile(`(?i)\b(?:draw|draws)\s+(?:a|two|three|\d+)\s+cards?\b|\blook at the top\b.*\bput (?:one|two|a card) into your hand\b`)
	landcycleRx  = regexp.MustCompile(`(?i)\b(?:plains|island|swamp|mountain|forest|basic land)cycling\b`)
)

// AnalyzeKarstenDeck computes Karsten land targets and diagnostic candidate lists for a deck.
func AnalyzeKarstenDeck(
	cards []Card,
	useEffectiveMV bool,
	customOverrides map[string]float64,
	customRampDraw *float64,
) KarstenDeckResult {
	res := KarstenDeckResult{Disclaimer: KarstenDisclaimer}
	var rawMVSum, effMVSum float64
	var nonLandTotal int

	overrides := knownEffectiveMVOverrides()
	condNames := conditionalEngineNames()

	for _, card := range cards {
		if card.IsCommander || strings.EqualFold(card.Board, "commanders") {
			continue
		}
		qty := card.Qty()
		tlLower := strings.ToLower(card.FrontTypeLine())
		oracleLower := strings.ToLower(card.CombinedOracle())

		mdfcKind := ClassifyMDFC(card)
		isBaseLand := card.IsLand || strings.HasPrefix(tlLower, "land") || tlLower == "land" ||
			strings.Contains(tlLower, "basic land") || strings.Contains(tlLower, "basic snow land")

		if mdfcKind != "" {
			if mdfcKind == "untapped" {
				res.UntappedMDFCs += qty
			} else {
				res.TappedMDFCs += qty
			}
		} else if isBaseLand {
			if bounceLands()[NormalizedKey(card.Name)] {
				res.Bouncelands += qty
			} else {
				res.RegularLands += qty
			}
		} else if card.HasAuthorTag("lands") || card.HasAuthorTag("land") {
			res.AuthorTaggedLands = append(res.AuthorTaggedLands, card.Name)
		}

		if !IsNonLandCard(card) {
			continue
		}

		rawMV := card.ManaValue
		effMV := rawMV
		applied := false
		if card.EffectiveMV != nil {
			effMV = *card.EffectiveMV
			applied = effMV != rawMV
		} else if customOverrides != nil {
			if v, ok := customOverrides[NormalizedKey(card.Name)]; ok {
				effMV = v
				applied = effMV != rawMV
			}
		}
		if !applied {
			if v, ok := overrides[NormalizedKey(card.Name)]; ok {
				effMV = v
				applied = effMV != rawMV
			}
		}
		if applied {
			res.EffectiveMVApplied = append(res.EffectiveMVApplied, fmt.Sprintf("%s (%.0f -> %.0f)", card.Name, rawMV, effMV))
		}

		rawMVSum += rawMV * float64(qty)
		effMVSum += effMV * float64(qty)
		nonLandTotal += qty

		activeMV := rawMV
		if useEffectiveMV {
			activeMV = effMV
		}

		frontKey := NormalizedKey(card.Name)
		if condNames[frontKey] {
			res.ConditionalEngines = append(res.ConditionalEngines, KarstenCandidate{
				Name: card.Name, ManaValue: rawMV, EffectiveMV: effMV, Reason: "conditional/opponent-dependent engine",
			})
			continue
		}

		isRamp := strings.EqualFold(card.Category, "Ramp") || card.HasAuthorTag("ramp") || rampOracleRx.MatchString(oracleLower)
		isDraw := strings.EqualFold(card.Category, "Card Draw") || card.HasAuthorTag("draw") || card.HasAuthorTag("card draw") || card.HasAuthorTag("cantrip") || drawOracleRx.MatchString(oracleLower)
		isLandcycler := landcycleRx.MatchString(oracleLower)

		if (isRamp || isDraw) && activeMV <= 2 {
			reason := "draw/cantrip MV<=2"
			if isRamp && isDraw {
				reason = "ramp + draw MV<=2"
			} else if isRamp {
				reason = "ramp MV<=2"
			}
			res.HeuristicRampDraw = append(res.HeuristicRampDraw, KarstenCandidate{
				Name: card.Name, ManaValue: rawMV, EffectiveMV: effMV, Reason: reason,
			})
		} else if isRamp || isDraw || isLandcycler {
			reason := "higher-MV ramp/draw (MV>2)"
			if isLandcycler {
				reason = "landcycler (evaluate manually)"
			}
			res.ConditionalEngines = append(res.ConditionalEngines, KarstenCandidate{
				Name: card.Name, ManaValue: rawMV, EffectiveMV: effMV, Reason: reason,
			})
		}
	}

	res.NonLandCount = nonLandTotal
	if nonLandTotal > 0 {
		res.RawAvgMV = round2(rawMVSum / float64(nonLandTotal))
		res.EffectiveAvgMV = round2(effMVSum / float64(nonLandTotal))
	}
	res.UsedAvgMV = res.RawAvgMV
	if useEffectiveMV {
		res.UsedAvgMV = res.EffectiveAvgMV
	}

	res.EffectiveLands = ComputeEffectiveLands(res.RegularLands, res.UntappedMDFCs, res.TappedMDFCs, res.Bouncelands)
	heuristicCount := float64(len(res.HeuristicRampDraw))
	allCount := heuristicCount + float64(len(res.ConditionalEngines))
	res.TargetWithHeuristic = ComputeKarstenLandTarget(res.UsedAvgMV, heuristicCount)
	res.TargetWithAll = ComputeKarstenLandTarget(res.UsedAvgMV, allCount)
	if customRampDraw != nil {
		t := ComputeKarstenLandTarget(res.UsedAvgMV, *customRampDraw)
		res.TargetCustom = &t
		res.CustomRampDraw = customRampDraw
		res.Delta = round2(res.EffectiveLands - t)
	} else {
		res.Delta = round2(res.EffectiveLands - res.TargetWithHeuristic)
	}

	slices.Sort(res.EffectiveMVApplied)
	slices.Sort(res.AuthorTaggedLands)
	return res
}

// FormatKarstenCalculator formats calculator-mode results with the mandatory disclaimer.
func FormatKarstenCalculator(avgMV, cheapRampDraw float64, regularLands, untappedMDFC, tappedMDFC, bouncelands int) string {
	target := ComputeKarstenLandTarget(avgMV, cheapRampDraw)
	var b strings.Builder
	b.WriteString("# Frank Karsten Land Count Calculator\n\n")
	fmt.Fprintf(&b, "> **%s**\n\n", KarstenDisclaimer)
	fmt.Fprintf(&b, "- **Formula:** `31.42 + 3.13 × %.2f - 0.28 × %.2f`\n", avgMV, cheapRampDraw)
	fmt.Fprintf(&b, "- **Suggested Target Lands (directional only):** **%.2f** (approx. %d)\n", target, int(math.Round(target)))
	if regularLands+untappedMDFC+tappedMDFC+bouncelands > 0 {
		eff := ComputeEffectiveLands(regularLands, untappedMDFC, tappedMDFC, bouncelands)
		delta := round2(eff - target)
		fmt.Fprintf(&b, "- **Effective Lands:** **%.2f** (Regular: %d, Bouncelands: %d, Untapped MDFC ×0.74: %d, Tapped MDFC ×0.38: %d)\n",
			eff, regularLands, bouncelands, untappedMDFC, tappedMDFC)
		fmt.Fprintf(&b, "- **Delta vs. Suggestion:** %+.2f\n", delta)
	}
	return b.String()
}

// FormatKarstenDeck formats deck-mode Karsten diagnostics with the mandatory disclaimer.
func FormatKarstenDeck(title string, r KarstenDeckResult, useEffectiveMV bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Frank Karsten Land Analysis: %s\n\n", title)
	fmt.Fprintf(&b, "> **%s**\n\n", r.Disclaimer)
	mvLabel := "Raw"
	if useEffectiveMV {
		mvLabel = "Effective"
	}
	fmt.Fprintf(&b, "- **Non-land spells counted:** %d (commander excluded)\n", r.NonLandCount)
	fmt.Fprintf(&b, "- **Avg MV:** Raw %.2f | Effective %.2f (using **%s: %.2f**)\n",
		r.RawAvgMV, r.EffectiveAvgMV, mvLabel, r.UsedAvgMV)
	fmt.Fprintf(&b, "- **Lands:** %d regular + %d bouncelands + %d untapped MDFCs (×0.74) + %d tapped MDFCs (×0.38) = **%.2f effective lands**\n",
		r.RegularLands, r.Bouncelands, r.UntappedMDFCs, r.TappedMDFCs, r.EffectiveLands)
	if len(r.AuthorTaggedLands) > 0 {
		fmt.Fprintf(&b, "- **Extra author-tagged `Lands` (review manually):** %s\n", strings.Join(r.AuthorTaggedLands, ", "))
	}
	b.WriteString("\n## Directional Suggestions\n")
	fmt.Fprintf(&b, "- With **%d heuristic MV≤2 ramp/draw candidates:** **%.2f** lands (Δ %+.2f)\n",
		len(r.HeuristicRampDraw), r.TargetWithHeuristic, round2(r.EffectiveLands-r.TargetWithHeuristic))
	fmt.Fprintf(&b, "- With **%d total** (including %d conditional/higher-MV/landcycler): **%.2f** lands (Δ %+.2f)\n",
		len(r.HeuristicRampDraw)+len(r.ConditionalEngines), len(r.ConditionalEngines), r.TargetWithAll, round2(r.EffectiveLands-r.TargetWithAll))
	if r.TargetCustom != nil && r.CustomRampDraw != nil {
		fmt.Fprintf(&b, "- With **your custom count (%.2f):** **%.2f** lands (Δ %+.2f)\n",
			*r.CustomRampDraw, *r.TargetCustom, r.Delta)
	}
	if len(r.EffectiveMVApplied) > 0 {
		fmt.Fprintf(&b, "\n## Effective MV Overrides Applied (%d)\n- %s\n",
			len(r.EffectiveMVApplied), strings.Join(r.EffectiveMVApplied, ", "))
	}
	if len(r.HeuristicRampDraw) > 0 {
		fmt.Fprintf(&b, "\n## Heuristic Early Ramp/Draw Candidates (MV≤2, %d)\n", len(r.HeuristicRampDraw))
		b.WriteString("_Review each card manually and re-run with `cheap_ramp_draw_count` if your judgment differs._\n")
		for _, c := range r.HeuristicRampDraw {
			fmt.Fprintf(&b, "- %s (MV %.0f, eff %.0f) — %s\n", c.Name, c.ManaValue, c.EffectiveMV, c.Reason)
		}
	}
	if len(r.ConditionalEngines) > 0 {
		fmt.Fprintf(&b, "\n## Conditional / Higher-MV / Landcycler Engines (%d)\n", len(r.ConditionalEngines))
		for _, c := range r.ConditionalEngines {
			fmt.Fprintf(&b, "- %s (MV %.0f, eff %.0f) — %s\n", c.Name, c.ManaValue, c.EffectiveMV, c.Reason)
		}
	}
	return b.String()
}
