package ai

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
)

// DefaultModel is the Claude model used when AI_MODEL is not set.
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

func (c *Claude) GenerateQuestions(ctx context.Context, req Request) ([]Question, error) {
	params := anthropic.BetaMessageNewParams{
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
	}
	if supportsFallback(c.model) {
		// A policy refusal is retried by the API on a fallback model.
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
	}
	resp, err := c.client.Beta.Messages.New(ctx, params)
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
	return parseQuestions(text.String())
}

// supportsFallback reports whether the model accepts server-side refusal
// fallbacks; sending them to other models (e.g. Haiku) is an error.
func supportsFallback(model string) bool {
	switch model {
	case "claude-fable-5-2", "claude-fable-5-1", "claude-opus-5-5", "claude-opus-5", "claude-sonnet-5-5":
		return true
	}
	return false
}

const claudeHint = "set ANTHROPIC_API_KEY"

// classify turns credential problems into a NotConfiguredError and every
// other SDK error into ErrUnavailable.
func classify(err error) error {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) && (apiErr.StatusCode == http.StatusUnauthorized || apiErr.StatusCode == http.StatusForbidden) {
		return &NotConfiguredError{Hint: claudeHint, Err: err}
	}
	// The SDK's no-credentials sentinel lives in an internal package, so it
	// cannot be matched with errors.Is; its message is stable.
	if strings.Contains(err.Error(), "no Anthropic credentials found") {
		return &NotConfiguredError{Hint: claudeHint, Err: err}
	}
	return fmt.Errorf("%w: %w", ErrUnavailable, err)
}
