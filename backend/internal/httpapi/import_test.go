package httpapi_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/kobajs/study-app/backend/internal/ai"
	api "github.com/kobajs/study-app/backend/internal/httpapi"
)

const sampleImport = `{
  "areas": [{"name": "Distributed systems", "weight": 1.5}],
  "concepts": [
    {"area": "Distributed systems", "name": "Replication", "description": "Copies of data on several nodes",
     "requires": [{"name": "Partitioning", "kind": "soft"}],
     "resources": [{"title": "DDIA", "kind": "reading", "segment": "ch. 5", "segment_minutes": 90}]},
    {"area": "Distributed systems", "name": "Partitioning",
     "resources": [{"title": "DDIA", "kind": "reading", "segment": "ch. 6"},
                   {"title": "Sharding talk", "kind": "video", "url": "https://example.com/v", "minutes": 40}]}
  ]
}`

func importCatalog(t *testing.T, dryRun bool, body string) api.ImportReport {
	t.Helper()
	var rep api.ImportReport
	must(t, http.StatusOK, "POST", fmt.Sprintf("/catalog/import?dry_run=%t", dryRun), body, &rep)
	return rep
}

// summary lists the report as "entity action label" lines.
func summary(rep api.ImportReport) []string {
	out := make([]string, len(rep.Items))
	for i, it := range rep.Items {
		out[i] = fmt.Sprintf("%s %s %s", it.Entity, it.Action, it.Label)
	}
	return out
}

