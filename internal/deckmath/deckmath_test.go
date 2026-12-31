package deckmath

import (
	"math"
	"strings"
	"testing"
)

func TestKarstenFormulaAndDisclaimer(t *testing.T) {
	t.Parallel()
	got := ComputeKarstenLandTarget(3.0, 10)
	want := 38.01 // 31.42 + 9.39 - 2.80
	if math.Abs(got-want) > 0.01 {
		t.Fatalf("ComputeKarstenLandTarget(3.0, 10) = %v, want %v", got, want)
	}
	eff := ComputeEffectiveLands(34, 2, 1, 0)
	if math.Abs(eff-35.86) > 0.01 {
		t.Fatalf("ComputeEffectiveLands = %v, want 35.86", eff)
	}
	calc := FormatKarstenCalculator(3.0, 10, 34, 2, 1, 0)
	if !strings.Contains(calc, "ONLY a general directional guideline") {
		t.Errorf("calculator output missing disclaimer:\n%s", calc)
	}

	deck := []Card{
		{Name: "Queen Marchesa", IsCommander: true, ManaValue: 4, TypeLine: "Legendary Creature"},
		{Name: "Plains", Quantity: 34, IsLand: true, TypeLine: "Basic Land — Plains"},
		{Name: "Fell the Profane // Fell Mire", Quantity: 1, ManaValue: 4, TypeLine: "Instant // Land", IsMDFC: true},
		{Name: "Valakut Awakening // Valakut Stoneforge", Quantity: 1, ManaValue: 3, TypeLine: "Instant // Land", IsMDFC: true},
		{Name: "Sol Ring", Quantity: 1, ManaValue: 1, TypeLine: "Artifact", OracleText: "{T}: Add {C}{C}."},
		{Name: "Blasphemous Act", Quantity: 1, ManaValue: 9, TypeLine: "Sorcery"},
		{Name: "Smothering Tithe", Quantity: 1, ManaValue: 4, TypeLine: "Enchantment"},
		{Name: "Lórien Revealed", Quantity: 1, ManaValue: 5, TypeLine: "Sorcery", OracleText: "Draw three cards. Islandcycling {1}", AuthorTags: []string{"Lands"}},
	}
	res := AnalyzeKarstenDeck(deck, true, nil, nil)
	if res.UntappedMDFCs != 1 || res.TappedMDFCs != 1 {
		t.Errorf("MDFC counts = (%d, %d), want (1, 1)", res.UntappedMDFCs, res.TappedMDFCs)
	}
	if res.EffectiveAvgMV >= res.RawAvgMV {
		t.Errorf("expected EffectiveAvgMV (%v) < RawAvgMV (%v)", res.EffectiveAvgMV, res.RawAvgMV)
	}
	if len(res.AuthorTaggedLands) != 1 || res.AuthorTaggedLands[0] != "Lórien Revealed" {
		t.Errorf("AuthorTaggedLands = %v, want [Lórien Revealed]", res.AuthorTaggedLands)
	}
	if len(res.HeuristicRampDraw) == 0 {
		t.Error("expected Sol Ring as heuristic ramp candidate")
	}
	if len(res.ConditionalEngines) < 2 {
		t.Errorf("expected Smothering Tithe & Lórien Revealed in conditional engines, got %+v", res.ConditionalEngines)
	}
}

func TestHypergeometric(t *testing.T) {
	t.Parallel()
	// Drawing >= 1 card from 10 successes in 99-card deck in 7 cards is ~53.8%.
	p := HypergeometricCDFAtLeast(99, 10, 7, 1)
	if math.Abs(p-0.538) > 0.01 {
		t.Errorf("CDFAtLeast(99,10,7,1) = %v, want ~0.538", p)
	}
	oh := SimulateOpeningHandProbabilities(99, 36, 10, 10)
	if oh.TwoToFourLands < 0.65 || oh.TwoToFourLands > 0.80 {
		t.Errorf("TwoToFourLands = %v, expected ~0.72", oh.TwoToFourLands)
	}
	if oh.PlayableHand <= 0 || oh.PlayableHand > oh.TwoToFourLands {
		t.Errorf("PlayableHand = %v invalid relative to TwoToFourLands = %v", oh.PlayableHand, oh.TwoToFourLands)
	}
}

