package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	middleware "github.com/oapi-codegen/nethttp-middleware"

	"github.com/kobajs/study-app/backend/internal/store"
)

const BasePath = "/api/v1"

// Server implements StrictServerInterface.
type Server struct {
	notImplemented
	pool *pgxpool.Pool
	q    *store.Queries
}

var _ StrictServerInterface = (*Server)(nil)

func NewServer(pool *pgxpool.Pool) *Server {
	return &Server{pool: pool, q: store.New(pool)}
}

// Handler mounts the router at /api/v1, with request validation from the OpenAPI spec.
func (s *Server) Handler() (http.Handler, error) {
	strict := NewStrictHandlerWithOptions(s, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			writeProblem(w, http.StatusBadRequest, err.Error())
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			if status, msg := statusFor(err); status != 0 {
				writeProblem(w, status, msg)
				return
			}
			slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
			writeProblem(w, http.StatusInternalServerError, "internal error")
		},
	})
	mux := HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseURL: BasePath,
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			writeProblem(w, http.StatusBadRequest, err.Error())
		},
	})

	spec, err := GetSwagger()
	if err != nil {
		return nil, fmt.Errorf("load openapi spec: %w", err)
	}
	spec.Servers = nil // the prefix is handled by Prefix below
	validate := middleware.OapiRequestValidatorWithOptions(spec, &middleware.Options{
		Prefix:               BasePath,
		DoNotValidateServers: true,
		Options: openapi3filter.Options{
			MultiError:         false,
			AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
		},
		ErrorHandler: func(w http.ResponseWriter, message string, status int) {
			writeProblem(w, status, message)
		},
	})
	return validate(mux), nil
}

func (s *Server) GetHealth(ctx context.Context, _ GetHealthRequestObject) (GetHealthResponseObject, error) {
	if err := s.pool.Ping(ctx); err != nil {
		return nil, err
	}
	return GetHealth200JSONResponse{Status: "ok"}, nil
}

// tx runs fn in a transaction.
func (s *Server) tx(ctx context.Context, fn func(q *store.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(s.q.WithTx(tx))
	})
}

func notFoundIfNoRows(err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound(what)
	}
	return err
}

func writeProblem(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Problem{Message: msg})
}
