package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// DefaultModel is used when AI_MODEL is not set.
const DefaultModel = "claude-opus-5-5"

// Claude generates questions with the Anthropic Messages API, using
// structured output so the reply always matches questionsSchema.
type Claude struct {
	client anthropic.Client
	model  string
}

// NewClaude reads credentials the SDK's usual way (ANTHROPIC_API_KEY, or a
// profile from `ant auth login`).
func NewClaude(model string) *Claude {
	if model == "" {
		model = DefaultModel
	}
	return &Claude{client: anthropic.NewClient(), model: model}
}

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

func (c *Claude) GenerateQuestions(ctx context.Context, req Request) ([]Question, error) {
	resp, err := c.client.Beta.Messages.New(ctx, anthropic.BetaMessageNewParams{
		Model:     c.model,
		MaxTokens: 16000,
		System:    []anthropic.BetaTextBlockParam{{Text: systemPrompt}},
		Messages: []anthropic.BetaMessageParam{
			anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(userPrompt(req))),
		},
		OutputConfig: anthropic.BetaOutputConfigParam{
			Effort: anthropic.BetaOutputConfigEffortMedium,
			Format: anthropic.BetaJSONOutputFormatParam{Schema: questionsSchema},
		},
		// A policy refusal is retried by the API on a fallback model.
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	})
	if err != nil {
		return nil, classify(err)
	}
	if resp.StopReason != anthropic.BetaStopReasonEndTurn {
		return nil, fmt.Errorf("%w: stopped with %s", ErrUnavailable, resp.StopReason)
	}
	var text strings.Builder
	for _, block := range resp.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			text.WriteString(t.Text)
		}
	}
	var out struct {
		Questions []Question `json:"questions"`
	}
	if err := json.Unmarshal([]byte(text.String()), &out); err != nil {
		return nil, fmt.Errorf("%w: invalid JSON: %w", ErrUnavailable, err)
	}
	return out.Questions, nil
}

// classify wraps an SDK error in ErrNotConfigured when credentials are the
// problem, and in ErrUnavailable otherwise.
func classify(err error) error {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) && (apiErr.StatusCode == http.StatusUnauthorized || apiErr.StatusCode == http.StatusForbidden) {
		return fmt.Errorf("%w: %w", ErrNotConfigured, err)
	}
	// The SDK's no-credentials sentinel lives in an internal package, so it
	// cannot be matched with errors.Is; its message is stable.
	if strings.Contains(err.Error(), "no Anthropic credentials found") {
		return fmt.Errorf("%w: %w", ErrNotConfigured, err)
	}
	return fmt.Errorf("%w: %w", ErrUnavailable, err)
}
