package httpapi_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/kobajs/study-app/backend/internal/ai"
	"github.com/kobajs/study-app/backend/internal/auth"
	api "github.com/kobajs/study-app/backend/internal/httpapi"
)

// authServer starts an API with a fake verifier: "Bearer <name>" signs in
// as user <name> with the address <name>@example.com, "Bearer unverified"
// is a valid token with an unverified address, anything else is invalid.
// The real verifier is unit-tested in internal/auth.
func authServer(t *testing.T) string {
	t.Helper()
	verify := func(h string) (auth.User, error) {
		name, ok := strings.CutPrefix(h, "Bearer ")
		switch {
		case !ok || name == "" || name == "expired":
			return auth.User{}, auth.ErrUnauthenticated
		case name == "unverified":
			return auth.User{}, &auth.ForbiddenError{Msg: "unverified@example.com is not verified by Google"}
		}
		return auth.User{ID: name, Email: name + "@example.com"}, nil
	}
	h, err := api.NewServer(tdb.Pool, api.WithAuth(verify), api.WithGenerator(fakeAI)).Handler()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

// as calls the API at base as the user named token ("" sends no token).
func as(t *testing.T, base, token, method, path string, body any) (resp, http.Header) {
	t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		buf, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(buf)
	}
	req, err := http.NewRequest(method, base+api.BasePath+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return resp{res.StatusCode, b}, res.Header
}

// asMust calls as the user and requires the status; decodes into out when set.
func asMust(t *testing.T, base, token string, want int, method, path string, body, out any) {
	t.Helper()
	r, _ := as(t, base, token, method, path, body)
	if r.Status != want {
		t.Fatalf("%s %s as %s: status %d, want %d; body: %s", method, path, token, r.Status, want, r.Body)
	}
	if out != nil {
		r.decode(t, out)
	}
}

func message(t *testing.T, r resp) string {
	t.Helper()
	var p api.Problem
	r.decode(t, &p)
	return p.Message
}

// promoteAdmin signs in as "admin" and promotes it by hand, as the README
// does for the first admin: there is no route that makes an admin.
func promoteAdmin(t *testing.T, base string) {
	t.Helper()
	asMust(t, base, "admin", http.StatusOK, "GET", "/me", nil, nil)
	if _, err := tdb.Pool.Exec(t.Context(), `UPDATE users SET role = 'admin', status = 'active' WHERE id = 'admin'`); err != nil {
		t.Fatal(err)
	}
}

// activate signs name in and, after promoting the admin, the admin activates name.
func activate(t *testing.T, base, name string) {
	t.Helper()
	promoteAdmin(t, base)
	asMust(t, base, name, http.StatusOK, "GET", "/me", nil, nil)
	asMust(t, base, "admin", http.StatusOK, "PATCH", "/admin/users/"+name, map[string]any{"status": "active"}, nil)
}

func TestAuthAndActivation(t *testing.T) {
	setup(t)
	base := authServer(t)

	if r, _ := as(t, base, "", "GET", "/health", nil); r.Status != http.StatusOK {
		t.Errorf("health without token: %d, want 200", r.Status)
	}
	r, hdr := as(t, base, "", "GET", "/areas", nil)
	if r.Status != http.StatusUnauthorized || hdr.Get("WWW-Authenticate") != "Bearer" {
		t.Errorf("areas without token: %d %q, want 401 with WWW-Authenticate", r.Status, hdr.Get("WWW-Authenticate"))
	}
	if r, _ := as(t, base, "expired", "GET", "/me", nil); r.Status != http.StatusUnauthorized {
		t.Errorf("me with a bad token: %d, want 401", r.Status)
	}
	if r, _ := as(t, base, "unverified", "GET", "/me", nil); r.Status != http.StatusForbidden {
		t.Errorf("me with an unverified address: %d, want 403", r.Status)
	}
	if r, _ := as(t, base, "", "GET", "/no-such-route", nil); r.Status != http.StatusNotFound {
		t.Errorf("unknown route: %d, want 404", r.Status)
	}

	// Every first sign-in is a pending member, the admin's too, until promoted by hand.
	var me api.User
	asMust(t, base, "admin", http.StatusOK, "GET", "/me", nil, &me)
	if me.Id != "admin" || me.Email != "admin@example.com" || me.Role != api.UserRoleMember || me.Status != api.UserStatusPending {
		t.Errorf("admin before promotion: %+v", me)
	}
	promoteAdmin(t, base)
	asMust(t, base, "admin", http.StatusOK, "GET", "/me", nil, &me)
	if me.Role != api.UserRoleAdmin || me.Status != api.UserStatusActive {
		t.Errorf("admin after promotion: %+v", me)
	}
	// The user's first track was created with the row, so areas have one.
	asMust(t, base, "admin", http.StatusCreated, "POST", "/areas", map[string]any{"name": "Algorithms"}, nil)

	// Anyone else waits for access: only GET /me answers.
	asMust(t, base, "alice", http.StatusOK, "GET", "/me", nil, &me)
	if me.Role != api.UserRoleMember || me.Status != api.UserStatusPending {
		t.Errorf("alice: %+v", me)
	}
	r, _ = as(t, base, "alice", "GET", "/areas", nil)
	if r.Status != http.StatusForbidden || message(t, r) != "alice@example.com is waiting for access" {
		t.Errorf("pending alice on /areas: %d %s", r.Status, r.Body)
	}
	if r, _ := as(t, base, "alice", "GET", "/admin/users", nil); r.Status != http.StatusForbidden {
		t.Errorf("pending alice on /admin/users: %d, want 403", r.Status)
	}

	var users []api.User
	asMust(t, base, "admin", http.StatusOK, "GET", "/admin/users", nil, &users)
	var ids []string
	for _, u := range users {
		ids = append(ids, u.Id+":"+string(u.Status))
	}
	if got := strings.Join(ids, " "); got != "local:active admin:active alice:pending" {
		t.Errorf("users: %s", got)
	}

	asMust(t, base, "admin", http.StatusOK, "PATCH", "/admin/users/alice", map[string]any{"status": "active"}, &me)
	if me.Status != api.UserStatusActive {
		t.Errorf("activated alice: %+v", me)
	}
	var areas []api.Area
	asMust(t, base, "alice", http.StatusOK, "GET", "/areas", nil, &areas)
	if len(areas) != 0 {
		t.Errorf("alice sees the admin's areas: %+v", areas)
	}
	asMust(t, base, "alice", http.StatusCreated, "POST", "/areas", map[string]any{"name": "Algorithms"}, nil)

	// Members cannot manage users; nobody changes their own status.
	if r, _ := as(t, base, "alice", "GET", "/admin/users", nil); r.Status != http.StatusForbidden {
		t.Errorf("member alice on /admin/users: %d, want 403", r.Status)
	}
	if r, _ := as(t, base, "admin", "PATCH", "/admin/users/admin", map[string]any{"status": "disabled"}); r.Status != http.StatusConflict {
		t.Errorf("admin disabling themselves: %d, want 409", r.Status)
	}
	if r, _ := as(t, base, "admin", "PATCH", "/admin/users/nobody", map[string]any{"status": "active"}); r.Status != http.StatusNotFound {
		t.Errorf("unknown user: %d, want 404", r.Status)
	}
	if r, _ := as(t, base, "admin", "PATCH", "/admin/users/alice", map[string]any{"status": "pending"}); r.Status != http.StatusBadRequest {
		t.Errorf("back to pending: %d, want 400", r.Status)
	}

	asMust(t, base, "admin", http.StatusOK, "PATCH", "/admin/users/alice", map[string]any{"status": "disabled"}, nil)
	r, _ = as(t, base, "alice", "GET", "/areas", nil)
	if r.Status != http.StatusForbidden || message(t, r) != "alice@example.com has been disabled" {
		t.Errorf("disabled alice on /areas: %d %s", r.Status, r.Body)
	}
	asMust(t, base, "alice", http.StatusOK, "GET", "/me", nil, &me)
	if me.Status != api.UserStatusDisabled {
		t.Errorf("disabled alice: %+v", me)
	}
}

// The app sends several requests at once on load: the first ones all miss
// the user, and exactly one of them must create it with its track.
func TestFirstRequestsConcurrently(t *testing.T) {
	setup(t)
	base := authServer(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			req, _ := http.NewRequest(http.MethodGet, base+api.BasePath+"/me", nil)
			req.Header.Set("Authorization", "Bearer bob")
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Error(err)
				return
			}
			_ = res.Body.Close()
			if res.StatusCode != http.StatusOK {
				t.Errorf("status %d", res.StatusCode)
			}
		})
	}
	wg.Wait()
	var tracks int
	if err := tdb.Pool.QueryRow(t.Context(), `SELECT count(*) FROM tracks WHERE user_id = 'bob'`).Scan(&tracks); err != nil {
		t.Fatal(err)
	}
	if tracks != 1 {
		t.Errorf("bob has %d tracks, want 1", tracks)
	}
}

