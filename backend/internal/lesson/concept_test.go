package lesson

import "testing"

func ids(rs []Candidate) []int64 {
	out := make([]int64, len(rs))
	for i, r := range rs {
		out[i] = r.ResourceID
	}
	return out
}

func TestForMode(t *testing.T) {
	all := []Candidate{
		{ConceptID: 1, ResourceID: 10, Category: "video", Stage: "available"},
		{ConceptID: 1, ResourceID: 11, Category: "practice", Stage: "available"},
		{ConceptID: 2, ResourceID: 20, Category: "practice", Stage: "learning"},
		{ConceptID: 3, ResourceID: 30, Category: "reading", Stage: "firm"},
	}
	if got := ids(ForMode(all, ModeLearn)); len(got) != 2 || got[0] != 10 || got[1] != 11 {
		t.Errorf("learn = %v, want [10 11] (available concepts, any category)", got)
	}
	if got := ids(ForMode(all, ModePractice)); len(got) != 2 || got[0] != 11 || got[1] != 20 {
		t.Errorf("practice = %v, want [11 20] (practices, available or learned)", got)
	}
	if n := CountConcepts(ForMode(all, ModeLearn)); n != 1 {
		t.Errorf("learn concepts = %d, want 1", n)
	}
}

func TestPickConcept(t *testing.T) {
	first := func() float64 { return 0 }
	cands := []Candidate{
		// Concept 1: two resources, scored once, in progress via its reading.
		{ConceptID: 1, ResourceID: 12, AreaID: 1, Category: "practice", AreaWeight: 1},
		{ConceptID: 1, ResourceID: 11, AreaID: 1, Category: "reading", AreaWeight: 1, InProgress: true},
		{ConceptID: 1, ResourceID: 10, AreaID: 1, Category: "video", AreaWeight: 1},
		// Concept 2: higher unlock value, but nothing in progress.
		{ConceptID: 2, ResourceID: 20, AreaID: 2, Category: "video", AreaWeight: 1, Unlock: 0.5},
	}

	// 1: 1.0 + 0.5 (in progress) = 1.5; 2: 1.0 + 0.8*0.5 = 1.4.
	got, ok := PickConcept(cands, nil, nil, params, first)
	if !ok || got.ConceptID != 1 {
		t.Fatalf("pick = %+v, want concept 1", got)
	}
	if r := ids(got.Resources); len(r) != 3 || r[0] != 11 || r[1] != 10 || r[2] != 12 {
		t.Errorf("resources = %v, want in progress first, then video, practice: [11 10 12]", r)
	}

	// The recent-area penalty applies per concept.
	if got, _ := PickConcept(cands, nil, []int64{1}, params, first); got.ConceptID != 2 {
		t.Errorf("recent area: picked %d, want 2", got.ConceptID)
	}

	// Excluded concepts are skipped until nothing else is left.
	if got, _ := PickConcept(cands, []int64{1}, nil, params, first); got.ConceptID != 2 {
		t.Errorf("exclude 1: picked %d, want 2", got.ConceptID)
	}
	if got, ok := PickConcept(cands, []int64{1, 2}, nil, params, first); !ok || got.ConceptID != 1 {
		t.Errorf("all excluded: %+v %v, want to start over with concept 1", got, ok)
	}

	// The draw covers the top K concepts, not resources.
	last := func() float64 { return 0.999999 }
	if got, _ := PickConcept(cands, nil, nil, Params{WeightArea: 1, TopK: 1, Temperature: 1}, last); got.ConceptID != 1 {
		t.Errorf("top 1: picked %d, want 1 (lowest ID on a tie)", got.ConceptID)
	}

	if _, ok := PickConcept(nil, nil, nil, params, first); ok {
		t.Error("no candidates: ok = true")
	}
}
