package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// httpError carries an HTTP status up to ResponseErrorHandlerFunc.
type httpError struct {
	status     int
	msg        string
	retryAfter int // seconds; sent as Retry-After when set
}

func (e *httpError) Error() string { return e.msg }

func notFound(what string) error {
	return &httpError{status: http.StatusNotFound, msg: what + " not found"}
}
func forbidden(msg string) error { return &httpError{status: http.StatusForbidden, msg: msg} }

func conflict(format string, a ...any) error {
	return &httpError{status: http.StatusConflict, msg: fmt.Sprintf(format, a...)}
}

func badGateway(msg string) error { return &httpError{status: http.StatusBadGateway, msg: msg} }

func badRequest(format string, a ...any) error {
	return &httpError{status: http.StatusBadRequest, msg: fmt.Sprintf(format, a...)}
}

// statusFor maps domain and Postgres errors to HTTP statuses.
// It returns 0 for unexpected errors (500).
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

// mustAffect turns "0 rows affected" into a 404.
func mustAffect(n int64, err error, what string) error {
	if err != nil {
		return err
	}
	if n == 0 {
		return notFound(what)
	}
	return nil
}
