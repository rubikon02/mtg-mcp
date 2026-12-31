package deckmath

import (
	"fmt"
	"math"
	"strings"
)

// Combinations returns C(n, k) using log-gamma to avoid intermediate overflow.
func Combinations(n, k int) float64 {
	if k < 0 || k > n || n < 0 {
		return 0
	}
	if k == 0 || k == n {
		return 1
	}
	return math.Round(math.Exp(logCombinations(n, k)))
}

func logCombinations(n, k int) float64 {
	if k < 0 || k > n || n < 0 {
		return math.Inf(-1)
	}
	if k == 0 || k == n {
		return 0
	}
	lgN, _ := math.Lgamma(float64(n + 1))
	lgK, _ := math.Lgamma(float64(k + 1))
	lgNK, _ := math.Lgamma(float64(n - k + 1))
	return lgN - lgK - lgNK
}

// HypergeometricPDF returns P(X = k) for population N, successes K, sample size n.
func HypergeometricPDF(population, successes, sampleSize, k int) float64 {
	if population <= 0 || successes < 0 || sampleSize < 0 || successes > population || sampleSize > population {
		return 0
	}
	if k < 0 || k > sampleSize || k > successes {
		return 0
	}
	if sampleSize-k > population-successes {
		return 0
	}
	logP := logCombinations(successes, k) +
		logCombinations(population-successes, sampleSize-k) -
		logCombinations(population, sampleSize)
	if math.IsInf(logP, -1) {
		return 0
	}
	p := math.Exp(logP)
	return math.Max(0, math.Min(1, p))
}

// HypergeometricCDFAtLeast returns P(X >= minK).
func HypergeometricCDFAtLeast(population, successes, sampleSize, minK int) float64 {
	if minK <= 0 {
		return 1
	}
	if minK > sampleSize || minK > successes {
		return 0
	}
	maxK := min(successes, sampleSize)
	var sum float64
	for i := minK; i <= maxK; i++ {
		sum += HypergeometricPDF(population, successes, sampleSize, i)
	}
	return math.Max(0, math.Min(1, sum))
}

// OpeningHandProbabilities holds exact hypergeometric opening hand probabilities (n=7).
type OpeningHandProbabilities struct {
	Population     int
	SampleSize     int
	LandsCount     int
	RampCount      int
	DrawCount      int
	LandsExact     map[int]float64
	LandsAtLeast   map[int]float64
	TwoToFourLands float64
	RampAtLeastOne float64
	RampAtLeastTwo float64
	DrawAtLeastOne float64
	PlayableHand   float64
}

// SimulateOpeningHandProbabilities computes exact 7-card opening hand odds.
func SimulateOpeningHandProbabilities(population, landsCount, rampCount, drawCount int) OpeningHandProbabilities {
	const sampleSize = 7
	res := OpeningHandProbabilities{
		Population:   population,
		SampleSize:   sampleSize,
		LandsCount:   landsCount,
		RampCount:    rampCount,
		DrawCount:    drawCount,
		LandsExact:   make(map[int]float64, sampleSize+1),
		LandsAtLeast: make(map[int]float64, sampleSize),
	}
	for k := 0; k <= sampleSize; k++ {
		res.LandsExact[k] = round4(HypergeometricPDF(population, landsCount, sampleSize, k))
		if k > 0 {
			res.LandsAtLeast[k] = round4(HypergeometricCDFAtLeast(population, landsCount, sampleSize, k))
		}
	}
	res.TwoToFourLands = round4(
		HypergeometricPDF(population, landsCount, sampleSize, 2) +
			HypergeometricPDF(population, landsCount, sampleSize, 3) +
			HypergeometricPDF(population, landsCount, sampleSize, 4),
	)
	res.RampAtLeastOne = round4(HypergeometricCDFAtLeast(population, rampCount, sampleSize, 1))
	res.RampAtLeastTwo = round4(HypergeometricCDFAtLeast(population, rampCount, sampleSize, 2))
	res.DrawAtLeastOne = round4(HypergeometricCDFAtLeast(population, drawCount, sampleSize, 1))

	// Multivariate playable hand: 2<=lands<=4 AND (ramp>=1 OR draw>=1).
	other := max(0, population-landsCount-rampCount-drawCount)
	logDenom := logCombinations(population, sampleSize)
	var fav float64
	for l := 2; l <= min(4, landsCount); l++ {
		for r := 0; r <= min(sampleSize-l, rampCount); r++ {
			for d := 0; d <= min(sampleSize-l-r, drawCount); d++ {
				if r == 0 && d == 0 {
					continue
				}
				o := sampleSize - l - r - d
				if o < 0 || o > other {
					continue
				}
				logNum := logCombinations(landsCount, l) +
					logCombinations(rampCount, r) +
					logCombinations(drawCount, d) +
					logCombinations(other, o)
				fav += math.Exp(logNum - logDenom)
			}
		}
	}
	res.PlayableHand = round4(math.Max(0, math.Min(1, fav)))
	return res
}

