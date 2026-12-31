package deckmath

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

// StrategyDNA describes a deck's detected archetypes and playstyle axes.
type StrategyDNA struct {
	PrimaryArchetype      string
	PrimaryKey            string
	SecondaryArchetype    string
	Confidence            float64
	Proactivity           float64 // 0.0 reactive -> 1.0 aggro
	ThreatVisibility      float64 // 0.0 under-radar -> 1.0 arch-enemy
	BoardDependency       float64 // 0.0 spell stack -> 1.0 permanent board
	InteractionStyle      string
	SignatureCards        []string
	ArchetypeDistribution map[string]int
}

type archetypeSpec struct {
	key      string
	label    string
	patterns []*regexp.Regexp
}

func archetypeSpecs() []archetypeSpec {
	return []archetypeSpec{
		{"aikido_defensive", "Aikido & Reactive Deflection", compileAll(
			`(?i)prevent (?:all |that )?combat damage`, `(?i)prevent that damage and deal that damage`,
			`(?i)deals that much damage to that source's controller`, `(?i)monarch`, `(?i)goad`,
			`(?i)whenever a creature attacks you`,
		)},
		{"aristocrats_sacrifice", "Aristocrats & Sacrifice Drain", compileAll(
			`(?i)sacrifice (?:a|another|one or more) (?:creature|permanent)`,
			`(?i)whenever (?:another |a )?creature (?:you control )?dies`,
			`(?i)each opponent loses \d+ life and you gain`, `(?i)blood artist`, `(?i)zulaport`,
		)},
		{"tokens_go_wide", "Tokens & Go-Wide Swarm", compileAll(
			`(?i)create (?:a|two|three|\d+) (?:[\w\s]+)?token`, `(?i)for each creature you control`,
			`(?i)creatures you control get \+`, `(?i)populate`,
		)},
		{"voltron_combat", "Voltron & Combat Cantrips", compileAll(
			`(?i)equipped creature gets`, `(?i)enchanted creature gets`, `(?i)double strike`,
			`(?i)commander damage`, `(?i)target creature gets \+`, `(?i)unblockable`, `(?i)protection from`,
		)},
		{"spellslinger", "Spellslinger & Storm", compileAll(
			`(?i)instant or sorcery`, `(?i)magecraft`, `(?i)copy target (?:instant|sorcery)`,
			`(?i)\bstorm\b`, `(?i)flashback`,
		)},
		{"blink_flicker", "Blink & Recursive ETB Value", compileAll(
			`(?i)exile (?:another |target )?(?:creature|permanent) (?:you control)?,? then return`,
			`(?i)enters the battlefield`, `(?i)flicker`,
		)},
		{"stax_control", "Stax Lockdown & Resource Denial", compileAll(
			`(?i)can't attack you unless`, `(?i)spells cost (?:\{\d\}|\d+) more`,
			`(?i)can't cast more than one spell`, `(?i)can't cast spells from`, `(?i)players can't`,
			`(?i)opponents can't`, `(?i)enter the battlefield tapped`, `(?i)sacrifices permanents`,
			`(?i)activated abilities of`,
		)},
		{"counters_plus1", "+1/+1 Counters & Proliferate", compileAll(
			`(?i)\+1/\+1 counter`, `(?i)proliferate`, `(?i)\bevolve\b`, `(?i)\badapt\b`,
		)},
		{"big_creatures", "Big Creatures & Stompy", compileAll(
			`(?i)power 4 or greater`, `(?i)power 6 or greater`, `(?i)\btrample\b`, `(?i)ferocious`,
		)},
		{"graveyard_recursion", "Graveyard Reanimator & Dredge", compileAll(
			`(?i)return (?:target )?[\w\s]+ from (?:your |a )?graveyard`, `(?i)reanimate`, `(?i)dredge`, `(?i)undergrowth`,
		)},
		{"artifacts_equipment", "Artifacts & Cheerios Synergy", compileAll(
			`(?i)artifact spells? you cast`, `(?i)affinity for artifacts`, `(?i)metalcraft`, `(?i)historic spells`,
		)},
		{"cheat_into_play", "Cheating Mana & Cascade", compileAll(
			`(?i)without paying its mana cost`, `(?i)\bcascade\b`, `(?i)\bdiscover \d`,
			`(?i)put (?:a|target) creature card from your hand onto the battlefield`,
		)},
		{"enchantress_auras", "Enchantress & Constellation", compileAll(
			`(?i)enchantment spells? you cast`, `(?i)whenever you cast an enchantment`, `(?i)constellation`, `(?i)aura spells? you cast`,
		)},
		{"landfall_ramp", "Landfall & Land Value Engine", compileAll(
			`(?i)\blandfall\b`, `(?i)whenever a land enters`, `(?i)play an additional land`,
		)},
		{"lifegain_drain", "Lifegain & Life Drain", compileAll(
			`(?i)whenever you gain life`, `(?i)life total is greater than`, `(?i)\bextort\b`, `(?i)\blifelink\b`,
		)},
		{"card_draw_wheels", "Card Draw & Wheels", compileAll(
			`(?i)whenever you draw`, `(?i)each player draws`, `(?i)each player discards their hand`,
		)},
		{"typal_kindred", "Typal & Kindred Tribal", compileAll(
			`(?i)choose a creature type`, `(?i)other (?:vampires?|dragons?|elves|zombies?|goblins?|slivers?|dinosaurs?) you control get`,
		)},
	}
}

