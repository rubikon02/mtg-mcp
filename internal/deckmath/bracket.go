package deckmath

import (
	"fmt"
	"slices"
	"strings"
)

// BracketInfo describes a WotC Dec 2026 Commander Bracket (1-5).
type BracketInfo struct {
	Number      int
	Name        string
	Turns       string
	Description string
}

// GetBracketInfo returns metadata for Commander Bracket 1-5 (Dec 14, 2026 WotC update).
func GetBracketInfo(b int) BracketInfo {
	switch b {
	case 1:
		return BracketInfo{1, "Bracket 1: Exhibition", "~9 turns", "Ultra-casual, theme-first builds. 0 Game Changers, no 2-card combos, no MLD."}
	case 2:
		return BracketInfo{2, "Bracket 2: Battlecruiser", "~8 turns", "Traditional relaxed Commander. 0 Game Changers, no 2-card combos, no MLD."}
	case 3:
		return BracketInfo{3, "Bracket 3: Clash", "~7 turns", "Splashy, synergistic games. Up to 3 Game Changers, 0 Permanent Fast Mana GC, no 2-card combos or MLD."}
	case 4:
		return BracketInfo{4, "Bracket 4: High-Power", "~5 turns", "Explosive, well-tuned decks. Up to 6 Game Changers (max 3 Permanent Fast Mana), 2-card combos & extra turns allowed, no MLD."}
	case 5:
		return BracketInfo{5, "Bracket 5: Unlimited / cEDH", "Any turn", "Unrestricted play including cEDH. No caps on Game Changers, Fast Mana, MLD, or combos."}
	default:
		return BracketInfo{2, "Bracket 2: Battlecruiser", "~8 turns", "Traditional relaxed Commander."}
	}
}

// OfficialGameChangers returns the exact 59 official Game Changers (Scryfall is:gamechanger, Dec 14, 2026).
func OfficialGameChangers() []string {
	return []string{
		"Ad Nauseam", "Ancient Tomb", "Aura Shards", "Bolas's Citadel", "Braids, Cabal Minion",
		"Chrome Mox", "Crop Rotation", "Cyclonic Rift", "Demonic Consultation", "Demonic Tutor",
		"Displacer Kitten", "Drannith Magistrate", "Enlightened Tutor", "Entomb", "Farewell",
		"Field of the Dead", "Fierce Guardianship", "Force of Will", "Gaea's Cradle", "Gamble",
		"Gemstone Caverns", "Gifts Ungiven", "Glacial Chasm", "Grand Arbiter Augustin IV", "Grim Monolith",
		"Griselbrand", "Humility", "Imperial Seal", "Intuition", "Jeska's Will",
		"Lion's Eye Diamond", "Mana Drain", "Mana Vault", "Mishra's Workshop", "Mox Amber",
		"Mox Diamond", "Mox Opal", "Mystical Tutor", "Narset, Parter of Veils", "Natural Order",
		"Necropotence", "Notion Thief", "Opposition Agent", "Orcish Bowmasters", "Rhystic Study",
		"Seedborn Muse", "Serra's Sanctum", "Smothering Tithe", "Survival of the Fittest", "Sylvan Primordial",
		"Tainted Pact", "Teferi's Protection", "Tergrid, God of Fright // Tergrid's Lantern", "Thassa's Oracle",
		"The One Ring", "The Tabernacle at Pendrell Vale", "Underworld Breach", "Vampiric Tutor", "Worldly Tutor",
	}
}

// PermanentFastManaList returns the 12-card Permanent Fast Mana Game Changers subcategory (Dec 2026).
// Sol Ring is intentionally excluded.
func PermanentFastManaList() []string {
	return []string{
		"Ancient Tomb", "Chrome Mox", "Gaea's Cradle", "Gemstone Caverns",
		"Grim Monolith", "Lion's Eye Diamond", "Mana Vault", "Mishra's Workshop",
		"Mox Amber", "Mox Diamond", "Mox Opal", "Serra's Sanctum",
	}
}

func mldStaxList() []string {
	return []string{
		"Armageddon", "Ravages of War", "Winter Orb", "Static Orb", "Stasis",
		"Ruination", "Blood Moon", "Back to Basics", "Nether Void", "Chains of Mephistopheles",
		"Sunder", "Jokulhaups", "Obliterate", "Decree of Annihilation",
	}
}

func efficientTutorsList() []string {
	return []string{
		"Demonic Tutor", "Vampiric Tutor", "Imperial Seal", "Enlightened Tutor",
		"Mystical Tutor", "Worldly Tutor", "Gamble", "Wishclaw Talisman",
	}
}

