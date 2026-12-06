package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	api "github.com/kobajs/study-app/backend/internal/httpapi"
)

func createResource(t *testing.T, title, kind string, minutes int) api.Resource {
	t.Helper()
	var r api.Resource
	must(t, http.StatusCreated, "POST", "/resources", map[string]any{"title": title, "kind": kind, "minutes": minutes}, &r)
	return r
}

func link(t *testing.T, conceptID, resourceID int64) {
	t.Helper()
	expectStatus(t, http.StatusCreated, "POST", fmt.Sprintf("/concepts/%d/resources", conceptID),
		map[string]any{"resource_id": resourceID, "is_primary": true})
}

func addEdge(t *testing.T, conceptID, prereqID int64, kind string) {
	t.Helper()
	expectStatus(t, http.StatusCreated, "POST", fmt.Sprintf("/concepts/%d/edges", conceptID),
		map[string]any{"prereq_id": prereqID, "kind": kind})
}

func pick(t *testing.T, body map[string]any) api.LessonPickResult {
	t.Helper()
	var res api.LessonPickResult
	must(t, http.StatusOK, "POST", "/lessons/pick", body, &res)
	return res
}

func stageOf(t *testing.T, id int64) api.Stage {
	t.Helper()
	var c api.ConceptDetail
	must(t, http.StatusOK, "GET", fmt.Sprintf("/concepts/%d", id), nil, &c)
	return c.Stage
}

func exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := tdb.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func TestPickLessonOutcomes(t *testing.T) {
	setup(t)

	if res := pick(t, map[string]any{"category": "video"}); res.Outcome != api.LessonPickResultOutcomeNothing {
		t.Fatalf("empty catalog: outcome %s, want nothing", res.Outcome)
	}

	area := createArea(t, "Distributed")
	repl := createConcept(t, area.Id, "Replication")
	consensus := createConcept(t, area.Id, "Consensus")
	addEdge(t, consensus.Id, repl.Id, "hard")

	talk := createResource(t, "Replication talk", "video", 30)
	chapter := createResource(t, "DDIA ch. 5", "reading", 10)
	paxos := createResource(t, "Paxos video", "video", 5)
	link(t, repl.Id, talk.Id)
	link(t, repl.Id, chapter.Id)
	link(t, consensus.Id, paxos.Id) // locked: must never be picked

	// The 30-min video does not fit in 20 min (+20% = 24), the locked
	// concept's 5-min video is not pickable, so suggest the reading.
	res := pick(t, map[string]any{"category": "video", "minutes": 20})
	if res.Outcome != api.LessonPickResultOutcomeSuggestCategories || res.Alternatives == nil ||
		len(*res.Alternatives) != 1 || (*res.Alternatives)[0].Category != api.CategoryReading {
		t.Fatalf("suggest: %+v", res)
	}

	res = pick(t, map[string]any{"category": "video", "minutes": 25})
	if res.Outcome != api.LessonPickResultOutcomeLesson || res.Lesson == nil {
		t.Fatalf("pick: %+v", res)
	}
	l := res.Lesson
	if l.Concept.Id != repl.Id || l.Resource.Resource.Id != talk.Id || l.Resource.Progress != api.ProgressInProgress {
		t.Errorf("lesson = %+v", l)
	}

	// Review gate: once the queue is over the limit, lessons are blocked.
	exec(t, `UPDATE settings SET value = '0' WHERE key = 'review_queue_limit'`)
	t.Cleanup(func() { exec(t, `UPDATE settings SET value = '50' WHERE key = 'review_queue_limit'`) })
	exec(t, `INSERT INTO concept_mastery (user_id, concept_id, stage, due) VALUES ('local', $1, 'learning', now() - interval '1 day')`, consensus.Id)
	if res := pick(t, map[string]any{"category": "video"}); res.Outcome == api.LessonPickResultOutcomeReviewFirst {
		t.Errorf("a due concept without questions cannot be reviewed, so it must not block lessons")
	}
	createQuestion(t, consensus.Id, 0)
	res = pick(t, map[string]any{"category": "video"})
	if res.Outcome != api.LessonPickResultOutcomeReviewFirst || res.ReviewQueueSize == nil || *res.ReviewQueueSize != 1 {
		t.Errorf("review gate: %+v", res)
	}
	// Under the limit, other categories are suggested before the review...
	exec(t, `UPDATE settings SET value = '50' WHERE key = 'review_queue_limit'`)
	if res := pick(t, map[string]any{"category": "practice"}); res.Outcome != api.LessonPickResultOutcomeSuggestCategories {
		t.Errorf("suggest categories before review: %+v", res)
	}
	// ...and the review is suggested once nothing else is left.
	expectStatus(t, http.StatusNoContent, "DELETE", fmt.Sprintf("/resources/%d", talk.Id), nil)
	expectStatus(t, http.StatusNoContent, "DELETE", fmt.Sprintf("/resources/%d", chapter.Id), nil)
	if res := pick(t, map[string]any{"category": "practice"}); res.Outcome != api.LessonPickResultOutcomeSuggestReview ||
		res.ReviewQueueSize == nil || *res.ReviewQueueSize != 1 {
		t.Errorf("suggest review: %+v", res)
	}
}

