package mtgserver

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/BlueMonday/go-scryfall"
	"github.com/nathanmartins/mtg-mcp/internal/archidekt"
	"github.com/nathanmartins/mtg-mcp/internal/deckmath"
	"github.com/nathanmartins/mtg-mcp/internal/moxfield"
)

type loadedDeck struct {
	Title           string
	Cards           []deckmath.Card
	DeclaredBracket *int
	Primer          string
	ColorIdentity   []string
}

// loadDeckForAnalysis loads a deck from Moxfield, Archidekt, or a plain text/JSON decklist,
// enriching any missing card oracle text / CMC / color identity via batched Scryfall lookups.
func (s *Server) loadDeckForAnalysis(ctx context.Context, args map[string]any, prefix string) (loadedDeck, error) {
	moxID := stringArg(args, prefix+"moxfield_deck_id", "")
	archID := stringArg(args, prefix+"archidekt_deck_id", "")
	rawList := stringArg(args, prefix+"decklist", "")
	cmdName := stringArg(args, prefix+"commander", "")

	switch {
	case moxID != "":
		return s.loadFromMoxfield(ctx, moxID)
	case archID != "":
		return s.loadFromArchidekt(ctx, archID)
	case rawList != "":
		return s.loadFromDecklist(ctx, cmdName, rawList)
	default:
		return loadedDeck{}, fmt.Errorf("%w: provide %smoxfield_deck_id, %sarchidekt_deck_id, or %sdecklist",
			errInvalid, prefix, prefix, prefix)
	}
}

func (s *Server) loadFromMoxfield(ctx context.Context, rawID string) (loadedDeck, error) {
	publicID := moxfield.ExtractPublicID(rawID)
	moxDeck, err := s.moxfield.GetDeck(ctx, publicID)
	if err != nil {
		return loadedDeck{}, fmt.Errorf("fetch Moxfield deck %q: %w", publicID, err)
	}
	deck := loadedDeck{
		Title:           moxDeck.Name,
		DeclaredBracket: moxDeck.Bracket,
		Primer:          moxDeck.Description,
	}
	if deck.Title == "" {
		deck.Title = publicID
	}

	addBoard := func(board string, entries map[string]moxfield.CardEntry, isCmd bool) {
		for _, entry := range entries {
			if entry.Card.Name == "" {
				continue
			}
			faces := make([]deckmath.CardFace, len(entry.Card.CardFaces))
			for i, f := range entry.Card.CardFaces {
				faces[i] = deckmath.CardFace{
					Name: f.Name, ManaCost: f.ManaCost, TypeLine: f.TypeLine, OracleText: f.OracleText,
				}
			}
			var tags []string
			if t, ok := moxDeck.AuthorTags[entry.Card.Name]; ok {
				tags = t
			} else if t, ok := moxDeck.AuthorTags[deckmath.FrontFaceName(entry.Card.Name)]; ok {
				tags = t
			}
			tlLower := strings.ToLower(entry.Card.TypeLine)
			qty := entry.Quantity
			if qty <= 0 {
				qty = 1
			}
			deck.Cards = append(deck.Cards, deckmath.Card{
				Name:          entry.Card.Name,
				Quantity:      qty,
				ManaValue:     entry.Card.CMC,
				ManaCost:      entry.Card.ManaCost,
				TypeLine:      entry.Card.TypeLine,
				OracleText:    entry.Card.OracleText,
				Colors:        entry.Card.Colors,
				ColorIdentity: entry.Card.ColorIdentity,
				IsCommander:   isCmd,
				IsLand:        strings.Contains(tlLower, "land"),
				IsMDFC:        len(faces) > 1 || strings.Contains(entry.Card.Name, " // "),
				AuthorTags:    tags,
				Board:         board,
				CardFaces:     faces,
			})
		}
	}
	addBoard("commanders", moxDeck.Commanders, true)
	addBoard("mainboard", moxDeck.Mainboard, false)
	addBoard("maybeboard", moxDeck.Maybeboard, false)
	addBoard("considering", moxDeck.Considering, false)
	addBoard("sideboard", moxDeck.Sideboard, false)

	if err := s.enrichMissingCards(ctx, deck.Cards); err != nil {
		return loadedDeck{}, err
	}
	deck.ColorIdentity = deckmath.UniqueColorIdentity(deck.Cards, nil)
	return deck, nil
}

