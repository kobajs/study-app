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
