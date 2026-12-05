package httpapi_test

import (
	"fmt"
	"net/http"
	"testing"

	api "github.com/kobajs/study-app/backend/internal/httpapi"
)

func createArea(t *testing.T, name string) api.Area {
	t.Helper()
	var a api.Area
	must(t, http.StatusCreated, "POST", "/areas", map[string]any{"name": name}, &a)
	return a
}

func createConcept(t *testing.T, areaID int64, name string) api.Concept {
	t.Helper()
	var c api.Concept
	must(t, http.StatusCreated, "POST", "/concepts", map[string]any{"area_id": areaID, "name": name}, &c)
	return c
}

func TestAreasCRUD(t *testing.T) {
	setup(t)

	a := createArea(t, "Distributed systems")
	if a.Weight != 1.0 {
		t.Errorf("default weight = %v, want 1.0", a.Weight)
	}

	var updated api.Area
	must(t, http.StatusOK, "PATCH", fmt.Sprintf("/areas/%d", a.Id), map[string]any{"weight": 1.5}, &updated)
	if updated.Weight != 1.5 || updated.Name != a.Name {
		t.Errorf("patch: got %+v", updated)
	}

	var list []api.Area
	must(t, http.StatusOK, "GET", "/areas", nil, &list)
	if len(list) != 1 {
		t.Fatalf("list len = %d", len(list))
	}

	expectStatus(t, http.StatusConflict, "POST", "/areas", map[string]any{"name": "Distributed systems"})
	expectStatus(t, http.StatusNoContent, "DELETE", fmt.Sprintf("/areas/%d", a.Id), nil)
	expectStatus(t, http.StatusNotFound, "GET", fmt.Sprintf("/areas/%d", a.Id), nil)
	expectStatus(t, http.StatusNotFound, "DELETE", fmt.Sprintf("/areas/%d", a.Id), nil)
}

func TestRequestValidationFromSpec(t *testing.T) {
	setup(t)
	cases := []struct {
		name, method, path string
		body               any
	}{
		{"empty name (minLength)", "POST", "/areas", map[string]any{"name": ""}},
		{"missing required", "POST", "/areas", map[string]any{}},
		{"negative weight", "POST", "/areas", map[string]any{"name": "x", "weight": -1}},
		{"bad enum", "POST", "/resources", map[string]any{"title": "x", "kind": "podcast"}},
		{"bad path id", "GET", "/areas/abc", nil},
		{"malformed json", "POST", "/areas", `{"name":`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := call(t, c.method, c.path, c.body)
			if r.Status != http.StatusBadRequest {
				t.Fatalf("status %d, want 400; body %s", r.Status, r.Body)
			}
			var p api.Problem
			r.decode(t, &p)
			if p.Message == "" {
				t.Error("problem without message")
			}
		})
	}
}

