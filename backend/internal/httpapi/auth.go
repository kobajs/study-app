package httpapi

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/routers/gorillamux"

	"github.com/kobajs/study-app/backend/internal/auth"
)

// WithAuth requires a valid bearer token on every operation the spec secures
// (all but those with `security: []`). verify gets the Authorization header and
// returns nil, auth.ErrUnauthenticated (401) or an *auth.ForbiddenError (403).
// Without this option the API is open, as in tests and local development.
func WithAuth(verify func(authorization string) error) Option {
	return func(s *Server) { s.verify = verify }
}

// requireAuth wraps next with the check from WithAuth. Routes missing from the
// spec pass through, so the validator still answers 404/405 for them.
func (s *Server) requireAuth(spec *openapi3.T, next http.Handler) (http.Handler, error) {
	if s.verify == nil {
		return next, nil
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
		if err := s.verify(r.Header.Get("Authorization")); err != nil {
			var forbidden *auth.ForbiddenError
			if errors.As(err, &forbidden) {
				writeProblem(w, http.StatusForbidden, forbidden.Error())
				return
			}
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeProblem(w, http.StatusUnauthorized, "sign in required")
			return
		}
		next.ServeHTTP(w, r)
	}), nil
}