func compileAll(patterns ...string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(patterns))
	for i, p := range patterns {
		out[i] = regexp.MustCompile(p)
	}
	return out
}

// AnalyzeStrategyDNA computes Strategy DNA purely from deck card oracle text and types.
func AnalyzeStrategyDNA(cards []Card) StrategyDNA {
	specs := archetypeSpecs()
	counts := make(map[string]int, len(specs))
	labels := make(map[string]string, len(specs))
	for _, s := range specs {
		labels[s.key] = s.label
	}

	var nonLands int
	var instantCount, permanentCount, aggroCount, highMVCount, defCount int
	seenSig := make(map[string]bool)
	var signatures []string

	for _, c := range cards {
		if c.IsCommander || strings.EqualFold(c.Board, "commanders") ||
			strings.EqualFold(c.Board, "maybeboard") || strings.EqualFold(c.Board, "sideboard") ||
			!IsNonLandCard(c) {
			continue
		}
		qty := c.Qty()
		nonLands++
		tl := strings.ToLower(c.FrontTypeLine())
		text := strings.ToLower(c.Name + " " + c.TypeLine + " " + c.CombinedOracle())

		if strings.Contains(tl, "instant") || strings.Contains(text, "flash") {
			instantCount += qty
		}
		if strings.Contains(tl, "creature") || strings.Contains(tl, "artifact") || strings.Contains(tl, "enchantment") {
			permanentCount += qty
		}
		if c.ManaValue >= 5 {
			highMVCount += qty
		}
		if strings.Contains(text, "attack") || strings.Contains(text, "combat") || strings.Contains(text, "haste") {
			aggroCount += qty
		}
		if strings.Contains(text, "prevent") || strings.Contains(text, "counter target") || strings.Contains(text, "cannot attack") {
			defCount += qty
		}

		matched := false
		for _, spec := range specs {
			for _, rx := range spec.patterns {
				if rx.MatchString(text) {
					counts[spec.key] += qty
					matched = true
					break
				}
			}
		}
		if matched && !seenSig[c.Name] && len(signatures) < 6 {
			seenSig[c.Name] = true
			signatures = append(signatures, c.Name)
		}
	}

	type kv struct {
		key string
		val int
	}
	ranked := make([]kv, 0, len(counts))
	for k, v := range counts {
		if v > 0 {
			ranked = append(ranked, kv{k, v})
		}
	}
	slices.SortFunc(ranked, func(a, b kv) int {
		if b.val != a.val {
			return b.val - a.val
		}
		return strings.Compare(a.key, b.key)
	})

	primaryKey := "midrange_synergy"
	primaryLabel := "Midrange Value & Engine"
	secondaryLabel := ""
	conf := 0.60
	total := float64(max(1, nonLands))
	if len(ranked) > 0 && ranked[0].val >= 2 {
		primaryKey = ranked[0].key
		primaryLabel = labels[primaryKey]
		conf = math.Min(0.95, 0.5+(float64(ranked[0].val)/total)*2)
	}
	if len(ranked) > 1 && ranked[1].val >= 2 {
		secondaryLabel = labels[ranked[1].key]
	}

	proactivity := clamp(0.50+(float64(aggroCount)/total)*0.45-(float64(defCount)/total+(float64(instantCount)/total)*0.5)*0.45, 0.12, 0.92)
	threat := clamp(0.45+float64(counts["stax_control"])*0.08+(float64(highMVCount)/total)*0.35-float64(counts["aikido_defensive"])*0.06, 0.15, 0.92)
	boardDep := clamp(float64(permanentCount)/total, 0.05, 0.95)

	style := "Balanced Spot Removal & Answers"
	switch {
	case float64(instantCount)/total > 0.35:
		style = "High Instant-Speed Stack Interaction"
	case counts["aikido_defensive"] >= 3:
		style = "Aikido Threat Redirection & Combat Deflection"
	case counts["stax_control"] >= 3:
		style = "Resource Denial & Tax Lockdown"
	case counts["aristocrats_sacrifice"] >= 4:
		style = "Sacrifice Outlets & Passive Death Drain"
	}

	return StrategyDNA{
		PrimaryArchetype:      primaryLabel,
		PrimaryKey:            primaryKey,
		SecondaryArchetype:    secondaryLabel,
		Confidence:            round2(conf),
		Proactivity:           round2(proactivity),
		ThreatVisibility:      round2(threat),
		BoardDependency:       round2(boardDep),
		InteractionStyle:      style,
		SignatureCards:        signatures,
		ArchetypeDistribution: counts,
	}
}

