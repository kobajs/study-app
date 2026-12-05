// Package mastery schedules concepts with FSRS and derives their stage.
package mastery

import (
	"time"

	fsrs "github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/kobajs/study-app/backend/internal/store"
)

const (
	StageLearning = "learning"
	StageFirm     = "firm"
	StageMastered = "mastered"
	StageDone     = "done"
)

type Scheduler struct {
	fsrs         *fsrs.FSRS
	firmDays     float64
	masteredDays float64
}

// NewScheduler uses FSRS's long-term scheduler (no minute-level learning
// steps): the unit is a concept reviewed over days, not a drilled flashcard.
func NewScheduler(requestRetention, firmDays, masteredDays float64) *Scheduler {
	p := fsrs.DefaultParam()
	p.RequestRetention = requestRetention
	p.EnableShortTerm = false
	return &Scheduler{fsrs: fsrs.NewFSRS(p), firmDays: firmDays, masteredDays: masteredDays}
}

// Stage maps FSRS stability to the concept stage (docs/design.md §3).
// done is only ever set by hand, so it is never derived here.
func (s *Scheduler) Stage(stability float64) string {
	switch {
	case stability >= s.masteredDays:
		return StageMastered
	case stability >= s.firmDays:
		return StageFirm
	default:
		return StageLearning
	}
}

// Review applies one rating to the concept's card. A nil current starts a
// new card: the lesson's completion (Good) or the first post-lesson answer
// re-rating it (Good if right, Again if wrong).
func (s *Scheduler) Review(conceptID int64, current *store.ConceptMastery, rating fsrs.Rating, now time.Time) (store.UpsertMasteryParams, error) {
	card := fsrs.NewCard(now)
	if current != nil {
		card = toCard(*current)
	}
	info, err := s.fsrs.Next(card, now, rating)
	if err != nil {
		return store.UpsertMasteryParams{}, err
	}
	next := info.Card
	stage := s.Stage(next.Stability)
	if current != nil && current.Stage == StageDone {
		stage = StageDone
	}
	last := next.LastReview
	return store.UpsertMasteryParams{
		ConceptID:      conceptID,
		Stage:          stage,
		FsrsState:      int16(next.State),
		Stability:      next.Stability,
		Difficulty:     next.Difficulty,
		ScheduledDays:  int32(next.ScheduledDays),
		Reps:           int32(next.Reps),
		Lapses:         int32(next.Lapses),
		RemainingSteps: int32(next.RemainingSteps),
		Due:            next.Due,
		LastReview:     &last,
	}, nil
}

func toCard(m store.ConceptMastery) fsrs.Card {
	c := fsrs.Card{
		Due:            m.Due,
		Stability:      m.Stability,
		Difficulty:     m.Difficulty,
		ScheduledDays:  uint64(max(m.ScheduledDays, 0)),
		Reps:           uint64(max(m.Reps, 0)),
		Lapses:         uint64(max(m.Lapses, 0)),
		State:          fsrs.State(m.FsrsState),
		RemainingSteps: int(m.RemainingSteps),
	}
	if m.LastReview != nil {
		c.LastReview = *m.LastReview
	}
	return c
}

// RatingFor converts a 0..1 quiz score into an FSRS rating. Select questions
// are graded right or wrong, so only Good and Again are produced.
func RatingFor(score float64) fsrs.Rating {
	if score >= 1 {
		return fsrs.Good
	}
	return fsrs.Again
}

// Rating re-exports the FSRS rating so callers need not import go-fsrs.
type Rating = fsrs.Rating
