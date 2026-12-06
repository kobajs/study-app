package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/kobajs/study-app/backend/internal/store"
)

// errRollback ends the import transaction without writing (dry run or errors).
var errRollback = errors.New("rollback")

// ImportCatalog creates or updates the catalog described by the body. It
// always runs for real inside a transaction and rolls it back on a dry run or
// when the report has errors, so the preview is exactly what applying does.
func (s *Server) ImportCatalog(ctx context.Context, req ImportCatalogRequestObject) (ImportCatalogResponseObject, error) {
	dryRun := req.Params.DryRun != nil && *req.Params.DryRun
	report, err := s.importCatalog(ctx, *req.Body, dryRun)
	if err != nil {
		return nil, err
	}
	return ImportCatalog200JSONResponse(report), nil
}

// importCatalog imports in into the caller's catalog (see ImportCatalog).
func (s *Server) importCatalog(ctx context.Context, in CatalogImport, dryRun bool) (ImportReport, error) {
	var report ImportReport
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		im := &importer{q: s.q.WithTx(tx), user: uid(ctx), seenAreas: map[int64]bool{}, seenResources: map[int64]bool{}}
		if err := im.run(ctx, in); err != nil {
			return err
		}
		report = im.report
		if dryRun || len(report.Errors) > 0 {
			return errRollback
		}
		return nil
	})
	if err != nil && !errors.Is(err, errRollback) {
		return ImportReport{}, err
	}
	report.Applied = err == nil
	return report, nil
}

type importer struct {
	q      *store.Queries
	user   string // every row is the caller's
	report ImportReport
	// Areas and resources are reported once, even when several concepts name them.
	seenAreas     map[int64]bool
	seenResources map[int64]bool
}

func (im *importer) item(entity ImportItemEntity, action ImportItemAction, label string) {
	im.report.Items = append(im.report.Items, ImportItem{Entity: entity, Action: action, Label: label})
}

func (im *importer) errorf(format string, a ...any) {
	im.report.Errors = append(im.report.Errors, fmt.Sprintf(format, a...))
}

