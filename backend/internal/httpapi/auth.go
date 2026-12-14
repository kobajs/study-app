package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/jackc/pgx/v5"

	"github.com/kobajs/study-app/backend/internal/auth"
	"github.com/kobajs/study-app/backend/internal/store"
)

// Roles and statuses of the users table (docs/design.md §12).
const (
	roleAdmin      = "admin"
	roleMember     = "member"
	statusPending  = "pending"
	statusActive   = "active"
	statusDisabled = "disabled"
)

// firstTrackName names the track every new user starts with.
const firstTrackName = "My catalog"

// localUser is the caller when auth is off (AUTH_DISABLED, tests): the
// migration creates it active and admin, and it owns the rows that existed
// before multi-user.
var localUser = store.User{ID: "local", Email: "local@localhost", Role: roleAdmin, Status: statusActive}

// WithAuth requires a valid bearer token on every operation the spec secures
// (all but those with `security: []`). verify gets the Authorization header
// and returns the caller, auth.ErrUnauthenticated (401) or an
// *auth.ForbiddenError (403). A caller's first request creates their user,
// active and admin when the email is adminEmail, pending otherwise.
// Without this option the API acts as localUser, as in tests and local
// development.
func WithAuth(verify func(authorization string) (auth.User, error), adminEmail string) Option {
	return func(s *Server) {
		s.verify = verify
		s.adminEmail = strings.TrimSpace(adminEmail)
	}
}

type userKey struct{}

func withUser(ctx context.Context, u store.User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}

// currentUser is the caller, set by requireAuth on every secured route.
func currentUser(ctx context.Context) store.User {
	u, ok := ctx.Value(userKey{}).(store.User)
	if !ok {
		// Only /health runs without a user, and it never asks for one.
		panic("httpapi: no user in the request context")
	}
	return u
}

// uid is the caller's id, the owner every store call filters by.
func uid(ctx context.Context) string { return currentUser(ctx).ID }

// requireAuth wraps next with the check from WithAuth and puts the caller in
// the request context. Pending and disabled users only reach GET /me. Routes
// missing from the spec pass through, so the validator still answers 404/405
// for them.
func (s *Server) requireAuth(spec *openapi3.T, next http.Handler) (http.Handler, error) {
	if s.verify == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(withUser(r.Context(), localUser)))
		}), nil
	}
	router, err := gorillamux.NewRouter(spec)
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, ok := strings.CutPrefix(r.URL.Path, BasePath)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		route, _, err := router.FindRoute(&http.Request{Method: r.Method, URL: &url.URL{Path: path}, Host: r.Host})
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		security := spec.Security
		if route.Operation.Security != nil {
			security = *route.Operation.Security
		}
		if len(security) == 0 {
			next.ServeHTTP(w, r)
			return
		}
		caller, err := s.verify(r.Header.Get("Authorization"))
		if err != nil {
			var forbidden *auth.ForbiddenError
			if errors.As(err, &forbidden) {
				writeProblem(w, http.StatusForbidden, forbidden.Error())
				return
			}
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeProblem(w, http.StatusUnauthorized, "sign in required")
			return
		}
		user, err := s.ensureUser(r.Context(), caller)
		if err != nil {
			s.internalError(w, r, err)
			return
		}
		if user.Status != statusActive && (route.Path != "/me" || r.Method != http.MethodGet) {
			writeProblem(w, http.StatusForbidden, inactiveMessage(user))
			return
		}
		next.ServeHTTP(w, r.WithContext(withUser(r.Context(), user)))
	}), nil
}

func inactiveMessage(u store.User) string {
	if u.Status == statusDisabled {
		return u.Email + " has been disabled"
	}
	return u.Email + " is waiting for access"
}

// ensureUser loads the caller's user, creating it (with its first track) on
// the first request. The app sends several requests at once on load, so two
// of them can both miss the user: the insert ignores the conflict and only
// the request that inserted the row creates the track.
func (s *Server) ensureUser(ctx context.Context, caller auth.User) (store.User, error) {
	u, err := s.q.GetUser(ctx, caller.ID)
	if err == nil || !errors.Is(err, pgx.ErrNoRows) {
		return u, err
	}
	role, status := roleMember, statusPending
	if s.adminEmail != "" && strings.EqualFold(caller.Email, s.adminEmail) {
		role, status = roleAdmin, statusActive
	}
	inserted := false
	err = s.tx(ctx, func(q *store.Queries) error {
		u, err = q.InsertUser(ctx, store.InsertUserParams{ID: caller.ID, Email: caller.Email, Role: role, Status: status})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		inserted = true
		return q.CreateTrack(ctx, store.CreateTrackParams{UserID: u.ID, Name: firstTrackName})
	})
	if err != nil || inserted {
		return u, err
	}
	return s.q.GetUser(ctx, caller.ID)
}
