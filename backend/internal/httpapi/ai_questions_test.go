package httpapi_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/kobajs/study-app/backend/internal/ai"
	api "github.com/kobajs/study-app/backend/internal/httpapi"
)

// fakeGenerator returns canned questions or catalogs and records the last request.
type fakeGenerator struct {
	questions   []ai.Question
	catalog     ai.Catalog
	err         error
	last        ai.Request
	lastCatalog ai.CatalogRequest
}

func (f *fakeGenerator) GenerateQuestions(_ context.Context, req ai.Request) ([]ai.Question, error) {
	f.last = req
	return f.questions, f.err
}

func (f *fakeGenerator) ParseCatalog(_ context.Context, req ai.CatalogRequest) (ai.Catalog, error) {
	f.lastCatalog = req
	return f.catalog, f.err
}

var fakeAI = &fakeGenerator{}

func useAI(t *testing.T, qs []ai.Question, err error) {
	t.Helper()
	fakeAI.questions, fakeAI.err, fakeAI.last = qs, err, ai.Request{}
	t.Cleanup(func() { fakeAI.questions, fakeAI.err = nil, nil })
}

func good(prompt string) ai.Question {
	return ai.Question{
		Level: "recall", Format: "single", Prompt: prompt,
		Options: []string{"a", "b", "c"}, CorrectOptions: []int{2}, Explanation: "because c",
	}
}

func TestGenerateQuestions(t *testing.T) {
	setup(t)
	area := createArea(t, "Distributed")
	concept := createConcept(t, area.Id, "Replication")
	createQuestion(t, concept.Id, 1) // existing prompt "Why?"

	bad := good("two answers in a single question")
	bad.CorrectOptions = []int{0, 1}
	useAI(t, []ai.Question{good("Q1"), bad, good("Q2"), good("Q3")}, nil)

	var out []api.Question
	must(t, http.StatusCreated, "POST", fmt.Sprintf("/concepts/%d/questions:generate", concept.Id),
		map[string]any{"count": 2, "level": "tradeoff"}, &out)

	if len(out) != 2 || out[0].Prompt != "Q1" || out[1].Prompt != "Q2" {
		t.Fatalf("stored = %+v, want Q1 and Q2 (invalid dropped, capped at count)", out)
	}
	for _, q := range out {
		if q.Status != api.QuestionStatusSuggested || q.Origin != api.OriginAi || q.Explanation == nil {
			t.Errorf("question = %+v, want suggested ai with explanation", q)
		}
	}
	r := fakeAI.last
	if r.Count != 2 || r.Level != "tradeoff" || r.Concept.Name != "Replication" || r.Concept.Area != "Distributed" ||
		r.Concept.Stage != "available" || fmt.Sprint(r.Existing) != "[Why?]" {
		t.Errorf("request = %+v", r)
	}

	// Suggested questions are not used for reviews until approved.
	var all []api.Question
	must(t, http.StatusOK, "GET", "/questions?status=suggested", nil, &all)
	if len(all) != 2 {
		t.Errorf("suggested list = %d, want 2", len(all))
	}
}

func TestGenerateQuestionsDefaultsAndErrors(t *testing.T) {
	setup(t)
	area := createArea(t, "Distributed")
	concept := createConcept(t, area.Id, "Replication")
	path := fmt.Sprintf("/concepts/%d/questions:generate", concept.Id)

	useAI(t, []ai.Question{good("Q1")}, nil)
	expectStatus(t, http.StatusCreated, "POST", path, nil)
	if fakeAI.last.Count != 3 || fakeAI.last.Level != "" {
		t.Errorf("defaults: %+v", fakeAI.last)
	}

	expectStatus(t, http.StatusNotFound, "POST", "/concepts/999999/questions:generate", nil)
	expectStatus(t, http.StatusBadRequest, "POST", path, map[string]any{"count": 11})

	useAI(t, nil, errors.New("boom"))
	expectStatus(t, http.StatusBadGateway, "POST", path, nil)
	useAI(t, nil, &ai.NotConfiguredError{Hint: "run: ollama pull qwen3:14b", Err: errors.New("not found")})
	if r := call(t, "POST", path, nil); r.Status != http.StatusBadGateway || !strings.Contains(string(r.Body), "ollama pull qwen3:14b") {
		t.Errorf("not configured: %d %s", r.Status, r.Body)
	}

	noAnswer := good("no answer")
	noAnswer.CorrectOptions = nil
	useAI(t, []ai.Question{noAnswer}, nil)
	expectStatus(t, http.StatusBadGateway, "POST", path, nil)
}
