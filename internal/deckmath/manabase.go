package deckmath

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

// ManaColors lists the five colors plus colorless.
func ManaColors() []string { return []string{"W", "U", "B", "R", "G", "C"} }

func coloredMana() []string { return []string{"W", "U", "B", "R", "G"} }

func aburDuals() map[string]bool {
	return toSet("tundra", "underground sea", "badlands", "taiga", "savannah",
		"scrubland", "volcanic island", "bayou", "plateau", "tropical island")
}

func shockLands() map[string]bool {
	return toSet("hallowed fountain", "watery grave", "blood crypt", "stomping ground",
		"temple garden", "godless shrine", "steam vents", "overgrown tomb",
		"sacred foundry", "breeding pool")
}

func fetchLands() map[string]bool {
	return toSet("flooded strand", "polluted delta", "bloodstained mire", "wooded foothills",
		"windswept heath", "marsh flats", "scalding tarn", "verdant catacombs",
		"arid mesa", "misty rainforest", "prismatic vista", "fabled passage")
}

func painLands() map[string]bool {
	return toSet("adarkar wastes", "underground river", "sulfurous springs", "karplusan forest",
		"brushland", "caves of koilos", "shivan reef", "llanowar wastes",
		"battlefield forge", "yavimaya coast")
}

func vergeLands() map[string]bool {
	return toSet("blazemire verge", "bleachbone verge", "sunbillow verge", "gloomlake verge",
		"hushwood verge", "riverpyre verge", "thornspire verge", "floodfarm verge")
}

func checkLands() map[string]bool {
	return toSet("glacial fortress", "drowned catacomb", "dragonskull summit", "rootbound crag",
		"sunpetal grove", "isolated chapel", "sulfur falls", "woodland cemetery",
		"clifftop retreat", "hinterland harbor")
}

func fastLands() map[string]bool {
	return toSet("seachrome coast", "darkslick shores", "blackcleave cliffs", "copperline gorge",
		"razorverge thicket", "concealed courtyard", "spirebluff canal", "blooming marsh",
		"inspiring vantage", "botanical sanctum")
}

func slowLands() map[string]bool {
	return toSet("deserted beach", "shipwreck marsh", "haunted ridge", "rockfall vale",
		"overgrown farmland", "shattered sanctuary", "stormcarved coast", "deathcap glade",
		"sundown pass", "dreamroot cascade")
}

func bondLands() map[string]bool {
	return toSet("sea of clouds", "morphic pool", "luxury suite", "spire garden",
		"bountiful promenade", "vault of champions", "training center", "undergrowth stadium",
		"spectator seating", "rejuvenating springs")
}

func filterLands() map[string]bool {
	return toSet("mystic gate", "sunken ruins", "graven cairns", "fire-lit thicket",
		"wooded bastion", "fetid heath", "cascade bluffs", "twilight mire",
		"rugged prairie", "flooded grove", "shadowblood ridge", "mossfire valley",
		"darkwater catacombs", "skycloud expanse", "sungrass prairie")
}

func horizonLands() map[string]bool {
	return toSet("horizon canopy", "grove of the burnwillows", "fiery islet", "silent clearing",
		"sunbaked canyon", "waterlogged grove", "nurturing peatland")
}

func bounceLands() map[string]bool {
	return toSet("azorius chancery", "dimir aqueduct", "rakdos carnarium", "gruul turf",
		"selesnya sanctuary", "orzhov basilica", "golgari rot farm", "simic growth chamber",
		"izzet boilerworks", "boros garrison", "guildless commons")
}

func triomesAndTrilands() map[string]bool {
	return toSet("indatha triome", "ketria triome", "raugrin triome", "savai triome", "zagoth triome",
		"spara's headquarters", "raffine's tower", "xander's lounge", "ziatora's proving ground",
		"jetmir's garden", "nomad outpost", "arcane sanctum", "crumbling necropolis",
		"savage lands", "jungle shrine", "seaside citadel", "mystic monastery",
		"opulent palace", "sandsteppe citadel", "frontier bivouac")
}

func rainbowLands() map[string]bool {
	return toSet("command tower", "mana confluence", "city of brass", "exotic orchard",
		"forbidden orchard", "reflecting pool", "gemstone mine", "tarnished citadel",
		"plaza of heroes", "path of ancestry", "spire of industry", "aether hub")
}

