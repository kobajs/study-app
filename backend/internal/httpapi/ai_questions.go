package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"

	"github.com/kobajs/study-app/backend/internal/ai"
	"github.com/kobajs/study-app/backend/internal/store"
)

const defaultGenerateCount = 3

// GenerateConceptQuestions asks the AI for questions about a concept and
// stores them as suggested (origin ai); the user approves them later.
// Generated questions that fail validation are dropped.
func (s *Server) GenerateConceptQuestions(ctx context.Context, req GenerateConceptQuestionsRequestObject) (GenerateConceptQuestionsResponseObject, error) {
	count, level := defaultGenerateCount, ""
	if b := req.Body; b != nil {
		if b.Count != nil {
			count = *b.Count
		}
		if b.Level != nil {
			level = string(*b.Level)
		}
	}

	concept, err := s.q.GetConcept(ctx, store.GetConceptParams{UserID: uid(ctx), ID: req.Id})
	if err != nil {
		return nil, notFoundIfNoRows(err, "concept")
	}
	area, err := s.q.GetArea(ctx, store.GetAreaParams{UserID: uid(ctx), ID: concept.AreaID})
	if err != nil {
		return nil, err
	}
	// Every existing question, rejected ones included, so they are not suggested again.
	existing, err := s.q.ListQuestions(ctx, store.ListQuestionsParams{UserID: uid(ctx), ConceptID: &concept.ID})
	if err != nil {
		return nil, err
	}
	prompts := make([]string, len(existing))
	for i, q := range existing {
		prompts[i] = q.Prompt
	}

	if s.ai == nil {
		return nil, badGateway("AI is not configured on this server")
	}
	if err := s.takeAICall(ctx); err != nil {
		return nil, err
	}
	info := ai.ConceptInfo{Area: area.Name, Name: concept.Name, Description: concept.Description, Stage: concept.Stage}
	generated, err := s.ai.GenerateQuestions(ctx, ai.Request{Concept: info, Count: count, Level: level, Existing: prompts})
	if err != nil {
		slog.ErrorContext(ctx, "generate questions", "concept", concept.ID, "err", err)
		var nc *ai.NotConfiguredError
		if errors.As(err, &nc) {
			return nil, badGateway("AI is not set up on the server: " + nc.Hint)
		}
		return nil, badGateway("the AI provider failed; try again")
	}

	var valid []ai.Question
	for _, g := range generated {
		if err := validateGenerated(g); err != nil {
			slog.WarnContext(ctx, "dropping generated question", "concept", concept.ID, "reason", err)
			continue
		}
		if len(valid) < count {
			valid = append(valid, g)
		}
	}
	if len(valid) == 0 {
		return nil, badGateway("the AI returned no usable questions; try again")
	}

	out := make([]Question, 0, len(valid))
	err = s.tx(ctx, func(q *store.Queries) error {
		for _, g := range valid {
			opts, err := json.Marshal(g.Options)
			if err != nil {
				return err
			}
			var explanation *string
			if e := strings.TrimSpace(g.Explanation); e != "" {
				explanation = &e
			}
			row, err := q.CreateQuestion(ctx, store.CreateQuestionParams{
				UserID: uid(ctx), ConceptID: concept.ID, Level: g.Level, Format: g.Format, Prompt: strings.TrimSpace(g.Prompt),
				Options: opts, CorrectOptions: int32s(g.CorrectOptions), Explanation: explanation,
				Origin: string(OriginAi), Status: string(QuestionStatusSuggested),
			})
			if err != nil {
				return err
			}
			question, err := toQuestion(row)
			if err != nil {
				return err
			}
			out = append(out, question)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return GenerateConceptQuestions201JSONResponse(out), nil
}

// validateGenerated applies the same rules as hand-written questions.
func validateGenerated(g ai.Question) error {
	if !QuestionLevel(g.Level).Valid() {
		return badRequest("unknown level %q", g.Level)
	}
	format := QuestionFormat(g.Format)
	if format != QuestionFormatSingle && format != QuestionFormatMulti {
		return badRequest("unsupported format %q", g.Format)
	}
	if strings.TrimSpace(g.Prompt) == "" {
		return badRequest("empty prompt")
	}
	return validateChoices(format, g.Options, g.CorrectOptions)
}