func (s *Server) loadFromArchidekt(ctx context.Context, rawID string) (loadedDeck, error) {
	deckID, err := archidekt.ExtractDeckID(rawID)
	if err != nil {
		return loadedDeck{}, fmt.Errorf("invalid Archidekt deck id %q: %w", rawID, err)
	}
	archDeck, err := s.archidekt.GetDeck(ctx, deckID)
	if err != nil {
		return loadedDeck{}, fmt.Errorf("fetch Archidekt deck %d: %w", deckID, err)
	}
	deck := loadedDeck{
		Title:           archDeck.Name,
		DeclaredBracket: archDeck.EdhBracket,
		Primer:          archDeck.Description,
	}
	if deck.Title == "" {
		deck.Title = fmt.Sprintf("Archidekt #%d", deckID)
	}
	excludedCats := map[string]bool{}
	for _, cat := range archDeck.Categories {
		if !cat.IncludedInDeck {
			excludedCats[strings.ToLower(cat.Name)] = true
		}
	}
	for _, entry := range archDeck.Cards {
		oc := entry.Card.OracleCard
		if oc.Name == "" {
			continue
		}
		isCmd := false
		board := "mainboard"
		for _, cat := range entry.Categories {
			lc := strings.ToLower(cat)
			if lc == "commander" {
				isCmd = true
				board = "commanders"
			} else if excludedCats[lc] && board == "mainboard" {
				board = "maybeboard"
			}
		}
		typeLine := strings.TrimSpace(strings.Join(append(append([]string{}, oc.SuperTypes...), oc.Types...), " "))
		if len(oc.SubTypes) > 0 {
			typeLine += " — " + strings.Join(oc.SubTypes, " ")
		}
		qty := entry.Quantity
		if qty <= 0 {
			qty = 1
		}
		deck.Cards = append(deck.Cards, deckmath.Card{
			Name:          oc.Name,
			Quantity:      qty,
			ManaValue:     float64(oc.CMC),
			ManaCost:      oc.ManaCost,
			TypeLine:      typeLine,
			OracleText:    oc.Text,
			ColorIdentity: oc.ColorIdentity,
			IsCommander:   isCmd,
			IsLand:        slices.ContainsFunc(oc.Types, func(t string) bool { return strings.EqualFold(t, "land") }),
			AuthorTags:    entry.Categories,
			Board:         board,
		})
	}
	if err := s.enrichMissingCards(ctx, deck.Cards); err != nil {
		return loadedDeck{}, err
	}
	deck.ColorIdentity = deckmath.UniqueColorIdentity(deck.Cards, nil)
	return deck, nil
}

func (s *Server) loadFromDecklist(ctx context.Context, commander, rawList string) (loadedDeck, error) {
	names := parseDecklistString(rawList)
	if len(names) == 0 {
		return loadedDeck{}, fmt.Errorf("%w: decklist is empty", errInvalid)
	}
	counts := make(map[string]int, len(names))
	display := make(map[string]string, len(names))
	for _, n := range names {
		k := cardKey(n)
		if k == "" {
			continue
		}
		counts[k]++
		if _, ok := display[k]; !ok {
			display[k] = n
		}
	}
	deck := loadedDeck{Title: "Custom Decklist"}
	if commander != "" {
		deck.Title = commander
		deck.Cards = append(deck.Cards, deckmath.Card{
			Name: commander, Quantity: 1, IsCommander: true, Board: "commanders",
		})
	}
	for _, k := range slices.Sorted(maps.Keys(counts)) {
		deck.Cards = append(deck.Cards, deckmath.Card{
			Name: display[k], Quantity: counts[k], Board: "mainboard",
		})
	}
	if err := s.enrichMissingCards(ctx, deck.Cards); err != nil {
		return loadedDeck{}, err
	}
	deck.ColorIdentity = deckmath.UniqueColorIdentity(deck.Cards, nil)
	return deck, nil
}

func (s *Server) enrichMissingCards(ctx context.Context, cards []deckmath.Card) error {
	var needLookup []string
	seen := make(map[string]bool)
	for _, c := range cards {
		if c.TypeLine != "" && (c.OracleText != "" || len(c.CardFaces) > 0 || c.IsLand) && len(c.ColorIdentity) > 0 {
			continue
		}
		k := cardKey(c.Name)
		if !seen[k] {
			seen[k] = true
			needLookup = append(needLookup, deckmath.FrontFaceName(c.Name))
		}
	}
	if len(needLookup) == 0 || s.scryfallClient == nil {
		return nil
	}
	found, _, err := s.lookupCards(ctx, needLookup)
	if err != nil {
		// Gracefully degrade when offline / unenriched in tests without Scryfall.
		return fmt.Errorf("enrich cards via Scryfall: %w", err)
	}
	for i := range cards {
		sc, ok := found[cardKey(cards[i].Name)]
		if !ok {
			sc, ok = found[cardKey(deckmath.FrontFaceName(cards[i].Name))]
		}
		if !ok {
			continue
		}
		applyScryfallCard(&cards[i], sc)
	}
	return nil
}

func applyScryfallCard(dst *deckmath.Card, sc scryfall.Card) {
	if dst.TypeLine == "" {
		dst.TypeLine = sc.TypeLine
	}
	if dst.ManaCost == "" {
		dst.ManaCost = sc.ManaCost
	}
	if dst.ManaValue == 0 && sc.CMC > 0 {
		dst.ManaValue = sc.CMC
	}
	if dst.OracleText == "" {
		dst.OracleText = sc.OracleText
	}
	if len(dst.ColorIdentity) == 0 && len(sc.ColorIdentity) > 0 {
		dst.ColorIdentity = make([]string, len(sc.ColorIdentity))
		for i, c := range sc.ColorIdentity {
			dst.ColorIdentity[i] = string(c)
		}
	}
	if len(dst.Colors) == 0 && len(sc.Colors) > 0 {
		dst.Colors = make([]string, len(sc.Colors))
		for i, c := range sc.Colors {
			dst.Colors[i] = string(c)
		}
	}
	if len(dst.CardFaces) == 0 && len(sc.CardFaces) > 0 {
		dst.CardFaces = make([]deckmath.CardFace, len(sc.CardFaces))
		for i, f := range sc.CardFaces {
			oracle := ""
			if f.OracleText != nil {
				oracle = *f.OracleText
			}
			dst.CardFaces[i] = deckmath.CardFace{
				Name: f.Name, ManaCost: f.ManaCost, TypeLine: f.TypeLine, OracleText: oracle,
			}
		}
		dst.IsMDFC = true
	}
	tl := strings.ToLower(dst.FrontTypeLine())
	if strings.HasPrefix(tl, "land") || tl == "land" || strings.Contains(tl, "basic land") {
		dst.IsLand = true
	}
}