func rainbowSources() map[string]bool {
	return toSet("command tower", "city of brass", "mana confluence", "exotic orchard",
		"reflecting pool", "path of ancestry", "spire of industry", "forbidden orchard",
		"tarnished citadel", "grand coliseum", "plaza of heroes", "cavern of souls",
		"unclaimed territory", "secluded courtyard", "aether hub", "glimmervoid",
		"arcane signet", "fellwar stone", "commander's sphere", "chromatic lantern",
		"birds of paradise", "mox diamond", "chrome mox", "mox opal", "mox amber",
		"delighted halfling", "paradise druid", "sylvan caryatid", "manalith",
		"darksteel ingot", "coalition relic")
}

func knownColorlessLands() map[string]bool {
	return toSet("rogue's passage", "ancient tomb", "strip mine", "wasteland", "ghost quarter",
		"field of ruin", "demolition field", "urza's saga", "inkmoth nexus", "blinkmoth nexus",
		"reliquary tower", "karn's bastion", "war room", "arcane lighthouse", "homeward path",
		"scavenger grounds", "the mycosynth gardens", "blast zone", "buried ruin", "inventors' fair")
}

func toSet(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, it := range items {
		m[it] = true
	}
	return m
}

// LandInfo describes a classified land's speed, archetype group, fetchability, and colorless flag.
type LandInfo struct {
	Speed        string // "untapped", "conditional", "tapped"
	Group        string
	IsColorless  bool
	IsFetchable  bool
	IsMulticolor bool
}

// IsLandFetchable reports whether typeLine carries any basic land type.
func IsLandFetchable(typeLine string) bool {
	l := strings.ToLower(typeLine)
	return strings.Contains(l, "plains") || strings.Contains(l, "island") ||
		strings.Contains(l, "swamp") || strings.Contains(l, "mountain") || strings.Contains(l, "forest")
}

// ClassifyLand classifies a land card into speed and archetype group.
func ClassifyLand(card Card) LandInfo {
	key := NormalizedKey(card.Name)
	tl := strings.ToLower(card.FrontTypeLine())
	oracle := strings.ToLower(card.CombinedOracle())
	fetchable := IsLandFetchable(card.FrontTypeLine())

	if kind := ClassifyMDFC(card); kind != "" {
		return LandInfo{Speed: kind, Group: "MDFC Land"}
	}
	if strings.Contains(tl, "basic land") || strings.Contains(tl, "basic snow land") {
		return LandInfo{Speed: "untapped", Group: "Basic Land", IsColorless: strings.Contains(key, "wastes"), IsFetchable: true}
	}
	switch {
	case aburDuals()[key]:
		return LandInfo{Speed: "untapped", Group: "Original Dual", IsFetchable: true, IsMulticolor: true}
	case fetchLands()[key]:
		return LandInfo{Speed: "untapped", Group: "Fetchland", IsMulticolor: true}
	case shockLands()[key]:
		return LandInfo{Speed: "conditional", Group: "Shockland", IsFetchable: true, IsMulticolor: true}
	case painLands()[key]:
		return LandInfo{Speed: "untapped", Group: "Painland", IsMulticolor: true}
	case vergeLands()[key]:
		return LandInfo{Speed: "conditional", Group: "Vergeland", IsMulticolor: true}
	case horizonLands()[key]:
		return LandInfo{Speed: "untapped", Group: "Horizon Land", IsMulticolor: true}
	case rainbowLands()[key]:
		return LandInfo{Speed: "untapped", Group: "Rainbow / Any-Color", IsMulticolor: true}
	case checkLands()[key]:
		return LandInfo{Speed: "conditional", Group: "Checkland", IsMulticolor: true}
	case fastLands()[key]:
		return LandInfo{Speed: "conditional", Group: "Fastland", IsMulticolor: true}
	case slowLands()[key]:
		return LandInfo{Speed: "conditional", Group: "Slowland", IsMulticolor: true}
	case bondLands()[key]:
		return LandInfo{Speed: "conditional", Group: "Bondland", IsMulticolor: true}
	case filterLands()[key]:
		return LandInfo{Speed: "untapped", Group: "Filterland", IsMulticolor: true}
	case bounceLands()[key]:
		return LandInfo{Speed: "tapped", Group: "Bounce Land", IsMulticolor: true}
	case triomesAndTrilands()[key]:
		return LandInfo{Speed: "tapped", Group: "Triome / Tri-land", IsFetchable: fetchable, IsMulticolor: true}
	case knownColorlessLands()[key] || (strings.Contains(oracle, "{t}: add {c}") && !strings.Contains(oracle, "any color")):
		return LandInfo{Speed: "untapped", Group: "Utility Land", IsColorless: true}
	case strings.Contains(oracle, "enters tapped") || strings.Contains(oracle, "enters the battlefield tapped") ||
		strings.HasPrefix(key, "temple of ") || strings.Contains(key, "guildgate"):
		return LandInfo{Speed: "tapped", Group: "Other Land", IsMulticolor: true}
	default:
		return LandInfo{Speed: "untapped", Group: "Utility Land", IsFetchable: fetchable}
	}
}

