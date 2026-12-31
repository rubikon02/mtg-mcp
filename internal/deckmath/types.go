// Package deckmath implements pure-Go Commander deck math, mana base diagnostics,
// hypergeometric probabilities, Monte Carlo opening hand simulation, Dec 2026
// Commander Bracket evaluation, EDHREC Salt Score analysis, Strategy DNA detection,
// and deck comparison.
package deckmath

import (
	"slices"
	"strings"
)

// CardFace holds rules text and types for one face of a double-faced or split card.
type CardFace struct {
	Name       string
	ManaCost   string
	TypeLine   string
	OracleText string
}

// Card is the normalized card representation shared across all deckmath analyzers.
type Card struct {
	Name          string
	Quantity      int
	ManaValue     float64
	EffectiveMV   *float64
	ManaCost      string
	TypeLine      string
	OracleText    string
	Colors        []string
	ColorIdentity []string
	IsCommander   bool
	IsLand        bool
	IsMDFC        bool
	MDFCType      string // "untapped", "tapped", or ""
	Category      string
	AuthorTags    []string
	Board         string // "commanders", "mainboard", "sideboard", "maybeboard", "considering"
	CardFaces     []CardFace
}

// Qty returns a positive card quantity (defaulting to 1 if zero or negative).
func (c Card) Qty() int {
	if c.Quantity > 0 {
		return c.Quantity
	}
	return 1
}

// HasAuthorTag reports whether the card carries the given Moxfield/Archidekt tag (case-insensitive).
func (c Card) HasAuthorTag(tag string) bool {
	want := strings.ToLower(strings.TrimSpace(tag))
	return slices.ContainsFunc(c.AuthorTags, func(t string) bool {
		return strings.ToLower(strings.TrimSpace(t)) == want
	})
}

// FrontFaceName returns the front-face portion of a split/DFC card name ("A // B" -> "A").
func FrontFaceName(name string) string {
	trimmed := strings.TrimSpace(name)
	front, _, _ := strings.Cut(trimmed, " // ")
	return strings.TrimSpace(front)
}

// NormalizedKey returns a lowercase trimmed front-face key for matching.
func NormalizedKey(name string) string {
	return strings.ToLower(FrontFaceName(name))
}

// FullNormalizedKey returns the lowercase trimmed full card name.
func FullNormalizedKey(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// FrontTypeLine returns the front face type line for DFCs, otherwise TypeLine.
func (c Card) FrontTypeLine() string {
	if len(c.CardFaces) > 0 && c.CardFaces[0].TypeLine != "" {
		return c.CardFaces[0].TypeLine
	}
	if front, _, ok := strings.Cut(c.TypeLine, " // "); ok {
		return strings.TrimSpace(front)
	}
	return c.TypeLine
}

// BackTypeLine returns the back face type line for DFCs, or empty if single-faced.
func (c Card) BackTypeLine() string {
	if len(c.CardFaces) > 1 && c.CardFaces[1].TypeLine != "" {
		return c.CardFaces[1].TypeLine
	}
	if _, back, ok := strings.Cut(c.TypeLine, " // "); ok {
		return strings.TrimSpace(back)
	}
	return ""
}

// CombinedOracle returns oracle text across all faces when present.
func (c Card) CombinedOracle() string {
	if c.OracleText != "" {
		return c.OracleText
	}
	if len(c.CardFaces) == 0 {
		return ""
	}
	parts := make([]string, 0, len(c.CardFaces))
	for _, f := range c.CardFaces {
		if f.OracleText != "" {
			parts = append(parts, f.OracleText)
		}
	}
	return strings.Join(parts, "\n")
}

// BackOracle returns the back-face oracle text when available, otherwise empty.
func (c Card) BackOracle() string {
	if len(c.CardFaces) > 1 {
		return c.CardFaces[1].OracleText
	}
	return ""
}

// FrontManaCost returns the front face mana cost for DFCs, otherwise ManaCost.
func (c Card) FrontManaCost() string {
	if c.ManaCost != "" {
		return c.ManaCost
	}
	if len(c.CardFaces) > 0 {
		return c.CardFaces[0].ManaCost
	}
	return ""
}

// UniqueColorIdentity extracts the union of commander color identities (or WUBRG fallback).
func UniqueColorIdentity(cards []Card, explicit []string) []string {
	set := make(map[string]bool)
	add := func(col string) {
		u := strings.ToUpper(strings.TrimSpace(col))
		if u == "W" || u == "U" || u == "B" || u == "R" || u == "G" {
			set[u] = true
		}
	}
	if len(explicit) > 0 {
		for _, c := range explicit {
			add(c)
		}
	} else {
		for _, card := range cards {
			if card.IsCommander {
				for _, c := range card.ColorIdentity {
					add(c)
				}
			}
		}
	}
	order := []string{"W", "U", "B", "R", "G"}
	out := make([]string, 0, len(set))
	for _, col := range order {
		if set[col] {
			out = append(out, col)
		}
	}
	return out
}
