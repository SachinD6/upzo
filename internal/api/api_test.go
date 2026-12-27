package api

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SachinD6/upzo/internal/model"
	"github.com/google/uuid"
)

func TestStatusCacheMissHitStaleAndDBFailure(t *testing.T) {
	cache := NewStatusCache(5 * time.Second)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	cache.nowFn = func() time.Time { return now }

	var calls atomic.Int32
	var shouldFail atomic.Bool

	loader := func(_ context.Context) (model.PublicStatusPayload, error) {
		n := calls.Add(1)
		if shouldFail.Load() {
			return model.PublicStatusPayload{}, errors.New("db down")
		}
		return model.PublicStatusPayload{
			Page: model.StatusPage{
				Slug:  "default",
				Title: "Upzo Status",
			},
			OverallStatus: "operational",
			OverallLabel:  "All Systems Operational",
			CachedAt:      now.Add(time.Duration(n) * time.Second),
		}, nil
	}

	// 1. MISS loads synchronously.
	raw1, etag1, state1, err := cache.GetOrLoad(context.Background(), "default", loader)
	if err != nil {
		t.Fatalf("first load failed: %v", err)
	}
	if state1 != CacheMiss || etag1 == "" {
		t.Fatalf("expected MISS with ETag, got state=%s etag=%s", state1, etag1)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected 1 loader call, got %d", calls.Load())
	}

	// 2. HIT serves from cache without calling loader again.
	raw2, etag2, state2, err := cache.GetOrLoad(context.Background(), "default", loader)
	if err != nil {
		t.Fatalf("second load failed: %v", err)
	}
	if state2 != CacheHit || etag2 != etag1 || string(raw2) != string(raw1) {
		t.Fatalf("expected identical HIT, got state=%s etag=%s", state2, etag2)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected still 1 loader call, got %d", calls.Load())
	}

	// 3. Advance past TTL while DB fails: serves STALE gracefully!
	now = now.Add(10 * time.Second)
	shouldFail.Store(true)

	raw3, etag3, state3, err := cache.GetOrLoad(context.Background(), "default", loader)
	if err != nil {
		t.Fatalf("stale load should not fail: %v", err)
	}
	if state3 != CacheStale || etag3 != etag1 {
		t.Fatalf("expected STALE with previous ETag, got state=%s etag=%s", state3, etag3)
	}
	var p model.PublicStatusPayload
	if err := json.Unmarshal(raw3, &p); err != nil {
		t.Fatalf("unmarshal stale payload: %v", err)
	}
	if !p.Stale {
		t.Fatalf("expected stale=true in payload")
	}

	// Wait briefly for background refresh goroutine to finish cleanly.
	time.Sleep(50 * time.Millisecond)

	// 4. Recover DB and confirm next stale read refreshes cache.
	shouldFail.Store(false)
	_, _, state4, err := cache.GetOrLoad(context.Background(), "default", loader)
	if err != nil {
		t.Fatalf("refresh trigger load failed: %v", err)
	}
	if state4 != CacheStale {
		t.Fatalf("expected STALE while background refresh runs, got %s", state4)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		_, _, st, _ := cache.GetOrLoad(context.Background(), "default", loader)
		if st == CacheHit {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("expected cache to refresh to HIT after DB recovery")
}

func TestRenderStatusBadgeSVG(t *testing.T) {
	cases := []struct {
		status model.MonitorStatus
		uptime float64
		want   []string
	}{
		{model.StatusUp, 99.98, []string{"<svg", "up", "99.98%", "#0D9488"}},
		{model.StatusDegraded, 98.50, []string{"degraded", "98.50%", "#D97706"}},
		{model.StatusDown, 91.20, []string{"down", "91.20%", "#DC2626"}},
		{model.StatusPaused, 100.0, []string{"paused", "#64748B"}},
		{model.StatusMaintenance, 100.0, []string{"maintenance", "scheduled", "#2563EB"}},
	}

	for _, tc := range cases {
		svg := RenderStatusBadgeSVG(tc.status, tc.uptime)
		for _, sub := range tc.want {
			if !strings.Contains(svg, sub) {
				t.Errorf("badge(%s, %.2f) missing %q in:\n%s", tc.status, tc.uptime, sub, svg)
			}
		}
		if !strings.HasSuffix(svg, "</svg>") {
			t.Errorf("badge(%s) does not end with </svg>", tc.status)
		}
	}
}

func TestRenderStatusRSSValidXML(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	payload := model.PublicStatusPayload{
		Page: model.StatusPage{
			Slug:        "default",
			Title:       "Upzo Cloud Status",
			Description: "Live status feed",
		},
		ActiveIncidents: []model.Incident{
			{
				ID:          uuid.New(),
				MonitorName: "Core API",
				Title:       "Elevated Latency",
				Summary:     "Investigating EU latency.",
				Status:      model.IncidentInvestigating,
				StartedAt:   now,
				UpdatedAt:   now.Add(5 * time.Minute),
				Updates: []model.IncidentUpdate{
					{Status: model.IncidentInvestigating, Message: "Root cause analysis started."},
				},
			},
		},
		Maintenance: []model.MaintenanceWindow{
			{
				ID:        uuid.New(),
				Title:     "Postgres Upgrade",
				Message:   "Minor patch release.",
				StartsAt:  now.Add(24 * time.Hour),
				EndsAt:    now.Add(26 * time.Hour),
				CreatedAt: now,
			},
		},
	}

	raw, err := RenderStatusRSS(payload, "https://status.upzo.dev")
	if err != nil {
		t.Fatalf("RenderStatusRSS failed: %v", err)
	}
	var parsed rssFeed
	if err := xml.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("invalid RSS XML: %v\n%s", err, string(raw))
	}
	if parsed.Version != "2.0" {
		t.Fatalf("expected RSS version 2.0, got %q", parsed.Version)
	}
	if len(parsed.Channel.Items) != 2 {
		t.Fatalf("expected 2 RSS items, got %d", len(parsed.Channel.Items))
	}
	if !strings.Contains(parsed.Channel.Items[0].Title, "Elevated Latency") {
		t.Fatalf("unexpected first item title: %s", parsed.Channel.Items[0].Title)
	}
	if !strings.Contains(parsed.Channel.Items[1].Title, "Postgres Upgrade") {
		t.Fatalf("unexpected second item title: %s", parsed.Channel.Items[1].Title)
	}
}
