package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

var testRequest = Request{Concept: ConceptInfo{Area: "Distributed", Name: "Raft", Stage: "learning"}, Count: 2}

func ollamaServer(t *testing.T, status int, body string, got *ollamaRequest) *Ollama {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" || r.Method != http.MethodPost {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		if got != nil {
			if err := json.NewDecoder(r.Body).Decode(got); err != nil {
				t.Error(err)
			}
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return NewOllama(srv.URL+"/", "qwen3:14b")
}

func TestOllamaGenerate(t *testing.T) {
	reply := `{"questions":[{"level":"recall","format":"single","prompt":"What does Raft elect?",` +
		`"options":["a leader","a quorum"],"correct_options":[0],"explanation":"Raft is leader-based."}]}`
	body, _ := json.Marshal(map[string]any{
		"message": map[string]string{"role": "assistant", "content": reply}, "done": true, "done_reason": "stop",
	})
	var got ollamaRequest
	qs, err := ollamaServer(t, http.StatusOK, string(body), &got).GenerateQuestions(context.Background(), testRequest)
	if err != nil {
		t.Fatal(err)
	}
	if len(qs) != 1 || qs[0].Prompt != "What does Raft elect?" || qs[0].CorrectOptions[0] != 0 {
		t.Errorf("questions = %+v", qs)
	}
	if got.Model != "qwen3:14b" || got.Stream || got.Format == nil || len(got.Messages) != 2 ||
		got.Messages[0].Role != "system" || got.Messages[1].Content != userPrompt(testRequest) {
		t.Errorf("request = %+v", got)
	}
}

func TestOllamaErrors(t *testing.T) {
	var nc *NotConfiguredError

	_, err := ollamaServer(t, http.StatusNotFound, `{"error":"model 'qwen3:14b' not found"}`, nil).
		GenerateQuestions(context.Background(), testRequest)
	if !errors.As(err, &nc) || nc.Hint != "run: ollama pull qwen3:14b" {
		t.Errorf("model not pulled: %v", err)
	}

	_, err = ollamaServer(t, http.StatusInternalServerError, `{"error":"out of memory"}`, nil).
		GenerateQuestions(context.Background(), testRequest)
	if !errors.Is(err, ErrUnavailable) || errors.As(err, &nc) {
		t.Errorf("server error: %v", err)
	}

	_, err = ollamaServer(t, http.StatusOK, `{"message":{"content":"not json"},"done_reason":"stop"}`, nil).
		GenerateQuestions(context.Background(), testRequest)
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("bad JSON reply: %v", err)
	}

	// Nothing listens on this port: Ollama is not running.
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	_, err = NewOllama(url, "qwen3:14b").GenerateQuestions(context.Background(), testRequest)
	if !errors.As(err, &nc) || nc.Hint != "start Ollama (ollama serve)" {
		t.Errorf("not running: %v", err)
	}

	_, err = NewOllama(url, "").GenerateQuestions(context.Background(), testRequest)
	if !errors.As(err, &nc) || nc.Hint != "set OLLAMA_MODEL" {
		t.Errorf("no model: %v", err)
	}
}