func clamp(v, lo, hi float64) float64 {
	return math.Max(lo, math.Min(hi, v))
}

// FormatStrategyDNA renders Strategy DNA as Markdown.
func FormatStrategyDNA(title string, r StrategyDNA) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Deck Strategy DNA: %s\n\n", title)
	fmt.Fprintf(&b, "- **Primary Archetype:** **%s** (`%s`, confidence %.0f%%)\n", r.PrimaryArchetype, r.PrimaryKey, r.Confidence*100)
	if r.SecondaryArchetype != "" {
		fmt.Fprintf(&b, "- **Secondary Archetype:** %s\n", r.SecondaryArchetype)
	}
	fmt.Fprintf(&b, "- **Interaction Style:** %s\n", r.InteractionStyle)
	fmt.Fprintf(&b, "- **Proactivity:** %.2f (0=reactive, 1=aggro)\n", r.Proactivity)
	fmt.Fprintf(&b, "- **Threat Visibility:** %.2f (0=under-radar, 1=arch-enemy)\n", r.ThreatVisibility)
	fmt.Fprintf(&b, "- **Board Dependency:** %.2f (0=spell stack, 1=permanents)\n", r.BoardDependency)
	if len(r.SignatureCards) > 0 {
		fmt.Fprintf(&b, "- **Signature Cards:** %s\n", strings.Join(r.SignatureCards, ", "))
	}
	if len(r.ArchetypeDistribution) > 0 {
		b.WriteString("\n## Archetype Pattern Counts\n")
		keys := make([]string, 0, len(r.ArchetypeDistribution))
		for k := range r.ArchetypeDistribution {
			keys = append(keys, k)
		}
		slices.SortFunc(keys, func(a, b string) int {
			if r.ArchetypeDistribution[b] != r.ArchetypeDistribution[a] {
				return r.ArchetypeDistribution[b] - r.ArchetypeDistribution[a]
			}
			return strings.Compare(a, b)
		})
		for _, k := range keys {
			fmt.Fprintf(&b, "- `%s`: %d\n", k, r.ArchetypeDistribution[k])
		}
	}
	return b.String()
}
