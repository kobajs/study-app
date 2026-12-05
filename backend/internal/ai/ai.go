// Package ai generates study questions with an LLM. Everything it returns
// is a suggestion: callers store it as status "suggested" until the user
// approves it.
package ai

import (
	"context"
	"errors"
	"fmt"
)

// ErrUnavailable means the provider failed or refused; callers answer 502.
var ErrUnavailable = errors.New("ai: provider unavailable")

// ErrNotConfigured means the server has no valid credentials for the
// provider. It wraps ErrUnavailable.
var ErrNotConfigured = fmt.Errorf("%w: credentials missing or invalid", ErrUnavailable)

// ConceptInfo describes the concept the questions are about.
type ConceptInfo struct {
	Area        string
	Name        string
	Description string
	// Stage is the concept's current stage (locked, available, learning,
	// firm, mastered, done). It hints at the level when none is requested.
	Stage string
}

// Request asks for Count questions. Level is "" (any), "recall",
// "tradeoff" or "scenario". Existing holds the prompts of the questions the
// concept already has, so the model avoids duplicates.
type Request struct {
	Concept  ConceptInfo
	Count    int
	Level    string
	Existing []string
}

// Question is one generated multiple-choice question.
type Question struct {
	Level          string   `json:"level"`
	Format         string   `json:"format"` // single | multi
	Prompt         string   `json:"prompt"`
	Options        []string `json:"options"`
	CorrectOptions []int    `json:"correct_options"`
	Explanation    string   `json:"explanation"`
}

// Generator produces question suggestions.
type Generator interface {
	GenerateQuestions(ctx context.Context, req Request) ([]Question, error)
}
