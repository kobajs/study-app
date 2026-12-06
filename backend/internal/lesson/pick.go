// Package lesson picks the next lesson from the available concepts.
// It is pure logic: callers load candidates from the database.
package lesson

import (
	"math"
	"sort"
)

// Candidate is one primary, unfinished resource of an available concept.
type Candidate struct {
	ConceptID   int64
	ResourceID  int64
	AreaID      int64
	Category    string
	Minutes     *int // nil = unknown duration
	InProgress  bool
	Provisional bool
	AreaWeight  float64
	// Unlock is the number of concepts that transitively depend on this one,
	// normalized to 0..1 by the graph maximum.
	Unlock float64
	// Stage is the concept's stage (available, learning, firm, mastered).
	Stage string

	Score float64
}

type Params struct {
	WeightArea        float64
	WeightUnlock      float64
	WeightInProgress  float64
	WeightRecentArea  float64
	WeightProvisional float64
	// RecentAreaPenalties scales WeightRecentArea for the areas of the latest
	// completed lessons, newest first (e.g. [1.0, 0.5]).
	RecentAreaPenalties []float64
	Temperature         float64
	TopK                int
	TimeSlack           float64 // 0.2 = a resource may run 20% over the available time
}

// Request is what the user asked for.
type Request struct {
	Category string
	Minutes  *int
	// RecentAreas are the areas of the latest completed lessons, newest first.
	RecentAreas []int64
}

// Fits reports whether c matches the category and fits in the available time.
// A resource with unknown duration always fits.
func Fits(c Candidate, category string, minutes *int, slack float64) bool {
	if c.Category != category {
		return false
	}
	if minutes == nil || c.Minutes == nil {
		return true
	}
	return float64(*c.Minutes) <= float64(*minutes)*(1+slack)
}

// Score implements the weighted sum from docs/design.md §7.
func Score(c Candidate, p Params, recentAreas []int64) float64 {
	s := p.WeightArea*c.AreaWeight + p.WeightUnlock*c.Unlock
	if c.InProgress {
		s += p.WeightInProgress
	}
	s -= p.WeightRecentArea * recentAreaPenalty(c.AreaID, recentAreas, p.RecentAreaPenalties)
	if c.Provisional {
		s -= p.WeightProvisional
	}
	return s
}

// recentAreaPenalty is penalties[i] when the area was the i-th most recent
// lesson's area (the newest match wins), and 0 when it is not recent.
func recentAreaPenalty(area int64, recent []int64, penalties []float64) float64 {
	for i, a := range recent {
		if i >= len(penalties) {
			break
		}
		if a == area {
			return penalties[i]
		}
	}
	return 0
}

// Pick filters, scores and draws one candidate from the top K with a softmax.
// rand must return a float in [0, 1). ok is false when nothing fits.
func Pick(all []Candidate, req Request, p Params, rand func() float64) (picked Candidate, ok bool) {
	var cands []Candidate
	for _, c := range all {
		if Fits(c, req.Category, req.Minutes, p.TimeSlack) {
			c.Score = Score(c, p, req.RecentAreas)
			cands = append(cands, c)
		}
	}
	if len(cands) == 0 {
		return Candidate{}, false
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].Score > cands[j].Score })
	if p.TopK > 0 && len(cands) > p.TopK {
		cands = cands[:p.TopK]
	}
	return cands[weightedIndex(softmax(cands, p.Temperature), rand())], true
}

// softmax turns scores into probabilities; a lower temperature favors the top.
func softmax(cands []Candidate, temperature float64) []float64 {
	if temperature <= 0 {
		temperature = 1e-6 // effectively argmax
	}
	maxScore := cands[0].Score // cands is sorted, so this avoids overflow
	probs := make([]float64, len(cands))
	var sum float64
	for i, c := range cands {
		probs[i] = math.Exp((c.Score - maxScore) / temperature)
		sum += probs[i]
	}
	for i := range probs {
		probs[i] /= sum
	}
	return probs
}

func weightedIndex(probs []float64, r float64) int {
	acc := 0.0
	for i, p := range probs {
		acc += p
		if r < acc {
			return i
		}
	}
	return len(probs) - 1
}

// Alternatives counts, per other category, the candidates that fit the time.
func Alternatives(all []Candidate, req Request, slack float64) map[string]int {
	out := map[string]int{}
	for _, c := range all {
		if c.Category != req.Category && Fits(c, c.Category, req.Minutes, slack) {
			out[c.Category]++
		}
	}
	return out
}