// GetKarstenRecommendedSources returns Frank Karsten's 90% source count for 99-card Commander.
func GetKarstenRecommendedSources(pips, turn int) int {
	if pips <= 0 {
		return 0
	}
	switch {
	case turn <= 1:
		return 23
	case turn == 2:
		if pips >= 2 {
			return 33
		}
		return 20
	case turn == 3:
		if pips >= 3 {
			return 37
		}
		if pips == 2 {
			return 27
		}
		return 16
	case turn == 4:
		if pips >= 2 {
			return 22
		}
		return 14
	default:
		if pips >= 3 {
			return 26
		}
		if pips == 2 {
			return 19
		}
		return 13
	}
}

// PipDetails separates raw, proportional, and strict mandatory colored pip counts.
type PipDetails struct {
	Raw          map[string]float64
	Proportional map[string]float64
	Strict       map[string]float64
}

var manaSymbolRx = regexp.MustCompile(`\{([^}]+)\}`)

// ParseManaCostDetails parses hybrid, Phyrexian, and two-brid mana symbols against allowedColors.
func ParseManaCostDetails(manaCost string, allowedColors map[string]bool) PipDetails {
	raw := map[string]float64{"W": 0, "U": 0, "B": 0, "R": 0, "G": 0, "C": 0}
	prop := map[string]float64{"W": 0, "U": 0, "B": 0, "R": 0, "G": 0, "C": 0}
	strict := map[string]float64{"W": 0, "U": 0, "B": 0, "R": 0, "G": 0, "C": 0}
	if manaCost == "" {
		return PipDetails{Raw: raw, Proportional: prop, Strict: strict}
	}
	matches := manaSymbolRx.FindAllStringSubmatch(manaCost, -1)
	for _, m := range matches {
		sym := strings.ToUpper(m[1])
		switch sym {
		case "W", "U", "B", "R", "G", "C":
			raw[sym]++
			prop[sym]++
			strict[sym]++
			continue
		}
		if !strings.Contains(sym, "/") {
			continue
		}
		parts := strings.Split(sym, "/")
		if len(parts) == 2 && (parts[0] == "P" || parts[1] == "P" || parts[0] == "2" || parts[1] == "2") {
			col := parts[0]
			if col == "P" || col == "2" {
				col = parts[1]
			}
			if isWUBRG(col) {
				raw[col]++
				prop[col] += 0.5
			}
			continue
		}
		var colored []string
		for _, p := range parts {
			if isWUBRG(p) {
				colored = append(colored, p)
				raw[p]++
			}
		}
		if len(colored) < 2 {
			continue
		}
		var avail []string
		for _, p := range colored {
			if allowedColors[p] {
				avail = append(avail, p)
			}
		}
		switch len(avail) {
		case 1:
			prop[avail[0]]++
			strict[avail[0]]++
		case 0:
			share := 1.0 / float64(len(colored))
			for _, p := range colored {
				prop[p] += share
			}
		default:
			share := 1.0 / float64(len(avail))
			for _, p := range avail {
				prop[p] += share
			}
		}
	}
	return PipDetails{Raw: raw, Proportional: prop, Strict: strict}
}

func isWUBRG(c string) bool {
	return c == "W" || c == "U" || c == "B" || c == "R" || c == "G"
}

var (
	reminderTextRx = regexp.MustCompile(`\([^)]*\)`)
	addClauseRx    = regexp.MustCompile(`(?i)\badd\s+([^.\n]+)`)
	producesManaRx = regexp.MustCompile(`(?i)\badd\s+(?:\{[wubrgc0-9]\}|one mana|two mana|three mana|mana of any|any color)`)
)

