package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/oapi-codegen/nullable"
)

func TestValidateChoices(t *testing.T) {
	opts := []string{"a", "b", "c"}
	cases := []struct {
		name    string
		format  QuestionFormat
		options []string
		correct []int
		wantErr bool
	}{
		{"single ok", QuestionFormatSingle, opts, []int{2}, false},
		{"multi ok", QuestionFormatMulti, opts, []int{0, 2}, false},
		{"multi with one answer ok", QuestionFormatMulti, opts, []int{1}, false},
		{"single with two answers", QuestionFormatSingle, opts, []int{0, 1}, true},
		{"no answers", QuestionFormatSingle, opts, nil, true},
		{"negative index", QuestionFormatSingle, opts, []int{-1}, true},
		{"index past end", QuestionFormatSingle, opts, []int{3}, true},
		{"repeated", QuestionFormatMulti, opts, []int{1, 1}, true},
		{"one option", QuestionFormatSingle, []string{"a"}, []int{0}, true},
		{"text not in v0", QuestionFormatText, opts, []int{0}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateChoices(c.format, c.options, c.correct)
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, c.wantErr)
			}
			if err != nil {
				if status, _ := statusFor(err); status != http.StatusBadRequest {
					t.Errorf("status = %d, want 400", status)
				}
			}
		})
	}
}

func TestStatusFor(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"not found", notFound("area"), http.StatusNotFound},
		{"conflict", conflict("x"), http.StatusConflict},
		{"wrapped bad request", fmt.Errorf("ctx: %w", badRequest("x")), http.StatusBadRequest},
		{"no rows", pgx.ErrNoRows, http.StatusNotFound},
		{"not implemented", ErrNotImplemented, http.StatusNotImplemented},
		{"fk violation", &pgconn.PgError{Code: "23503"}, http.StatusBadRequest},
		{"unique violation", &pgconn.PgError{Code: "23505"}, http.StatusConflict},
		{"check violation", &pgconn.PgError{Code: "23514"}, http.StatusBadRequest},
		{"other pg error", &pgconn.PgError{Code: "40001"}, 0},
		{"unknown", errors.New("boom"), 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, _ := statusFor(c.err); got != c.want {
				t.Errorf("statusFor = %d, want %d", got, c.want)
			}
		})
	}
}

func TestMustAffect(t *testing.T) {
	if err := mustAffect(1, nil, "x"); err != nil {
		t.Errorf("1 row: %v", err)
	}
	if status, _ := statusFor(mustAffect(0, nil, "x")); status != http.StatusNotFound {
		t.Errorf("0 rows: status %d, want 404", status)
	}
	boom := errors.New("boom")
	if err := mustAffect(0, boom, "x"); !errors.Is(err, boom) {
		t.Errorf("error should pass through, got %v", err)
	}
}

func TestPatchField(t *testing.T) {
	var absent nullable.Nullable[string]
	if set, v := patchField(absent); set || v != nil {
		t.Errorf("absent: set=%v v=%v", set, v)
	}
	if set, v := patchField(nullable.NewNullNullable[string]()); !set || v != nil {
		t.Errorf("null: set=%v v=%v", set, v)
	}
	if set, v := patchField(nullable.NewNullableWithValue("x")); !set || v == nil || *v != "x" {
		t.Errorf("value: set=%v v=%v", set, v)
	}
}
