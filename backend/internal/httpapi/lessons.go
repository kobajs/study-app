package httpapi

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	fsrs "github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/kobajs/study-app/backend/internal/lesson"
	"github.com/kobajs/study-app/backend/internal/mastery"
	"github.com/kobajs/study-app/backend/internal/settings"
	"github.com/kobajs/study-app/backend/internal/store"
)

// postLessonQuestions is how many quick questions follow a lesson (design: 1–2).
const postLessonQuestions = 2

// categoryOrder keeps suggestions in a stable order.
var categoryOrder = []Category{CategoryVideo, CategoryReading, CategoryPractice}

func (s *Server) PickLesson(ctx context.Context, req PickLessonRequestObject) (PickLessonResponseObject, error) {
	cfg, err := settings.Load(ctx, s.q)
	if err != nil {
		return nil, err
	}
	queue, err := s.q.ReviewQueueSize(ctx, store.ReviewQueueSizeParams{UserID: uid(ctx), Now: s.now()})
	if err != nil {
		return nil, err
	}
	queueSize := int(queue)
	// Marathon mode is v1; until then the review limit always applies.
	if queueSize > cfg.ReviewQueueLimit {
		return PickLesson200JSONResponse{Outcome: LessonPickResultOutcomeReviewFirst, ReviewQueueSize: &queueSize}, nil
	}

	all, err := s.studyCandidates(ctx)
	if err != nil {
		return nil, err
	}
	cands := lesson.ForMode(all, lesson.ModeLearn)
	recent, err := s.recentAreas(ctx, cfg)
	if err != nil {
		return nil, err
	}
	lreq := lesson.Request{Category: string(req.Body.Category), Minutes: req.Body.Minutes, RecentAreas: recent}

	picked, ok := lesson.Pick(cands, lreq, pickParams(cfg), s.rand)
	if !ok {
		alts := lesson.Alternatives(cands, lreq, cfg.TimeSlack)
		if len(alts) > 0 {
			out := make([]CategoryCount, 0, len(alts))
			for _, c := range categoryOrder {
				if n := alts[string(c)]; n > 0 {
					out = append(out, CategoryCount{Category: c, Count: n})
				}
			}
			return PickLesson200JSONResponse{Outcome: LessonPickResultOutcomeSuggestCategories, Alternatives: &out}, nil
		}
		if queueSize > 0 {
			return PickLesson200JSONResponse{Outcome: LessonPickResultOutcomeSuggestReview, ReviewQueueSize: &queueSize}, nil
		}
		return PickLesson200JSONResponse{Outcome: LessonPickResultOutcomeNothing}, nil
	}

	category := string(req.Body.Category)
	l, err := s.startLesson(ctx, picked.ConceptID, picked.ResourceID, category, req.Body.Minutes)
	if err != nil {
		return nil, err
	}
	return PickLesson200JSONResponse{Outcome: LessonPickResultOutcomeLesson, Lesson: &l}, nil
}

// startLesson opens a lesson session on a concept resource and marks the
// resource in progress.
func (s *Server) startLesson(ctx context.Context, conceptID, resourceID int64, category string, minutes *int) (Lesson, error) {
	var session store.StudySession
	user := uid(ctx)
	err := s.tx(ctx, func(q *store.Queries) error {
		concept, err := q.GetConcept(ctx, store.GetConceptParams{UserID: user, ID: conceptID})
		if err != nil {
			return notFoundIfNoRows(err, "concept")
		}
		session, err = q.CreateLessonSession(ctx, store.CreateLessonSessionParams{
			UserID: user, Category: &category, Minutes: int32Ptr(minutes),
			ConceptID: &conceptID, ResourceID: &resourceID, AreaID: &concept.AreaID,
		})
		if err != nil {
			return err
		}
		return q.SetResourceProgress(ctx, store.SetResourceProgressParams{
			UserID: user, ConceptID: conceptID, ResourceID: resourceID, Progress: string(ProgressInProgress),
		})
	})
	if err != nil {
		return Lesson{}, err
	}

	concept, err := s.concept(ctx, conceptID)
	if err != nil {
		return Lesson{}, err
	}
	cr, err := s.q.GetConceptResource(ctx, store.GetConceptResourceParams{UserID: user, ConceptID: conceptID, ResourceID: resourceID})
	if err != nil {
		return Lesson{}, err
	}
	return Lesson{
		Id: session.ID, Concept: concept,
		Resource: toConceptResource(store.ListConceptResourcesRow(cr)), StartedAt: session.StartedAt,
	}, nil
}