func (im *importer) run(ctx context.Context, in CatalogImport) error {
	im.report.Items, im.report.Errors = []ImportItem{}, []string{}
	if !im.validate(in) {
		return nil
	}
	if in.Areas != nil {
		for _, a := range *in.Areas {
			if _, err := im.area(ctx, strings.TrimSpace(a.Name), a.Weight); err != nil {
				return err
			}
		}
	}
	concepts := make([]store.Concept, len(in.Concepts))
	for i, c := range in.Concepts {
		area, err := im.area(ctx, strings.TrimSpace(c.Area), nil)
		if err != nil {
			return err
		}
		if concepts[i], err = im.concept(ctx, area, c); err != nil {
			return err
		}
	}
	// Links and prerequisites come after every concept exists, so a
	// concept may require one defined later in the file.
	for i, c := range in.Concepts {
		if c.Resources != nil {
			for _, r := range *c.Resources {
				if err := im.resource(ctx, concepts[i], r); err != nil {
					return err
				}
			}
		}
		if c.Requires != nil {
			for _, p := range *c.Requires {
				if err := im.edge(ctx, concepts[i], p); err != nil {
					return err
				}
			}
		}
		if c.Questions != nil {
			for _, q := range *c.Questions {
				if err := im.question(ctx, concepts[i], q); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// validate catches problems in the file itself: blank names, concepts
// listed twice and malformed questions.
func (im *importer) validate(in CatalogImport) bool {
	seen := map[string]bool{}
	for _, c := range in.Concepts {
		area, name := strings.TrimSpace(c.Area), strings.TrimSpace(c.Name)
		if area == "" || name == "" {
			im.errorf("a concept has a blank area or name")
			continue
		}
		key := strings.ToLower(area) + "\x00" + strings.ToLower(name)
		if seen[key] {
			im.errorf("%q is listed twice in %q", name, area)
		}
		seen[key] = true
		if c.Requires != nil {
			for _, p := range *c.Requires {
				if strings.TrimSpace(p.Name) == "" {
					im.errorf("%q has a prerequisite with a blank name", name)
				}
			}
		}
		if c.Resources != nil {
			for _, r := range *c.Resources {
				if strings.TrimSpace(r.Title) == "" {
					im.errorf("%q has a resource with a blank title", name)
				}
			}
		}
		if c.Questions != nil {
			im.validateQuestions(name, *c.Questions)
		}
	}
	return len(im.report.Errors) == 0
}

func (im *importer) validateQuestions(concept string, qs []ImportQuestion) {
	prompts := map[string]bool{}
	for _, q := range qs {
		prompt := strings.TrimSpace(q.Prompt)
		if prompt == "" {
			im.errorf("%q has a question with a blank prompt", concept)
			continue
		}
		key := promptKey(prompt)
		if prompts[key] {
			im.errorf("%q lists the question %q twice", concept, shorten(prompt))
		}
		prompts[key] = true
		for _, o := range q.Options {
			if strings.TrimSpace(o) == "" {
				im.errorf("%q: question %q has a blank option", concept, shorten(prompt))
			}
		}
		if err := validateChoices(importFormat(q), q.Options, q.CorrectOptions); err != nil {
			im.errorf("%q: question %q: %v", concept, shorten(prompt), err)
		}
	}
}

// importFormat is the question's format, inferred from the answer key when
// the file leaves it out.
func importFormat(q ImportQuestion) QuestionFormat {
	if q.Format != nil {
		return QuestionFormat(*q.Format)
	}
	if len(q.CorrectOptions) == 1 {
		return QuestionFormatSingle
	}
	return QuestionFormatMulti
}

// area finds an area by name or creates it; weight, when set, is applied.
func (im *importer) area(ctx context.Context, name string, weight *float64) (store.Area, error) {
	a, err := im.q.FindAreaByName(ctx, store.FindAreaByNameParams{UserID: im.user, Name: name})
	action := ImportItemActionUnchanged
	label := name
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		w := 1.0
		if weight != nil {
			w = *weight
		}
		if a, err = im.q.CreateArea(ctx, store.CreateAreaParams{UserID: im.user, Name: name, Weight: w}); err != nil {
			return a, err
		}
		action = ImportItemActionCreate
	case err != nil:
		return a, err
	case weight != nil && *weight != a.Weight:
		if a, err = im.q.UpdateArea(ctx, store.UpdateAreaParams{UserID: im.user, ID: a.ID, Weight: weight}); err != nil {
			return a, err
		}
		action, label = ImportItemActionUpdate, fmt.Sprintf("%s (weight %g)", a.Name, a.Weight)
	default:
		label = a.Name
		if im.seenAreas[a.ID] {
			return a, nil
		}
	}
	im.seenAreas[a.ID] = true
	im.item(ImportItemEntityArea, action, label)
	return a, nil
}

func (im *importer) concept(ctx context.Context, area store.Area, in ImportConcept) (store.Concept, error) {
	name := strings.TrimSpace(in.Name)
	label := area.Name + " / " + name
	var desc *string
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		desc = &d
	}
	c, err := im.q.FindConceptByName(ctx, store.FindConceptByNameParams{UserID: im.user, AreaID: area.ID, Name: name})
	if errors.Is(err, pgx.ErrNoRows) {
		d := ""
		if desc != nil {
			d = *desc
		}
		c, err = im.q.CreateConcept(ctx, store.CreateConceptParams{UserID: im.user, AreaID: area.ID, Name: name, Description: d})
		if err == nil {
			im.item(ImportItemEntityConcept, ImportItemActionCreate, label)
		}
		return c, err
	}
	if err != nil {
		return c, err
	}
	label = area.Name + " / " + c.Name
	if desc != nil && *desc != c.Description {
		c, err = im.q.UpdateConcept(ctx, store.UpdateConceptParams{UserID: im.user, ID: c.ID, Description: desc})
		if err == nil {
			im.item(ImportItemEntityConcept, ImportItemActionUpdate, label+" (description)")
		}
		return c, err
	}
	im.item(ImportItemEntityConcept, ImportItemActionUnchanged, label)
	return c, nil
}

// resource finds or creates the resource and links it to the concept. A
// resource is matched by URL, or by title and kind when it has no URL.
func (im *importer) resource(ctx context.Context, concept store.Concept, in ImportResource) error {
	title := strings.TrimSpace(in.Title)
	var url *string
	if in.Url != nil {
		if u := strings.TrimSpace(*in.Url); u != "" {
			url = &u
		}
	}
	var (
		r   store.Resource
		err error
	)
	if url != nil {
		r, err = im.q.FindResourceByURL(ctx, store.FindResourceByURLParams{UserID: im.user, Url: url})
	} else {
		r, err = im.q.FindResourceByTitle(ctx, store.FindResourceByTitleParams{UserID: im.user, Title: title, Kind: string(in.Kind)})
	}
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		r, err = im.q.CreateResource(ctx, store.CreateResourceParams{
			UserID: im.user, Title: title, Url: url, Kind: string(in.Kind), Minutes: int32Ptr(in.Minutes),
		})
		if err != nil {
			return err
		}
		im.item(ImportItemEntityResource, ImportItemActionCreate, title)
	case err != nil:
		return err
	default:
		if r, err = im.updateResource(ctx, r, title, url != nil, in.Minutes); err != nil {
			return err
		}
	}
	im.seenResources[r.ID] = true
	return im.link(ctx, concept, r, in)
}

// updateResource applies the title (when matched by URL) and the minutes.
func (im *importer) updateResource(ctx context.Context, r store.Resource, title string, byURL bool, minutes *int) (store.Resource, error) {
	first := !im.seenResources[r.ID]
	p := store.UpdateResourceParams{UserID: im.user, ID: r.ID}
	var changes []string
	if byURL && title != r.Title {
		p.Title = &title
		changes = append(changes, "title")
	}
	if minutes != nil && (r.Minutes == nil || int(*r.Minutes) != *minutes) {
		p.SetMinutes, p.Minutes = true, int32Ptr(minutes)
		changes = append(changes, "minutes")
	}
	if len(changes) == 0 {
		if first {
			im.item(ImportItemEntityResource, ImportItemActionUnchanged, r.Title)
		}
		return r, nil
	}
	r, err := im.q.UpdateResource(ctx, p)
	if err != nil {
		return r, err
	}
	im.item(ImportItemEntityResource, ImportItemActionUpdate, fmt.Sprintf("%s (%s)", r.Title, strings.Join(changes, ", ")))
	return r, nil
}

// link upserts the concept ↔ resource link. Fields left out keep their
// current value, and progress is never touched.
func (im *importer) link(ctx context.Context, concept store.Concept, r store.Resource, in ImportResource) error {
	label := concept.Name + " ← " + r.Title
	segment := trimmed(in.Segment)
	if segment != nil {
		label += " (" + *segment + ")"
	}
	want := store.UpsertConceptResourceParams{
		UserID: im.user, ConceptID: concept.ID, ResourceID: r.ID, Segment: segment, Minutes: int32Ptr(in.SegmentMinutes), IsPrimary: true,
	}
	if in.IsPrimary != nil {
		want.IsPrimary = *in.IsPrimary
	}
	cur, err := im.q.FindConceptResource(ctx, store.FindConceptResourceParams{UserID: im.user, ConceptID: concept.ID, ResourceID: r.ID})
	action := ImportItemActionCreate
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return err
	default:
		if want.Segment == nil {
			want.Segment = cur.Segment
		}
		if want.Minutes == nil {
			want.Minutes = cur.Minutes
		}
		if in.IsPrimary == nil {
			want.IsPrimary = cur.IsPrimary
		}
		if eqPtr(want.Segment, cur.Segment) && eqPtr(want.Minutes, cur.Minutes) && want.IsPrimary == cur.IsPrimary {
			im.item(ImportItemEntityLink, ImportItemActionUnchanged, label)
			return nil
		}
		action = ImportItemActionUpdate
	}
	if _, err := im.q.UpsertConceptResource(ctx, want); err != nil {
		return err
	}
	im.item(ImportItemEntityLink, action, label)
	return nil
}

