// Package auth verifies Neon Auth (Managed Better Auth) JWTs.
//
// Neon Auth signs 15-minute access tokens with EdDSA. Both iss and aud are the
// origin of NEON_AUTH_BASE_URL (scheme and host, without the path). The app
// is single-user and signs in with Google only, so a valid token is not
// enough: its email must be the one allowed address, verified by Google.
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

// ForbiddenError means the token is valid but belongs to another account.
type ForbiddenError struct{ Email string }

func (e *ForbiddenError) Error() string {
	return fmt.Sprintf("%s is not allowed to use this app", e.Email)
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
	email   string
}

// New returns a Verifier that fetches signing keys from jwksURL and caches
// them, refreshing in the background until ctx ends. Only tokens for the
// verified address email (compared case-insensitively) pass.
func New(ctx context.Context, baseURL, jwksURL, email string) (*Verifier, error) {
	if jwksURL == "" {
		jwksURL = strings.TrimSuffix(baseURL, "/") + "/.well-known/jwks.json"
	}
	k, err := keyfunc.NewDefaultCtx(ctx, []string{jwksURL})
	if err != nil {
		return nil, fmt.Errorf("neon auth jwks: %w", err)
	}
	return NewWithKeyfunc(k.Keyfunc, baseURL, email)
}

// NewWithKeyfunc is New with the key lookup supplied by the caller (tests).
func NewWithKeyfunc(kf jwt.Keyfunc, baseURL, email string) (*Verifier, error) {
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("NEON_AUTH_BASE_URL must be an absolute URL")
	}
	email = strings.TrimSpace(email)
	if email == "" {
		return nil, fmt.Errorf("AUTH_EMAIL is required")
	}
	return &Verifier{keyfunc: kf, origin: u.Scheme + "://" + u.Host, email: email}, nil
}

// Verify checks an Authorization header value ("Bearer <jwt>").
func (v *Verifier) Verify(header string) error {
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || token == "" {
		return ErrUnauthenticated
	}
	var c claims
	_, err := jwt.ParseWithClaims(token, &c, v.keyfunc,
		jwt.WithValidMethods([]string{"EdDSA"}),
		jwt.WithIssuer(v.origin),
		jwt.WithAudience(v.origin),
		jwt.WithExpirationRequired(),
	)
	if err != nil || c.Subject == "" || c.Email == "" {
		return ErrUnauthenticated
	}
	if !c.EmailVerified || !strings.EqualFold(c.Email, v.email) {
		return &ForbiddenError{Email: c.Email}
	}
	return nil
}
