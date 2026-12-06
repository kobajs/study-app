package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	baseURL = "https://ep-test.neonauth.example.com/neondb/auth"
	origin  = "https://ep-test.neonauth.example.com"
	owner   = "owner@gmail.com"
)

func newVerifier(t *testing.T) (*Verifier, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	v, err := NewWithKeyfunc(func(*jwt.Token) (any, error) { return pub, nil }, baseURL, owner)
	if err != nil {
		t.Fatal(err)
	}
	return v, priv
}

func sign(t *testing.T, key ed25519.PrivateKey, c claims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, c).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + s
}

func valid(email string) claims {
	return claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "user-1",
			Issuer:    origin,
			Audience:  jwt.ClaimStrings{origin},
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)),
		},
		Email:         email,
		EmailVerified: true,
	}
}

func TestVerify(t *testing.T) {
	v, key := newVerifier(t)
	_, otherKey, _ := ed25519.GenerateKey(rand.Reader)

	expired := valid(owner)
	expired.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute))
	fullURLIssuer := valid(owner)
	fullURLIssuer.Issuer = baseURL
	wrongAudience := valid(owner)
	wrongAudience.Audience = jwt.ClaimStrings{"https://evil.example.com"}
	noExpiry := valid(owner)
	noExpiry.ExpiresAt = nil
	noSubject := valid(owner)
	noSubject.Subject = ""

	unauthenticated := map[string]string{
		"missing":         "",
		"not bearer":      "Basic abc",
		"garbage":         "Bearer not-a-jwt",
		"expired":         sign(t, key, expired),
		"other key":       sign(t, otherKey, valid(owner)),
		"full-URL issuer": sign(t, key, fullURLIssuer),
		"wrong audience":  sign(t, key, wrongAudience),
		"no expiry":       sign(t, key, noExpiry),
		"no subject":      sign(t, key, noSubject),
		"no email":        sign(t, key, valid("")),
	}
	for name, header := range unauthenticated {
		if err := v.Verify(header); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("%s: got %v, want ErrUnauthenticated", name, err)
		}
	}

	unverified := valid(owner)
	unverified.EmailVerified = false
	forbidden := map[string]string{
		"other address":      sign(t, key, valid("someone@gmail.com")),
		"unverified address": sign(t, key, unverified),
	}
	for name, header := range forbidden {
		var fe *ForbiddenError
		if err := v.Verify(header); !errors.As(err, &fe) {
			t.Errorf("%s: got %v, want ForbiddenError", name, err)
		}
	}

	if err := v.Verify(sign(t, key, valid(owner))); err != nil {
		t.Errorf("owner: %v", err)
	}
	if err := v.Verify(sign(t, key, valid("Owner@Gmail.com"))); err != nil {
		t.Errorf("owner with different case: %v", err)
	}
}

func TestVerifyHS256Rejected(t *testing.T) {
	v, _ := newVerifier(t)
	// A token signed with HMAC must not pass even if the keyfunc returned a usable secret.
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, valid(owner)).SignedString([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Verify("Bearer " + s); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("got %v, want ErrUnauthenticated", err)
	}
}

func TestNewWithKeyfuncValidates(t *testing.T) {
	if _, err := NewWithKeyfunc(nil, "/neondb/auth", owner); err == nil {
		t.Error("want error for a relative base URL")
	}
	if _, err := NewWithKeyfunc(nil, baseURL, " "); err == nil {
		t.Error("want error for an empty allowed email")
	}
}

func TestProxy(t *testing.T) {
	var got *http.Request
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(r.Context())
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "http://localhost:5173")
		h.Set("Access-Control-Allow-Credentials", "true")
		h.Set("Vary", "Origin")
		h.Add("Set-Cookie", "__Secure-neon-auth.session_token=abc; Path=/; HttpOnly; Secure; SameSite=None; Partitioned")
		h.Add("Set-Cookie", "other=1; Domain=.neon.example; Path=/")
		h.Set("Set-Auth-Jwt", "jwt")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer upstream.Close()

	p, err := NewProxy(upstream.URL + "/neondb/auth")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(ProxyPath+"/", http.StripPrefix(ProxyPath, p))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodPost, srv.URL+ProxyPath+"/sign-in/social?x=1", strings.NewReader(`{}`))
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Authorization", "Bearer api-token")
	req.Header.Set("Cookie", "__Secure-neon-auth.session_challenge=c")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, _ := io.ReadAll(res.Body)

	if got.URL.Path != "/neondb/auth/sign-in/social" || got.URL.RawQuery != "x=1" {
		t.Errorf("upstream got %s?%s", got.URL.Path, got.URL.RawQuery)
	}
	if got.Method != http.MethodPost || got.Header.Get("Origin") != "http://localhost:5173" {
		t.Errorf("method %s, origin %q: want POST with the browser's origin", got.Method, got.Header.Get("Origin"))
	}
	if got.Header.Get("Cookie") == "" {
		t.Error("cookies were not forwarded")
	}
	if got.Header.Get("Authorization") != "" {
		t.Error("the API bearer token was forwarded to Neon Auth")
	}
	if string(body) != `{"ok":true}` {
		t.Errorf("body %s", body)
	}
	if res.Header.Get("Access-Control-Allow-Origin") != "" || res.Header.Get("Access-Control-Allow-Credentials") != "" {
		t.Error("Neon's CORS headers leaked through")
	}
	if res.Header.Get("Set-Auth-Jwt") != "jwt" {
		t.Error("set-auth-jwt was dropped")
	}
	cookies := res.Header.Values("Set-Cookie")
	if len(cookies) != 2 || strings.Contains(strings.ToLower(cookies[1]), "domain") || !strings.Contains(cookies[0], "Partitioned") {
		t.Errorf("cookies %q", cookies)
	}
}

func TestStripDomain(t *testing.T) {
	got := stripDomain("a=b; Path=/; domain=example.com; Secure")
	if got != "a=b; Path=/; Secure" {
		t.Errorf("got %q", got)
	}
	if got := stripDomain("a=b"); got != "a=b" {
		t.Errorf("got %q", got)
	}
}

func TestNewProxyRejectsRelativeURL(t *testing.T) {
	if _, err := NewProxy("/neondb/auth"); err == nil {
		t.Error("want error")
	}
}
