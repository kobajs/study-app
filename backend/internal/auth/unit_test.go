package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	baseURL = "https://ep-test.neonauth.example.com/neondb/auth"
	origin  = "https://ep-test.neonauth.example.com"
	owner   = "user-owner"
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

func sign(t *testing.T, key ed25519.PrivateKey, claims jwt.RegisteredClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + s
}

func valid(sub string) jwt.RegisteredClaims {
	return jwt.RegisteredClaims{
		Subject:   sub,
		Issuer:    origin,
		Audience:  jwt.ClaimStrings{origin},
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)),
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

	unauthenticated := map[string]string{
		"missing":         "",
		"not bearer":      "Basic abc",
		"garbage":         "Bearer not-a-jwt",
		"expired":         sign(t, key, expired),
		"other key":       sign(t, otherKey, valid(owner)),
		"full-URL issuer": sign(t, key, fullURLIssuer),
		"wrong audience":  sign(t, key, wrongAudience),
		"no expiry":       sign(t, key, noExpiry),
		"no subject":      sign(t, key, valid("")),
	}
	for name, header := range unauthenticated {
		if err := v.Verify(header); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("%s: got %v, want ErrUnauthenticated", name, err)
		}
	}

	var forbidden *ForbiddenError
	if err := v.Verify(sign(t, key, valid("someone-else"))); !errors.As(err, &forbidden) || forbidden.UserID != "someone-else" {
		t.Errorf("other account: got %v, want ForbiddenError", err)
	}
	if err := v.Verify(sign(t, key, valid(owner))); err != nil {
		t.Errorf("owner: %v", err)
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

func TestNoAllowedUserRejectsEveryone(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	v, err := NewWithKeyfunc(func(*jwt.Token) (any, error) { return pub, nil }, baseURL, "")
	if err != nil {
		t.Fatal(err)
	}
	var forbidden *ForbiddenError
	if err := v.Verify(sign(t, priv, valid(owner))); !errors.As(err, &forbidden) {
		t.Errorf("got %v, want ForbiddenError", err)
	}
}

func TestNewWithKeyfuncRejectsRelativeURL(t *testing.T) {
	if _, err := NewWithKeyfunc(nil, "/neondb/auth", owner); err == nil {
		t.Error("want error for a relative base URL")
	}
}
