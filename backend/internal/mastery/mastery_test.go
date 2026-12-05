package mastery

import (
	"testing"
	"time"

	fsrs "github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/kobajs/study-app/backend/internal/store"
)

var now = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

func toRow(p store.UpsertMasteryParams) *store.ConceptMastery {
	return &store.ConceptMastery{
		ConceptID: p.ConceptID, Stage: p.Stage, FsrsState: p.FsrsState, Stability: p.Stability,
		Difficulty: p.Difficulty, ScheduledDays: p.ScheduledDays, Reps: p.Reps, Lapses: p.Lapses,
		RemainingSteps: p.RemainingSteps, Due: p.Due, LastReview: p.LastReview,
	}
}

func TestStage(t *testing.T) {
	s := NewScheduler(0.9, 7, 60)
	for stability, want := range map[float64]string{0.5: "learning", 6.99: "learning", 7: "firm", 59: "firm", 60: "mastered", 400: "mastered"} {
		if got := s.Stage(stability); got != want {
			t.Errorf("Stage(%v) = %s, want %s", stability, got, want)
		}
	}
}

func TestReviewLifecycle(t *testing.T) {
	s := NewScheduler(0.9, 7, 60)

	first, err := s.Review(1, nil, fsrs.Good, now)
	if err != nil {
		t.Fatal(err)
	}
	if first.Stage != StageLearning || !first.Due.After(now) || first.Reps != 1 {
		t.Fatalf("first review = %+v", first)
	}
	// Long-term scheduler: the first interval is in days, not minutes.
	if first.Due.Sub(now) < 24*time.Hour {
		t.Errorf("first interval = %v, want at least a day", first.Due.Sub(now))
	}

	// Keep answering right on the due date: stability grows until firm, then mastered.
	cur := toRow(first)
	seen := map[string]bool{}
	for i := 0; i < 12 && cur.Stage != StageMastered; i++ {
		next, err := s.Review(1, cur, fsrs.Good, cur.Due)
		if err != nil {
			t.Fatal(err)
		}
		if next.Stability <= cur.Stability {
			t.Fatalf("stability should grow on Good: %v → %v", cur.Stability, next.Stability)
		}
		cur = toRow(next)
		seen[cur.Stage] = true
	}
	if !seen[StageFirm] || cur.Stage != StageMastered {
		t.Errorf("expected to pass through firm and reach mastered; seen=%v final=%s", seen, cur.Stage)
	}

	// A wrong answer drops stability (and the stage) and counts a lapse.
	lapsed, err := s.Review(1, cur, fsrs.Again, cur.Due)
	if err != nil {
		t.Fatal(err)
	}
	if lapsed.Stability >= cur.Stability || lapsed.Lapses != cur.Lapses+1 || lapsed.Stage == StageMastered {
		t.Errorf("after Again: %+v (was stability %v)", lapsed, cur.Stability)
	}
}

func TestDoneIsSticky(t *testing.T) {
	s := NewScheduler(0.9, 7, 60)
	first, _ := s.Review(1, nil, fsrs.Good, now)
	cur := toRow(first)
	cur.Stage = StageDone
	next, err := s.Review(1, cur, fsrs.Again, cur.Due)
	if err != nil {
		t.Fatal(err)
	}
	if next.Stage != StageDone {
		t.Errorf("done should only be changed by hand, got %s", next.Stage)
	}
}

func TestRatingFor(t *testing.T) {
	if RatingFor(1) != fsrs.Good || RatingFor(0.5) != fsrs.Again || RatingFor(0) != fsrs.Again {
		t.Error("select questions: 1 → Good, anything less → Again")
	}
}