func TestCompleteLesson(t *testing.T) {
	setup(t)
	area := createArea(t, "Distributed")
	repl := createConcept(t, area.Id, "Replication")
	consensus := createConcept(t, area.Id, "Consensus")
	addEdge(t, consensus.Id, repl.Id, "soft")
	link(t, repl.Id, createResource(t, "Replication talk", "video", 30).Id)
	link(t, consensus.Id, createResource(t, "Raft paper", "reading", 40).Id)

	// Without questions, completing the lesson moves the concept to learning.
	l := pick(t, map[string]any{"category": "video"}).Lesson
	var done api.LessonCompleteResult
	must(t, http.StatusOK, "POST", fmt.Sprintf("/lessons/%d/complete", l.Id), nil, &done)
	if len(done.Questions) != 0 {
		t.Errorf("questions = %+v, want none", done.Questions)
	}
	if s := stageOf(t, repl.Id); s != api.StageLearning {
		t.Errorf("replication stage = %s, want learning", s)
	}
	// soft dependency: the lesson alone unlocks Consensus.
	if s := stageOf(t, consensus.Id); s != api.StageAvailable {
		t.Errorf("consensus stage = %s, want available", s)
	}
	expectStatus(t, http.StatusConflict, "POST", fmt.Sprintf("/lessons/%d/complete", l.Id), nil)
	expectStatus(t, http.StatusNotFound, "POST", "/lessons/9999/complete", nil)
	// The finished resource is never picked again.
	if res := pick(t, map[string]any{"category": "video"}); res.Outcome == api.LessonPickResultOutcomeLesson {
		t.Errorf("finished video picked again: %+v", res.Lesson)
	}

	// With questions, completing returns them without the answer key and
	// already moves the concept to learning, so skipping the quiz does not
	// strand it.
	for _, prompt := range []string{"Q1", "Q2", "Q3"} {
		expectStatus(t, http.StatusCreated, "POST", fmt.Sprintf("/concepts/%d/questions", consensus.Id), map[string]any{
			"level": "recall", "format": "single", "prompt": prompt,
			"options": []string{"a", "b"}, "correct_options": []int{1},
		})
	}
	l = pick(t, map[string]any{"category": "reading"}).Lesson
	r := call(t, "POST", fmt.Sprintf("/lessons/%d/complete", l.Id), nil)
	if r.Status != http.StatusOK {
		t.Fatalf("complete: %d %s", r.Status, r.Body)
	}
	if strings.Contains(string(r.Body), "correct_options") {
		t.Errorf("post-lesson questions leak the answer key: %s", r.Body)
	}
	r.decode(t, &done)
	if len(done.Questions) != 2 {
		t.Errorf("got %d questions, want 2", len(done.Questions))
	}
	if s := stageOf(t, consensus.Id); s != api.StageLearning {
		t.Errorf("consensus stage = %s, want learning even before the quiz is answered", s)
	}
}

func TestSkipLesson(t *testing.T) {
	setup(t)
	area := createArea(t, "Distributed")
	repl := createConcept(t, area.Id, "Replication")
	talk := createResource(t, "Replication talk", "video", 30)
	link(t, repl.Id, talk.Id)

	progress := func() api.Progress {
		t.Helper()
		var c api.ConceptDetail
		must(t, http.StatusOK, "GET", fmt.Sprintf("/concepts/%d", repl.Id), nil, &c)
		return c.Resources[0].Progress
	}

	// Skipping a fresh pick restores not_started, so it gets no in-progress bonus.
	l := pick(t, map[string]any{"category": "video"}).Lesson
	expectStatus(t, http.StatusNoContent, "POST", fmt.Sprintf("/lessons/%d/skip", l.Id), nil)
	if p := progress(); p != api.ProgressNotStarted {
		t.Errorf("progress after skip = %s, want not_started", p)
	}
	expectStatus(t, http.StatusNotFound, "POST", fmt.Sprintf("/lessons/%d/skip", l.Id), nil)

	// A resource left in progress by an earlier, unfinished lesson stays so.
	pick(t, map[string]any{"category": "video"})
	l = pick(t, map[string]any{"category": "video"}).Lesson
	expectStatus(t, http.StatusNoContent, "POST", fmt.Sprintf("/lessons/%d/skip", l.Id), nil)
	if p := progress(); p != api.ProgressInProgress {
		t.Errorf("progress after skipping a resumed lesson = %s, want in_progress", p)
	}

	// Completed lessons cannot be skipped; review sessions are not lessons.
	l = pick(t, map[string]any{"category": "video"}).Lesson
	expectStatus(t, http.StatusOK, "POST", fmt.Sprintf("/lessons/%d/complete", l.Id), nil)
	expectStatus(t, http.StatusConflict, "POST", fmt.Sprintf("/lessons/%d/skip", l.Id), nil)
	expectStatus(t, http.StatusNotFound, "POST", fmt.Sprintf("/lessons/%d/skip", reviewSession(t)), nil)
}