// edge adds "concept requires prereq". The prerequisite is looked up in the
// named area, else the concept's own area, else any area (when unique).
func (im *importer) edge(ctx context.Context, concept store.Concept, in ImportPrereq) error {
	kind := string(EdgeKindHard)
	if in.Kind != nil {
		kind = string(*in.Kind)
	}
	prereq, ok, err := im.findPrereq(ctx, concept, in)
	if err != nil || !ok {
		return err
	}
	label := fmt.Sprintf("%s requires %s (%s)", concept.Name, prereq.Name, kind)
	if prereq.ID == concept.ID {
		im.errorf("%q cannot require itself", concept.Name)
		return nil
	}
	cur, err := im.q.FindEdge(ctx, store.FindEdgeParams{UserID: im.user, ConceptID: concept.ID, PrereqID: prereq.ID})
	action := ImportItemActionCreate
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		cycle, err := im.q.WouldCreateCycle(ctx, store.WouldCreateCycleParams{UserID: im.user, ConceptID: concept.ID, PrereqID: prereq.ID})
		if err != nil {
			return err
		}
		if cycle {
			im.errorf("%q already depends on %q; requiring it would create a cycle", prereq.Name, concept.Name)
			return nil
		}
	case err != nil:
		return err
	case cur.Kind == kind:
		im.item(ImportItemEntityEdge, ImportItemActionUnchanged, label)
		return nil
	default:
		action = ImportItemActionUpdate
	}
	if _, err := im.q.UpsertEdge(ctx, store.UpsertEdgeParams{UserID: im.user, ConceptID: concept.ID, PrereqID: prereq.ID, Kind: kind}); err != nil {
		return err
	}
	im.item(ImportItemEntityEdge, action, label)
	return nil
}

