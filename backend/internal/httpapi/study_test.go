package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"

	api "github.com/kobajs/study-app/backend/internal/httpapi"
)

func studySummary(t *testing.T) api.StudySummary {
	t.Helper()
	var s api.StudySummary
	must(t, http.StatusOK, "GET", "/study/summary", nil, &s)
	return s
}

func pickConcept(t *testing.T, body map[string]any) api.ConceptPickResult {
	t.Helper()
	var res api.ConceptPickResult
	must(t, http.StatusOK, "POST", "/concepts:pick", body, &res)
	return res
}

func startLesson(t *testing.T, conceptID, resourceID int64) api.Lesson {
	t.Helper()
	var l api.Lesson
	must(t, http.StatusCreated, "POST", "/lessons", map[string]any{"concept_id": conceptID, "resource_id": resourceID}, &l)
	return l
}

func resourceIDs(res api.ConceptPickResult) []int64 {
	if res.Resources == nil {
		return nil
	}
	out := make([]int64, len(*res.Resources))
	for i, r := range *res.Resources {
		out[i] = r.Resource.Id
	}
	return out
}

func TestStudySummary(t *testing.T) {
	setup(t)
	if s := studySummary(t); s.Learn != 0 || s.Practice != 0 || s.Review != 0 || s.ReviewQueueLimit != 50 || s.NextReviewAt.IsSpecified() {
		t.Fatalf("empty catalog: %+v", s)
	}

	area := createArea(t, "Distributed")
	repl := createConcept(t, area.Id, "Replication")
	consensus := createConcept(t, area.Id, "Consensus")
	locked := createConcept(t, area.Id, "Paxos")
	addEdge(t, locked.Id, consensus.Id, "hard")
	talk := createResource(t, "Replication talk", "video", 30)
	lab := createResource(t, "Replication lab", "practice", 60)
	link(t, repl.Id, talk.Id)
	link(t, repl.Id, lab.Id)
	link(t, consensus.Id, createResource(t, "Raft paper", "reading", 40).Id)
	link(t, locked.Id, createResource(t, "Paxos lab", "practice", 60).Id)

	// Counts are concepts: Replication's two resources count once.
	if s := studySummary(t); s.Learn != 2 || s.Practice != 1 {
		t.Errorf("before lessons: learn %d practice %d, want 2 and 1", s.Learn, s.Practice)
	}

	// Learning Replication takes it out of Learn but its practice remains.
	l := startLesson(t, repl.Id, talk.Id)
	expectStatus(t, http.StatusOK, "POST", fmt.Sprintf("/lessons/%d/complete", l.Id), nil)
	s := studySummary(t)
	if s.Learn != 1 || s.Practice != 1 || s.Review != 0 {
		t.Errorf("after the video: %+v, want learn 1, practice 1, review 0", s)
	}
	if s.NextReviewAt.IsSpecified() {
		t.Errorf("a concept without questions cannot be reviewed, so it has no next review: %+v", s)
	}

	createQuestion(t, repl.Id, 0)
	if s := studySummary(t); !s.NextReviewAt.IsSpecified() {
		t.Errorf("next review missing: %+v", s)
	}
	exec(t, `UPDATE concept_mastery SET due = now() - interval '1 minute' WHERE concept_id = $1`, repl.Id)
	if s := studySummary(t); s.Review != 1 || s.NextReviewAt.IsSpecified() {
		t.Errorf("due now: %+v, want review 1 and no next review", s)
	}
}

func TestPickConcept(t *testing.T) {
	setup(t)
	if res := pickConcept(t, map[string]any{"mode": "learn"}); res.Outcome != api.ConceptPickResultOutcomeNothing {
		t.Fatalf("empty catalog: %+v", res)
	}
	expectStatus(t, http.StatusBadRequest, "POST", "/concepts:pick", map[string]any{"mode": "marathon"})

	area := createArea(t, "Distributed")
	repl := createConcept(t, area.Id, "Replication")
	consensus := createConcept(t, area.Id, "Consensus")
	addEdge(t, consensus.Id, repl.Id, "soft") // Replication unlocks Consensus, so it scores higher
	lab := createResource(t, "Replication lab", "practice", 60)
	chapter := createResource(t, "DDIA ch. 5", "reading", 40)
	talk := createResource(t, "Replication talk", "video", 30)
	raft := createResource(t, "Raft paper", "reading", 40)
	link(t, repl.Id, lab.Id)
	link(t, repl.Id, chapter.Id)
	link(t, repl.Id, talk.Id)

	// Every unfinished primary resource, video first and practice last.
	res := pickConcept(t, map[string]any{"mode": "learn"})
	if res.Outcome != api.ConceptPickResultOutcomeConcept || res.Concept == nil || res.Concept.Id != repl.Id {
		t.Fatalf("learn: %+v", res)
	}
	if got := resourceIDs(res); len(got) != 3 || got[0] != talk.Id || got[1] != chapter.Id || got[2] != lab.Id {
		t.Errorf("resources = %v, want video, reading, practice", got)
	}
	// Picking writes nothing.
	var detail api.ConceptDetail
	must(t, http.StatusOK, "GET", fmt.Sprintf("/concepts/%d", repl.Id), nil, &detail)
	for _, r := range detail.Resources {
		if r.Progress != api.ProgressNotStarted {
			t.Errorf("pick changed %s to %s", r.Resource.Title, r.Progress)
		}
	}

	// "Something else" with only one concept starts over with it.
	if res := pickConcept(t, map[string]any{"mode": "learn", "exclude": []int64{repl.Id}}); res.Concept == nil || res.Concept.Id != repl.Id {
		t.Errorf("exclude the only concept: %+v", res)
	}

	// Practice after the reading: Replication is learned, so Learn moves on
	// to Consensus and Practice offers only the lab.
	l := startLesson(t, repl.Id, chapter.Id)
	expectStatus(t, http.StatusOK, "POST", fmt.Sprintf("/lessons/%d/complete", l.Id), nil)
	link(t, consensus.Id, raft.Id)
	if res := pickConcept(t, map[string]any{"mode": "learn"}); res.Concept == nil || res.Concept.Id != consensus.Id {
		t.Errorf("learn after the reading: %+v, want Consensus", res)
	}
	res = pickConcept(t, map[string]any{"mode": "practice"})
	if res.Concept == nil || res.Concept.Id != repl.Id {
		t.Fatalf("practice: %+v, want Replication", res)
	}
	if got := resourceIDs(res); len(got) != 1 || got[0] != lab.Id {
		t.Errorf("practice resources = %v, want only the lab", got)
	}

	// Review gate.
	exec(t, `UPDATE settings SET value = '0' WHERE key = 'review_queue_limit'`)
	t.Cleanup(func() { exec(t, `UPDATE settings SET value = '50' WHERE key = 'review_queue_limit'`) })
	createQuestion(t, repl.Id, 0)
	exec(t, `UPDATE concept_mastery SET due = now() - interval '1 minute' WHERE concept_id = $1`, repl.Id)
	res = pickConcept(t, map[string]any{"mode": "practice"})
	if res.Outcome != api.ConceptPickResultOutcomeReviewFirst || res.ReviewQueueSize == nil || *res.ReviewQueueSize != 1 {
		t.Errorf("review gate: %+v", res)
	}
	expectStatus(t, http.StatusConflict, "POST", "/lessons", map[string]any{"concept_id": repl.Id, "resource_id": lab.Id})
}

