package httpapi

import (
	"encoding/json"
	"time"

	"github.com/oapi-codegen/nullable"

	"github.com/kobajs/study-app/backend/internal/store"
)

func toArea(a store.Area) Area {
	return Area{Id: a.ID, Name: a.Name, Weight: a.Weight, CreatedAt: a.CreatedAt}
}

func toConcept(c store.Concept, stage string, due *time.Time) Concept {
	return Concept{
		Id:          c.ID,
		AreaId:      c.AreaID,
		Name:        c.Name,
		Description: c.Description,
		Provisional: c.Provisional,
		Stage:       Stage(stage),
		Due:         nullableOf(due),
		CreatedAt:   c.CreatedAt,
	}
}

func toResource(r store.Resource) Resource {
	return Resource{
		Id:        r.ID,
		Title:     r.Title,
		Url:       nullableOf(r.Url),
		Kind:      Category(r.Kind),
		Minutes:   nullableOf(intPtr(r.Minutes)),
		CreatedAt: r.CreatedAt,
	}
}

func toConceptResource(row store.ListConceptResourcesRow) ConceptResource {
	return ConceptResource{
		ConceptId: row.ConceptID,
		Resource:  toResource(row.Resource),
		Segment:   nullableOf(row.Segment),
		Minutes:   nullableOf(intPtr(row.SegmentMinutes)),
		IsPrimary: row.IsPrimary,
		Progress:  Progress(row.Progress),
	}
}

func toQuestion(q store.Question) (Question, error) {
	var opts []string
	if err := json.Unmarshal(q.Options, &opts); err != nil {
		return Question{}, err
	}
	if opts == nil {
		opts = []string{}
	}
	return Question{
		Id:             q.ID,
		ConceptId:      q.ConceptID,
		Level:          QuestionLevel(q.Level),
		Format:         QuestionFormat(q.Format),
		Prompt:         q.Prompt,
		Options:        opts,
		CorrectOptions: ints(q.CorrectOptions),
		Explanation:    nullableOf(q.Explanation),
		Origin:         Origin(q.Origin),
		Status:         QuestionStatus(q.Status),
		CreatedAt:      q.CreatedAt,
	}, nil
}

func toQuestions(qs []store.Question) ([]Question, error) {
	out := make([]Question, 0, len(qs))
	for _, q := range qs {
		v, err := toQuestion(q)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// ---- helpers ----

func nullableOf[T any](p *T) nullable.Nullable[T] {
	if p == nil {
		return nullable.NewNullNullable[T]()
	}
	return nullable.NewNullableWithValue(*p)
}

// patchField unpacks a nullable PATCH field: set=false → leave as is; set=true, v=nil → clear.
func patchField[T any](n nullable.Nullable[T]) (set bool, v *T) {
	if !n.IsSpecified() {
		return false, nil
	}
	if n.IsNull() {
		return true, nil
	}
	val := n.MustGet()
	return true, &val
}

func intPtr(p *int32) *int {
	if p == nil {
		return nil
	}
	v := int(*p)
	return &v
}

func int32Ptr(p *int) *int32 {
	if p == nil {
		return nil
	}
	v := int32(*p)
	return &v
}

func ints(xs []int32) []int {
	out := make([]int, len(xs))
	for i, x := range xs {
		out[i] = int(x)
	}
	return out
}

func int32s(xs []int) []int32 {
	out := make([]int32, len(xs))
	for i, x := range xs {
		out[i] = int32(x)
	}
	return out
}

func strPtr[T ~string](p *T) *string {
	if p == nil {
		return nil
	}
	s := string(*p)
	return &s
}

func toQuestionPublic(q store.Question) (QuestionPublic, error) {
	full, err := toQuestion(q)
	if err != nil {
		return QuestionPublic{}, err
	}
	return QuestionPublic{
		Id: full.Id, ConceptId: full.ConceptId, Level: full.Level,
		Format: full.Format, Prompt: full.Prompt, Options: full.Options,
	}, nil
}