func extraTurnCombatList() []string {
	return []string{
		"Aggravated Assault", "Time Warp", "Capture of Jingzhou", "Temporal Manipulation",
		"Expropriate", "Nexus of Fate", "Time Stretch",
	}
}

// BracketCheck records one evaluated rule trigger.
type BracketCheck struct {
	ID            string
	Name          string
	BracketBump   int
	Triggered     bool
	Severity      string
	Details       string
	CardsInvolved []string
}

// BracketEvaluation summarizes Dec 2026 Commander Bracket compliance.
type BracketEvaluation struct {
	EvaluatedMinBracket int
	BracketName         string
	ExpectedTurns       string
	DeclaredBracket     *int
	Comparison          string
	GameChangers        []string
	PermanentFastMana   []string
	TwoCardCombos       []string
	ThreePlusCombos     []string
	MLDStax             []string
	ExtraTurns          []string
	Tutors              []string
	Checks              []BracketCheck
	ManualChecks        []string
}

// EvaluateDeckBracket evaluates a deck against the Dec 14, 2026 5-tier Commander Bracket rules.
// combos is a list of EDHREC combo card-name tuples (each []string).
func EvaluateDeckBracket(cards []Card, combos [][]string, declaredBracket *int) BracketEvaluation {
	present := make(map[string]bool, len(cards)*2)
	for _, c := range cards {
		if strings.EqualFold(c.Board, "maybeboard") || strings.EqualFold(c.Board, "sideboard") {
			continue
		}
		present[FullNormalizedKey(c.Name)] = true
		present[NormalizedKey(c.Name)] = true
	}

	matchList := func(list []string) []string {
		var found []string
		for _, name := range list {
			if present[FullNormalizedKey(name)] || present[NormalizedKey(name)] {
				found = append(found, name)
			}
		}
		return found
	}

	gc := matchList(OfficialGameChangers())
	pfm := matchList(PermanentFastManaList())
	mld := matchList(mldStaxList())
	tutors := matchList(efficientTutorsList())
	extraTurns := matchList(extraTurnCombatList())

	var twoCard, threePlus []string
	seenCombo := make(map[string]bool)
	for _, combo := range combos {
		if len(combo) < 2 {
			continue
		}
		allIn := true
		for _, piece := range combo {
			if !present[FullNormalizedKey(piece)] && !present[NormalizedKey(piece)] {
				allIn = false
				break
			}
		}
		if !allIn {
			continue
		}
		title := strings.Join(combo, " + ")
		if seenCombo[title] {
			continue
		}
		seenCombo[title] = true
		if len(combo) == 2 {
			twoCard = append(twoCard, title)
		} else {
			threePlus = append(threePlus, title)
		}
	}
	slices.Sort(twoCard)
	slices.Sort(threePlus)

	var checks []BracketCheck
	switch {
	case len(gc) > 6:
		checks = append(checks, BracketCheck{"gc_b5", "Game Changers (>6)", 5, true, "critical", fmt.Sprintf("%d Game Changers exceed Bracket 4 cap of 6.", len(gc)), gc})
	case len(gc) > 3:
		checks = append(checks, BracketCheck{"gc_b4", "Game Changers (4-6)", 4, true, "critical", fmt.Sprintf("%d Game Changers qualify for Bracket 4 (High-Power).", len(gc)), gc})
	case len(gc) > 0:
		checks = append(checks, BracketCheck{"gc_b3", "Game Changers (1-3)", 3, true, "warning", fmt.Sprintf("%d Game Changer(s) — up to 3 allowed in Bracket 3 (Clash).", len(gc)), gc})
	default:
		checks = append(checks, BracketCheck{"gc_none", "Game Changers (0)", 2, false, "info", "0 Game Changers (compliant with B1-B2).", nil})
	}

	switch {
	case len(pfm) > 3:
		checks = append(checks, BracketCheck{"pfm_b5", "Permanent Fast Mana GC (>3)", 5, true, "critical", fmt.Sprintf("%d Permanent Fast Mana cards exceed Bracket 4 cap of 3.", len(pfm)), pfm})
	case len(pfm) > 0:
		checks = append(checks, BracketCheck{"pfm_b4", "Permanent Fast Mana GC (1-3)", 4, true, "critical", "Permanent Fast Mana Game Changers are banned in Bracket 3 (Clash); max 3 in Bracket 4.", pfm})
	default:
		checks = append(checks, BracketCheck{"pfm_none", "Permanent Fast Mana GC (0)", 2, false, "info", "No Permanent Fast Mana Game Changers detected.", nil})
	}

	switch {
	case len(twoCard) > 0:
		checks = append(checks, BracketCheck{"combos_2", "2-Card Infinite Combos", 4, true, "critical", fmt.Sprintf("%d two-card combo(s) barred in Brackets 1-3.", len(twoCard)), twoCard})
	case len(threePlus) > 0:
		checks = append(checks, BracketCheck{"combos_3", "3+ Card Combos", 3, true, "warning", fmt.Sprintf("%d three+-card combo(s) allowed in Bracket 3+.", len(threePlus)), threePlus})
	default:
		checks = append(checks, BracketCheck{"combos_none", "Infinite Combos (0)", 2, false, "info", "No complete EDHREC combos detected.", nil})
	}

	if len(mld) > 0 {
		checks = append(checks, BracketCheck{"mld", "Mass Land Denial / Hard Stax", 5, true, "critical", "MLD is barred in Brackets 1-4 (Bracket 5 / Unlimited only).", mld})
	}
	if len(tutors) > 0 {
		checks = append(checks, BracketCheck{"tutors_adv", "Efficient Tutors (Advisory)", 2, false, "info", "Premier tutors are tracked as Game Changers; assess intent manually.", tutors})
	}
	switch {
	case len(extraTurns) >= 2:
		checks = append(checks, BracketCheck{"extra_multi", "Multiple Extra Turn / Combat Cards", 4, true, "warning", "Multiple extra-turn/combat cards qualify for Bracket 4+.", extraTurns})
	case len(extraTurns) == 1:
		checks = append(checks, BracketCheck{"extra_one", "Extra Turn / Combat Card (1)", 3, true, "warning", "Permitted in Bracket 3+.", extraTurns})
	}

	maxB := 2
	for _, ch := range checks {
		if ch.Triggered && ch.BracketBump > maxB {
			maxB = ch.BracketBump
		}
	}
	info := GetBracketInfo(maxB)

	comp := fmt.Sprintf("No declared bracket. Hard rules indicate at least Bracket %d (%s).", maxB, info.Name)
	var normDeclared *int
	if declaredBracket != nil && *declaredBracket >= 1 && *declaredBracket <= 5 {
		v := *declaredBracket
		normDeclared = &v
		switch {
		case v == maxB:
			comp = fmt.Sprintf("Match: declared Bracket %d aligns with hard rules.", v)
		case maxB > v:
			comp = fmt.Sprintf("Warning: hard rules require Bracket %d, higher than declared Bracket %d!", maxB, v)
		default:
			comp = fmt.Sprintf("Declared Bracket %d; hard rules floor is Bracket %d (intent may justify playing higher).", v, maxB)
		}
	}

	return BracketEvaluation{
		EvaluatedMinBracket: maxB,
		BracketName:         info.Name,
		ExpectedTurns:       info.Turns,
		DeclaredBracket:     normDeclared,
		Comparison:          comp,
		GameChangers:        gc,
		PermanentFastMana:   pfm,
		TwoCardCombos:       twoCard,
		ThreePlusCombos:     threePlus,
		MLDStax:             mld,
		ExtraTurns:          extraTurns,
		Tutors:              tutors,
		Checks:              checks,
		ManualChecks: []string{
			"Intended game pacing vs. bracket expectations (B1 ~9t, B2 ~8t, B3 ~7t, B4 ~5t, B5 any turn)",
			"Free interaction density (Force of Will, Fierce Guardianship, Deflecting Swat, Solitude)",
			"Whether combos are easily tutored or assembled organically under Rule 0 intent",
			"Playstyle alignment with the table (aikido, pillowfort, stax, forced combat)",
		},
	}
}

// FormatBracketEvaluation renders a Markdown bracket compliance report.
func FormatBracketEvaluation(title string, r BracketEvaluation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Commander Bracket Evaluation (Dec 2026 Rules): %s\n\n", title)
	fmt.Fprintf(&b, "- **Minimum Bracket:** **%s** (expected pace: %s)\n", r.BracketName, r.ExpectedTurns)
	fmt.Fprintf(&b, "- **Comparison:** %s\n\n", r.Comparison)
	b.WriteString("## Automated Checks\n")
	for _, ch := range r.Checks {
		flag := "OK"
		if ch.Triggered {
			flag = fmt.Sprintf("B%d", ch.BracketBump)
		}
		line := fmt.Sprintf("- **[%s] %s:** %s", flag, ch.Name, ch.Details)
		if len(ch.CardsInvolved) > 0 {
			line += " Cards: " + strings.Join(ch.CardsInvolved, ", ")
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n## Rule 0 Manual Intent Checklist\n")
	for _, m := range r.ManualChecks {
		fmt.Fprintf(&b, "- %s\n", m)
	}
	return b.String()
}