func TestConceptsAndEdges(t *testing.T) {
	setup(t)
	area := createArea(t, "Distributed")

	expectStatus(t, http.StatusBadRequest, "POST", "/concepts", map[string]any{"area_id": 9999, "name": "orphan"})

	repl := createConcept(t, area.Id, "Replication")
	elect := createConcept(t, area.Id, "Leader election")
	consensus := createConcept(t, area.Id, "Consensus")
	if repl.Stage != api.StageAvailable {
		t.Errorf("new concept without prereqs: stage %s, want available", repl.Stage)
	}

	edge := func(c, p int64, kind string) resp {
		return call(t, "POST", fmt.Sprintf("/concepts/%d/edges", c), map[string]any{"prereq_id": p, "kind": kind})
	}
	if r := edge(elect.Id, repl.Id, "soft"); r.Status != http.StatusCreated {
		t.Fatalf("edge: %d %s", r.Status, r.Body)
	}
	if r := edge(consensus.Id, elect.Id, "hard"); r.Status != http.StatusCreated {
		t.Fatalf("edge: %d %s", r.Status, r.Body)
	}

	// Transitive cycle: Replication → Consensus → Election → Replication.
	if r := edge(repl.Id, consensus.Id, "hard"); r.Status != http.StatusConflict {
		t.Errorf("cycle: status %d, want 409; %s", r.Status, r.Body)
	}
	if r := edge(repl.Id, repl.Id, "hard"); r.Status != http.StatusBadRequest {
		t.Errorf("self edge: status %d, want 400", r.Status)
	}
	if r := edge(9999, repl.Id, "hard"); r.Status != http.StatusNotFound {
		t.Errorf("unknown concept: status %d, want 404", r.Status)
	}
	// Repeating an edge updates its kind (upsert).
	if r := edge(elect.Id, repl.Id, "hard"); r.Status != http.StatusCreated {
		t.Errorf("upsert edge: %d", r.Status)
	}

	var d api.ConceptDetail
	must(t, http.StatusOK, "GET", fmt.Sprintf("/concepts/%d", consensus.Id), nil, &d)
	if d.Stage != api.StageLocked {
		t.Errorf("consensus stage = %s, want locked", d.Stage)
	}
	if len(d.Prerequisites) != 1 || d.Prerequisites[0].PrereqName != "Leader election" ||
		d.Prerequisites[0].Kind != api.EdgeKindHard || d.Prerequisites[0].PrereqStage != api.StageLocked {
		t.Errorf("prerequisites = %+v", d.Prerequisites)
	}

	var byArea []api.Concept
	must(t, http.StatusOK, "GET", fmt.Sprintf("/concepts?area_id=%d", area.Id), nil, &byArea)
	if len(byArea) != 3 {
		t.Errorf("concepts by area = %d, want 3", len(byArea))
	}

	expectStatus(t, http.StatusNoContent, "DELETE", fmt.Sprintf("/concepts/%d/edges/%d", consensus.Id, elect.Id), nil)
	must(t, http.StatusOK, "GET", fmt.Sprintf("/concepts/%d", consensus.Id), nil, &d)
	if d.Stage != api.StageAvailable {
		t.Errorf("after removing edge: stage %s, want available", d.Stage)
	}

	// Deleting the area deletes its concepts.
	expectStatus(t, http.StatusNoContent, "DELETE", fmt.Sprintf("/areas/%d", area.Id), nil)
	expectStatus(t, http.StatusNotFound, "GET", fmt.Sprintf("/concepts/%d", repl.Id), nil)
}

func TestResourcesAndLinks(t *testing.T) {
	setup(t)
	area := createArea(t, "Distributed")
	c := createConcept(t, area.Id, "Replication")

	var r api.Resource
	must(t, http.StatusCreated, "POST", "/resources",
		map[string]any{"title": "DDIA", "kind": "reading", "url": "https://dataintensive.net", "minutes": 600}, &r)

	// PATCH: url null clears it; absent minutes are left as is.
	var p api.Resource
	must(t, http.StatusOK, "PATCH", fmt.Sprintf("/resources/%d", r.Id), `{"url": null, "title": "DDIA (2nd ed.)"}`, &p)
	if p.Url.IsSpecified() && !p.Url.IsNull() {
		t.Errorf("url should be cleared, got %v", p.Url)
	}
	if m, err := p.Minutes.Get(); err != nil || m != 600 {
		t.Errorf("minutes should be kept at 600, got %v (%v)", m, err)
	}
	if p.Title != "DDIA (2nd ed.)" {
		t.Errorf("title = %q", p.Title)
	}

	var link api.ConceptResource
	must(t, http.StatusCreated, "POST", fmt.Sprintf("/concepts/%d/resources", c.Id),
		map[string]any{"resource_id": r.Id, "segment": "cap. 5", "minutes": 90}, &link)
	if !link.IsPrimary || link.Progress != api.ProgressNotStarted || link.Segment.MustGet() != "cap. 5" {
		t.Errorf("link = %+v", link)
	}
	expectStatus(t, http.StatusNotFound, "POST", fmt.Sprintf("/concepts/%d/resources", c.Id), map[string]any{"resource_id": 9999})

	var d api.ConceptDetail
	must(t, http.StatusOK, "GET", fmt.Sprintf("/concepts/%d", c.Id), nil, &d)
	if len(d.Resources) != 1 || d.Resources[0].Resource.Title != "DDIA (2nd ed.)" || d.Resources[0].Minutes.MustGet() != 90 {
		t.Errorf("concept resources = %+v", d.Resources)
	}

	var readings []api.Resource
	must(t, http.StatusOK, "GET", "/resources?kind=reading", nil, &readings)
	var videos []api.Resource
	must(t, http.StatusOK, "GET", "/resources?kind=video", nil, &videos)
	if len(readings) != 1 || len(videos) != 0 {
		t.Errorf("filter by kind: readings=%d videos=%d", len(readings), len(videos))
	}

	expectStatus(t, http.StatusNoContent, "DELETE", fmt.Sprintf("/concepts/%d/resources/%d", c.Id, r.Id), nil)
	expectStatus(t, http.StatusNotFound, "DELETE", fmt.Sprintf("/concepts/%d/resources/%d", c.Id, r.Id), nil)
}
