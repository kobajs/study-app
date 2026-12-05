package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// httpError carrega o status HTTP até o ResponseErrorHandlerFunc.
type httpError struct {
	status int
	msg    string
}

func (e *httpError) Error() string { return e.msg }

func notFound(what string) error { return &httpError{http.StatusNotFound, what + " not found"} }
func conflict(format string, a ...any) error {
	return &httpError{http.StatusConflict, fmt.Sprintf(format, a...)}
}

func badRequest(format string, a ...any) error {
	return &httpError{http.StatusBadRequest, fmt.Sprintf(format, a...)}
}

// statusFor traduz erros de domínio e do Postgres em status HTTP.
// Retorna 0 para erros inesperados (500).
func statusFor(err error) (int, string) {
	var he *httpError
	if errors.As(err, &he) {
		return he.status, he.msg
	}
	if errors.Is(err, ErrNotImplemented) {
		return http.StatusNotImplemented, err.Error()
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return http.StatusNotFound, "not found"
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23503": // foreign_key_violation
			return http.StatusBadRequest, "referenced entity does not exist (" + pg.ConstraintName + ")"
		case "23505": // unique_violation
			return http.StatusConflict, "already exists (" + pg.ConstraintName + ")"
		case "23514": // check_violation
			return http.StatusBadRequest, "invalid value (" + pg.ConstraintName + ")"
		}
	}
	return 0, ""
}

// mustAffect transforma "0 linhas afetadas" em 404.
func mustAffect(n int64, err error, what string) error {
	if err != nil {
		return err
	}
	if n == 0 {
		return notFound(what)
	}
	return nil
}
