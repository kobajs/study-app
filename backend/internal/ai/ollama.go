package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"syscall"
	"time"
)

// DefaultOllamaURL is where `ollama serve` listens by default.
const DefaultOllamaURL = "http://localhost:11434"

// Ollama talks to a local model through Ollama's /api/chat. The reply is
// constrained to the requested schema with Ollama's "format" field.
// Meant for free local testing; Claude writes better questions.
type Ollama struct {
	baseURL string
	model   string
	client  *http.Client
}

// NewOllama talks to the Ollama server at baseURL (DefaultOllamaURL if
// empty) and uses model, which must already be pulled.
func NewOllama(baseURL, model string) *Ollama {
	if baseURL == "" {
		baseURL = DefaultOllamaURL
	}
	return &Ollama{
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		// Local models can take a while, especially on the first (cold) call.
		client: &http.Client{Timeout: 5 * time.Minute},
	}
}

type ollamaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaRequest struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Stream   bool            `json:"stream"`
	Format   map[string]any  `json:"format"`
}

type ollamaResponse struct {
	Message    ollamaMessage `json:"message"`
	DoneReason string        `json:"done_reason"`
	Error      string        `json:"error"`
}

func (o *Ollama) GenerateQuestions(ctx context.Context, req Request) ([]Question, error) {
	text, err := o.complete(ctx, systemPrompt, userPrompt(req), questionsSchema)
	if err != nil {
		return nil, err
	}
	return parseQuestions(text)
}

func (o *Ollama) ParseCatalog(ctx context.Context, req CatalogRequest) (Catalog, error) {
	text, err := o.complete(ctx, catalogSystemPrompt, catalogUserPrompt(req), catalogSchema)
	if err != nil {
		return Catalog{}, err
	}
	return parseCatalog(text)
}

// complete sends one prompt and returns the reply, constrained to schema.
func (o *Ollama) complete(ctx context.Context, system, user string, schema map[string]any) (string, error) {
	if o.model == "" {
		return "", &NotConfiguredError{Hint: "set OLLAMA_MODEL", Err: errors.New("no model")}
	}
	body, err := json.Marshal(ollamaRequest{
		Model: o.model,
		Messages: []ollamaMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		Format: schema,
	})
	if err != nil {
		return "", err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, o.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(httpReq)
	if err != nil {
		if errors.Is(err, syscall.ECONNREFUSED) {
			return "", &NotConfiguredError{Hint: "start Ollama (ollama serve)", Err: err}
		}
		return "", fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	var out ollamaResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("%w: status %d: invalid response: %w", ErrUnavailable, resp.StatusCode, err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return "", &NotConfiguredError{Hint: "run: ollama pull " + o.model, Err: errors.New(out.Error)}
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: status %d: %s", ErrUnavailable, resp.StatusCode, out.Error)
	}
	if out.DoneReason == "length" {
		return "", ErrTooLong
	}
	if out.DoneReason != "" && out.DoneReason != "stop" {
		return "", fmt.Errorf("%w: stopped with %s", ErrUnavailable, out.DoneReason)
	}
	return out.Message.Content, nil
}
