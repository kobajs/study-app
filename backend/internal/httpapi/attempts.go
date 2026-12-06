package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/kobajs/study-app/backend/internal/mastery"
	"github.com/kobajs/study-app/backend/internal/settings"
	"github.com/kobajs/study-app/backend/internal/store"
)

func (s *Server) CreateAttempt(ctx context.Context, req CreateAttemptRequestObject) (CreateAttemptResponseObject, error) {
	b := req.Body
	cfg, err := settings.Load(ctx, s.q)
	if err != nil {
		return nil, err
	}
	sched := mastery.NewScheduler(cfg.FSRSRequestRetention, cfg.FirmStabilityDays, cfg.MasteredStabilityDays)

	var (
		attempt  store.Attempt
		question Question
		correct  bool
	)
	user := uid(ctx)
	err = s.tx(ctx, func(q *store.Queries) error {
		row, err := q.GetQuestion(ctx, store.GetQuestionParams{UserID: user, ID: b.QuestionId})
		if err != nil {
			return notFoundIfNoRows(err, "question")
		}
		if question, err = toQuestion(row); err != nil {
			return err
		}
		if question.Status != QuestionStatusActive {
			return badRequest("question %d is %s, not active", question.Id, question.Status)
		}
		// Locking the session serializes answers to it, so the "one answer
		// per concept" check below cannot race with a concurrent attempt.
		session, err := q.LockSession(ctx, store.LockSessionParams{UserID: user, ID: b.SessionId})
		if err != nil {
			return notFoundIfNoRows(err, "session")
		}
		if err := checkSessionContext(session, b.Context, question.ConceptId); err != nil {
			return err
		}
		answered, err := q.ConceptAnsweredInSession(ctx, store.ConceptAnsweredInSessionParams{UserID: user, SessionID: &session.ID, ConceptID: question.ConceptId})
		if err != nil {
			return err
		}
		if answered && b.Context == AttemptContextReview {
			return conflict("concept %d was already answered in review session %d", question.ConceptId, session.ID)
		}

		correct, err = grade(question, b.Selected)
		if err != nil {
			return err
		}
		score := 0.0
		if correct {
			score = 1
		}
		rating := mastery.RatingFor(score)
		answer, err := json.Marshal(map[string]any{"selected": b.Selected})
		if err != nil {
			return err
		}
		attempt, err = q.CreateAttempt(ctx, store.CreateAttemptParams{
			UserID: user, QuestionID: question.Id, SessionID: &session.ID, Context: string(b.Context),
			Answer: answer, Score: score, FsrsRating: int16(rating),
		})
		if err != nil {
			return err
		}
		return s.schedule(ctx, q, sched, user, b.Context, question.ConceptId, rating, answered)
	})
	if err != nil {
		return nil, err
	}

	concept, err := s.concept(ctx, question.ConceptId)
	if err != nil {
		return nil, err
	}
	return CreateAttempt201JSONResponse{
		AttemptId: attempt.ID, Correct: correct, Score: attempt.Score,
		CorrectOptions: question.CorrectOptions, Explanation: question.Explanation, Concept: concept,
	}, nil
}

// checkSessionContext ensures the attempt belongs to a matching session:
// post_lesson answers go to that concept's lesson, review answers to a review.
func checkSessionContext(session store.StudySession, ctxKind AttemptContext, conceptID int64) error {
	switch ctxKind {
	case AttemptContextPostLesson:
		if session.Mode != "lesson" {
			return badRequest("post_lesson attempts need a lesson session")
		}
		if session.ConceptID == nil || *session.ConceptID != conceptID {
			return badRequest("the question is not about this lesson's concept")
		}
		if session.CompletedAt == nil {
			return conflict("complete the lesson before answering its questions")
		}
	case AttemptContextReview:
		if session.Mode != "review" {
			return badRequest("review attempts need a review session")
		}
	default:
		return badRequest("unknown context %q", ctxKind)
	}
	return nil
}

// schedule updates the concept's FSRS state after an attempt.
//   - post_lesson: completing the lesson already put the concept into
//     learning (rated Good). The first answer of the lesson re-rates that
//     first step: Good if right, Again if wrong (so it comes back sooner).
//     Later post-lesson answers, or answers after the concept has been
//     reviewed, do not reschedule it.
//   - review: one FSRS review per answer, only for due concepts.
//
// answeredBefore tells whether the session already had an answer for the concept.
func (s *Server) schedule(ctx context.Context, q *store.Queries, sched *mastery.Scheduler, user string, kind AttemptContext, conceptID int64, rating mastery.Rating, answeredBefore bool) error {
	current, err := q.GetMastery(ctx, store.GetMasteryParams{UserID: user, ConceptID: conceptID})
	exists := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	switch kind {
	case AttemptContextPostLesson:
		if exists && (answeredBefore || current.Reps > 1 || current.Stage == mastery.StageDone) {
			return nil
		}
		p, err := sched.Review(conceptID, nil, rating, s.now())
		if err != nil {
			return err
		}
		p.UserID = user
		_, err = q.UpsertMastery(ctx, p)
		return err
	case AttemptContextReview:
		if !exists {
			return conflict("concept %d has not been learned yet, so it cannot be reviewed", conceptID)
		}
		if current.Stage == mastery.StageDone {
			return conflict("concept %d is done, so it is not reviewed", conceptID)
		}
		if current.Due.After(s.now()) {
			return conflict("concept %d is not due for review until %s", conceptID, current.Due.Format(time.RFC3339))
		}
		p, err := sched.Review(conceptID, &current, rating, s.now())
		if err != nil {
			return err
		}
		p.UserID = user
		_, err = q.UpsertMastery(ctx, p)
		return err
	}
	return nil
}

// grade checks a select answer. single needs exactly one selection; both
// formats are right only when the selection equals the answer key.
func grade(q Question, selected []int) (bool, error) {
	seen := map[int]bool{}
	for _, i := range selected {
		if i < 0 || i >= len(q.Options) {
			return false, badRequest("selected option %d is out of range (0..%d)", i, len(q.Options)-1)
		}
		if seen[i] {
			return false, badRequest("selected option %d is repeated", i)
		}
		seen[i] = true
	}
	switch q.Format {
	case QuestionFormatSingle:
		if len(selected) != 1 {
			return false, badRequest("single-choice questions take exactly 1 selected option")
		}
	case QuestionFormatMulti:
		if len(selected) == 0 {
			return false, badRequest("select at least 1 option")
		}
	default:
		return false, badRequest("format %s is not supported in v0", q.Format)
	}
	a, b := slices.Clone(selected), slices.Clone(q.CorrectOptions)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b), nil
}
