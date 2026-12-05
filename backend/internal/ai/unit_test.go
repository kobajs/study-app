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
	if err := classify(errors.New("no Anthropic credentials found. The SDK tried...")); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("missing credentials: %v", err)
	}
	err := classify(errors.New("connection reset"))
	if !errors.Is(err, ErrUnavailable) || errors.Is(err, ErrNotConfigured) {
		t.Errorf("network error: %v", err)
	}
}
