package httpapi_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	api "github.com/kobajs/study-app/backend/internal/httpapi"
)

// createLeveledQuestion creates an active question; any other status is set
// with a PATCH, since hand-written questions start active.
func createLeveledQuestion(t *testing.T, conceptID int64, level, status string) api.Question {
	t.Helper()
	var q api.Question
	must(t, http.StatusCreated, "POST", fmt.Sprintf("/concepts/%d/questions", conceptID), map[string]any{
		"level": level, "format": "single", "prompt": level + "?",
		"options": []string{"a", "b"}, "correct_options": []int{0},
	}, &q)
	if status != "active" {
		must(t, http.StatusOK, "PATCH", fmt.Sprintf("/questions/%d", q.Id), map[string]any{"status": status}, &q)
	}
	return q
}

func setMastery(t *testing.T, conceptID int64, stage, due string) {
	t.Helper()
	exec(t, `INSERT INTO concept_mastery (user_id, concept_id, stage, due, reps, stability, difficulty, fsrs_state, last_review)
	         VALUES ('local', $1, $2, now() + $3::interval, 1, 1, 5, 2, now() - interval '1 day')`, conceptID, stage, due)
}

func reviewQueue(t *testing.T) api.ReviewQueue {
	t.Helper()
	r := call(t, "GET", "/reviews/queue", nil)
	if r.Status != http.StatusOK {
		t.Fatalf("GET /reviews/queue: %d %s", r.Status, r.Body)
	}
	if strings.Contains(string(r.Body), "correct_options") {
		t.Fatalf("the queue leaks the answer key: %s", r.Body)
	}
	var q api.ReviewQueue
	r.decode(t, &q)
	return q
}

func TestReviewQueue(t *testing.T) {
	setup(t)
	area := createArea(t, "Distributed")
	concept := func(name string) int64 { return createConcept(t, area.Id, name).Id }

	learning, firm := concept("Learning"), concept("Firm")
	future, noQuestion, done := concept("Future"), concept("No question"), concept("Done")

	learningRecall := createLeveledQuestion(t, learning, "recall", "active")
	createLeveledQuestion(t, learning, "tradeoff", "active")
	createLeveledQuestion(t, firm, "recall", "active")
	firmTradeoff := createLeveledQuestion(t, firm, "tradeoff", "active")
	createLeveledQuestion(t, future, "recall", "active")
	createLeveledQuestion(t, noQuestion, "recall", "suggested")
	createLeveledQuestion(t, done, "recall", "active")

	setMastery(t, learning, "learning", "-1 hour")
	setMastery(t, firm, "firm", "-1 day")
	setMastery(t, future, "learning", "1 day")
	setMastery(t, noQuestion, "learning", "-1 hour")
	setMastery(t, done, "done", "-1 hour")

	q := reviewQueue(t)
	got := map[int64]int64{} // concept → question
	for _, it := range q.Items {
		got[it.Concept.Id] = it.Question.Id
	}
	want := map[int64]int64{learning: learningRecall.Id, firm: firmTradeoff.Id}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("queue concept→question = %v, want %v (level follows the stage)", got, want)
	}

	// Reloading resumes the same session with the same order.
	again := reviewQueue(t)
	if again.SessionId != q.SessionId || fmt.Sprint(again.Items) != fmt.Sprint(q.Items) {
		t.Errorf("reload changed the queue: %+v vs %+v", again, q)
	}

	// Answered concepts leave the queue of that session.
	expectStatus(t, http.StatusCreated, "POST", "/attempts", map[string]any{
		"question_id": learningRecall.Id, "session_id": q.SessionId, "context": "review", "selected": []int{0},
	})
	after := reviewQueue(t)
	if after.SessionId != q.SessionId || len(after.Items) != 1 || after.Items[0].Concept.Id != firm {
		t.Errorf("after answering: %+v", after)
	}

	// An idle session is not resumed.
	exec(t, `UPDATE study_sessions SET started_at = now() - interval '3 hours' WHERE id = $1`, q.SessionId)
	exec(t, `UPDATE attempts SET created_at = now() - interval '2 hours' WHERE session_id = $1`, q.SessionId)
	if fresh := reviewQueue(t); fresh.SessionId == q.SessionId {
		t.Errorf("an idle session was resumed")
	}
}
