package httpapi

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/kobajs/study-app/backend/internal/store"
)

// reviewIdleTimeout is how long a review session stays open without
// answers. Within it, reloading the queue resumes the same session, so
// answered concepts stay out and the order does not change.
const reviewIdleTimeout = time.Hour

func (s *Server) GetReviewQueue(ctx context.Context, _ GetReviewQueueRequestObject) (GetReviewQueueResponseObject, error) {
	now := s.now()
	var (
		session store.StudySession
		rows    []store.Question
	)
	user := uid(ctx)
	err := s.tx(ctx, func(q *store.Queries) error {
		var err error
		session, err = q.OpenReviewSession(ctx, store.OpenReviewSessionParams{UserID: user, ActiveSince: now.Add(-reviewIdleTimeout)})
		if errors.Is(err, pgx.ErrNoRows) {
			session, err = q.CreateReviewSession(ctx, user)
		}
		if err != nil {
			return err
		}
		rows, err = q.ReviewQuestions(ctx, store.ReviewQuestionsParams{UserID: user, Now: now, SessionID: session.ID})
		return err
	})
	if err != nil {
		return nil, err
	}

	items := make([]ReviewItem, 0, len(rows))
	for _, row := range rows {
		question, err := toQuestionPublic(row)
		if err != nil {
			return nil, err
		}
		concept, err := s.concept(ctx, row.ConceptID)
		if err != nil {
			return nil, err
		}
		items = append(items, ReviewItem{Concept: concept, Question: question})
	}
	// Shuffle with the session as the seed: interleaved, but stable on reload.
	seed := uint64(session.ID) //nolint:gosec // ids are positive
	rand.New(rand.NewPCG(seed, 0)).Shuffle(len(items), func(i, j int) {
		items[i], items[j] = items[j], items[i]
	})
	return GetReviewQueue200JSONResponse{SessionId: session.ID, Items: items}, nil
}