// studyCandidates loads every primary, unfinished resource of available and
// learned concepts, with its unlock value.
func (s *Server) studyCandidates(ctx context.Context) ([]lesson.Candidate, error) {
	rows, err := s.q.StudyCandidates(ctx, uid(ctx))
	if err != nil {
		return nil, err
	}
	counts, err := s.q.DescendantCounts(ctx, uid(ctx))
	if err != nil {
		return nil, err
	}
	descendants := make(map[int64]int32, len(counts))
	var maxDesc int32
	for _, c := range counts {
		descendants[c.ConceptID] = c.Descendants
		maxDesc = max(maxDesc, c.Descendants)
	}
	out := make([]lesson.Candidate, 0, len(rows))
	for _, r := range rows {
		minutes := r.SegmentMinutes
		if minutes == nil {
			minutes = r.ResourceMinutes
		}
		unlock := 0.0
		if maxDesc > 0 {
			unlock = float64(descendants[r.ConceptID]) / float64(maxDesc)
		}
		out = append(out, lesson.Candidate{
			ConceptID: r.ConceptID, ResourceID: r.ResourceID, AreaID: r.AreaID, Category: r.Category,
			Minutes: intPtr(minutes), InProgress: r.Progress == string(ProgressInProgress),
			Provisional: r.Provisional, AreaWeight: r.AreaWeight, Unlock: unlock, Stage: r.Stage,
		})
	}
	return out, nil
}

// recentAreas returns the areas of the latest completed lessons, as many as
// there are recent-area penalties.
func (s *Server) recentAreas(ctx context.Context, cfg settings.Settings) ([]int64, error) {
	return s.q.RecentLessonAreas(ctx, store.RecentLessonAreasParams{
		UserID: uid(ctx), Lim: int32(len(cfg.RecentAreaPenalties)), //nolint:gosec // a short settings list
	})
}

func pickParams(cfg settings.Settings) lesson.Params {
	return lesson.Params{
		WeightArea: cfg.WeightArea, WeightUnlock: cfg.WeightUnlock, WeightInProgress: cfg.WeightInProgress,
		WeightRecentArea: cfg.WeightRecentArea, WeightProvisional: cfg.WeightProvisional,
		RecentAreaPenalties: cfg.RecentAreaPenalties,
		Temperature:         cfg.PickTemperature, TopK: cfg.PickTopK, TimeSlack: cfg.TimeSlack,
	}
}

