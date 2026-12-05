package lesson

import (
	"math"
	"testing"
)

func ptr(n int) *int { return &n }

var params = Params{
	WeightArea: 1.0, WeightUnlock: 0.8, WeightInProgress: 0.5, WeightRecentArea: 0.7, WeightProvisional: 0.3,
	RecentAreaPenalties: []float64{1.0, 0.5},
	Temperature:         0.5, TopK: 5, TimeSlack: 0.2,
}

func TestFits(t *testing.T) {
	video30 := Candidate{Category: "video", Minutes: ptr(30)}
	cases := []struct {
		name     string
		c        Candidate
		category string
		minutes  *int
		want     bool
	}{
		{"other category", video30, "reading", nil, false},
		{"no time limit", video30, "video", nil, true},
		{"fits exactly", video30, "video", ptr(30), true},
		{"fits within 20% slack", video30, "video", ptr(25), true},
		{"too long", video30, "video", ptr(24), false},
		{"unknown duration always fits", Candidate{Category: "video"}, "video", ptr(5), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Fits(c.c, c.category, c.minutes, 0.2); got != c.want {
				t.Errorf("Fits = %v, want %v", got, c.want)
			}
		})
	}
}

func TestScore(t *testing.T) {
	base := Candidate{AreaID: 1, AreaWeight: 1.0, Unlock: 0.5}
	if got := Score(base, params, nil); math.Abs(got-1.4) > 1e-9 {
		t.Errorf("base score = %v, want 1.4", got)
	}
	inProgress := base
	inProgress.InProgress = true
	if Score(inProgress, params, nil) <= Score(base, params, nil) {
		t.Error("in-progress resources should score higher")
	}
	provisional := base
	provisional.Provisional = true
	if Score(provisional, params, nil) >= Score(base, params, nil) {
		t.Error("provisional concepts should score lower")
	}
	last := Score(base, params, []int64{1, 2})
	beforeLast := Score(base, params, []int64{2, 1})
	older := Score(base, params, []int64{2, 3, 1})
	if !(last < beforeLast && beforeLast < older) || older != Score(base, params, nil) {
		t.Errorf("recent-area penalty: last=%v beforeLast=%v older=%v", last, beforeLast, older)
	}
}

func TestPick(t *testing.T) {
	cands := []Candidate{
		{ConceptID: 1, Category: "video", AreaWeight: 1.0},
		{ConceptID: 2, Category: "video", AreaWeight: 2.0},
		{ConceptID: 3, Category: "reading", AreaWeight: 9.0},
		{ConceptID: 4, Category: "video", AreaWeight: 1.5, Minutes: ptr(60)},
	}
	req := Request{Category: "video", Minutes: ptr(20)}

	// rand=0 always draws the best-scored candidate.
	got, ok := Pick(cands, req, params, func() float64 { return 0 })
	if !ok || got.ConceptID != 2 {
		t.Fatalf("pick = %+v (ok=%v), want concept 2", got, ok)
	}
	// rand close to 1 draws the last of the top K; concept 4 never fits in 20 min.
	got, _ = Pick(cands, req, params, func() float64 { return 0.999999 })
	if got.ConceptID != 1 {
		t.Errorf("pick with rand≈1 = concept %d, want 1", got.ConceptID)
	}
	// TopK=1 and any rand: only the best.
	p := params
	p.TopK = 1
	if got, _ := Pick(cands, req, p, func() float64 { return 0.9 }); got.ConceptID != 2 {
		t.Errorf("TopK=1 pick = concept %d, want 2", got.ConceptID)
	}
	if _, ok := Pick(cands, Request{Category: "practice"}, params, func() float64 { return 0 }); ok {
		t.Error("no practice candidates, pick should fail")
	}
}

func TestSoftmaxTemperature(t *testing.T) {
	cands := []Candidate{{Score: 2}, {Score: 1}}
	hot := softmax(cands, 10)
	cold := softmax(cands, 0.1)
	if !(cold[0] > hot[0] && cold[0] > 0.99) {
		t.Errorf("lower temperature should favor the top: hot=%v cold=%v", hot, cold)
	}
	if math.Abs(hot[0]+hot[1]-1) > 1e-9 {
		t.Errorf("probabilities should sum to 1: %v", hot)
	}
}

func TestAlternatives(t *testing.T) {
	cands := []Candidate{
		{Category: "video", Minutes: ptr(60)},
		{Category: "reading", Minutes: ptr(10)},
		{Category: "reading"},
		{Category: "practice", Minutes: ptr(90)},
	}
	got := Alternatives(cands, Request{Category: "video", Minutes: ptr(15)}, 0.2)
	if len(got) != 1 || got["reading"] != 2 {
		t.Errorf("alternatives = %v, want reading:2", got)
	}
}
