package httpapi

import (
	"context"
	"encoding/json"

	"github.com/kobajs/study-app/backend/internal/store"
)

func (s *Server) ListQuestions(ctx context.Context, req ListQuestionsRequestObject) (ListQuestionsResponseObject, error) {
	rows, err := s.q.ListQuestions(ctx, store.ListQuestionsParams{UserID: uid(ctx), Status: strPtr(req.Params.Status)})
	if err != nil {
		return nil, err
	}
	out, err := toQuestions(rows)
	if err != nil {
		return nil, err
	}
	return ListQuestions200JSONResponse(out), nil
}

func (s *Server) ListConceptQuestions(ctx context.Context, req ListConceptQuestionsRequestObject) (ListConceptQuestionsResponseObject, error) {
	// A concept that is missing or another user's answers 404, not an empty list.
	if _, err := s.concept(ctx, req.Id); err != nil {
		return nil, err
	}
	rows, err := s.q.ListQuestions(ctx, store.ListQuestionsParams{UserID: uid(ctx), ConceptID: &req.Id, Status: strPtr(req.Params.Status)})
	if err != nil {
		return nil, err
	}
	out, err := toQuestions(rows)
	if err != nil {
		return nil, err
	}
	return ListConceptQuestions200JSONResponse(out), nil
}

// Questions written by the user start active; AI-generated ones start suggested.
func (s *Server) CreateConceptQuestion(ctx context.Context, req CreateConceptQuestionRequestObject) (CreateConceptQuestionResponseObject, error) {
	b := req.Body
	if err := validateChoices(b.Format, b.Options, b.CorrectOptions); err != nil {
		return nil, err
	}
	if _, err := s.concept(ctx, req.Id); err != nil {
		return nil, err
	}
	opts, err := json.Marshal(b.Options)
	if err != nil {
		return nil, err
	}
	q, err := s.q.CreateQuestion(ctx, store.CreateQuestionParams{
		UserID: uid(ctx), ConceptID: req.Id, Level: string(b.Level), Format: string(b.Format), Prompt: b.Prompt,
		Options: opts, CorrectOptions: int32s(b.CorrectOptions), Explanation: b.Explanation,
		Origin: string(OriginUser), Status: string(QuestionStatusActive),
	})
	if err != nil {
		return nil, err
	}
	out, err := toQuestion(q)
	if err != nil {
		return nil, err
	}
	return CreateConceptQuestion201JSONResponse(out), nil
}

func (s *Server) UpdateQuestion(ctx context.Context, req UpdateQuestionRequestObject) (UpdateQuestionResponseObject, error) {
	b := req.Body
	var updated store.Question
	user := uid(ctx)
	err := s.tx(ctx, func(q *store.Queries) error {
		cur, err := q.GetQuestion(ctx, store.GetQuestionParams{UserID: user, ID: req.Id})
		if err != nil {
			return notFoundIfNoRows(err, "question")
		}
		curQ, err := toQuestion(cur)
		if err != nil {
			return err
		}
		// Validate the final state (options and answer key may change separately).
		opts, correct := curQ.Options, curQ.CorrectOptions
		if b.Options != nil {
			opts = *b.Options
		}
		if b.CorrectOptions != nil {
			correct = *b.CorrectOptions
		}
		if err := validateChoices(curQ.Format, opts, correct); err != nil {
			return err
		}

		p := store.UpdateQuestionParams{UserID: user, ID: req.Id, Status: strPtr(b.Status), Level: strPtr(b.Level), Prompt: b.Prompt}
		if b.Options != nil {
			if p.Options, err = json.Marshal(*b.Options); err != nil {
				return err
			}
		}
		if b.CorrectOptions != nil {
			p.CorrectOptions = int32s(*b.CorrectOptions)
		}
		p.SetExplanation, p.Explanation = patchField(b.Explanation)
		updated, err = q.UpdateQuestion(ctx, p)
		return err
	})
	if err != nil {
		return nil, err
	}
	out, err := toQuestion(updated)
	if err != nil {
		return nil, err
	}
	return UpdateQuestion200JSONResponse(out), nil
}

func (s *Server) DeleteQuestion(ctx context.Context, req DeleteQuestionRequestObject) (DeleteQuestionResponseObject, error) {
	n, err := s.q.DeleteQuestion(ctx, store.DeleteQuestionParams{UserID: uid(ctx), ID: req.Id})
	if err := mustAffect(n, err, "question"); err != nil {
		return nil, err
	}
	return DeleteQuestion204Response{}, nil
}

// validateChoices ensures the answer key points at existing options,
// without repeats, and that single-choice has exactly one correct answer.
func validateChoices(format QuestionFormat, options []string, correct []int) error {
	if format == QuestionFormatText {
		return badRequest("format text is not supported in v0")
	}
	if len(options) < 2 {
		return badRequest("at least 2 options are required")
	}
	if len(correct) == 0 {
		return badRequest("at least 1 correct option is required")
	}
	seen := map[int]bool{}
	for _, i := range correct {
		if i < 0 || i >= len(options) {
			return badRequest("correct option %d is out of range (0..%d)", i, len(options)-1)
		}
		if seen[i] {
			return badRequest("correct option %d is repeated", i)
		}
		seen[i] = true
	}
	if format == QuestionFormatSingle && len(correct) != 1 {
		return badRequest("single-choice questions need exactly 1 correct option")
	}
	return nil
}