func (s *Server) CompleteLesson(ctx context.Context, req CompleteLessonRequestObject) (CompleteLessonResponseObject, error) {
	cfg, err := settings.Load(ctx, s.q)
	if err != nil {
		return nil, err
	}
	var questions []store.Question
	var followUp bool
	user := uid(ctx)
	err = s.tx(ctx, func(q *store.Queries) error {
		session, err := q.GetSession(ctx, store.GetSessionParams{UserID: user, ID: req.Id})
		if err != nil {
			return notFoundIfNoRows(err, "lesson")
		}
		if session.Mode != "lesson" {
			return notFound("lesson")
		}
		if session.ConceptID == nil || session.ResourceID == nil {
			return conflict("the lesson's concept or resource was deleted")
		}
		if _, err := q.CompleteSession(ctx, store.CompleteSessionParams{UserID: user, ID: req.Id}); errors.Is(err, pgx.ErrNoRows) {
			return conflict("lesson %d is already completed", req.Id)
		} else if err != nil {
			return err
		}
		conceptID := *session.ConceptID
		if err := q.SetResourceProgress(ctx, store.SetResourceProgressParams{
			UserID: user, ConceptID: conceptID, ResourceID: *session.ResourceID, Progress: string(ProgressDone),
		}); err != nil {
			return err
		}
		// A follow-up lesson (e.g. a practice after the video) on a concept
		// already in FSRS neither reschedules it nor asks quick questions:
		// the review queue already tests it.
		if _, err := q.GetMastery(ctx, store.GetMasteryParams{UserID: user, ConceptID: conceptID}); err == nil {
			followUp = true
			return nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		questions, err = q.PostLessonQuestions(ctx, store.PostLessonQuestionsParams{UserID: user, ConceptID: conceptID, Lim: postLessonQuestions})
		if err != nil {
			return err
		}
		// The lesson alone moves the concept to learning, so it is scheduled
		// even if the quiz is skipped (its resource is done, so it would
		// never be picked again). The first quiz answer, if any, re-rates it.
		return s.startLearning(ctx, q, cfg, user, conceptID)
	})
	if err != nil {
		return nil, err
	}
	out := CompleteLesson200JSONResponse{SessionId: req.Id, FollowUp: &followUp, Questions: make([]QuestionPublic, 0, len(questions))}
	for _, q := range questions {
		pub, err := toQuestionPublic(q)
		if err != nil {
			return nil, err
		}
		out.Questions = append(out.Questions, pub)
	}
	return out, nil
}

// SkipLesson discards a picked, unfinished lesson and undoes the in_progress
// mark the pick put on its resource, unless another open lesson on the same
// resource means it was already in progress before.
func (s *Server) SkipLesson(ctx context.Context, req SkipLessonRequestObject) (SkipLessonResponseObject, error) {
	user := uid(ctx)
	err := s.tx(ctx, func(q *store.Queries) error {
		session, err := q.LockSession(ctx, store.LockSessionParams{UserID: user, ID: req.Id})
		if err != nil {
			return notFoundIfNoRows(err, "lesson")
		}
		if session.Mode != "lesson" {
			return notFound("lesson")
		}
		if session.CompletedAt != nil {
			return conflict("lesson %d is already completed", req.Id)
		}
		if err := q.DeleteSession(ctx, store.DeleteSessionParams{UserID: user, ID: req.Id}); err != nil {
			return err
		}
		if session.ConceptID == nil || session.ResourceID == nil {
			return nil
		}
		cr, err := q.GetConceptResource(ctx, store.GetConceptResourceParams{UserID: user, ConceptID: *session.ConceptID, ResourceID: *session.ResourceID})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // the link was removed meanwhile
		} else if err != nil {
			return err
		}
		if cr.Progress != string(ProgressInProgress) {
			return nil
		}
		stillOpen, err := q.OtherOpenLessons(ctx, store.OtherOpenLessonsParams{
			UserID: user, ID: req.Id, ConceptID: *session.ConceptID, ResourceID: *session.ResourceID,
		})
		if err != nil || stillOpen {
			return err
		}
		return q.SetResourceProgress(ctx, store.SetResourceProgressParams{
			UserID: user, ConceptID: *session.ConceptID, ResourceID: *session.ResourceID, Progress: string(ProgressNotStarted),
		})
	})
	if err != nil {
		return nil, err
	}
	return SkipLesson204Response{}, nil
}

// startLearning puts a concept into FSRS (stage learning) unless it already is.
func (s *Server) startLearning(ctx context.Context, q *store.Queries, cfg settings.Settings, user string, conceptID int64) error {
	if _, err := q.GetMastery(ctx, store.GetMasteryParams{UserID: user, ConceptID: conceptID}); err == nil {
		return nil
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	sched := mastery.NewScheduler(cfg.FSRSRequestRetention, cfg.FirmStabilityDays, cfg.MasteredStabilityDays)
	p, err := sched.Review(conceptID, nil, fsrs.Good, s.now())
	if err != nil {
		return err
	}
	p.UserID = user
	_, err = q.UpsertMastery(ctx, p)
	return err
}