func countRows(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := tdb.Pool.QueryRow(t.Context(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestImportDryRunWritesNothing(t *testing.T) {
	setup(t)
	rep := importCatalog(t, true, sampleImport)
	if rep.Applied || len(rep.Errors) != 0 {
		t.Fatalf("dry run: applied=%v errors=%v", rep.Applied, rep.Errors)
	}
	want := []string{
		"area create Distributed systems",
		"concept create Distributed systems / Replication",
		"concept create Distributed systems / Partitioning",
		"resource create DDIA",
		"link create Replication ← DDIA (ch. 5)",
		"edge create Replication requires Partitioning (soft)",
		"link create Partitioning ← DDIA (ch. 6)",
		"resource create Sharding talk",
		"link create Partitioning ← Sharding talk",
	}
	if got := summary(rep); !slices.Equal(got, want) {
		t.Fatalf("report:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, table := range []string{"areas", "concepts", "resources", "concept_edges"} {
		if n := countRows(t, table); n != 0 {
			t.Errorf("%s has %d rows after a dry run", table, n)
		}
	}
}

func TestImportApplyIsIdempotent(t *testing.T) {
	setup(t)
	if rep := importCatalog(t, false, sampleImport); !rep.Applied {
		t.Fatalf("not applied: %v", rep.Errors)
	}

	var concepts []api.Concept
	must(t, http.StatusOK, "GET", "/concepts", nil, &concepts)
	if len(concepts) != 2 {
		t.Fatalf("concepts = %+v", concepts)
	}
	var repl api.ConceptDetail
	for _, c := range concepts {
		if c.Name == "Replication" {
			must(t, http.StatusOK, "GET", fmt.Sprintf("/concepts/%d", c.Id), nil, &repl)
		}
	}
	if len(repl.Prerequisites) != 1 || repl.Prerequisites[0].PrereqName != "Partitioning" || repl.Prerequisites[0].Kind != api.EdgeKindSoft {
		t.Errorf("prerequisites = %+v", repl.Prerequisites)
	}
	if len(repl.Resources) != 1 || repl.Resources[0].Segment.MustGet() != "ch. 5" || repl.Resources[0].Minutes.MustGet() != 90 {
		t.Errorf("resources = %+v", repl.Resources)
	}
	if n := countRows(t, "resources"); n != 2 {
		t.Errorf("resources = %d, want 2 (DDIA shared by both concepts)", n)
	}

	// Progress must survive a re-import, and a second import changes nothing.
	exec(t, "UPDATE concept_resources SET progress = 'done'")
	rep := importCatalog(t, false, sampleImport)
	for _, it := range rep.Items {
		if it.Action != api.ImportItemActionUnchanged {
			t.Errorf("second import: %s %s %s", it.Entity, it.Action, it.Label)
		}
	}
	if n := countRows(t, "concept_resources WHERE progress <> 'done'"); n != 0 {
		t.Errorf("%d links lost their progress", n)
	}
}

func TestImportUpdatesAndMatchesNamesCaseInsensitively(t *testing.T) {
	setup(t)
	area := createArea(t, "Databases")
	createConcept(t, area.Id, "Indexes")

	rep := importCatalog(t, false, `{
	  "areas": [{"name": "databases", "weight": 2}],
	  "concepts": [{"area": "DATABASES", "name": "indexes", "description": "B-trees and LSM trees",
	                "requires": [{"name": "Storage", "area": "Systems"}]},
	               {"area": "Systems", "name": "Storage"}]
	}`)
	want := []string{
		"area update Databases (weight 2)",
		"concept update Databases / Indexes (description)",
		"area create Systems",
		"concept create Systems / Storage",
		"edge create Indexes requires Storage (hard)",
	}
	if got := summary(rep); !rep.Applied || !slices.Equal(got, want) {
		t.Fatalf("applied=%v errors=%v report:\n%s", rep.Applied, rep.Errors, strings.Join(got, "\n"))
	}
	if n := countRows(t, "concepts"); n != 2 {
		t.Errorf("concepts = %d, want 2 (the existing one reused)", n)
	}
}

func TestImportErrorsWriteNothing(t *testing.T) {
	setup(t)
	a := createArea(t, "A")
	b := createArea(t, "B")
	createConcept(t, a.Id, "Shared")
	createConcept(t, b.Id, "Shared")
	x := createConcept(t, a.Id, "X")
	y := createConcept(t, a.Id, "Y")
	addEdge(t, y.Id, x.Id, "hard") // Y requires X

	rep := importCatalog(t, false, `{"concepts": [
	  {"area": "A", "name": "New", "requires": [{"name": "Missing"}]},
	  {"area": "C", "name": "Other", "requires": [{"name": "Shared"}]},
	  {"area": "A", "name": "X", "requires": [{"name": "Y"}]}
	]}`)
	if rep.Applied {
		t.Fatal("applied despite errors")
	}
	want := []string{"Missing", "several areas", "cycle"}
	if len(rep.Errors) != len(want) {
		t.Fatalf("errors = %q", rep.Errors)
	}
	for i, w := range want {
		if !strings.Contains(rep.Errors[i], w) {
			t.Errorf("error %d = %q, want it to mention %q", i, rep.Errors[i], w)
		}
	}
	if n := countRows(t, "concepts"); n != 4 {
		t.Errorf("concepts = %d, want 4 (nothing written)", n)
	}

	dup := importCatalog(t, false, `{"concepts": [{"area": "A", "name": "Z"}, {"area": "a", "name": " z "}]}`)
	if dup.Applied || len(dup.Errors) != 1 || !strings.Contains(dup.Errors[0], "twice") {
		t.Errorf("duplicate: applied=%v errors=%q", dup.Applied, dup.Errors)
	}
}

func TestImportValidation(t *testing.T) {
	setup(t)
	expectStatus(t, http.StatusBadRequest, "POST", "/catalog/import",
		`{"concepts": [{"area": "A", "name": "B", "resources": [{"title": "T", "kind": "podcast"}]}]}`)
	expectStatus(t, http.StatusBadRequest, "POST", "/catalog/import", `{"areas": []}`)
}

func TestParseCatalogImport(t *testing.T) {
	setup(t)
	area := createArea(t, "Distributed")
	createConcept(t, area.Id, "Replication")

	fakeAI.catalog = ai.Catalog{Concepts: []ai.CatalogConcept{{
		Area: "Distributed", Name: "Consensus",
		Requires:  []ai.CatalogPrereq{{Name: "Replication", Kind: "hard"}},
		Resources: []ai.CatalogResource{{Title: "Raft paper", Kind: "reading", URL: "https://raft.github.io"}},
	}}}
	t.Cleanup(func() { fakeAI.catalog = ai.Catalog{} })

	var out api.CatalogImport
	must(t, http.StatusOK, "POST", "/catalog/import:parse", map[string]any{"text": "Raft, after replication"}, &out)

	got := fakeAI.lastCatalog
	if got.Text != "Raft, after replication" || !slices.Equal(got.Areas, []string{"Distributed"}) ||
		len(got.Existing) != 1 || got.Existing[0] != (ai.ExistingConcept{Area: "Distributed", Name: "Replication"}) {
		t.Errorf("AI request = %+v", got)
	}
	if len(out.Concepts) != 1 || out.Concepts[0].Name != "Consensus" || out.Areas != nil {
		t.Fatalf("parsed = %+v", out)
	}
	c := out.Concepts[0]
	if c.Requires == nil || (*c.Requires)[0].Kind == nil || *(*c.Requires)[0].Kind != api.EdgeKindHard {
		t.Errorf("requires = %+v", c.Requires)
	}
	if c.Resources == nil || *(*c.Resources)[0].Url != "https://raft.github.io" || (*c.Resources)[0].Minutes != nil {
		t.Errorf("resources = %+v", c.Resources)
	}

	// The parsed catalog imports as is.
	if rep := importCatalog(t, true, mustJSON(t, out)); len(rep.Errors) != 0 {
		t.Errorf("parsed catalog does not import: %v", rep.Errors)
	}
}

func TestParseCatalogImportFailures(t *testing.T) {
	setup(t)
	expectStatus(t, http.StatusBadRequest, "POST", "/catalog/import:parse", map[string]any{"text": ""})
	// Nothing found: the fake returns an empty catalog.
	expectStatus(t, http.StatusBadGateway, "POST", "/catalog/import:parse", map[string]any{"text": "hello"})
	useAI(t, nil, &ai.NotConfiguredError{Hint: "set OLLAMA_MODEL", Err: errors.New("no model")})
	r := call(t, "POST", "/catalog/import:parse", map[string]any{"text": "hello"})
	if r.Status != http.StatusBadGateway || !strings.Contains(string(r.Body), "OLLAMA_MODEL") {
		t.Errorf("not configured: %d %s", r.Status, r.Body)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestImportQuestions(t *testing.T) {
	setup(t)
	body := `{"concepts": [{"area": "Distributed systems", "name": "Replication", "questions": [
	  {"prompt": "Why replicate data?", "options": ["Availability", "Smaller disks"], "correct_options": [0],
	   "explanation": "Copies keep serving when a node fails."},
	  {"prompt": "Which are replication strategies?", "level": "tradeoff",
	   "options": ["Single-leader", "Leaderless", "Sharding"], "correct_options": [0, 1]}
	]}]}`
	rep := importCatalog(t, false, body)
	want := []string{
		"area create Distributed systems",
		"concept create Distributed systems / Replication",
		"question create Replication: Why replicate data?",
		"question create Replication: Which are replication strategies?",
	}
	if got := summary(rep); !rep.Applied || !slices.Equal(got, want) {
		t.Fatalf("applied=%v errors=%v report:\n%s", rep.Applied, rep.Errors, strings.Join(got, "\n"))
	}

	var qs []api.Question
	must(t, http.StatusOK, "GET", "/questions?status=active", nil, &qs)
	if len(qs) != 2 {
		t.Fatalf("active questions = %+v, want 2", qs)
	}
	for _, q := range qs {
		if q.Origin != api.OriginUser {
			t.Errorf("%q origin = %s, want user", q.Prompt, q.Origin)
		}
		switch q.Prompt {
		case "Why replicate data?":
			if q.Format != api.QuestionFormatSingle || q.Level != api.QuestionLevelRecall {
				t.Errorf("first question = %+v, want single recall", q)
			}
		default:
			if q.Format != api.QuestionFormatMulti || q.Level != api.QuestionLevelTradeoff {
				t.Errorf("second question = %+v, want multi tradeoff", q)
			}
		}
	}

	// Same file again: nothing changes.
	again := importCatalog(t, false, body)
	for _, it := range again.Items {
		if it.Action != api.ImportItemActionUnchanged {
			t.Errorf("second import changed %s %s", it.Entity, it.Label)
		}
	}

	// Matched by prompt, case-insensitively; status is kept (a rejected one stays rejected).
	var first api.Question
	for _, q := range qs {
		if q.Prompt == "Why replicate data?" {
			first = q
		}
	}
	must(t, http.StatusOK, "PATCH", fmt.Sprintf("/questions/%d", first.Id), `{"status": "rejected"}`, nil)
	upd := importCatalog(t, false, `{"concepts": [{"area": "Distributed systems", "name": "Replication", "questions": [
	  {"prompt": "why replicate DATA?", "options": ["Availability", "Smaller disks", "Lower latency"], "correct_options": [0, 2]}
	]}]}`)
	if got := summary(upd); !upd.Applied || !slices.Contains(got, "question update Replication: why replicate DATA? (format, options, answer)") {
		t.Fatalf("applied=%v errors=%v report:\n%s", upd.Applied, upd.Errors, strings.Join(got, "\n"))
	}
	var rejected []api.Question
	must(t, http.StatusOK, "GET", fmt.Sprintf("/concepts/%d/questions?status=rejected", first.ConceptId), nil, &rejected)
	if len(rejected) != 1 {
		t.Fatalf("rejected = %+v, want the updated question still rejected", rejected)
	}
	after := rejected[0]
	if after.Format != api.QuestionFormatMulti || len(after.Options) != 3 || after.Explanation == nil {
		t.Errorf("updated question = %+v, want multi with 3 options and the explanation kept", after)
	}
	if n := countRows(t, "questions"); n != 2 {
		t.Errorf("questions = %d, want 2", n)
	}
}

func TestImportQuestionErrorsWriteNothing(t *testing.T) {
	setup(t)
	rep := importCatalog(t, false, `{"concepts": [{"area": "A", "name": "B", "questions": [
	  {"prompt": "Q1", "options": ["x", "y"], "correct_options": [2]},
	  {"prompt": "Q2", "format": "single", "options": ["x", "y"], "correct_options": [0, 1]},
	  {"prompt": "q2", "options": ["x", "y"], "correct_options": [0]},
	  {"prompt": " ", "options": ["x", "y"], "correct_options": [0]}
	]}]}`)
	if rep.Applied {
		t.Fatal("applied despite errors")
	}
	want := []string{"out of range", "exactly 1", "twice", "blank prompt"}
	if len(rep.Errors) != len(want) {
		t.Fatalf("errors = %q", rep.Errors)
	}
	for i, w := range want {
		if !strings.Contains(rep.Errors[i], w) {
			t.Errorf("error %d = %q, want it to mention %q", i, rep.Errors[i], w)
		}
	}
	if n := countRows(t, "concepts"); n != 0 {
		t.Errorf("concepts = %d, want 0 (nothing written)", n)
	}
}

func TestImportQuestionUpdates(t *testing.T) {
	setup(t)
	area := createArea(t, "A")
	concept := createConcept(t, area.Id, "B")
	var q api.Question
	must(t, http.StatusCreated, "POST", fmt.Sprintf("/concepts/%d/questions", concept.Id), map[string]any{
		"level": "recall", "format": "multi", "prompt": "Which?",
		"options": []string{"x", "y", "z"}, "correct_options": []int{2, 0}, "explanation": "because",
	}, &q)
	file := func(question string) string {
		return `{"concepts": [{"area": "A", "name": "B", "questions": [` + question + `]}]}`
	}

	// Same answer key in another order: unchanged. An empty explanation clears it.
	rep := importCatalog(t, false, file(`{"prompt": "which?", "options": ["x", "y", "z"], "correct_options": [0, 2], "explanation": ""}`))
	if got := summary(rep); !rep.Applied || !slices.Equal(got, []string{
		"area unchanged A", "concept unchanged A / B", "question update B: which? (explanation)",
	}) {
		t.Fatalf("applied=%v errors=%v report:\n%s", rep.Applied, rep.Errors, strings.Join(got, "\n"))
	}
	var qs []api.Question
	must(t, http.StatusOK, "GET", fmt.Sprintf("/concepts/%d/questions", concept.Id), nil, &qs)
	if e := qs[0].Explanation; e.IsSpecified() && !e.IsNull() {
		t.Errorf("explanation = %v, want cleared", qs[0].Explanation)
	}

	// Once answered, the options cannot change.
	if _, err := tdb.Pool.Exec(t.Context(),
		`INSERT INTO attempts (user_id, question_id, context, answer, score, fsrs_rating) VALUES ('local', $1, 'review', '{"selected":[0]}', 1, 3)`, q.Id); err != nil {
		t.Fatal(err)
	}
	rep = importCatalog(t, false, file(`{"prompt": "Which?", "options": ["z", "y", "x"], "correct_options": [0, 2]}`))
	if rep.Applied || len(rep.Errors) != 1 || !strings.Contains(rep.Errors[0], "already answered") {
		t.Fatalf("applied=%v errors=%q", rep.Applied, rep.Errors)
	}
	// A suggested question waits for approval.
	rep = importCatalog(t, false, file(`{"prompt": "New?", "options": ["a", "b"], "correct_options": [1], "status": "suggested"}`))
	if !rep.Applied {
		t.Fatalf("errors=%q", rep.Errors)
	}
	var suggested []api.Question
	must(t, http.StatusOK, "GET", "/questions?status=suggested", nil, &suggested)
	if len(suggested) != 1 || suggested[0].Prompt != "New?" {
		t.Errorf("suggested = %+v, want New?", suggested)
	}
}
