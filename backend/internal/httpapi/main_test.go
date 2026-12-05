package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/kobajs/study-app/backend/internal/httpapi"
	"github.com/kobajs/study-app/backend/internal/testdb"
)

var (
	tdb       *testdb.DB
	skipWhy   string
	apiServer *httptest.Server
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	var err error
	tdb, skipWhy, err = testdb.Open(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "testdb:", err)
		os.Exit(1)
	}
	if tdb != nil {
		// rand=0 always picks the best-scored lesson, so tests are deterministic.
		h, err := httpapi.NewServer(tdb.Pool,
			httpapi.WithRand(func() float64 { return 0 }),
			httpapi.WithGenerator(fakeAI),
		).Handler()
		if err != nil {
			fmt.Fprintln(os.Stderr, "handler:", err)
			os.Exit(1)
		}
		apiServer = httptest.NewServer(h)
	}
	code := m.Run()
	if tdb != nil {
		apiServer.Close()
		if err := tdb.Close(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "testdb close:", err)
		}
	}
	os.Exit(code)
}

// setup skips the test without Postgres and wipes the data.
func setup(t *testing.T) {
	t.Helper()
	if tdb == nil {
		t.Skip(skipWhy)
	}
	tdb.Reset(t)
}

type resp struct {
	Status int
	Body   []byte
}

func (r resp) decode(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("decode %s: %v", r.Body, err)
	}
}

// call sends a request to /api/v1 + path. body may be nil, a value (encoded as JSON) or a string (raw JSON).
func call(t *testing.T, method, path string, body any) resp {
	t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = bytes.NewBufferString(b)
	default:
		buf, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(buf)
	}
	req, err := http.NewRequest(method, apiServer.URL+httpapi.BasePath+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return resp{res.StatusCode, b}
}

// must calls and requires the status; decodes into out when it is not nil.
func must(t *testing.T, want int, method, path string, body, out any) {
	t.Helper()
	r := call(t, method, path, body)
	if r.Status != want {
		t.Fatalf("%s %s: status %d, want %d; body: %s", method, path, r.Status, want, r.Body)
	}
	if out != nil {
		r.decode(t, out)
	}
}

func expectStatus(t *testing.T, want int, method, path string, body any) {
	t.Helper()
	must(t, want, method, path, body, nil)
}
