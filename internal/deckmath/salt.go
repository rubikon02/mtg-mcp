package deckmath

import (
	"fmt"
	"slices"
	"strings"
)

// SaltCardData holds an EDHREC community salt score and short rationale.
type SaltCardData struct {
	Name   string
	Score  float64
	Reason string
}

// SaltyCardEntry records a scored card in a deck's salt breakdown.
type SaltyCardEntry struct {
	Name       string
	Score      float64
	Reason     string
	Quantity   int
	TotalScore float64
}

// DeckSaltAnalysis summarizes EDHREC Salt Score for a deck.
type DeckSaltAnalysis struct {
	TotalSalt      float64
	AverageSalt    float64
	SaltTier       string // chill, seasoned, salty, toxic
	TierLabel      string
	SaltyCards     []SaltyCardEntry
	TopSaltyCards  []SaltyCardEntry
	ScoredCardQty  int
	TotalCardCount int
}

func edhrecSaltScores() map[string]SaltCardData {
	return map[string]SaltCardData{
		"stasis":                          {Name: "Stasis", Score: 3.05, Reason: "Players skip their untap step"},
		"armageddon":                      {Name: "Armageddon", Score: 2.98, Reason: "Destroy all lands"},
		"winter orb":                      {Name: "Winter Orb", Score: 2.93, Reason: "Untap only one land per turn"},
		"the tabernacle at pendrell vale": {Name: "The Tabernacle at Pendrell Vale", Score: 2.83, Reason: "Creatures cost upkeep or destroy"},
		"rhystic study":                   {Name: "Rhystic Study", Score: 2.82, Reason: "Draw card on opponent spell tax"},
		"tergrid, god of fright":          {Name: "Tergrid, God of Fright", Score: 2.81, Reason: "Steal all sacrificed or discarded cards"},
		"grand arbiter augustin iv":       {Name: "Grand Arbiter Augustin IV", Score: 2.76, Reason: "Opponent spells cost {1} more"},
		"vivi ornitier":                   {Name: "Vivi Ornitier", Score: 2.71, Reason: "Heavy storm and burst damage engine"},
		"static orb":                      {Name: "Static Orb", Score: 2.71, Reason: "Untap max two permanents"},
		"ravages of war":                  {Name: "Ravages of War", Score: 2.63, Reason: "Destroy all lands"},
		"smothering tithe":                {Name: "Smothering Tithe", Score: 2.62, Reason: "Opponent draw treasure tax"},
		"jokulhaups":                      {Name: "Jokulhaups", Score: 2.59, Reason: "Destroy all artifacts, creatures, lands"},
		"obliterate":                      {Name: "Obliterate", Score: 2.58, Reason: "Uncounterable mass wipe of lands, creatures, artifacts"},
		"vorinclex, voice of hunger":      {Name: "Vorinclex, Voice of Hunger", Score: 2.55, Reason: "Double mana for owner, tap lands for opponents an extra turn"},
		"sunder":                          {Name: "Sunder", Score: 2.52, Reason: "Return all lands to hand"},
		"thassa's oracle":                 {Name: "Thassa's Oracle", Score: 2.50, Reason: "Instant win combo piece with Consult/Pact"},
		"jin-gitaxias, core augur":        {Name: "Jin-Gitaxias, Core Augur", Score: 2.50, Reason: "Reduce opponents maximum hand size to zero"},
		"humility":                        {Name: "Humility", Score: 2.48, Reason: "All creatures lose all abilities and become 1/1"},
		"drannith magistrate":             {Name: "Drannith Magistrate", Score: 2.47, Reason: "Opponents cannot cast commanders or exile spells"},
		"the one ring":                    {Name: "The One Ring", Score: 2.45, Reason: "Protection from everything and hyper card advantage"},
		"devastation":                     {Name: "Devastation", Score: 2.44, Reason: "Destroy all creatures and lands"},
		"mana crypt":                      {Name: "Mana Crypt", Score: 2.42, Reason: "0-mana explosive acceleration"},
		"decree of annihilation":          {Name: "Decree of Annihilation", Score: 2.39, Reason: "Exile all artifacts, creatures, lands, graveyards, hands"},
		"opposition agent":                {Name: "Opposition Agent", Score: 2.39, Reason: "Control opponent searching library and steal cards"},
		"worldfire":                       {Name: "Worldfire", Score: 2.38, Reason: "Exile all permanents and set life totals to 1"},
		"cyclonic rift":                   {Name: "Cyclonic Rift", Score: 2.35, Reason: "Instant-speed one-sided mass bounce"},
		"toxrill, the corrosive":          {Name: "Toxrill, the Corrosive", Score: 2.32, Reason: "Slime counters wipe opponent board each end step"},
		"winter moon":                     {Name: "Winter Moon", Score: 2.32, Reason: "Nonbasic lands do not untap freely"},
		"farewell":                        {Name: "Farewell", Score: 2.32, Reason: "Choose all: exile artifacts, creatures, enchantments, graveyards"},
		"hokori, dust drinker":            {Name: "Hokori, Dust Drinker", Score: 2.32, Reason: "Winter Orb on a commander"},
		"rising waters":                   {Name: "Rising Waters", Score: 2.31, Reason: "Untap only one land per turn"},
		"deflecting swat":                 {Name: "Deflecting Swat", Score: 2.31, Reason: "Free redirection with commander"},
		"fierce guardianship":             {Name: "Fierce Guardianship", Score: 2.29, Reason: "Free counterspell with commander in play"},
		"apocalypse":                      {Name: "Apocalypse", Score: 2.29, Reason: "Exile all permanents and discard your hand"},
		"sheoldred, the apocalypse":       {Name: "Sheoldred, the Apocalypse", Score: 2.28, Reason: "2 life damage on every opponent card draw"},
		"blood moon":                      {Name: "Blood Moon", Score: 2.24, Reason: "Nonbasic lands are Mountains"},
		"gaea's cradle":                   {Name: "Gaea's Cradle", Score: 2.23, Reason: "Massive mana acceleration land"},
		"urza, lord high artificer":       {Name: "Urza, Lord High Artificer", Score: 2.23, Reason: "Construct token engine and infinite mana outlet"},
		"smokestack":                      {Name: "Smokestack", Score: 2.22, Reason: "Cumulative permanent sacrifice stax"},
		"expropriate":                     {Name: "Expropriate", Score: 2.21, Reason: "Time Walk + permanent theft"},
		"jin-gitaxias, progress tyrant":   {Name: "Jin-Gitaxias, Progress Tyrant", Score: 2.21, Reason: "Counter opponent first artifact/instant/sorcery each turn"},
		"nether void":                     {Name: "Nether Void", Score: 2.18, Reason: "All spells cost {3} more or countered"},
		"tectonic break":                  {Name: "Tectonic Break", Score: 2.17, Reason: "Destroy X lands each player controls"},
		"back to basics":                  {Name: "Back to Basics", Score: 2.16, Reason: "Nonbasic lands do not untap"},
		"force of will":                   {Name: "Force of Will", Score: 2.15, Reason: "Free 0-mana counterspell with pitch card"},
		"braids, cabal minion":            {Name: "Braids, Cabal Minion", Score: 2.15, Reason: "Sacrifice permanent on each upkeep"},
		"notion thief":                    {Name: "Notion Thief", Score: 2.14, Reason: "Flash steal all opponent extra card draws"},
		"edgar markov":                    {Name: "Edgar Markov", Score: 2.11, Reason: "Eminence free vampire tokens from command zone"},
		"global ruin":                     {Name: "Global Ruin", Score: 2.11, Reason: "Each player chooses one land of each basic type and destroys rest"},
		"ruination":                       {Name: "Ruination", Score: 2.11, Reason: "Destroy all nonbasic lands"},
		"mana breach":                     {Name: "Mana Breach", Score: 2.11, Reason: "Return a land to hand whenever a spell is cast"},
		"yuriko, the tiger's shadow":      {Name: "Yuriko, the Tiger's Shadow", Score: 2.10, Reason: "Commander ninjutsu bypassing tax and high burn"},
		"the legend of yangchen":          {Name: "The Legend of Yangchen", Score: 2.09, Reason: "Oppressive tempo lock"},
		"orcish bowmasters":               {Name: "Orcish Bowmasters", Score: 2.09, Reason: "Punishes every card draw with ping and army amass"},
		"sen triplets":                    {Name: "Sen Triplets", Score: 2.08, Reason: "Play cards from opponent hand on your turn"},
		"deadpool, trading card":          {Name: "Deadpool, Trading Card", Score: 2.06, Reason: "Rule-bending silver-border stax"},
		"narset, parter of veils":         {Name: "Narset, Parter of Veils", Score: 2.06, Reason: "Opponents cannot draw more than one card each turn"},
		"toxic deluge":                    {Name: "Toxic Deluge", Score: 2.05, Reason: "Cheap 3-mana mass wipe bypassing indestructible"},
		"glacial chasm":                   {Name: "Glacial Chasm", Score: 2.04, Reason: "Cumulative upkeep land preventing all damage"},
		"aura shards":                     {Name: "Aura Shards", Score: 2.04, Reason: "Repeatable artifact/enchantment destruction on creature ETB"},
		"mana drain":                      {Name: "Mana Drain", Score: 2.03, Reason: "Hard counterspell that gives colorless mana next turn"},
		"kinnan, bonder prodigy":          {Name: "Kinnan, Bonder Prodigy", Score: 2.02, Reason: "Doubles nonland mana and cheats big creatures"},
		"mindslaver":                      {Name: "Mindslaver", Score: 2.02, Reason: "Control target player during their next turn"},
		"wake of destruction":             {Name: "Wake of Destruction", Score: 2.01, Reason: "Destroy all lands with target land name"},
		"grave pact":                      {Name: "Grave Pact", Score: 2.01, Reason: "Opponents sacrifice creature whenever yours dies"},
		"hullbreaker horror":              {Name: "Hullbreaker Horror", Score: 2.00, Reason: "Uncounterable flash bounce on every spell cast"},
		"tsunami":                         {Name: "Tsunami", Score: 2.00, Reason: "Destroy all Islands"},
		"epicenter":                       {Name: "Epicenter", Score: 2.00, Reason: "Destroy all lands with threshold"},
		"catastrophe":                     {Name: "Catastrophe", Score: 2.00, Reason: "Choose: destroy all creatures or destroy all lands"},
		"the ur-dragon":                   {Name: "The Ur-Dragon", Score: 1.99, Reason: "Eminence discount on all dragons"},
		"acid rain":                       {Name: "Acid Rain", Score: 1.98, Reason: "Destroy all Forests"},
		"emrakul, the promised end":       {Name: "Emrakul, the Promised End", Score: 1.98, Reason: "Cast discount and control target opponent turn"},
		"overwhelming splendor":           {Name: "Overwhelming Splendor", Score: 1.97, Reason: "Curse turning opponent creatures into 1/1 vanilla"},
		"blightsteel colossus":            {Name: "Blightsteel Colossus", Score: 1.97, Reason: "Indestructible 11/11 Trample Infect one-shot"},
		"void winnower":                   {Name: "Void Winnower", Score: 1.97, Reason: "Opponents cannot cast spells with even mana values"},
		"prismari, the inspiration":       {Name: "Prismari, the Inspiration", Score: 1.97, Reason: "Explosive spell copying engine"},
		"teferi's protection":             {Name: "Teferi's Protection", Score: 1.96, Reason: "Phase out board and gain protection from everything"},
		"flashfires":                      {Name: "Flashfires", Score: 1.95, Reason: "Destroy all Plains"},
		"force of negation":               {Name: "Force of Negation", Score: 1.95, Reason: "Free noncreature counterspell on opponent turn"},
		"magus of the moon":               {Name: "Magus of the Moon", Score: 1.93, Reason: "Creature that turns nonbasic lands into Mountains"},
		"thieves' auction":                {Name: "Thieves' Auction", Score: 1.92, Reason: "Exile all permanents and draft them back"},
		"scrambleverse":                   {Name: "Scrambleverse", Score: 1.92, Reason: "Randomly redistribute all nonland permanents"},
		"mana vortex":                     {Name: "Mana Vortex", Score: 1.92, Reason: "Land sacrifice upkeep tax"},
		"impending disaster":              {Name: "Impending Disaster", Score: 1.92, Reason: "Destroy all lands if player controls 7 or more"},
		"elesh norn, mother of machines":  {Name: "Elesh Norn, Mother of Machines", Score: 1.92, Reason: "Double ETB triggers and shut off opponent ETBs"},
		"boiling seas":                    {Name: "Boiling Seas", Score: 1.92, Reason: "Destroy all Islands"},
		"dictate of erebos":               {Name: "Dictate of Erebos", Score: 1.91, Reason: "Flash sacrifice trigger board control"},
		"thoughts of ruin":                {Name: "Thoughts of Ruin", Score: 1.91, Reason: "Each player destroys lands equal to cards in hand"},
		"ulamog, the defiler":             {Name: "Ulamog, the Defiler", Score: 1.91, Reason: "Exile cards from opponent deck and Annihilator"},
		"warp world":                      {Name: "Warp World", Score: 1.90, Reason: "Shuffle all permanents into library and reveal new ones"},
		"time stretch":                    {Name: "Time Stretch", Score: 1.90, Reason: "Take two extra turns"},
		"boil":                            {Name: "Boil", Score: 1.89, Reason: "Destroy all Islands"},
		"demonic consultation":            {Name: "Demonic Consultation", Score: 1.88, Reason: "Tainted pact / exile library for Thassa combo"},
		"torpor orb":                      {Name: "Torpor Orb", Score: 1.88, Reason: "Creatures entering battlefield do not trigger abilities"},
		"jodah, the unifier":              {Name: "Jodah, the Unifier", Score: 1.86, Reason: "Cascade-style legend cascade and anthem"},
		"esper sentinel":                  {Name: "Esper Sentinel", Score: 1.86, Reason: "Rhystic Study on a 1-mana artifact creature"},
		"etali, primal conqueror":         {Name: "Etali, Primal Conqueror", Score: 1.85, Reason: "Steal and cast free spell from each player deck"},
		"improvisation capstone":          {Name: "Improvisation Capstone", Score: 1.84, Reason: "Explosive artifact cost reduction"},
		"maha, its feathers night":        {Name: "Maha, Its Feathers Night", Score: 1.83, Reason: "All opponent creatures have base toughness 1"},
		"ad nauseam":                      {Name: "Ad Nauseam", Score: 1.83, Reason: "Draw entire deck in exchange for life points"},
		"possessed portal":                {Name: "Possessed Portal", Score: 1.82, Reason: "Skip all draws and sacrifice permanent on end step"},
		"consecrated sphinx":              {Name: "Consecrated Sphinx", Score: 1.82, Reason: "Draw two cards whenever an opponent draws"},
		"vampiric tutor":                  {Name: "Vampiric Tutor", Score: 1.82, Reason: "1-mana instant tutor to top of library"},
		"rule of law":                     {Name: "Rule of Law", Score: 1.81, Reason: "Each player can cast only one spell each turn"},
		"demonic tutor":                   {Name: "Demonic Tutor", Score: 1.61, Reason: "Unconditional 2-mana tutor"},
		"sol ring":                        {Name: "Sol Ring", Score: 1.59, Reason: "Ubiquitous fast mana staple"},
		"counterspell":                    {Name: "Counterspell", Score: 0.96, Reason: "Hard unconditional 2-mana counter"},
		"swords to plowshares":            {Name: "Swords to Plowshares", Score: 0.55, Reason: "Premier 1-mana exile spot removal"},
		"path to exile":                   {Name: "Path to Exile", Score: 0.48, Reason: "Premier 1-mana exile spot removal"},
		"llanowar elves":                  {Name: "Llanowar Elves", Score: 0.25, Reason: "Standard 1-mana mana dork"},
	}
}