func (im *importer) findPrereq(ctx context.Context, concept store.Concept, in ImportPrereq) (store.Concept, bool, error) {
	name := strings.TrimSpace(in.Name)
	areaID := concept.AreaID
	if a := trimmed(in.Area); a != nil {
		area, err := im.q.FindAreaByName(ctx, store.FindAreaByNameParams{UserID: im.user, Name: *a})
		if errors.Is(err, pgx.ErrNoRows) {
			im.errorf("%q requires %q in area %q, which does not exist", concept.Name, name, *a)
			return store.Concept{}, false, nil
		}
		if err != nil {
			return store.Concept{}, false, err
		}
		areaID = area.ID
	}
	c, err := im.q.FindConceptByName(ctx, store.FindConceptByNameParams{UserID: im.user, AreaID: areaID, Name: name})
	if err == nil {
		return c, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return c, false, err
	}
	if in.Area != nil {
		im.errorf("%q requires %q, which is not in area %q", concept.Name, name, *in.Area)
		return c, false, nil
	}
	all, err := im.q.FindConceptsByNameAnyArea(ctx, store.FindConceptsByNameAnyAreaParams{UserID: im.user, Name: name})
	if err != nil {
		return c, false, err
	}
	switch len(all) {
	case 1:
		return all[0], true, nil
	case 0:
		im.errorf("%q requires %q, which is neither in the file nor in the catalog", concept.Name, name)
	default:
		im.errorf("%q requires %q, which exists in several areas; set its area", concept.Name, name)
	}
	return c, false, nil
}

// promptKey normalizes a prompt for matching. Validation and the lookup of
// existing questions use the same key, so they agree on what is a duplicate.
func promptKey(prompt string) string {
	return strings.ToLower(strings.TrimSpace(prompt))
}

