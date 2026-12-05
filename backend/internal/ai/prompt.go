package ai

import (
	"encoding/json"
	"fmt"
	"strings"
)

// The prompt and the output schema are shared by every provider.

const systemPrompt = `You write multiple-choice questions for a personal spaced-repetition study app.

Questions are about the concept itself, not about any particular book, video or author, so they apply to any material on the topic.

Levels:
- recall: a definition, purpose or key fact ("Why replicate data?").
- tradeoff: compare options or explain what is gained and lost.
- scenario: apply the concept to a concrete situation and choose what to do.

Rules:
- format "single": exactly one correct option. format "multi": two or more correct options; use it only when the question clearly asks to select all that apply.
- 3 to 5 options. Wrong options must be plausible to someone who half-knows the topic, and similar in length and style to the right one.
- correct_options are 0-based indexes into options.
- explanation: one or two sentences on why the answer is right, shown after the user answers.
- Write in English. Do not repeat or rephrase the questions the concept already has.`

var questionsSchema = map[string]any{
	"type":                 "object",
	"additionalProperties": false,
	"required":             []string{"questions"},
	"properties": map[string]any{
		"questions": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type":                 "object",
				"additionalProperties": false,
				"required":             []string{"level", "format", "prompt", "options", "correct_options", "explanation"},
				"properties": map[string]any{
					"level":           map[string]any{"type": "string", "enum": []string{"recall", "tradeoff", "scenario"}},
					"format":          map[string]any{"type": "string", "enum": []string{"single", "multi"}},
					"prompt":          map[string]any{"type": "string"},
					"options":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"correct_options": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
					"explanation":     map[string]any{"type": "string"},
				},
			},
		},
	},
}

// levelForStage is the level asked for when the request names none.
func levelForStage(stage string) string {
	switch stage {
	case "firm":
		return "tradeoff"
	case "mastered", "done":
		return "scenario"
	default:
		return "recall"
	}
}

func userPrompt(req Request) string {
	var b strings.Builder
	c := req.Concept
	fmt.Fprintf(&b, "Area: %s\nConcept: %s\n", c.Area, c.Name)
	if c.Description != "" {
		fmt.Fprintf(&b, "Description: %s\n", c.Description)
	}
	level := req.Level
	if level == "" {
		level = levelForStage(c.Stage)
	}
	fmt.Fprintf(&b, "\nWrite %d question(s) at level %q.\n", req.Count, level)
	if len(req.Existing) > 0 {
		b.WriteString("\nThe concept already has these questions:\n")
		for _, p := range req.Existing {
			fmt.Fprintf(&b, "- %s\n", p)
		}
	}
	return b.String()
}

// parseQuestions decodes a reply that follows questionsSchema.
func parseQuestions(text string) ([]Question, error) {
	var out struct {
		Questions []Question `json:"questions"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return nil, fmt.Errorf("%w: invalid JSON: %w", ErrUnavailable, err)
	}
	return out.Questions, nil
}
