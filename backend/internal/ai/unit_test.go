package ai

import (
	"errors"
	"strings"
	"testing"
)

func TestUserPrompt(t *testing.T) {
	p := userPrompt(Request{
		Concept:  ConceptInfo{Area: "Distributed", Name: "Raft", Description: "Leader-based consensus", Stage: "firm"},
		Count:    2,
		Existing: []string{"What is a term?"},
	})
	for _, want := range []string{"Concept: Raft", "Leader-based consensus", `2 question(s) at level "tradeoff"`, "- What is a term?"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q:\n%s", want, p)
		}
	}
	if p := userPrompt(Request{Concept: ConceptInfo{Stage: "learning"}, Count: 1, Level: "scenario"}); !strings.Contains(p, `level "scenario"`) {
		t.Errorf("an explicit level must win over the stage:\n%s", p)
	}
}

func TestLevelForStage(t *testing.T) {
	for stage, want := range map[string]string{"available": "recall", "learning": "recall", "firm": "tradeoff", "mastered": "scenario"} {
		if got := levelForStage(stage); got != want {
			t.Errorf("levelForStage(%s) = %s, want %s", stage, got, want)
		}
	}
}

func TestClassify(t *testing.T) {
	var nc *NotConfiguredError
	err := classify(errors.New("no Anthropic credentials found. The SDK tried..."))
	if !errors.As(err, &nc) || nc.Hint != claudeHint || !errors.Is(err, ErrUnavailable) {
		t.Errorf("missing credentials: %v", err)
	}
	err = classify(errors.New("connection reset"))
	if !errors.Is(err, ErrUnavailable) || errors.As(err, &nc) {
		t.Errorf("network error: %v", err)
	}
}

func TestSupportsFallback(t *testing.T) {
	if !supportsFallback("claude-opus-5-5") || supportsFallback("claude-haiku-5-5") {
		t.Error("fallbacks: only the models that accept them")
	}
}

func TestCatalogUserPrompt(t *testing.T) {
	p := catalogUserPrompt(CatalogRequest{
		Text:     "DDIA ch. 5: Replication",
		Areas:    []string{"Distributed"},
		Existing: []ExistingConcept{{Area: "Distributed", Name: "Partitioning"}},
	})
	for _, want := range []string{"- Distributed\n", "- Distributed / Partitioning", "<text>\nDDIA ch. 5: Replication\n</text>"} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q:\n%s", want, p)
		}
	}
}

func TestParseCatalogCleansUp(t *testing.T) {
	got, err := parseCatalog(`{"concepts": [
	  {"area": " Distributed ", "name": " Raft ", "description": "", "requires": [
	     {"name": "raft", "kind": "hard"}, {"name": "Replication", "kind": "maybe"}, {"name": " "}],
	   "resources": [{"title": "Paper", "kind": "reading", "minutes": -3}, {"title": "Pod", "kind": "podcast"}]},
	  {"area": "", "name": "No area", "description": "", "requires": [], "resources": []}
	]}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Concepts) != 1 {
		t.Fatalf("concepts = %+v, want the one with an area", got.Concepts)
	}
	c := got.Concepts[0]
	if c.Area != "Distributed" || c.Name != "Raft" {
		t.Errorf("names not trimmed: %+v", c)
	}
	if len(c.Requires) != 1 || c.Requires[0] != (CatalogPrereq{Name: "Replication", Kind: "soft"}) {
		t.Errorf("requires = %+v, want only Replication as soft (self and blank dropped)", c.Requires)
	}
	if len(c.Resources) != 1 || c.Resources[0].Title != "Paper" || c.Resources[0].Minutes != 0 {
		t.Errorf("resources = %+v, want Paper without minutes", c.Resources)
	}
	if _, err := parseCatalog("not json"); !errors.Is(err, ErrUnavailable) {
		t.Errorf("invalid JSON: %v", err)
	}
}

func TestParseCatalogCleansQuestions(t *testing.T) {
	got, err := parseCatalog(`{"concepts": [{"area": "A", "name": "B", "description": "", "requires": [], "resources": [], "questions": [
	  {"prompt": " Why? ", "level": "deep", "format": "multi", "options": [" a ", "b"], "correct_options": [1]},
	  {"prompt": "Which?", "level": "tradeoff", "format": "single", "options": ["a", "b", "c"], "correct_options": [0, 2]},
	  {"prompt": "WHY?", "level": "recall", "format": "single", "options": ["c", "d"], "correct_options": [0]},
	  {"prompt": "Out of range", "level": "recall", "format": "single", "options": ["a", "b"], "correct_options": [2]},
	  {"prompt": "No answer", "level": "recall", "format": "single", "options": ["a", "b"], "correct_options": []},
	  {"prompt": "Blank option", "level": "recall", "format": "single", "options": ["a", " "], "correct_options": [0]}
	]}]}`)
	if err != nil {
		t.Fatal(err)
	}
	qs := got.Concepts[0].Questions
	if len(qs) != 2 {
		t.Fatalf("questions = %+v, want the first two (invalid ones and the repeat dropped)", qs)
	}
	for _, q := range qs {
		if q.Status != "suggested" {
			t.Errorf("%q status = %q, want suggested", q.Prompt, q.Status)
		}
	}
	if q := qs[0]; q.Prompt != "Why?" || q.Level != "recall" || q.Format != "single" || q.Options[0] != "a" {
		t.Errorf("first = %+v, want trimmed, recall, single", q)
	}
	if q := qs[1]; q.Format != "multi" || q.Level != "tradeoff" {
		t.Errorf("second = %+v, want multi tradeoff", q)
	}
}