// question creates or updates a review question, matched by concept and
// prompt. New questions are active unless the file says suggested (as the AI
// parse does); an existing question keeps its status, so a rejected one stays
// rejected. Level and explanation left out keep their current value; an empty
// explanation clears it. The options of a question that was already answered
// cannot change, since attempts record the chosen option indexes.
func (im *importer) question(ctx context.Context, concept store.Concept, in ImportQuestion) error {
	prompt := strings.TrimSpace(in.Prompt)
	label := concept.Name + ": " + shorten(prompt)
	format := string(importFormat(in))
	options := make([]string, len(in.Options))
	for i, o := range in.Options {
		options[i] = strings.TrimSpace(o)
	}
	opts, err := json.Marshal(options)
	if err != nil {
		return err
	}
	correct := slices.Sorted(slices.Values(int32s(in.CorrectOptions)))
	explanation := trimmed(in.Explanation)

	cur, found, err := im.findQuestion(ctx, concept.ID, prompt)
	if err != nil {
		return err
	}
	if !found {
		level := string(QuestionLevelRecall)
		if in.Level != nil {
			level = string(*in.Level)
		}
		status := string(QuestionStatusActive)
		if in.Status != nil {
			status = string(*in.Status)
		}
		_, err = im.q.CreateQuestion(ctx, store.CreateQuestionParams{
			UserID: im.user, ConceptID: concept.ID, Level: level, Format: format, Prompt: prompt,
			Options: opts, CorrectOptions: correct, Explanation: explanation,
			Origin: string(OriginUser), Status: status,
		})
		if err == nil {
			im.item(ImportItemEntityQuestion, ImportItemActionCreate, label)
		}
		return err
	}

	var curOpts []string
	if err := json.Unmarshal(cur.Options, &curOpts); err != nil {
		return err
	}
	p := store.UpdateQuestionParams{UserID: im.user, ID: cur.ID}
	var changes []string
	if in.Level != nil && string(*in.Level) != cur.Level {
		p.Level = strPtr(in.Level)
		changes = append(changes, "level")
	}
	if format != cur.Format {
		p.Format = &format
		changes = append(changes, "format")
	}
	if !slices.Equal(options, curOpts) {
		answered, err := im.q.QuestionHasAttempts(ctx, store.QuestionHasAttemptsParams{UserID: im.user, QuestionID: cur.ID})
		if err != nil {
			return err
		}
		if answered {
			im.errorf("%q: question %q was already answered, so its options cannot change; give the new version a different prompt", concept.Name, shorten(prompt))
			return nil
		}
		p.Options = opts
		changes = append(changes, "options")
	}
	if !slices.Equal(correct, slices.Sorted(slices.Values(cur.CorrectOptions))) {
		p.CorrectOptions = correct
		changes = append(changes, "answer")
	}
	if in.Explanation != nil && !eqPtr(explanation, cur.Explanation) {
		p.SetExplanation, p.Explanation = true, explanation
		changes = append(changes, "explanation")
	}
	if len(changes) == 0 {
		im.item(ImportItemEntityQuestion, ImportItemActionUnchanged, label)
		return nil
	}
	if _, err := im.q.UpdateQuestion(ctx, p); err != nil {
		return err
	}
	im.item(ImportItemEntityQuestion, ImportItemActionUpdate, fmt.Sprintf("%s (%s)", label, strings.Join(changes, ", ")))
	return nil
}

// findQuestion looks up the concept's question with the same promptKey.
func (im *importer) findQuestion(ctx context.Context, conceptID int64, prompt string) (store.Question, bool, error) {
	qs, err := im.q.ListQuestions(ctx, store.ListQuestionsParams{UserID: im.user, ConceptID: &conceptID})
	if err != nil {
		return store.Question{}, false, err
	}
	key := promptKey(prompt)
	var match store.Question
	found := false
	for _, q := range qs {
		if promptKey(q.Prompt) == key && (!found || q.ID < match.ID) {
			match, found = q, true // the oldest match wins
		}
	}
	return match, found, nil
}

// shorten keeps report lines readable when prompts are long.
func shorten(s string) string {
	const limit = 80
	if r := []rune(s); len(r) > limit {
		return string(r[:limit-1]) + "…"
	}
	return s
}

func trimmed(p *string) *string {
	if p == nil {
		return nil
	}
	s := strings.TrimSpace(*p)
	if s == "" {
		return nil
	}
	return &s
}

func eqPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