// aliceCatalog is what alice owns in the isolation test.
type aliceCatalog struct {
	area, concept, prereq, resource, question, lesson, review int64
}

// TestIsolation calls every route in the spec as bob with alice's ids:
// routes with an id of alice's answer 404, lists and summaries show none of
// her rows, and creating rows that reference her ids answers 404. A new
// route must be added to the table, so it cannot skip the check.
func TestIsolation(t *testing.T) {
	setup(t)
	base := authServer(t)
	activate(t, base, "alice")
	activate(t, base, "bob")

	alice := func(want int, method, path string, body, out any) {
		t.Helper()
		asMust(t, base, "alice", want, method, path, body, out)
	}
	var a aliceCatalog
	var area api.Area
	alice(http.StatusCreated, "POST", "/areas", map[string]any{"name": "Distributed"}, &area)
	a.area = area.Id
	var c api.Concept
	alice(http.StatusCreated, "POST", "/concepts", map[string]any{"area_id": a.area, "name": "Replication"}, &c)
	a.concept = c.Id
	alice(http.StatusCreated, "POST", "/concepts", map[string]any{"area_id": a.area, "name": "Alice-only consensus"}, &c)
	a.prereq = c.Id
	var res api.Resource
	alice(http.StatusCreated, "POST", "/resources", map[string]any{"title": "DDIA ch. 5", "kind": "reading", "url": "https://example.com/ddia"}, &res)
	a.resource = res.Id
	alice(http.StatusCreated, "POST", fmt.Sprintf("/concepts/%d/resources", a.concept), map[string]any{"resource_id": a.resource}, nil)
	alice(http.StatusCreated, "POST", fmt.Sprintf("/concepts/%d/edges", a.prereq), map[string]any{"prereq_id": a.concept, "kind": "soft"}, nil)
	var q api.Question
	alice(http.StatusCreated, "POST", fmt.Sprintf("/concepts/%d/questions", a.concept), map[string]any{
		"level": "recall", "format": "single", "prompt": "Why replicate?", "options": []string{"a", "b"}, "correct_options": []int{0},
	}, &q)
	a.question = q.Id
	var l api.Lesson
	alice(http.StatusCreated, "POST", "/lessons", map[string]any{"concept_id": a.concept, "resource_id": a.resource}, &l)
	a.lesson = l.Id
	var queue api.ReviewQueue
	alice(http.StatusOK, "GET", "/reviews/queue", nil, &queue)
	a.review = queue.SessionId

	// bob's own rows, to try linking them to alice's.
	bob := func(method, path string, body any) resp {
		t.Helper()
		r, _ := as(t, base, "bob", method, path, body)
		return r
	}
	var bobArea api.Area
	asMust(t, base, "bob", http.StatusCreated, "POST", "/areas", map[string]any{"name": "Distributed"}, &bobArea)
	var bobConcept api.Concept
	asMust(t, base, "bob", http.StatusCreated, "POST", "/concepts", map[string]any{"area_id": bobArea.Id, "name": "Replication"}, &bobConcept)
	var bobQueue api.ReviewQueue
	asMust(t, base, "bob", http.StatusOK, "GET", "/reviews/queue", nil, &bobQueue)

	notFound := func(r resp) error {
		if r.Status != http.StatusNotFound {
			return fmt.Errorf("status %d, want 404; body %s", r.Status, r.Body)
		}
		return nil
	}
	ok := func(r resp) error {
		if r.Status/100 != 2 {
			return fmt.Errorf("status %d; body %s", r.Status, r.Body)
		}
		return mentionsAlice(r, a)
	}
	forbidden := func(r resp) error {
		if r.Status != http.StatusForbidden {
			return fmt.Errorf("status %d, want 403; body %s", r.Status, r.Body)
		}
		return nil
	}
	id := func(n int64) string { return strconv.FormatInt(n, 10) }

	type check struct {
		params map[string]string // path parameters
		body   any
		want   func(resp) error
	}
	cases := map[string][]check{
		"getHealth": {{want: ok}},
		"getMe":     {{want: ok}},
		// bob is a member.
		"listUsers":  {{want: forbidden}},
		"updateUser": {{params: map[string]string{"id": "alice"}, body: map[string]any{"status": "disabled"}, want: forbidden}},

		"listAreas":  {{want: func(r resp) error { return withoutIDs(r, a.area) }}},
		"createArea": {{body: map[string]any{"name": "Algorithms"}, want: ok}},
		"getArea":    {{params: map[string]string{"id": id(a.area)}, want: notFound}},
		"updateArea": {{params: map[string]string{"id": id(a.area)}, body: map[string]any{"weight": 2}, want: notFound}},
		"deleteArea": {{params: map[string]string{"id": id(a.area)}, want: notFound}},

		"listConcepts":  {{want: func(r resp) error { return withoutIDs(r, a.concept, a.prereq) }}},
		"createConcept": {{body: map[string]any{"area_id": a.area, "name": "Leaders"}, want: notFound}},
		"getConcept":    {{params: map[string]string{"id": id(a.concept)}, want: notFound}},
		"updateConcept": {
			{params: map[string]string{"id": id(a.concept)}, body: map[string]any{"name": "x"}, want: notFound},
			{params: map[string]string{"id": id(bobConcept.Id)}, body: map[string]any{"area_id": a.area}, want: notFound},
		},
		"deleteConcept": {{params: map[string]string{"id": id(a.concept)}, want: notFound}},
		"addConceptEdge": {
			{params: map[string]string{"id": id(a.concept)}, body: map[string]any{"prereq_id": bobConcept.Id, "kind": "hard"}, want: notFound},
			{params: map[string]string{"id": id(bobConcept.Id)}, body: map[string]any{"prereq_id": a.concept, "kind": "hard"}, want: notFound},
		},
		"deleteConceptEdge": {{params: map[string]string{"id": id(a.prereq), "prereqId": id(a.concept)}, want: notFound}},
		"linkConceptResource": {
			{params: map[string]string{"id": id(a.concept)}, body: map[string]any{"resource_id": a.resource}, want: notFound},
			{params: map[string]string{"id": id(bobConcept.Id)}, body: map[string]any{"resource_id": a.resource}, want: notFound},
		},
		"unlinkConceptResource": {{params: map[string]string{"id": id(a.concept), "resourceId": id(a.resource)}, want: notFound}},

		"listResources":  {{want: func(r resp) error { return withoutIDs(r, a.resource) }}},
		"createResource": {{body: map[string]any{"title": "DDIA ch. 5", "kind": "reading", "url": "https://example.com/ddia"}, want: ok}},
		"getResource":    {{params: map[string]string{"id": id(a.resource)}, want: notFound}},
		"updateResource": {{params: map[string]string{"id": id(a.resource)}, body: map[string]any{"title": "x"}, want: notFound}},
		"deleteResource": {{params: map[string]string{"id": id(a.resource)}, want: notFound}},

		"importCatalog": {{params: map[string]string{}, body: map[string]any{
			"concepts": []map[string]any{{"area": "Distributed", "name": "Leaders", "requires": []map[string]any{{"name": "Replication"}}}},
		}, want: ok}},
		"parseCatalogImport":   {{body: map[string]any{"text": "a reading list"}, want: func(r resp) error { return nil }}},
		"importStarterCatalog": {{want: okStatus}},

		"getStudySummary": {{want: func(r resp) error {
			var s api.StudySummary
			if err := json.Unmarshal(r.Body, &s); err != nil || r.Status != http.StatusOK {
				return fmt.Errorf("status %d: %s", r.Status, r.Body)
			}
			if s.Review != 0 {
				return fmt.Errorf("summary counts alice's reviews: %+v", s)
			}
			return nil
		}}},
		"pickConcept": {{body: map[string]any{"mode": "learn", "exclude": []int64{a.concept}}, want: ok}},
		"startLesson": {
			{body: map[string]any{"concept_id": a.concept, "resource_id": a.resource}, want: notFound},
			{body: map[string]any{"concept_id": bobConcept.Id, "resource_id": a.resource}, want: notFound},
		},
		"pickLesson":     {{body: map[string]any{"category": "reading"}, want: ok}},
		"completeLesson": {{params: map[string]string{"id": id(a.lesson)}, want: notFound}},
		"skipLesson":     {{params: map[string]string{"id": id(a.lesson)}, want: notFound}},
		"getReviewQueue": {{want: ok}},
		"createAttempt": {
			{body: map[string]any{"question_id": a.question, "session_id": bobQueue.SessionId, "context": "review", "selected": []int{0}}, want: notFound},
			{body: map[string]any{"question_id": a.question, "session_id": a.review, "context": "review", "selected": []int{0}}, want: notFound},
		},

		"listConceptQuestions":     {{params: map[string]string{"id": id(a.concept)}, want: notFound}},
		"createConceptQuestion":    {{params: map[string]string{"id": id(a.concept)}, body: map[string]any{"level": "recall", "format": "single", "prompt": "x", "options": []string{"a", "b"}, "correct_options": []int{0}}, want: notFound}},
		"generateConceptQuestions": {{params: map[string]string{"id": id(a.concept)}, want: notFound}},
		"listQuestions":            {{want: func(r resp) error { return withoutIDs(r, a.question) }}},
		"updateQuestion":           {{params: map[string]string{"id": id(a.question)}, body: map[string]any{"status": "rejected"}, want: notFound}},
		"deleteQuestion":           {{params: map[string]string{"id": id(a.question)}, want: notFound}},
	}

	spec, err := api.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for path, item := range spec.Paths.Map() {
		for method, op := range item.Operations() {
			// The embedded spec capitalizes operation ids; the table uses the spec's spelling.
			opID := strings.ToLower(op.OperationID[:1]) + op.OperationID[1:]
			seen[opID] = true
			checks, found := cases[opID]
			if !found {
				t.Errorf("%s %s (%s) has no isolation check; add it to TestIsolation", method, path, opID)
				continue
			}
			for _, c := range checks {
				p := path
				for k, v := range c.params {
					p = strings.ReplaceAll(p, "{"+k+"}", v)
				}
				if strings.Contains(p, "{") {
					t.Errorf("%s %s: missing path parameters", method, p)
					continue
				}
				if err := c.want(bob(method, p, c.body)); err != nil {
					t.Errorf("%s %s as bob: %v", method, p, err)
				}
			}
		}
	}
	for opID := range cases {
		if !seen[opID] {
			t.Errorf("TestIsolation checks %s, which is not in the spec", opID)
		}
	}

	// The AI parse only saw bob's catalog (alice alone has "Alice-only consensus").
	if len(fakeAI.lastCatalog.Existing) == 0 {
		t.Error("the AI parse got no existing concepts; bob's should be there")
	}
	for _, e := range fakeAI.lastCatalog.Existing {
		if e.Name == "Alice-only consensus" {
			t.Errorf("the AI parse saw alice's concept %+v", e)
		}
	}

	// alice's catalog is untouched.
	alice(http.StatusOK, "GET", "/areas/"+id(a.area), nil, &area)
	if area.Weight != 1 {
		t.Errorf("alice's area weight changed: %v", area.Weight)
	}
	var detail api.ConceptDetail
	alice(http.StatusOK, "GET", "/concepts/"+id(a.concept), nil, &detail)
	if detail.Name != "Replication" || len(detail.Resources) != 1 {
		t.Errorf("alice's concept changed: %+v", detail)
	}
	alice(http.StatusOK, "GET", "/concepts/"+id(a.prereq), nil, &detail)
	if len(detail.Prerequisites) != 1 {
		t.Errorf("alice's edge changed: %+v", detail.Prerequisites)
	}
	alice(http.StatusOK, "GET", "/resources/"+id(a.resource), nil, &res)
	var qs []api.Question
	alice(http.StatusOK, "GET", "/questions", nil, &qs)
	if len(qs) != 1 || qs[0].Status != api.QuestionStatusActive {
		t.Errorf("alice's questions changed: %+v", qs)
	}
	alice(http.StatusOK, "POST", fmt.Sprintf("/lessons/%d/complete", a.lesson), nil, nil)
}

