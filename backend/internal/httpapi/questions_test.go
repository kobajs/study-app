package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"

	api "github.com/kobajs/study-app/backend/internal/httpapi"
)

func TestQuestions(t *testing.T) {
	setup(t)
	c := createConcept(t, createArea(t, "Distributed").Id, "Replication")
	path := fmt.Sprintf("/concepts/%d/questions", c.Id)

	valid := map[string]any{
		"level": "recall", "format": "single",
		"prompt":          "Por que replicar dados?",
		"options":         []string{"Disponibilidade e leitura escalável", "Reduzir o tamanho do banco"},
		"correct_options": []int{0},
	}
	var q api.Question
	must(t, http.StatusCreated, "POST", path, valid, &q)
	if q.Origin != api.OriginUser || q.Status != api.QuestionStatusActive || len(q.Options) != 2 {
		t.Errorf("created = %+v", q)
	}

	bad := []struct {
		name string
		mod  func(m map[string]any)
	}{
		{"index out of range", func(m map[string]any) { m["correct_options"] = []int{2} }},
		{"single with two answers", func(m map[string]any) { m["correct_options"] = []int{0, 1} }},
		{"repeated answer", func(m map[string]any) { m["format"] = "multi"; m["correct_options"] = []int{1, 1} }},
		{"text not in v0", func(m map[string]any) { m["format"] = "text" }},
		{"one option", func(m map[string]any) { m["options"] = []string{"só uma"} }},
	}
	for _, b := range bad {
		t.Run(b.name, func(t *testing.T) {
			m := map[string]any{}
			for k, v := range valid {
				m[k] = v
			}
			b.mod(m)
			expectStatus(t, http.StatusBadRequest, "POST", path, m)
		})
	}

	// Rejeitar e filtrar por status.
	must(t, http.StatusOK, "PATCH", fmt.Sprintf("/questions/%d", q.Id), map[string]any{"status": "rejected"}, &q)
	if q.Status != api.QuestionStatusRejected {
		t.Errorf("status = %s", q.Status)
	}
	var active, rejected []api.Question
	must(t, http.StatusOK, "GET", path+"?status=active", nil, &active)
	must(t, http.StatusOK, "GET", "/questions?status=rejected", nil, &rejected)
	if len(active) != 0 || len(rejected) != 1 {
		t.Errorf("active=%d rejected=%d", len(active), len(rejected))
	}

	// PATCH valida o estado final: trocar opções invalida o gabarito antigo? Aqui não (índice 0 continua).
	must(t, http.StatusOK, "PATCH", fmt.Sprintf("/questions/%d", q.Id),
		map[string]any{"options": []string{"A", "B", "C"}, "explanation": "porque sim"}, &q)
	if len(q.Options) != 3 || q.Explanation.MustGet() != "porque sim" {
		t.Errorf("patched = %+v", q)
	}
	expectStatus(t, http.StatusBadRequest, "PATCH", fmt.Sprintf("/questions/%d", q.Id), map[string]any{"correct_options": []int{5}})
	must(t, http.StatusOK, "PATCH", fmt.Sprintf("/questions/%d", q.Id), `{"explanation": null}`, &q)
	if q.Explanation.IsSpecified() && !q.Explanation.IsNull() {
		t.Errorf("explanation should be cleared")
	}

	expectStatus(t, http.StatusNoContent, "DELETE", fmt.Sprintf("/questions/%d", q.Id), nil)
	expectStatus(t, http.StatusNotFound, "PATCH", fmt.Sprintf("/questions/%d", q.Id), map[string]any{"status": "active"})
}