// GetCardProducedColors determines the mana colors a card can produce within commanderIdentity.
func GetCardProducedColors(card Card, commanderIdentity []string) []string {
	active := make([]string, 0, len(commanderIdentity))
	activeSet := make(map[string]bool, len(commanderIdentity))
	for _, c := range commanderIdentity {
		u := strings.ToUpper(strings.TrimSpace(c))
		if isWUBRG(u) && !activeSet[u] {
			activeSet[u] = true
			active = append(active, u)
		}
	}
	if len(active) == 0 {
		active = coloredMana()
		for _, c := range active {
			activeSet[c] = true
		}
	}

	key := NormalizedKey(card.Name)
	tl := strings.ToLower(card.TypeLine)
	oracle := strings.ToLower(reminderTextRx.ReplaceAllString(card.CombinedOracle(), " "))
	produced := make(map[string]bool)

	if rainbowSources()[key] || strings.Contains(oracle, "any color") || strings.Contains(oracle, "any type") ||
		strings.Contains(oracle, "commander's color identity") {
		return active
	}
	if strings.Contains(tl, "plains") {
		produced["W"] = true
	}
	if strings.Contains(tl, "island") {
		produced["U"] = true
	}
	if strings.Contains(tl, "swamp") {
		produced["B"] = true
	}
	if strings.Contains(tl, "mountain") {
		produced["R"] = true
	}
	if strings.Contains(tl, "forest") {
		produced["G"] = true
	}
	if strings.Contains(tl, "wastes") {
		produced["C"] = true
	}
	if strings.Contains(oracle, "search your library for") {
		if strings.Contains(oracle, "basic land card") || fetchLands()[key] && (strings.Contains(key, "prismatic") || strings.Contains(key, "fabled")) {
			for _, c := range active {
				produced[c] = true
			}
		}
		for color, word := range map[string]string{"W": "plains", "U": "island", "B": "swamp", "R": "mountain", "G": "forest"} {
			if strings.Contains(oracle, word) {
				produced[color] = true
			}
		}
	}
	for _, m := range addClauseRx.FindAllStringSubmatch(oracle, -1) {
		cl := m[1]
		for _, col := range []string{"w", "u", "b", "r", "g", "c"} {
			if strings.Contains(cl, "{"+col+"}") {
				produced[strings.ToUpper(col)] = true
			}
		}
	}
	if ClassifyMDFC(card) != "" {
		for _, col := range card.ColorIdentity {
			u := strings.ToUpper(col)
			if isWUBRG(u) || u == "C" {
				produced[u] = true
			}
		}
	}
	if strings.Contains(key, "sol ring") || strings.Contains(key, "mana crypt") || strings.Contains(key, "mind stone") {
		produced["C"] = true
	}

	var out []string
	for _, c := range ManaColors() {
		if produced[c] && (c == "C" || activeSet[c]) {
			out = append(out, c)
		}
	}
	return out
}

func isTreasureProducer(card Card) bool {
	oracle := strings.ToLower(card.CombinedOracle())
	key := NormalizedKey(card.Name)
	return strings.Contains(oracle, "treasure token") ||
		strings.Contains(oracle, "create a treasure") ||
		strings.Contains(oracle, "creates a treasure") ||
		card.HasAuthorTag("treasure") ||
		toSet("smothering tithe", "curse of opulence", "lotho, corrupt shirriff",
			"generous plunderer", "ragavan, nimble pilferer", "professional face-breaker",
			"grim hireling", "pitiless plunderer", "revel in riches")[key]
}

func isConditionalSource(card Card) bool {
	key := NormalizedKey(card.Name)
	oracle := strings.ToLower(card.CombinedOracle())
	return strings.Contains(oracle, "if you control") ||
		strings.Contains(oracle, "as long as you") ||
		strings.Contains(oracle, "activate only if") ||
		strings.Contains(oracle, "this mana can't be spent") ||
		strings.Contains(oracle, "spend this mana only") ||
		strings.Contains(key, "spire of industry") ||
		strings.Contains(key, "gemstone caverns") ||
		strings.Contains(key, "grand coliseum")
}

func isReactiveSpell(card Card) bool {
	tl := strings.ToLower(card.FrontTypeLine())
	oracle := strings.ToLower(card.CombinedOracle())
	if strings.Contains(tl, "instant") || strings.Contains(oracle, "flash") {
		if strings.Contains(tl, "creature") && strings.EqualFold(card.Category, "Synergy / Other") {
			return false
		}
		return true
	}
	return strings.Contains(oracle, "counter target") || strings.Contains(oracle, "prevent all damage") ||
		strings.Contains(oracle, "prevent all combat damage")
}