// GetCardSaltData looks up salt score data by full or front-face name.
func GetCardSaltData(name string) (SaltCardData, bool) {
	scores := edhrecSaltScores()
	if d, ok := scores[FullNormalizedKey(name)]; ok {
		return d, true
	}
	d, ok := scores[NormalizedKey(name)]
	return d, ok
}

// CalculateDeckSaltScore computes deck total/average salt and classifies the salt tier.
func CalculateDeckSaltScore(cards []Card) DeckSaltAnalysis {
	var salty []SaltyCardEntry
	var totalSalt float64
	var totalCards, scoredQty int

	for _, c := range cards {
		qty := c.Qty()
		totalCards += qty
		if data, ok := GetCardSaltData(c.Name); ok && data.Score > 0 {
			scoredQty += qty
			cardTotal := round2(data.Score * float64(qty))
			totalSalt += cardTotal
			salty = append(salty, SaltyCardEntry{
				Name:       c.Name,
				Score:      data.Score,
				Reason:     data.Reason,
				Quantity:   qty,
				TotalScore: cardTotal,
			})
		}
	}

	slices.SortFunc(salty, func(a, b SaltyCardEntry) int {
		if b.Score > a.Score {
			return 1
		}
		if b.Score < a.Score {
			return -1
		}
		return strings.Compare(a.Name, b.Name)
	})

	roundedTotal := round2(totalSalt)
	var avg float64
	if totalCards > 0 {
		avg = round2(totalSalt / float64(totalCards))
	}

	tier, label := "chill", "Casual / Chill"
	hasVeryHigh := slices.ContainsFunc(salty, func(e SaltyCardEntry) bool { return e.Score >= 2.9 })
	hasHigh := slices.ContainsFunc(salty, func(e SaltyCardEntry) bool { return e.Score >= 2.4 })
	switch {
	case roundedTotal >= 35 || hasVeryHigh:
		tier, label = "toxic", "Toxic / MLD"
	case roundedTotal >= 22 || hasHigh:
		tier, label = "salty", "High Salt / Heavy Stax"
	case roundedTotal >= 10 || avg >= 0.12:
		tier, label = "seasoned", "Seasoned"
	}

	topCount := min(5, len(salty))
	return DeckSaltAnalysis{
		TotalSalt:      roundedTotal,
		AverageSalt:    avg,
		SaltTier:       tier,
		TierLabel:      label,
		SaltyCards:     salty,
		TopSaltyCards:  salty[:topCount],
		ScoredCardQty:  scoredQty,
		TotalCardCount: totalCards,
	}
}

// FormatDeckSalt renders a salt score report in Markdown.
func FormatDeckSalt(title string, r DeckSaltAnalysis) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# EDHREC Salt Score Analysis: %s\n\n", title)
	fmt.Fprintf(&b, "- **Total Salt:** **%.2f**\n", r.TotalSalt)
	fmt.Fprintf(&b, "- **Average Salt / Card:** %.2f (%d scored / %d total cards)\n",
		r.AverageSalt, r.ScoredCardQty, r.TotalCardCount)
	fmt.Fprintf(&b, "- **Tier:** **%s** (`%s`)\n\n", r.TierLabel, r.SaltTier)
	if len(r.SaltyCards) == 0 {
		b.WriteString("No cards from the embedded EDHREC Salt list were found.\n")
		return b.String()
	}
	b.WriteString("## Salty Cards\n")
	for _, e := range r.SaltyCards {
		fmt.Fprintf(&b, "- **%s** — **%.2f** (×%d) — %s\n", e.Name, e.Score, e.Quantity, e.Reason)
	}
	return b.String()
}
