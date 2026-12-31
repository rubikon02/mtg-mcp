package deckmath

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
)

// DeckDiffEntry describes one card entry in a deck comparison.
type DeckDiffEntry struct {
	Name      string
	TypeGroup string
	QtyA      int
	QtyB      int
	Rationale string
}

// DeckComparison holds the structured diff between Deck A and Deck B.
type DeckComparison struct {
	LabelA        string
	LabelB        string
	TotalA        int
	TotalB        int
	SharedCount   int
	OnlyACount    int
	OnlyBCount    int
	SimilarityPct float64
	Shared        []DeckDiffEntry
	OnlyInA       []DeckDiffEntry
	OnlyInB       []DeckDiffEntry
}

func diffKey(name string) string {
	k := NormalizedKey(name)
	replacer := strings.NewReplacer("'", "", "\"", "", ",", "", ".", "", "-", "")
	return replacer.Replace(k)
}

func cardTypeGroup(c Card) string {
	if c.IsCommander || strings.EqualFold(c.Board, "commanders") {
		return "Commander"
	}
	tl := strings.ToLower(c.FrontTypeLine())
	switch {
	case strings.Contains(tl, "land"):
		return "Land"
	case strings.Contains(tl, "creature"):
		return "Creature"
	case strings.Contains(tl, "instant"):
		return "Instant"
	case strings.Contains(tl, "sorcery"):
		return "Sorcery"
	case strings.Contains(tl, "artifact"):
		return "Artifact"
	case strings.Contains(tl, "enchantment"):
		return "Enchantment"
	case strings.Contains(tl, "planeswalker"):
		return "Planeswalker"
	default:
		return "Other"
	}
}

var (
	moxWrapperRx = regexp.MustCompile(`(?i)===(?:accordion|endaccordion|endpanel|center|endcenter)|===panel:[^\n\r]*`)
	markupStripRx = regexp.MustCompile("[#*`_~]")
)

// ExtractPrimerRationale returns a short snippet from a primer/description mentioning cardName.
func ExtractPrimerRationale(primerText, cardName string) string {
	if strings.TrimSpace(primerText) == "" || strings.TrimSpace(cardName) == "" {
		return ""
	}
	cleaned := moxWrapperRx.ReplaceAllString(primerText, "")
	paras := strings.Split(cleaned, "\n\n")
	search := []string{strings.TrimSpace(cardName)}
	if front := FrontFaceName(cardName); front != search[0] {
		search = append(search, front)
	}
	for _, target := range search {
		rx := regexp.MustCompile(`(?i)(?:\[\[(?:[^\]|]+\|)?` + regexp.QuoteMeta(target) + `(?:\|[^\]]+)?\]\]|(?:^|[^a-zA-Z0-9])` + regexp.QuoteMeta(target) + `(?:[^a-zA-Z0-9]|$))`)
		for _, p := range paras {
			p = strings.TrimSpace(p)
			if p == "" || !rx.MatchString(p) {
				continue
			}
			readable := markupStripRx.ReplaceAllString(p, "")
			readable = strings.Join(strings.Fields(readable), " ")
			if strings.HasPrefix(readable, "- ") || strings.HasPrefix(readable, "* ") {
				continue
			}
			if len(readable) > 260 {
				return readable[:257] + "..."
			}
			return readable
		}
	}
	return ""
}

// CompareDecks computes the diff between Deck A and Deck B.
func CompareDecks(labelA string, cardsA []Card, primerA, labelB string, cardsB []Card, primerB string, includeConsidering bool) DeckComparison {
	filter := func(list []Card) map[string]Card {
		m := make(map[string]Card, len(list))
		for _, c := range list {
			b := strings.ToLower(c.Board)
			if (b == "maybeboard" || b == "considering" || b == "sideboard") && !includeConsidering {
				continue
			}
			k := diffKey(c.Name)
			if ex, ok := m[k]; ok {
				ex.Quantity = ex.Qty() + c.Qty()
				m[k] = ex
			} else {
				m[k] = c
			}
		}
		return m
	}

	mapA := filter(cardsA)
	mapB := filter(cardsB)
	res := DeckComparison{LabelA: labelA, LabelB: labelB}

	for k, a := range mapA {
		res.TotalA += a.Qty()
		rat := ExtractPrimerRationale(primerA, a.Name)
		if rat == "" {
			rat = ExtractPrimerRationale(primerB, a.Name)
		}
		if b, ok := mapB[k]; ok {
			res.SharedCount += a.Qty()
			res.Shared = append(res.Shared, DeckDiffEntry{Name: a.Name, TypeGroup: cardTypeGroup(a), QtyA: a.Qty(), QtyB: b.Qty(), Rationale: rat})
		} else {
			res.OnlyACount += a.Qty()
			res.OnlyInA = append(res.OnlyInA, DeckDiffEntry{Name: a.Name, TypeGroup: cardTypeGroup(a), QtyA: a.Qty(), Rationale: rat})
		}
	}
	for k, b := range mapB {
		res.TotalB += b.Qty()
		if _, ok := mapA[k]; ok {
			continue
		}
		rat := ExtractPrimerRationale(primerB, b.Name)
		if rat == "" {
			rat = ExtractPrimerRationale(primerA, b.Name)
		}
		res.OnlyBCount += b.Qty()
		res.OnlyInB = append(res.OnlyInB, DeckDiffEntry{Name: b.Name, TypeGroup: cardTypeGroup(b), QtyB: b.Qty(), Rationale: rat})
	}
	if res.TotalA > 0 {
		res.SimilarityPct = math.Round(float64(res.SharedCount) / float64(res.TotalA) * 100)
	}
	sortEntries := func(s []DeckDiffEntry) {
		slices.SortFunc(s, func(a, b DeckDiffEntry) int {
			if a.TypeGroup != b.TypeGroup {
				return strings.Compare(a.TypeGroup, b.TypeGroup)
			}
			return strings.Compare(a.Name, b.Name)
		})
	}
	sortEntries(res.Shared)
	sortEntries(res.OnlyInA)
	sortEntries(res.OnlyInB)
	return res
}

// FormatDeckComparison renders a Markdown deck diff report.
func FormatDeckComparison(r DeckComparison) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Deck Comparison: %s vs. %s\n\n", r.LabelA, r.LabelB)
	fmt.Fprintf(&b, "- **Similarity (vs Deck A):** **%.0f%%**\n", r.SimilarityPct)
	fmt.Fprintf(&b, "- **Totals:** A=%d | B=%d | Shared=%d | Only in A=%d | Only in B=%d\n\n",
		r.TotalA, r.TotalB, r.SharedCount, r.OnlyACount, r.OnlyBCount)

	writeSection := func(heading string, entries []DeckDiffEntry, showRat bool) {
		fmt.Fprintf(&b, "## %s (%d unique)\n", heading, len(entries))
		if len(entries) == 0 {
			b.WriteString("_None._\n\n")
			return
		}
		for _, e := range entries {
			line := fmt.Sprintf("- [%s] %s", e.TypeGroup, e.Name)
			if showRat && e.Rationale != "" {
				line += " — _" + e.Rationale + "_"
			}
			b.WriteString(line + "\n")
		}
		b.WriteString("\n")
	}
	writeSection("Only in "+r.LabelA, r.OnlyInA, true)
	writeSection("Only in "+r.LabelB, r.OnlyInB, true)
	writeSection("Shared Cards", r.Shared, false)
	return b.String()
}
