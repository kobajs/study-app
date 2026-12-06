// Package ai generates study questions and catalog imports with an LLM.
// Everything it returns is a suggestion: questions are stored as status
// "suggested" until the user approves them, and imports are previewed
// before they are applied.
package ai

import (
	"context"
	"errors"
	"fmt"
)

// ErrUnavailable means the provider failed or refused; callers answer 502.
var ErrUnavailable = errors.New("ai: provider unavailable")

// ErrTooLong means the reply hit the output limit and was cut off; it also
// matches ErrUnavailable.
var ErrTooLong = fmt.Errorf("%w: reply too long", ErrUnavailable)

// NotConfiguredError means the provider is not set up on this server
// (missing credentials, Ollama not running, model not pulled). Hint tells
// the user how to fix it. It matches ErrUnavailable with errors.Is.
type NotConfiguredError struct {
	Hint string
	Err  error
}

func (e *NotConfiguredError) Error() string {
	return fmt.Sprintf("ai: not configured (%s): %v", e.Hint, e.Err)
}

func (e *NotConfiguredError) Unwrap() []error { return []error{ErrUnavailable, e.Err} }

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

// Generator produces suggestions for the user to review: questions about a
// concept, and catalog imports parsed from free text.
type Generator interface {
	GenerateQuestions(ctx context.Context, req Request) ([]Question, error)
	ParseCatalog(ctx context.Context, req CatalogRequest) (Catalog, error)
}