func TestStartLesson(t *testing.T) {
	setup(t)
	area := createArea(t, "Distributed")
	repl := createConcept(t, area.Id, "Replication")
	paxos := createConcept(t, area.Id, "Paxos")
	addEdge(t, paxos.Id, repl.Id, "hard")
	talk := createResource(t, "Replication talk", "video", 30)
	chapter := createResource(t, "DDIA ch. 5", "reading", 40)
	lab := createResource(t, "Replication lab", "practice", 60)
	extra := createResource(t, "Extra notes", "reading", 10)
	paxosVideo := createResource(t, "Paxos video", "video", 20)
	link(t, repl.Id, talk.Id)
	link(t, repl.Id, chapter.Id)
	link(t, repl.Id, lab.Id)
	link(t, paxos.Id, paxosVideo.Id)
	expectStatus(t, http.StatusCreated, "POST", fmt.Sprintf("/concepts/%d/resources", repl.Id),
		map[string]any{"resource_id": extra.Id, "is_primary": false})

	start := func(conceptID, resourceID int64) resp {
		return call(t, "POST", "/lessons", map[string]any{"concept_id": conceptID, "resource_id": resourceID})
	}
	for name, c := range map[string]struct {
		concept, resource int64
		want              int
	}{
		"unknown concept": {9999, talk.Id, http.StatusNotFound},
		"not linked":      {repl.Id, paxosVideo.Id, http.StatusNotFound},
		"not primary":     {repl.Id, extra.Id, http.StatusConflict},
		"locked concept":  {paxos.Id, paxosVideo.Id, http.StatusConflict},
	} {
		if r := start(c.concept, c.resource); r.Status != c.want {
			t.Errorf("%s: %d, want %d; %s", name, r.Status, c.want, r.Body)
		}
	}

	l := startLesson(t, repl.Id, talk.Id)
	if l.Concept.Id != repl.Id || l.Resource.Resource.Id != talk.Id || l.Resource.Progress != api.ProgressInProgress {
		t.Errorf("lesson = %+v", l)
	}
	createQuestion(t, repl.Id, 0)
	var done api.LessonCompleteResult
	must(t, http.StatusOK, "POST", fmt.Sprintf("/lessons/%d/complete", l.Id), nil, &done)
	if done.FollowUp == nil || *done.FollowUp || len(done.Questions) != 1 {
		t.Errorf("first lesson: follow_up %v, %d questions; want false and 1", done.FollowUp, len(done.Questions))
	}

	// Once learned, only the practice can be started, and finishing it is a
	// follow-up: no questions, and the schedule does not change.
	if r := start(repl.Id, talk.Id); r.Status != http.StatusConflict {
		t.Errorf("done resource: %d, want 409", r.Status)
	}
	if r := start(repl.Id, chapter.Id); r.Status != http.StatusConflict {
		t.Errorf("reading of a learned concept: %d, want 409", r.Status)
	}
	var before api.ConceptDetail
	must(t, http.StatusOK, "GET", fmt.Sprintf("/concepts/%d", repl.Id), nil, &before)
	l = startLesson(t, repl.Id, lab.Id)
	must(t, http.StatusOK, "POST", fmt.Sprintf("/lessons/%d/complete", l.Id), nil, &done)
	if done.FollowUp == nil || !*done.FollowUp || len(done.Questions) != 0 {
		t.Errorf("practice follow-up: follow_up %v, %d questions; want true and 0", done.FollowUp, len(done.Questions))
	}
	var after api.ConceptDetail
	must(t, http.StatusOK, "GET", fmt.Sprintf("/concepts/%d", repl.Id), nil, &after)
	if after.Stage != before.Stage || after.Due.MustGet() != before.Due.MustGet() {
		t.Errorf("follow-up rescheduled the concept: %s %v → %s %v", before.Stage, before.Due, after.Stage, after.Due)
	}
}