// DensityRow stores P(X >= 1) across candidate package counts for one turn.
type DensityRow struct {
	Turn      int
	CardsSeen int
	Probs     map[int]float64
}

// CompareDensities compares P(hit >= 1) across turns (cardsSeen = 7 + turn - 1).
func CompareDensities(population int, counts, turns []int) []DensityRow {
	rows := make([]DensityRow, 0, len(turns))
	for _, turn := range turns {
		seen := 7 + turn - 1
		probs := make(map[int]float64, len(counts))
		for _, c := range counts {
			probs[c] = round4(HypergeometricCDFAtLeast(population, c, seen, 1))
		}
		rows = append(rows, DensityRow{Turn: turn, CardsSeen: seen, Probs: probs})
	}
	return rows
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

// FormatHypergeometric formats exact odds plus optional opening-hand profile and density table.
func FormatHypergeometric(
	population, successes, sampleSize, targetK int,
	landsCount, rampCount, drawCount *int,
	densityCounts, densityTurns []int,
) string {
	var b strings.Builder
	b.WriteString("# Hypergeometric Probability Analysis\n\n")
	if successes > 0 || sampleSize > 0 {
		exact := HypergeometricPDF(population, successes, sampleSize, targetK)
		atLeast := HypergeometricCDFAtLeast(population, successes, sampleSize, targetK)
		fmt.Fprintf(&b, "- **Parameters:** N=%d (library), K=%d (successes), n=%d (cards seen), k=%d\n",
			population, successes, sampleSize, targetK)
		fmt.Fprintf(&b, "- **P(X = %d):** %.2f%%\n", targetK, exact*100)
		fmt.Fprintf(&b, "- **P(X ≥ %d):** %.2f%%\n\n", targetK, atLeast*100)
	}
	if landsCount != nil {
		r, d := 0, 0
		if rampCount != nil {
			r = *rampCount
		}
		if drawCount != nil {
			d = *drawCount
		}
		oh := SimulateOpeningHandProbabilities(population, *landsCount, r, d)
		fmt.Fprintf(&b, "## Opening Hand Profile (N=%d, n=7, Lands=%d, Ramp=%d, Draw=%d)\n",
			population, *landsCount, r, d)
		fmt.Fprintf(&b, "- **2–4 Lands:** %.2f%%\n", oh.TwoToFourLands*100)
		fmt.Fprintf(&b, "- **≥1 Ramp:** %.2f%% | **≥2 Ramp:** %.2f%%\n", oh.RampAtLeastOne*100, oh.RampAtLeastTwo*100)
		fmt.Fprintf(&b, "- **≥1 Draw:** %.2f%%\n", oh.DrawAtLeastOne*100)
		fmt.Fprintf(&b, "- **Playable Hand (2–4 Lands AND (≥1 Ramp OR ≥1 Draw)):** %.2f%%\n\n", oh.PlayableHand*100)
	}
	if len(densityCounts) > 0 && len(densityTurns) > 0 {
		rows := CompareDensities(population, densityCounts, densityTurns)
		b.WriteString("## Turn-by-Turn Density Comparison (P(X ≥ 1), cards seen = 7 + turn - 1)\n")
		b.WriteString("| Turn | Cards Seen |")
		for _, c := range densityCounts {
			fmt.Fprintf(&b, " K=%d |", c)
		}
		b.WriteString("\n| --- | --- |")
		for range densityCounts {
			b.WriteString(" --- |")
		}
		b.WriteString("\n")
		for _, row := range rows {
			fmt.Fprintf(&b, "| T%d | %d |", row.Turn, row.CardsSeen)
			for _, c := range densityCounts {
				fmt.Fprintf(&b, " %.1f%% |", row.Probs[c]*100)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}
