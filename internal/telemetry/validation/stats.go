package validation

import (
	"math"
	"math/rand/v2"
	"slices"
)

const (
	verdictSufficient   = "sufficient"
	verdictLow          = "low"
	verdictUndecided    = "undecided"
	verdictNotValidated = "not_validated"
	verdictUndefined    = "undefined"

	// threshold is the kappa from which agreement counts as substantial
	// (Landis and Koch).
	threshold = 0.6

	bootstrapIterations = 2000
)

// Cells is a 2x2 table of heuristic against rater; positive is recovered.
type Cells struct{ TP, FP, FN, TN float64 }

func (c *Cells) add(heuristic, rater bool, weight float64) {
	switch {
	case heuristic && rater:
		c.TP += weight
	case heuristic:
		c.FP += weight
	case rater:
		c.FN += weight
	default:
		c.TN += weight
	}
}

// Kappa is Cohen's kappa of the table. It is undefined, and the second result
// false, on an empty table and when chance alone gives full agreement.
func (c Cells) Kappa() (float64, bool) {
	n := c.TP + c.FP + c.FN + c.TN
	// Observed and chance agreement, times n and n squared.
	observed := c.TP + c.TN
	chance := (c.TP+c.FP)*(c.TP+c.FN) + (c.FN+c.TN)*(c.FP+c.TN)
	if n == 0 || chance == n*n {
		return 0, false
	}
	return (observed*n - chance) / (n*n - chance), true
}

// judgements holds the rater's judgements (true is recovered) of the labelled PRs,
// per heuristic outcome, with the population each stratum stands for.
type judgements struct {
	recovered, none                     []bool
	populationRecovered, populationNone int
}

// weighted estimates the table of the population: each labelled PR stands for
// an equal share of its stratum. The weights follow from the labelled PRs, so a
// stratum without any adds nothing.
func (s judgements) weighted() Cells {
	var c Cells
	// Multiply before dividing, so that whole shares stay whole numbers.
	tally := func(judged []bool, heuristic bool, population int) {
		yes := 0
		for _, rater := range judged {
			if rater {
				yes++
			}
		}
		if n := len(judged); n > 0 {
			c.add(heuristic, true, float64(yes*population)/float64(n))
			c.add(heuristic, false, float64((n-yes)*population)/float64(n))
		}
	}
	tally(s.recovered, true, s.populationRecovered)
	tally(s.none, false, s.populationNone)
	return c
}

// interval is the 95% percentile bootstrap interval of the weighted kappa,
// resampling within each stratum. The same seed gives the same interval; false
// when no resample has a defined kappa.
func (s judgements) interval(seed int64) (low, high float64, ok bool) {
	r := rand.New(rand.NewPCG(uint64(seed), 0))
	resample := func(from, into []bool) {
		for i := range into {
			into[i] = from[r.IntN(len(from))]
		}
	}
	draw := s
	draw.recovered, draw.none = make([]bool, len(s.recovered)), make([]bool, len(s.none))
	kappas := make([]float64, 0, bootstrapIterations)
	for range bootstrapIterations {
		resample(s.recovered, draw.recovered)
		resample(s.none, draw.none)
		if k, defined := draw.weighted().Kappa(); defined {
			kappas = append(kappas, k)
		}
	}
	if len(kappas) == 0 {
		return 0, 0, false
	}
	slices.Sort(kappas)
	last := float64(len(kappas) - 1)
	return kappas[int(math.Floor(0.025*last))], kappas[int(math.Ceil(0.975*last))], true
}

// verdict compares the interval with the threshold. For an undecided one it
// also estimates the extra labels, on top of n, that would move the bound on
// the threshold's side of kappa past it; 0 when kappa lies on the threshold.
func verdict(kappa, low, high float64, n int) (string, int) {
	switch {
	case low >= threshold:
		return verdictSufficient, 0
	case high < threshold:
		return verdictLow, 0
	}
	gap := math.Abs(kappa - threshold)
	if gap < 1e-9 {
		return verdictUndecided, 0
	}
	// A percentile interval is skewed, so take the side of the threshold.
	distance := high - kappa
	if kappa > threshold {
		distance = kappa - low
	}
	// The half-width shrinks with 1/sqrt(n). Round off float noise before Ceil.
	needed := math.Round(float64(n)*(distance/gap)*(distance/gap)*1e9) / 1e9
	return verdictUndecided, max(1, int(math.Ceil(needed))-n)
}
