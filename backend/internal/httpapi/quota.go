package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/kobajs/study-app/backend/internal/settings"
	"github.com/kobajs/study-app/backend/internal/store"
)

// takeAICall counts one AI request against the caller's daily quota
// (ai_daily_calls_per_user, per UTC day) before the provider is called.
// Past the quota it answers 429 with Retry-After until the next UTC day.
// The count is taken atomically, so parallel requests cannot all pass.
func (s *Server) takeAICall(ctx context.Context) error {
	cfg, err := settings.Load(ctx, s.q)
	if err != nil {
		return err
	}
	now := s.now().UTC()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	calls, err := s.q.TakeAICall(ctx, store.TakeAICallParams{UserID: uid(ctx), Now: now})
	if err != nil {
		return err
	}
	if int(calls) <= cfg.AIDailyCallsPerUser {
		return nil
	}
	retry := int(day.AddDate(0, 0, 1).Sub(now).Seconds()) + 1
	return &httpError{
		status:     http.StatusTooManyRequests,
		msg:        fmt.Sprintf("you have used today's %d AI requests; try again tomorrow (UTC)", cfg.AIDailyCallsPerUser),
		retryAfter: retry,
	}
}
