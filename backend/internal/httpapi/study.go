package httpapi

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/kobajs/study-app/backend/internal/lesson"
	"github.com/kobajs/study-app/backend/internal/settings"
	"github.com/kobajs/study-app/backend/internal/store"
)

func (s *Server) GetStudySummary(ctx context.Context, _ GetStudySummaryRequestObject) (GetStudySummaryResponseObject, error) {
	cfg, err := settings.Load(ctx, s.q)
	if err != nil {
		return nil, err
	}
	now := s.now()
	review, err := s.q.ReviewQueueSize(ctx, store.ReviewQueueSizeParams{UserID: uid(ctx), Now: now})
	if err != nil {
		return nil, err
	}
	all, err := s.studyCandidates(ctx)
	if err != nil {
		return nil, err
	}
	out := StudySummary{
		Learn:            lesson.CountConcepts(lesson.ForMode(all, lesson.ModeLearn)),
		Practice:         lesson.CountConcepts(lesson.ForMode(all, lesson.ModePractice)),
		Review:           int(review),
		ReviewQueueLimit: cfg.ReviewQueueLimit,
	}
	if review == 0 {
		next, err := s.q.NextReviewAt(ctx, store.NextReviewAtParams{UserID: uid(ctx), Now: now})
		switch {
		case err == nil:
			out.NextReviewAt = nullableOf(&next)
		case !errors.Is(err, pgx.ErrNoRows):
			return nil, err
		}
	}
	return GetStudySummary200JSONResponse(out), nil
}

func (s *Server) PickConcept(ctx context.Context, req PickConceptRequestObject) (PickConceptResponseObject, error) {
	cfg, err := settings.Load(ctx, s.q)
	if err != nil {
		return nil, err
	}
	if size, blocked, err := s.reviewGate(ctx, cfg); err != nil {
		return nil, err
	} else if blocked {
		return PickConcept200JSONResponse{Outcome: ConceptPickResultOutcomeReviewFirst, ReviewQueueSize: &size}, nil
	}

	all, err := s.studyCandidates(ctx)
	if err != nil {
		return nil, err
	}
	recent, err := s.recentAreas(ctx, cfg)
	if err != nil {
		return nil, err
	}
	var exclude []int64
	if req.Body.Exclude != nil {
		exclude = *req.Body.Exclude
	}
	cands := lesson.ForMode(all, lesson.Mode(req.Body.Mode))
	picked, ok := lesson.PickConcept(cands, exclude, recent, pickParams(cfg), s.rand)
	if !ok {
		return PickConcept200JSONResponse{Outcome: ConceptPickResultOutcomeNothing}, nil
	}

	concept, err := s.concept(ctx, picked.ConceptID)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.ListConceptResources(ctx, store.ListConceptResourcesParams{UserID: uid(ctx), ConceptID: picked.ConceptID})
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]store.ListConceptResourcesRow, len(rows))
	for _, r := range rows {
		byID[r.Resource.ID] = r
	}
	resources := make([]ConceptResource, 0, len(picked.Resources))
	for _, c := range picked.Resources {
		if r, ok := byID[c.ResourceID]; ok {
			resources = append(resources, toConceptResource(r))
		}
	}
	return PickConcept200JSONResponse{Outcome: ConceptPickResultOutcomeConcept, Concept: &concept, Resources: &resources}, nil
}

func (s *Server) StartLesson(ctx context.Context, req StartLessonRequestObject) (StartLessonResponseObject, error) {
	cfg, err := settings.Load(ctx, s.q)
	if err != nil {
		return nil, err
	}
	if size, blocked, err := s.reviewGate(ctx, cfg); err != nil {
		return nil, err
	} else if blocked {
		return nil, conflict("%d concepts are due for review; clear some before starting new lessons", size)
	}

	conceptID, resourceID := req.Body.ConceptId, req.Body.ResourceId
	concept, err := s.concept(ctx, conceptID)
	if err != nil {
		return nil, err
	}
	cr, err := s.q.GetConceptResource(ctx, store.GetConceptResourceParams{UserID: uid(ctx), ConceptID: conceptID, ResourceID: resourceID})
	if err != nil {
		return nil, notFoundIfNoRows(err, "concept resource")
	}
	switch {
	case !cr.IsPrimary:
		return nil, conflict("the resource is not a primary resource of the concept")
	case cr.Progress == string(ProgressDone):
		return nil, conflict("the resource is already done")
	case concept.Stage == StageLocked || concept.Stage == StageDone:
		return nil, conflict("the concept is %s", concept.Stage)
	case concept.Stage != StageAvailable && cr.Resource.Kind != string(CategoryPractice):
		return nil, conflict("the concept is already learned; only its practice resources can be started")
	}

	l, err := s.startLesson(ctx, conceptID, resourceID, cr.Resource.Kind, nil)
	if err != nil {
		return nil, err
	}
	return StartLesson201JSONResponse(l), nil
}

// reviewGate reports whether new lessons are blocked by the review queue.
func (s *Server) reviewGate(ctx context.Context, cfg settings.Settings) (size int, blocked bool, err error) {
	n, err := s.q.ReviewQueueSize(ctx, store.ReviewQueueSizeParams{UserID: uid(ctx), Now: s.now()})
	if err != nil {
		return 0, false, err
	}
	return int(n), int(n) > cfg.ReviewQueueLimit, nil
}