func okStatus(r resp) error {
	if r.Status/100 != 2 {
		return fmt.Errorf("status %d; body %s", r.Status, r.Body)
	}
	return nil
}

// mentionsAlice fails when a response names one of alice's rows by its text.
func mentionsAlice(r resp, a aliceCatalog) error {
	if strings.Contains(string(r.Body), "Why replicate?") {
		return fmt.Errorf("response shows alice's question: %s", r.Body)
	}
	for _, idv := range []int64{a.concept, a.prereq} {
		if strings.Contains(string(r.Body), fmt.Sprintf(`"concept_id":%d`, idv)) {
			return fmt.Errorf("response shows alice's concept %d: %s", idv, r.Body)
		}
	}
	return nil
}

// withoutIDs checks a list answers 200 without any of alice's rows.
func withoutIDs(r resp, ids ...int64) error {
	var rows []struct {
		ID int64 `json:"id"`
	}
	if r.Status != http.StatusOK {
		return fmt.Errorf("status %d; body %.300s", r.Status, r.Body)
	}
	if err := json.Unmarshal(r.Body, &rows); err != nil {
		return err
	}
	for _, row := range rows {
		if slices.Contains(ids, row.ID) {
			return fmt.Errorf("list shows alice's row %d", row.ID)
		}
	}
	return nil
}

