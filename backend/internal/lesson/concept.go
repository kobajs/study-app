package lesson

import (
	"cmp"
	"slices"
)

// Mode is a Study screen card that picks concepts (docs/design.md §7.1).
type Mode string

const (
	ModeLearn    Mode = "learn"
	ModePractice Mode = "practice"
)

const (
	stageAvailable   = "available"
	categoryPractice = "practice"
)

// ForMode keeps the candidates a mode can offer. Learn takes every resource
// of available concepts. Practice takes the practice resources of available
// and already learned concepts, because finishing a concept's first resource
// takes it out of the frontier but its practice is still to do.
// Locked and done concepts are expected to be filtered out already.
func ForMode(all []Candidate, mode Mode) []Candidate {
	var out []Candidate
	for _, c := range all {
		switch mode {
		case ModeLearn:
			if c.Stage == stageAvailable {
				out = append(out, c)
			}
		case ModePractice:
			if c.Category == categoryPractice {
				out = append(out, c)
			}
		}
	}
	return out
}

// CountConcepts is the number of distinct concepts among the candidates.
func CountConcepts(cands []Candidate) int {
	seen := map[int64]bool{}
	for _, c := range cands {
		seen[c.ConceptID] = true
	}
	return len(seen)
}

// ConceptPick is a picked concept and the resources the user chooses from.
type ConceptPick struct {
	ConceptID int64
	Resources []Candidate
}

// PickConcept scores concepts instead of resources and draws one from the
// top K with a softmax, like Pick. A concept is in progress when any of its
// resources is. Concepts in exclude are left out unless that leaves nothing,
// in which case the draw starts over with all of them.
// rand must return a float in [0, 1). ok is false when there are no candidates.
func PickConcept(cands []Candidate, exclude []int64, recentAreas []int64, p Params, rand func() float64) (picked ConceptPick, ok bool) {
	if kept := withoutConcepts(cands, exclude); len(kept) > 0 {
		cands = kept
	}
	if len(cands) == 0 {
		return ConceptPick{}, false
	}

	byConcept := map[int64][]Candidate{}
	var concepts []Candidate
	for _, c := range cands {
		if _, seen := byConcept[c.ConceptID]; !seen {
			concepts = append(concepts, c)
		}
		byConcept[c.ConceptID] = append(byConcept[c.ConceptID], c)
	}
	for i := range concepts {
		c := &concepts[i]
		c.InProgress = slices.ContainsFunc(byConcept[c.ConceptID], func(r Candidate) bool { return r.InProgress })
		c.Score = Score(*c, p, recentAreas)
	}
	// Ties are broken by ID so the order does not depend on the query's.
	slices.SortFunc(concepts, func(a, b Candidate) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.ConceptID, b.ConceptID))
	})
	if p.TopK > 0 && len(concepts) > p.TopK {
		concepts = concepts[:p.TopK]
	}
	id := concepts[weightedIndex(softmax(concepts, p.Temperature), rand())].ConceptID
	return ConceptPick{ConceptID: id, Resources: SortResources(byConcept[id])}, true
}

var categoryRank = map[string]int{"video": 0, "reading": 1, "practice": 2}

// SortResources orders a concept's resources for the user to choose from:
// in progress first, then video, reading, practice.
func SortResources(rs []Candidate) []Candidate {
	out := slices.Clone(rs)
	slices.SortStableFunc(out, func(a, b Candidate) int {
		if a.InProgress != b.InProgress {
			if a.InProgress {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(categoryRank[a.Category], categoryRank[b.Category]), cmp.Compare(a.ResourceID, b.ResourceID))
	})
	return out
}

func withoutConcepts(cands []Candidate, exclude []int64) []Candidate {
	if len(exclude) == 0 {
		return cands
	}
	var out []Candidate
	for _, c := range cands {
		if !slices.Contains(exclude, c.ConceptID) {
			out = append(out, c)
		}
	}
	return out
}