// ColorHealthDetail holds pip/source diagnostics for one color.
type ColorHealthDetail struct {
	Color              string
	Pips               float64
	PipPct             float64
	DirectSources      int
	ConditionalSources int
	RecommendedSources int
	Deficit            int
	HealthScore        int
	Status             string // healthy, warning, critical
	HardestProactive   string
	HardestReactive    string
}

// ManaBaseAnalysis summarizes colored pip balancing and land quality.
type ManaBaseAnalysis struct {
	Identity           []string
	OverallHealthScore int
	Colors             []ColorHealthDetail
	Warnings           []string
	LandCount          int
	UntappedLands      int
	ConditionalLands   int
	TappedLands        int
	FetchableLands     int
	ColorlessLands     int
	LandGroups         map[string]int
}

// AnalyzeManaBase performs full colored source balancing and land classification on a deck.
func AnalyzeManaBase(cards []Card, explicitIdentity []string) ManaBaseAnalysis {
	identity := UniqueColorIdentity(cards, explicitIdentity)
	if len(identity) == 0 {
		identity = coloredMana()
	}
	allowed := make(map[string]bool, len(identity))
	for _, c := range identity {
		allowed[c] = true
	}

	pips := map[string]float64{"W": 0, "U": 0, "B": 0, "R": 0, "G": 0, "C": 0}
	rec := map[string]int{}
	hardestPro := map[string]string{}
	hardestProNeed := map[string]int{}
	hardestRea := map[string]string{}
	hardestReaNeed := map[string]int{}
	direct := map[string]int{}
	cond := map[string]int{}
	landGroups := map[string]int{}

	res := ManaBaseAnalysis{Identity: identity, LandGroups: landGroups}

	for _, card := range cards {
		if strings.EqualFold(card.Board, "maybeboard") || strings.EqualFold(card.Board, "sideboard") {
			continue
		}
		qty := card.Qty()
		tlLower := strings.ToLower(card.FrontTypeLine())
		isLand := card.IsLand || strings.HasPrefix(tlLower, "land") || tlLower == "land" ||
			strings.Contains(tlLower, "basic land") || strings.Contains(tlLower, "basic snow land")
		isMDFC := ClassifyMDFC(card) != ""

		if isLand || isMDFC {
			info := ClassifyLand(card)
			res.LandCount += qty
			landGroups[info.Group] += qty
			switch info.Speed {
			case "untapped":
				res.UntappedLands += qty
			case "conditional":
				res.ConditionalLands += qty
			default:
				res.TappedLands += qty
			}
			if info.IsFetchable {
				res.FetchableLands += qty
			}
			if info.IsColorless {
				res.ColorlessLands += qty
			}
		}

		if IsNonLandCard(card) {
			mc := card.FrontManaCost()
			details := ParseManaCostDetails(mc, allowed)
			for _, col := range ManaColors() {
				pips[col] += details.Proportional[col] * float64(qty)
			}
			mv := card.ManaValue
			if card.EffectiveMV != nil {
				mv = *card.EffectiveMV
			} else if ov, ok := GetEffectiveMVOverride(card.Name); ok {
				mv = ov
			}
			turn := max(1, int(math.Round(mv)))
			reactive := isReactiveSpell(card)
			for _, col := range identity {
				strictPips := int(details.Strict[col])
				if strictPips <= 0 {
					continue
				}
				needed := GetKarstenRecommendedSources(strictPips, turn)
				if needed > rec[col] {
					rec[col] = needed
				}
				if reactive {
					if needed > hardestReaNeed[col] {
						hardestReaNeed[col] = needed
						hardestRea[col] = fmt.Sprintf("%s (%s, T%d -> %d)", card.Name, mc, turn, needed)
					}
				} else if needed > hardestProNeed[col] {
					hardestProNeed[col] = needed
					hardestPro[col] = fmt.Sprintf("%s (%s, T%d -> %d)", card.Name, mc, turn, needed)
				}
			}
		}

		if isTreasureProducer(card) {
			for _, col := range identity {
				cond[col] += qty
			}
		}
		cleanOracle := strings.ToLower(reminderTextRx.ReplaceAllString(card.CombinedOracle(), " "))
		producesMana := isLand || isMDFC || strings.EqualFold(card.Category, "Ramp") || producesManaRx.MatchString(cleanOracle)
		if producesMana {
			produced := GetCardProducedColors(card, identity)
			isCond := !isLand && !isMDFC && isConditionalSource(card)
			for _, col := range produced {
				if col != "C" && !allowed[col] {
					continue
				}
				if isCond {
					cond[col] += qty
				} else {
					direct[col] += qty
				}
			}
		}
	}

	var totalPips float64
	for _, col := range identity {
		totalPips += pips[col]
	}

	scoreSum := 0
	for _, col := range identity {
		if rec[col] == 0 && pips[col] > 0 {
			rec[col] = 20
		}
		pct := 0.0
		if totalPips > 0 {
			pct = math.Round((pips[col]/totalPips)*1000) / 10
		}
		deficit := max(0, rec[col]-direct[col])
		health := 100
		if rec[col] > 0 {
			health = min(100, int(math.Round(float64(direct[col])/float64(rec[col])*100)))
		}
		status := "healthy"
		switch {
		case deficit >= 5 || health < 75:
			status = "critical"
		case deficit > 0:
			status = "warning"
		}
		if deficit > 0 {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %d direct sources vs %d recommended (deficit -%d, conditional/treasure: %d)",
				col, direct[col], rec[col], deficit, cond[col]))
		}
		scoreSum += health
		res.Colors = append(res.Colors, ColorHealthDetail{
			Color:              col,
			Pips:               round2(pips[col]),
			PipPct:             pct,
			DirectSources:      direct[col],
			ConditionalSources: cond[col],
			RecommendedSources: rec[col],
			Deficit:            deficit,
			HealthScore:        health,
			Status:             status,
			HardestProactive:   hardestPro[col],
			HardestReactive:    hardestRea[col],
		})
	}
	if len(identity) > 0 {
		res.OverallHealthScore = int(math.Round(float64(scoreSum) / float64(len(identity))))
	}
	return res
}

