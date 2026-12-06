// Package auth verifies Neon Auth (Managed Better Auth) JWTs.
//
// Neon Auth signs 15-minute access tokens with EdDSA. Both iss and aud are the
// origin of NEON_AUTH_BASE_URL (scheme and host, without the path). The app
// is single-user, so a valid token is not enough: its subject must also be
// the one allowed user ID.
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
type ForbiddenError struct{ UserID string }

func (e *ForbiddenError) Error() string {
	return fmt.Sprintf("account %s is not allowed to use this app", e.UserID)
}

// Verifier checks bearer tokens.
type Verifier struct {
	keyfunc jwt.Keyfunc
	origin  string
	userID  string
}

// New returns a Verifier that fetches signing keys from jwksURL and caches
// them, refreshing in the background until ctx ends. An empty userID rejects
// every account with a ForbiddenError, which tells the owner their ID.
func New(ctx context.Context, baseURL, jwksURL, userID string) (*Verifier, error) {
	if jwksURL == "" {
		jwksURL = strings.TrimSuffix(baseURL, "/") + "/.well-known/jwks.json"
	}
	k, err := keyfunc.NewDefaultCtx(ctx, []string{jwksURL})
	if err != nil {
		return nil, fmt.Errorf("neon auth jwks: %w", err)
	}
	return NewWithKeyfunc(k.Keyfunc, baseURL, userID)
}

// NewWithKeyfunc is New with the key lookup supplied by the caller (tests).
func NewWithKeyfunc(kf jwt.Keyfunc, baseURL, userID string) (*Verifier, error) {
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("NEON_AUTH_BASE_URL must be an absolute URL")
	}
	return &Verifier{keyfunc: kf, origin: u.Scheme + "://" + u.Host, userID: userID}, nil
}

// Verify checks an Authorization header value ("Bearer <jwt>").
func (v *Verifier) Verify(header string) error {
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || token == "" {
		return ErrUnauthenticated
	}
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(token, &claims, v.keyfunc,
		jwt.WithValidMethods([]string{"EdDSA"}),
		jwt.WithIssuer(v.origin),
		jwt.WithAudience(v.origin),
		jwt.WithExpirationRequired(),
	)
	if err != nil || claims.Subject == "" {
		return ErrUnauthenticated
	}
	if claims.Subject != v.userID {
		return &ForbiddenError{UserID: claims.Subject}
	}
	return nil
}