func TestManaBaseAndLands(t *testing.T) {
	t.Parallel()
	deck := []Card{
		{Name: "Commander", IsCommander: true, ColorIdentity: []string{"W", "U"}},
		{Name: "Hallowed Fountain", Quantity: 1, IsLand: true, TypeLine: "Land — Plains Island"},
		{Name: "Flooded Strand", Quantity: 1, IsLand: true, TypeLine: "Land", OracleText: "Search your library for a Plains or Island card"},
		{Name: "Plains", Quantity: 15, IsLand: true, TypeLine: "Basic Land — Plains"},
		{Name: "Counterspell", Quantity: 1, ManaValue: 2, ManaCost: "{U}{U}", TypeLine: "Instant", OracleText: "Counter target spell."},
		{Name: "Azorius Guildmage", Quantity: 1, ManaValue: 2, ManaCost: "{W/U}{W/U}", TypeLine: "Creature"},
	}
	mb := AnalyzeManaBase(deck, nil)
	if mb.LandCount != 17 || mb.FetchableLands != 16 {
		t.Errorf("LandCount=%d Fetchable=%d, want 17 and 16", mb.LandCount, mb.FetchableLands)
	}
	if len(mb.Warnings) == 0 {
		t.Error("expected warning for blue source deficit with Counterspell")
	}
	info := ClassifyLand(deck[1])
	if info.Group != "Shockland" || info.Speed != "conditional" || !info.IsFetchable {
		t.Errorf("ClassifyLand(Hallowed Fountain) = %+v", info)
	}
}

func TestOpeningHandMonteCarlo(t *testing.T) {
	t.Parallel()
	deck := []Card{
		{Name: "Cmd", IsCommander: true, ColorIdentity: []string{"W", "B"}},
		{Name: "Plains", Quantity: 18, IsLand: true, TypeLine: "Basic Land — Plains"},
		{Name: "Swamp", Quantity: 18, IsLand: true, TypeLine: "Basic Land — Swamp"},
		{Name: "Arcane Signet", Quantity: 10, ManaValue: 2, TypeLine: "Artifact", OracleText: "{T}: Add one mana of any color in your commander's color identity."},
		{Name: "Night's Whisper", Quantity: 10, ManaValue: 2, TypeLine: "Sorcery", OracleText: "You draw two cards."},
		{Name: "Swords to Plowshares", Quantity: 10, ManaValue: 1, TypeLine: "Instant", OracleText: "Exile target creature."},
		{Name: "Filler Creature", Quantity: 33, ManaValue: 3, TypeLine: "Creature"},
	}
	r1 := RunOpeningHandMonteCarlo(deck, nil, GetStrategyPreset("control"), 1000, 42)
	r2 := RunOpeningHandMonteCarlo(deck, nil, GetStrategyPreset("control"), 1000, 42)
	if r1 != r2 {
		t.Errorf("deterministic seed mismatch: %+v vs %+v", r1, r2)
	}
	if r1.KeepableWithFreeMulliganPct < r1.KeepableInitialPct {
		t.Errorf("free mulligan keep %v < initial %v", r1.KeepableWithFreeMulliganPct, r1.KeepableInitialPct)
	}
}