// FormatManaBase renders a Markdown mana-base health report.
func FormatManaBase(title string, r ManaBaseAnalysis) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Mana Base & Color Health Analysis: %s\n\n", title)
	fmt.Fprintf(&b, "- **Commander Identity:** %s\n", strings.Join(r.Identity, ""))
	fmt.Fprintf(&b, "- **Overall Health Score:** **%d / 100**\n", r.OverallHealthScore)
	fmt.Fprintf(&b, "- **Lands (+MDFCs):** %d total | Untapped: %d | Conditional: %d | Tapped: %d | Fetchable: %d | Colorless: %d\n\n",
		r.LandCount, r.UntappedLands, r.ConditionalLands, r.TappedLands, r.FetchableLands, r.ColorlessLands)

	b.WriteString("## Color Pip vs. Source Balance (Frank Karsten 90% Tables)\n")
	b.WriteString("| Color | Pips (%) | Direct | Conditional/Treasure | Target (90%) | Deficit | Status |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
	for _, c := range r.Colors {
		fmt.Fprintf(&b, "| %s | %.1f (%.1f%%) | %d | %d | %d | %d | %s |\n",
			c.Color, c.Pips, c.PipPct, c.DirectSources, c.ConditionalSources, c.RecommendedSources, c.Deficit, c.Status)
	}
	if len(r.Warnings) > 0 {
		b.WriteString("\n## Warnings\n")
		for _, w := range r.Warnings {
			fmt.Fprintf(&b, "- %s\n", w)
		}
	}
	var hardLines []string
	for _, c := range r.Colors {
		if c.HardestProactive != "" {
			hardLines = append(hardLines, fmt.Sprintf("- **%s proactive:** %s", c.Color, c.HardestProactive))
		}
		if c.HardestReactive != "" {
			hardLines = append(hardLines, fmt.Sprintf("- **%s reactive:** %s", c.Color, c.HardestReactive))
		}
	}
	if len(hardLines) > 0 {
		b.WriteString("\n## Hardest Spells to Cast on Curve\n")
		b.WriteString(strings.Join(hardLines, "\n") + "\n")
	}
	if len(r.LandGroups) > 0 {
		b.WriteString("\n## Land Classification\n")
		groups := make([]string, 0, len(r.LandGroups))
		for g := range r.LandGroups {
			groups = append(groups, g)
		}
		slices.Sort(groups)
		for _, g := range groups {
			fmt.Fprintf(&b, "- **%s:** %d\n", g, r.LandGroups[g])
		}
	}
	return b.String()
}
