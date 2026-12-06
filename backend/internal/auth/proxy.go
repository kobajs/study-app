package auth

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// ProxyPath is where the API serves Neon Auth. The browser talks to Neon Auth
// through it, so the session cookies belong to the API's site instead of
// Neon's: browsers that block third-party cookies (Safari) keep the session.
const ProxyPath = "/api/auth"

// NewProxy forwards ProxyPath/* to NEON_AUTH_BASE_URL/*. Mount it with the
// prefix stripped. The browser's Origin is kept, so Neon Auth still checks it
// against the branch's trusted domains. Neon's CORS headers are dropped (the
// API's own CORS middleware answers for its origin), and any Domain attribute
// on Set-Cookie is removed so cookies bind to the API's host.
func NewProxy(baseURL string) (http.Handler, error) {
	target, err := url.Parse(baseURL)
	if err != nil || target.Scheme == "" || target.Host == "" {
		return nil, fmt.Errorf("NEON_AUTH_BASE_URL must be an absolute URL")
	}
	return &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			// Neon Auth needs no API credentials; never forward them.
			r.Out.Header.Del("Authorization")
		},
		ModifyResponse: func(res *http.Response) error {
			for k := range res.Header {
				if strings.HasPrefix(http.CanonicalHeaderKey(k), "Access-Control-") {
					res.Header.Del(k)
				}
			}
			if cookies := res.Header.Values("Set-Cookie"); len(cookies) > 0 {
				res.Header.Del("Set-Cookie")
				for _, c := range cookies {
					res.Header.Add("Set-Cookie", stripDomain(c))
				}
			}
			return nil
		},
	}, nil
}

// stripDomain removes the Domain attribute from a Set-Cookie value.
func stripDomain(cookie string) string {
	parts := strings.Split(cookie, ";")
	kept := parts[:1]
	for _, p := range parts[1:] {
		name, _, _ := strings.Cut(strings.TrimSpace(p), "=")
		if strings.EqualFold(name, "domain") {
			continue
		}
		kept = append(kept, p)
	}
	return strings.Join(kept, ";")
}
