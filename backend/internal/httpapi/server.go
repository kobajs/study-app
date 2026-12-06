package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	middleware "github.com/oapi-codegen/nethttp-middleware"

	"github.com/kobajs/study-app/backend/internal/ai"
	"github.com/kobajs/study-app/backend/internal/auth"
	"github.com/kobajs/study-app/backend/internal/store"
)

const BasePath = "/api/v1"

// Server implements StrictServerInterface.
type Server struct {
	notImplemented //nolint:unused // empty while every route is implemented; new routes get 501 stubs here

	pool *pgxpool.Pool
	q    *store.Queries
	now  func() time.Time
	rand func() float64
	ai   ai.Generator

	verify     func(authorization string) (auth.User, error)
	adminEmail string
}

var _ StrictServerInterface = (*Server)(nil)

type Option func(*Server)

// WithGenerator sets the AI question generator. Without one, generating
// questions answers 502.
func WithGenerator(g ai.Generator) Option { return func(s *Server) { s.ai = g } }

// WithClock overrides time.Now (tests).
func WithClock(now func() time.Time) Option { return func(s *Server) { s.now = now } }

// WithRand overrides the random source used to pick lessons (tests).
func WithRand(r func() float64) Option { return func(s *Server) { s.rand = r } }

func NewServer(pool *pgxpool.Pool, opts ...Option) *Server {
	s := &Server{pool: pool, q: store.New(pool), now: time.Now, rand: rand.Float64}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Handler mounts the router at /api/v1, with request validation from the
// OpenAPI spec and, with WithAuth, the bearer-token check.
func (s *Server) Handler() (http.Handler, error) {
	strict := NewStrictHandlerWithOptions(s, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			writeProblem(w, http.StatusBadRequest, err.Error())
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			var he *httpError
			if errors.As(err, &he) && he.retryAfter > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(he.retryAfter))
			}
			if status, msg := statusFor(err); status != 0 {
				writeProblem(w, status, msg)
				return
			}
			s.internalError(w, r, err)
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
	return s.requireAuth(spec, validate(mux))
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

// internalError logs an unexpected error and answers 500 without details.
func (s *Server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeProblem(w, http.StatusInternalServerError, "internal error")
}

func writeProblem(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Problem{Message: msg})
}
