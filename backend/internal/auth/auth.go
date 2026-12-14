// Package auth verifies Neon Auth (Managed Better Auth) JWTs.
//
// Neon Auth signs 15-minute access tokens with EdDSA. Both iss and aud are the
// origin of NEON_AUTH_BASE_URL (scheme and host, without the path). Sign-in
// is Google only, and only Google-verified addresses are accepted. Who may
// use the app is decided by the API's users table, not here.
package auth

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
)

// ErrUnauthenticated means the token is missing, malformed, expired or not signed by Neon Auth.
var ErrUnauthenticated = errors.New("unauthenticated")

// ForbiddenError means the token is valid but the account may not use the
// app (an unverified address, or a user who is not active).
type ForbiddenError struct{ Msg string }

func (e *ForbiddenError) Error() string { return e.Msg }

// User is the caller a valid token names.
type User struct {
	ID    string // the token's sub
	Email string
}

// claims are the Neon Auth JWT claims the API reads.
type claims struct {
	jwt.RegisteredClaims
	Email         string `json:"email"`
	EmailVerified bool   `json:"emailVerified"`
}

// Verifier checks bearer tokens.
type Verifier struct {
	keyfunc jwt.Keyfunc
	origin  string
}

// New returns a Verifier that fetches signing keys from jwksURL and caches
// them, refreshing in the background until ctx ends.
func New(ctx context.Context, baseURL, jwksURL string) (*Verifier, error) {
	if jwksURL == "" {
		jwksURL = strings.TrimSuffix(baseURL, "/") + "/.well-known/jwks.json"
	}
	k, err := keyfunc.NewDefaultCtx(ctx, []string{jwksURL})
	if err != nil {
		return nil, fmt.Errorf("neon auth jwks: %w", err)
	}
	return NewWithKeyfunc(k.Keyfunc, baseURL)
}

// NewWithKeyfunc is New with the key lookup supplied by the caller (tests).
func NewWithKeyfunc(kf jwt.Keyfunc, baseURL string) (*Verifier, error) {
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("NEON_AUTH_BASE_URL must be an absolute URL")
	}
	return &Verifier{keyfunc: kf, origin: u.Scheme + "://" + u.Host}, nil
}

// Verify checks an Authorization header value ("Bearer <jwt>") and returns
// the caller.
func (v *Verifier) Verify(header string) (User, error) {
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || token == "" {
		return User{}, ErrUnauthenticated
	}
	var c claims
	_, err := jwt.ParseWithClaims(token, &c, v.keyfunc,
		jwt.WithValidMethods([]string{"EdDSA"}),
		jwt.WithIssuer(v.origin),
		jwt.WithAudience(v.origin),
		jwt.WithExpirationRequired(),
	)
	if err != nil || c.Subject == "" || c.Email == "" {
		return User{}, ErrUnauthenticated
	}
	if !c.EmailVerified {
		return User{}, &ForbiddenError{Msg: c.Email + " is not verified by Google"}
	}
	return User{ID: c.Subject, Email: c.Email}, nil
}