func TestBracketEvaluatorDec2026(t *testing.T) {
	t.Parallel()
	if len(OfficialGameChangers()) != 59 {
		t.Fatalf("OfficialGameChangers len = %d, want 59", len(OfficialGameChangers()))
	}
	if len(PermanentFastManaList()) != 12 {
		t.Fatalf("PermanentFastManaList len = %d, want 12", len(PermanentFastManaList()))
	}
	// Clean casual -> B2
	clean := EvaluateDeckBracket([]Card{{Name: "Sol Ring"}, {Name: "Plains", IsLand: true}}, nil, nil)
	if clean.EvaluatedMinBracket != 2 {
		t.Errorf("clean bracket = %d, want 2", clean.EvaluatedMinBracket)
	}
	// 1 Permanent Fast Mana -> B4 (banned in B3)
	pfm1 := EvaluateDeckBracket([]Card{{Name: "Ancient Tomb"}}, nil, intPtr(3))
	if pfm1.EvaluatedMinBracket != 4 {
		t.Errorf("Ancient Tomb bracket = %d, want 4", pfm1.EvaluatedMinBracket)
	}
	// 4 Permanent Fast Mana -> B5
	pfm4 := EvaluateDeckBracket([]Card{
		{Name: "Ancient Tomb"}, {Name: "Chrome Mox"}, {Name: "Mox Diamond"}, {Name: "Mana Vault"},
	}, nil, nil)
	if pfm4.EvaluatedMinBracket != 5 {
		t.Errorf("4 PFM bracket = %d, want 5", pfm4.EvaluatedMinBracket)
	}
	// MLD -> B5
	mld := EvaluateDeckBracket([]Card{{Name: "Armageddon"}}, nil, nil)
	if mld.EvaluatedMinBracket != 5 {
		t.Errorf("Armageddon bracket = %d, want 5", mld.EvaluatedMinBracket)
	}
	// 2-card combo -> B4
	combo := EvaluateDeckBracket(
		[]Card{{Name: "Thassa's Oracle"}, {Name: "Demonic Consultation"}},
		[][]string{{"Thassa's Oracle", "Demonic Consultation"}},
		nil,
	)
	if combo.EvaluatedMinBracket != 4 || len(combo.TwoCardCombos) != 1 {
		t.Errorf("2-card combo eval = %+v", combo)
	}
}

func TestSaltStrategyDNAAndDiff(t *testing.T) {
	t.Parallel()
	deckA := []Card{
		{Name: "Armageddon", Quantity: 1, ManaValue: 4, TypeLine: "Sorcery"},
		{Name: "Blood Artist", Quantity: 1, ManaValue: 2, TypeLine: "Creature", OracleText: "Whenever Blood Artist or another creature dies, target player loses 1 life and you gain 1 life."},
		{Name: "Zulaport Cutthroat", Quantity: 1, ManaValue: 2, TypeLine: "Creature", OracleText: "Whenever Zulaport Cutthroat or another creature you control dies, each opponent loses 1 life and you gain 1 life."},
		{Name: "Sol Ring", Quantity: 1, ManaValue: 1, TypeLine: "Artifact"},
	}
	salt := CalculateDeckSaltScore(deckA)
	if salt.SaltTier != "toxic" || len(salt.SaltyCards) < 2 {
		t.Errorf("salt = %+v, want toxic", salt)
	}
	dna := AnalyzeStrategyDNA(deckA)
	if dna.PrimaryKey != "aristocrats_sacrifice" {
		t.Errorf("DNA primary = %s, want aristocrats_sacrifice", dna.PrimaryKey)
	}
	deckB := []Card{
		{Name: "Sol Ring", Quantity: 1, ManaValue: 1, TypeLine: "Artifact"},
		{Name: "Arcane Signet", Quantity: 1, ManaValue: 2, TypeLine: "Artifact"},
	}
	diff := CompareDecks("A", deckA, "Sol Ring accelerates fast.", "B", deckB, "", true)
	if diff.SharedCount != 1 || diff.OnlyACount != 3 || diff.OnlyBCount != 1 {
		t.Errorf("diff = %+v", diff)
	}
}

func intPtr(v int) *int { return &v }
