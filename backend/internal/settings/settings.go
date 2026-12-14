// Package settings loads the tunable parameters stored in the settings table.
package settings

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/kobajs/study-app/backend/internal/store"
)

// Settings mirrors the rows seeded by the migrations. Every key is required,
// so a typo or a missing row fails loudly instead of silently using zero.
type Settings struct {
	WeightArea            float64
	WeightUnlock          float64
	WeightInProgress      float64
	WeightRecentArea      float64
	WeightProvisional     float64
	RecentAreaPenalties   []float64
	PickTemperature       float64
	PickTopK              int
	TimeSlack             float64
	ReviewQueueLimit      int
	MarathonDepth         int
	FirmStabilityDays     float64
	MasteredStabilityDays float64
	FSRSRequestRetention  float64
	AIDailyCallsPerUser   int
}

func Load(ctx context.Context, q *store.Queries) (Settings, error) {
	rows, err := q.ListSettings(ctx)
	if err != nil {
		return Settings{}, err
	}
	raw := make(map[string][]byte, len(rows))
	for _, r := range rows {
		raw[r.Key] = r.Value
	}
	var s Settings
	fields := []struct {
		key string
		dst any
	}{
		{"weight_area", &s.WeightArea},
		{"weight_unlock", &s.WeightUnlock},
		{"weight_in_progress", &s.WeightInProgress},
		{"weight_recent_area", &s.WeightRecentArea},
		{"weight_provisional", &s.WeightProvisional},
		{"recent_area_penalties", &s.RecentAreaPenalties},
		{"pick_temperature", &s.PickTemperature},
		{"pick_top_k", &s.PickTopK},
		{"time_slack", &s.TimeSlack},
		{"review_queue_limit", &s.ReviewQueueLimit},
		{"marathon_depth", &s.MarathonDepth},
		{"firm_stability_days", &s.FirmStabilityDays},
		{"mastered_stability_days", &s.MasteredStabilityDays},
		{"fsrs_request_retention", &s.FSRSRequestRetention},
		{"ai_daily_calls_per_user", &s.AIDailyCallsPerUser},
	}
	for _, f := range fields {
		v, ok := raw[f.key]
		if !ok {
			return Settings{}, fmt.Errorf("setting %q is missing", f.key)
		}
		if err := json.Unmarshal(v, f.dst); err != nil {
			return Settings{}, fmt.Errorf("setting %q: %w", f.key, err)
		}
	}
	return s, nil
}