// A catalog moves to another user with one update per root table (the
// one-off move of `local`'s rows to the admin after the first deploy).
func TestMoveCatalogToAnotherUser(t *testing.T) {
	setup(t)
	area := createArea(t, "Distributed")
	concept := createConcept(t, area.Id, "Replication")
	prereq := createConcept(t, area.Id, "Consensus")
	res := createResource(t, "DDIA", "reading", 30)
	link(t, concept.Id, res.Id)
	addEdge(t, prereq.Id, concept.Id, "soft")
	q := createQuestion(t, concept.Id, 0)
	lesson := startLesson(t, concept.Id, res.Id)
	expectStatus(t, http.StatusOK, "POST", fmt.Sprintf("/lessons/%d/complete", lesson.Id), nil)
	expectStatus(t, http.StatusCreated, "POST", "/attempts", map[string]any{
		"question_id": q.Id, "session_id": lesson.Id, "context": "post_lesson", "selected": []int{0},
	})

	exec(t, `INSERT INTO users (id, email, role, status) VALUES ('owner', 'owner@example.com', 'admin', 'active')`)
	err := pgx.BeginFunc(t.Context(), tdb.Pool, func(tx pgx.Tx) error {
		for _, sql := range moveCatalogSQL {
			if _, err := tx.Exec(t.Context(), sql); err != nil {
				return fmt.Errorf("%s: %w", sql, err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{
		"tracks", "areas", "concepts", "concept_edges", "resources", "concept_resources",
		"concept_mastery", "questions", "study_sessions", "attempts",
	} {
		var left int
		if err := tdb.Pool.QueryRow(t.Context(), "SELECT count(*) FROM "+table+" WHERE user_id = 'local'").Scan(&left); err != nil {
			t.Fatal(err)
		}
		if left != 0 {
			t.Errorf("%s: %d rows still belong to local", table, left)
		}
	}
	// local starts over with a track, as a new user would.
	exec(t, `INSERT INTO tracks (user_id, name) VALUES ('local', 'My catalog')`)
}

// moveCatalogSQL moves every row of `local` to `owner` (README: first deploy).
var moveCatalogSQL = []string{
	`SET CONSTRAINTS ALL DEFERRED`,
	`UPDATE tracks SET user_id = 'owner' WHERE user_id = 'local'`,
	`UPDATE resources SET user_id = 'owner' WHERE user_id = 'local'`,
	`UPDATE study_sessions SET user_id = 'owner' WHERE user_id = 'local'`,
	`UPDATE concept_mastery SET user_id = 'owner' WHERE user_id = 'local'`,
}

func TestAIQuota(t *testing.T) {
	setup(t)
	exec(t, `UPDATE settings SET value = '2' WHERE key = 'ai_daily_calls_per_user'`)
	t.Cleanup(func() { exec(t, `UPDATE settings SET value = '30' WHERE key = 'ai_daily_calls_per_user'`) })
	area := createArea(t, "Distributed")
	concept := createConcept(t, area.Id, "Replication")
	path := fmt.Sprintf("/concepts/%d/questions:generate", concept.Id)

	useAI(t, []ai.Question{good("Q1")}, nil)
	expectStatus(t, http.StatusCreated, "POST", path, nil)
	// A failed provider call still counts: the quota is per request.
	useAI(t, nil, errors.New("boom"))
	expectStatus(t, http.StatusBadGateway, "POST", path, nil)

	useAI(t, []ai.Question{good("Q2")}, nil)
	req, _ := http.NewRequest(http.MethodPost, apiServer.URL+api.BasePath+path, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	retry, _ := strconv.Atoi(res.Header.Get("Retry-After"))
	if res.StatusCode != http.StatusTooManyRequests || retry < 1 || retry > 24*60*60 {
		t.Errorf("third request: %d, Retry-After %q; want 429 within a day", res.StatusCode, res.Header.Get("Retry-After"))
	}
	// The parse shares the quota.
	expectStatus(t, http.StatusTooManyRequests, "POST", "/catalog/import:parse", map[string]any{"text": "a list"})
}

func TestStarterCatalog(t *testing.T) {
	setup(t)
	var rep api.ImportReport
	must(t, http.StatusOK, "POST", "/catalog/starter", nil, &rep)
	if !rep.Applied || len(rep.Errors) != 0 || countRows(t, "concepts") < 100 {
		t.Fatalf("starter: applied %v, errors %v, %d concepts", rep.Applied, rep.Errors, countRows(t, "concepts"))
	}
	var hub int
	if err := tdb.Pool.QueryRow(t.Context(), `SELECT count(*) FROM resources WHERE url LIKE '%hub.la%'`).Scan(&hub); err != nil {
		t.Fatal(err)
	}
	if hub != 0 {
		t.Errorf("the starter has %d hub.la links", hub)
	}
	must(t, http.StatusOK, "POST", "/catalog/starter", nil, &rep)
	for _, it := range rep.Items {
		if it.Action != api.ImportItemActionUnchanged {
			t.Errorf("second import changed %s %s", it.Entity, it.Label)
		}
	}
}
