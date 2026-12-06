package httpapi_test

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	api "github.com/kobajs/study-app/backend/internal/httpapi"
)

func createQuestion(t *testing.T, conceptID int64, correct int) api.Question {
	t.Helper()
	var q api.Question
	must(t, http.StatusCreated, "POST", fmt.Sprintf("/concepts/%d/questions", conceptID), map[string]any{
		"level": "recall", "format": "single", "prompt": "Why?",
		"options": []string{"wrong", "right", "also wrong"}, "correct_options": []int{correct},
		"explanation": "because",
	}, &q)
	return q
}

func answer(t *testing.T, questionID, sessionID int64, ctx string, selected ...int) resp {
	t.Helper()
	if selected == nil {
		selected = []int{}
	}
	return call(t, "POST", "/attempts", map[string]any{
		"question_id": questionID, "session_id": sessionID, "context": ctx, "selected": selected,
	})
}

func reviewSession(t *testing.T) int64 {
	t.Helper()
	var id int64
	if err := tdb.Pool.QueryRow(context.Background(), `INSERT INTO study_sessions (user_id, mode) VALUES ('local', 'review') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// learnedLesson sets up a concept with one question and a lesson for it.
func learnedLesson(t *testing.T) (concept api.Concept, q api.Question, lessonID int64) {
	t.Helper()
	area := createArea(t, "Distributed")
	concept = createConcept(t, area.Id, "Replication")
	link(t, concept.Id, createResource(t, "Replication talk", "video", 30).Id)
	q = createQuestion(t, concept.Id, 1)
	lessonID = pick(t, map[string]any{"category": "video"}).Lesson.Id
	return concept, q, lessonID
}

func TestPostLessonAttempts(t *testing.T) {
	setup(t)
	concept, q, lessonID := learnedLesson(t)

	if r := answer(t, q.Id, lessonID, "post_lesson", 1); r.Status != http.StatusConflict {
		t.Errorf("answer before completing: %d, want 409", r.Status)
	}
	expectStatus(t, http.StatusOK, "POST", fmt.Sprintf("/lessons/%d/complete", lessonID), nil)

	// Wrong: graded, answer key revealed, and the concept still enters
	// learning (rated Again) so it is not stranded.
	var res api.AttemptResult
	r := answer(t, q.Id, lessonID, "post_lesson", 0)
	if r.Status != http.StatusCreated {
		t.Fatalf("wrong answer: %d %s", r.Status, r.Body)
	}
	r.decode(t, &res)
	if res.Correct || res.Score != 0 || len(res.CorrectOptions) != 1 || res.CorrectOptions[0] != 1 ||
		res.Explanation.MustGet() != "because" || res.Concept.Stage != api.StageLearning || !res.Concept.Due.IsSpecified() {
		t.Fatalf("wrong answer result = %+v", res)
	}
	due := res.Concept.Due.MustGet()

	// Answering right afterwards does not reschedule.
	answer(t, q.Id, lessonID, "post_lesson", 1).decode(t, &res)
	if !res.Correct || !res.Concept.Due.MustGet().Equal(due) {
		t.Fatalf("right answer after wrong = %+v", res)
	}

	// A question about another concept is rejected for this lesson.
	other := createConcept(t, concept.AreaId, "Consensus")
	otherQ := createQuestion(t, other.Id, 0)
	if r := answer(t, otherQ.Id, lessonID, "post_lesson", 0); r.Status != http.StatusBadRequest {
		t.Errorf("question from another concept: %d, want 400", r.Status)
	}
	// A review attempt cannot use a lesson session.
	if r := answer(t, q.Id, lessonID, "review", 1); r.Status != http.StatusBadRequest {
		t.Errorf("review context on a lesson session: %d, want 400", r.Status)
	}
}

func TestPostLessonRatingSetsFirstInterval(t *testing.T) {
	setup(t)
	area := createArea(t, "Distributed")
	dueAfter := func(name string, selected int) time.Time {
		c := createConcept(t, area.Id, name)
		link(t, c.Id, createResource(t, name+" talk", "video", 10).Id)
		q := createQuestion(t, c.Id, 1)
		l := pick(t, map[string]any{"category": "video"}).Lesson
		expectStatus(t, http.StatusOK, "POST", fmt.Sprintf("/lessons/%d/complete", l.Id), nil)
		var res api.AttemptResult
		answer(t, q.Id, l.Id, "post_lesson", selected).decode(t, &res)
		return res.Concept.Due.MustGet()
	}
	wrong := dueAfter("Wrong first", 0)
	right := dueAfter("Right first", 1)
	if !right.After(wrong) {
		t.Errorf("a right first answer should be due later than a wrong one: right=%v wrong=%v", right, wrong)
	}
}

func TestReviewAttempts(t *testing.T) {
	setup(t)
	concept, q, lessonID := learnedLesson(t)
	session := reviewSession(t)

	// Not learned yet: nothing to review.
	if r := answer(t, q.Id, session, "review", 1); r.Status != http.StatusConflict {
		t.Errorf("review before learning: %d, want 409", r.Status)
	}

	expectStatus(t, http.StatusOK, "POST", fmt.Sprintf("/lessons/%d/complete", lessonID), nil)
	expectStatus(t, http.StatusCreated, "POST", "/attempts", map[string]any{
		"question_id": q.Id, "session_id": lessonID, "context": "post_lesson", "selected": []int{1},
	})

	// Not due yet: a review answer would reschedule it early.
	if r := answer(t, q.Id, session, "review", 1); r.Status != http.StatusConflict {
		t.Errorf("review before due: %d, want 409", r.Status)
	}
	exec(t, `UPDATE concept_mastery SET due = now() - interval '1 minute' WHERE concept_id = $1`, concept.Id)

	var res api.AttemptResult
	answer(t, q.Id, session, "review", 1).decode(t, &res)
	if !res.Correct || res.Concept.Stage != api.StageLearning {
		t.Errorf("review = %+v", res)
	}
	var reps int
	if err := tdb.Pool.QueryRow(context.Background(), `SELECT reps FROM concept_mastery WHERE concept_id = $1`, concept.Id).Scan(&reps); err != nil {
		t.Fatal(err)
	}
	if reps != 2 {
		t.Errorf("reps = %d, want 2 (lesson + review)", reps)
	}
	// One answer per concept per review session.
	if r := answer(t, q.Id, session, "review", 1); r.Status != http.StatusConflict {
		t.Errorf("second review answer in the same session: %d, want 409", r.Status)
	}
	// Done concepts are not reviewed, even when due.
	exec(t, `UPDATE concept_mastery SET stage = 'done', due = now() - interval '1 minute' WHERE concept_id = $1`, concept.Id)
	if r := answer(t, q.Id, reviewSession(t), "review", 1); r.Status != http.StatusConflict {
		t.Errorf("review of a done concept: %d, want 409", r.Status)
	}
}

func TestAttemptValidation(t *testing.T) {
	setup(t)
	_, q, lessonID := learnedLesson(t)
	expectStatus(t, http.StatusOK, "POST", fmt.Sprintf("/lessons/%d/complete", lessonID), nil)

	cases := []struct {
		name     string
		question int64
		session  int64
		selected []int
		want     int
	}{
		{"two picks on single", q.Id, lessonID, []int{0, 1}, http.StatusBadRequest},
		{"out of range", q.Id, lessonID, []int{7}, http.StatusBadRequest},
		{"no picks", q.Id, lessonID, nil, http.StatusBadRequest},
		{"unknown question", 9999, lessonID, []int{0}, http.StatusNotFound},
		{"unknown session", q.Id, 9999, []int{0}, http.StatusNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if r := answer(t, c.question, c.session, "post_lesson", c.selected...); r.Status != c.want {
				t.Errorf("status %d, want %d; %s", r.Status, c.want, r.Body)
			}
		})
	}

	// Suggested (unapproved) questions cannot be answered.
	exec(t, `UPDATE questions SET status = 'suggested' WHERE id = $1`, q.Id)
	if r := answer(t, q.Id, lessonID, "post_lesson", 1); r.Status != http.StatusBadRequest {
		t.Errorf("suggested question: %d, want 400", r.Status)
	}
}
