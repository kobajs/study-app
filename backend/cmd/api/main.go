package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kobajs/study-app/backend/db"
	"github.com/kobajs/study-app/backend/internal/ai"
	"github.com/kobajs/study-app/backend/internal/auth"
	"github.com/kobajs/study-app/backend/internal/httpapi"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	if os.Getenv("MIGRATE_ON_START") == "true" {
		if err := migrate(ctx, pool); err != nil {
			return err
		}
	}

	gen, err := newGenerator()
	if err != nil {
		return err
	}
	opts := []httpapi.Option{httpapi.WithGenerator(gen)}
	authOpt, err := authOption(ctx)
	if err != nil {
		return err
	}
	if authOpt != nil {
		opts = append(opts, authOpt)
	}
	api := httpapi.NewServer(pool, opts...)
	apiHandler, err := api.Handler()
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("/", apiHandler)
	if base := os.Getenv("NEON_AUTH_BASE_URL"); base != "" {
		proxy, err := auth.NewProxy(base)
		if err != nil {
			return err
		}
		mux.Handle(auth.ProxyPath+"/", http.StripPrefix(auth.ProxyPath, proxy))
	}
	handler := withCORS(os.Getenv("CORS_ORIGINS"), mux)

	srv := &http.Server{
		Addr:              ":" + envOr("PORT", "8080"),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errc := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", srv.Addr)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// migrate applies pending migrations. When DATABASE_URL_UNPOOLED is set (Neon
// writes it next to the pooled DATABASE_URL), migrations run over that direct
// connection: a transaction-mode pooler drops session state between statements.
func migrate(ctx context.Context, pool *pgxpool.Pool) error {
	direct, err := directURL(os.Getenv("DATABASE_URL"), os.Getenv("DATABASE_URL_UNPOOLED"))
	if err != nil {
		return err
	}
	if direct == "" {
		return db.Migrate(ctx, pool)
	}
	migratePool, err := pgxpool.New(ctx, direct)
	if err != nil {
		return err
	}
	defer migratePool.Close()
	return db.Migrate(ctx, migratePool)
}

// directURL returns direct when it is set and reaches the same database as
// pooled: same user, database and host once Neon's "-pooler" suffix is
// removed from the endpoint name. A mismatch is an error, so a stale variable
// cannot migrate a database the app does not use.
func directURL(pooled, direct string) (string, error) {
	if direct == "" {
		return "", nil
	}
	p, err := pgconn.ParseConfig(pooled)
	if err != nil {
		return "", fmt.Errorf("DATABASE_URL: %w", err)
	}
	d, err := pgconn.ParseConfig(direct)
	if err != nil {
		return "", fmt.Errorf("DATABASE_URL_UNPOOLED: %w", err)
	}
	endpoint, rest, _ := strings.Cut(p.Host, ".")
	host := strings.TrimSuffix(endpoint, "-pooler")
	if rest != "" {
		host += "." + rest
	}
	if d.Host != host || d.Database != p.Database || d.User != p.User {
		return "", errors.New("DATABASE_URL_UNPOOLED does not point at the database in DATABASE_URL")
	}
	return direct, nil
}

// authOption turns on Neon Auth when NEON_AUTH_BASE_URL is set: every route
// but /health then needs a JWT for a Google-verified address, and only active
// users get past GET /me. The address in AUTH_EMAIL becomes the admin on its
// first sign-in; everyone else waits for the admin to activate them. Running without
// auth must be explicit (AUTH_DISABLED=true, set by `make dev`), so a missing
// variable in production fails the start instead of opening the API.
func authOption(ctx context.Context) (httpapi.Option, error) {
	base := os.Getenv("NEON_AUTH_BASE_URL")
	if base == "" {
		if os.Getenv("AUTH_DISABLED") == "true" {
			slog.Warn("auth disabled: the API is open to anyone who can reach it")
			return nil, nil
		}
		return nil, errors.New("NEON_AUTH_BASE_URL is required (or AUTH_DISABLED=true for local development)")
	}
	admin := strings.TrimSpace(os.Getenv("AUTH_EMAIL"))
	if admin == "" {
		return nil, errors.New("AUTH_EMAIL is required with NEON_AUTH_BASE_URL (the admin's address)")
	}
	v, err := auth.New(ctx, base, os.Getenv("NEON_AUTH_JWKS_URL"))
	if err != nil {
		return nil, err
	}
	return httpapi.WithAuth(v.Verify, admin), nil
}

// newGenerator picks the AI provider from AI_PROVIDER:
//   - claude (default): credentials from ANTHROPIC_API_KEY (or an
//     `ant auth login` profile), model from AI_MODEL.
//   - ollama: a local model for free testing; OLLAMA_MODEL is required,
//     OLLAMA_URL defaults to http://localhost:11434.
//
// Missing credentials or models are reported when generating (502 with a hint).
func newGenerator() (ai.Generator, error) {
	switch p := envOr("AI_PROVIDER", "claude"); p {
	case "claude":
		return ai.NewClaude(os.Getenv("AI_MODEL")), nil
	case "ollama":
		return ai.NewOllama(os.Getenv("OLLAMA_URL"), os.Getenv("OLLAMA_MODEL")), nil
	default:
		return nil, fmt.Errorf("unknown AI_PROVIDER %q (want claude or ollama)", p)
	}
}

// withCORS allows only the listed origins (comma-separated), with
// credentials so the Neon Auth proxy's cookies reach the API from the app.
// In dev, Vite proxies /api, so CORS is not needed.
func withCORS(origins string, next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, o := range strings.Split(origins, ",") {
		if o = strings.TrimSpace(o); o != "" {
			allowed[o] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); allowed[origin] {
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Vary", "Origin")
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Neon-Client-Info")
			// The Neon Auth SDK reads the JWT from this response header.
			h.Set("Access-Control-Expose-Headers", "set-auth-jwt")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
