package httpapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kobajs/study-app/backend/internal/auth"
	"github.com/kobajs/study-app/backend/internal/httpapi"
)

func TestAuth(t *testing.T) {
	setup(t)
	// A fake verifier: the real one is unit-tested in internal/auth.
	verify := func(h string) error {
		switch h {
		case "Bearer owner":
			return nil
		case "Bearer stranger":
			return &auth.ForbiddenError{Email: "stranger@gmail.com"}
		default:
			return auth.ErrUnauthenticated
		}
	}
	h, err := httpapi.NewServer(tdb.Pool, httpapi.WithAuth(verify)).Handler()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	get := func(path, authorization string) (int, string, http.Header) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, srv.URL+httpapi.BasePath+path, nil)
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, _ := io.ReadAll(res.Body)
		var p struct{ Message string }
		_ = json.Unmarshal(b, &p)
		return res.StatusCode, p.Message, res.Header
	}

	if status, _, _ := get("/health", ""); status != http.StatusOK {
		t.Errorf("health without token: %d, want 200", status)
	}
	status, _, hdr := get("/areas", "")
	if status != http.StatusUnauthorized || hdr.Get("WWW-Authenticate") != "Bearer" {
		t.Errorf("areas without token: %d %q, want 401 with WWW-Authenticate", status, hdr.Get("WWW-Authenticate"))
	}
	if status, _, _ := get("/areas", "Bearer expired"); status != http.StatusUnauthorized {
		t.Errorf("areas with a bad token: %d, want 401", status)
	}
	if status, msg, _ := get("/areas", "Bearer stranger"); status != http.StatusForbidden || msg != "stranger@gmail.com is not allowed to use this app" {
		t.Errorf("areas as another account: %d %q, want 403 naming the address", status, msg)
	}
	if status, _, _ := get("/areas", "Bearer owner"); status != http.StatusOK {
		t.Errorf("areas as owner: %d, want 200", status)
	}
	if status, _, _ := get("/areas/1", "Bearer owner"); status != http.StatusNotFound {
		t.Errorf("missing area as owner: %d, want 404", status)
	}
	if status, _, _ := get("/no-such-route", ""); status != http.StatusNotFound {
		t.Errorf("unknown route: %d, want 404", status)
	}
}
