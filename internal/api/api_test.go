package api

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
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

func TestParseImportMonitorsJSONAndYAML(t *testing.T) {
	jsonMons, err := parseImportMonitors("application/json", "", []byte(`{"monitors":[{"name":"API","type":"http","target":"https://api.example.com"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(jsonMons) != 1 || jsonMons[0].Name != "API" {
		t.Fatalf("json import: %+v", jsonMons)
	}

	yamlDoc := []byte("version: 1\nmonitors:\n  - slug: core-api\n    name: Core API\n    type: http\n    target: https://api.example.com/health\n")
	yamlMons, err := parseImportMonitors("application/yaml", "", yamlDoc)
	if err != nil {
		t.Fatal(err)
	}
	if len(yamlMons) != 1 || yamlMons[0].Slug != "core-api" || yamlMons[0].Target != "https://api.example.com/health" {
		t.Fatalf("yaml import: %+v", yamlMons)
	}

	fieldMons, err := parseImportMonitors("application/json", "", []byte(`{"format":"yaml","yaml":"monitors:\n  - name: Edge\n    type: http\n    target: https://edge.example.com\n"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(fieldMons) != 1 || fieldMons[0].Name != "Edge" {
		t.Fatalf("format=yaml field: %+v", fieldMons)
	}
}

func reqFromIP(ip string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = ip + ":1234"
	return r
}

func TestIPLimiterRateLimitAndExpiry(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	l := newIPLimiter(2, time.Minute)
	l.nowFn = func() time.Time { return now }
	l.lastCleanup = now

	if !l.allow(reqFromIP("192.0.2.1")) || !l.allow(reqFromIP("192.0.2.1")) {
		t.Fatal("first two requests should be allowed")
	}
	if l.allow(reqFromIP("192.0.2.1")) {
		t.Fatal("third request inside window should be rate limited")
	}
	// A different IP has its own bucket.
	if !l.allow(reqFromIP("192.0.2.2")) {
		t.Fatal("different IP should be allowed")
	}
	// After the window passes, the bucket is usable again.
	now = now.Add(2 * time.Minute)
	if !l.allow(reqFromIP("192.0.2.1")) {
		t.Fatal("request after window expiry should be allowed")
	}
}

func TestIPLimiterEvictsExpiredAndCapsIPs(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	l := newIPLimiter(10, time.Minute)
	l.nowFn = func() time.Time { return now }
	l.lastCleanup = now
	l.maxIPs = 3

	l.allow(reqFromIP("192.0.2.1"))
	l.allow(reqFromIP("192.0.2.2"))
	// Advance past the window and the cleanup interval: the next allow()
	// runs lazy cleanup and evicts both expired IPs.
	now = now.Add(2 * time.Minute)
	l.allow(reqFromIP("192.0.2.3"))
	l.mu.Lock()
	n := len(l.buckets)
	_, has1 := l.buckets["192.0.2.1"]
	_, has2 := l.buckets["192.0.2.2"]
	l.mu.Unlock()
	if n != 1 || has1 || has2 {
		t.Fatalf("expired IPs should be evicted, buckets=%d has1=%v has2=%v", n, has1, has2)
	}

	// Cap: many distinct IPs never grow the map past maxIPs; the stalest go.
	now = now.Add(time.Second)
	l.allow(reqFromIP("192.0.2.4"))
	now = now.Add(time.Second)
	l.allow(reqFromIP("192.0.2.5"))
	now = now.Add(time.Second)
	l.allow(reqFromIP("192.0.2.6"))
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.buckets) > 3 {
		t.Fatalf("buckets grew past cap: %d", len(l.buckets))
	}
	if _, ok := l.buckets["192.0.2.6"]; !ok {
		t.Fatalf("newest IP should be tracked, buckets=%v", l.buckets)
	}
}

func TestStatusCacheBoundAndErrorsNotCached(t *testing.T) {
	cache := NewStatusCache(time.Minute)
	cache.maxEntries = 3
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	cache.nowFn = func() time.Time { return now }

	loaderFor := func(slug string) func(context.Context) (model.PublicStatusPayload, error) {
		return func(context.Context) (model.PublicStatusPayload, error) {
			return model.PublicStatusPayload{Page: model.StatusPage{Slug: slug}}, nil
		}
	}
	for _, slug := range []string{"a", "b", "c", "d"} {
		if _, _, _, err := cache.GetOrLoad(context.Background(), slug, loaderFor(slug)); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second)
	}
	cache.mu.RLock()
	n := len(cache.entries)
	_, hasA := cache.entries["a"]
	cache.mu.RUnlock()
	if n > 3 {
		t.Fatalf("status cache grew past bound: %d", n)
	}
	if hasA {
		t.Fatalf("oldest slug should have been evicted")
	}

	// Loader errors (e.g. not-found for a probed slug) are never cached and
	// the loader runs again on the next request.
	var calls atomic.Int32
	errLoader := func(context.Context) (model.PublicStatusPayload, error) {
		calls.Add(1)
		return model.PublicStatusPayload{}, errors.New("not found")
	}
	for i := 0; i < 2; i++ {
		if _, _, _, err := cache.GetOrLoad(context.Background(), "missing", errLoader); err == nil {
			t.Fatal("expected loader error")
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("error result must not be cached, loader calls=%d", calls.Load())
	}
	cache.mu.RLock()
	_, cached := cache.entries["missing"]
	cache.mu.RUnlock()
	if cached {
		t.Fatal("missing slug must not enter the cache")
	}
}

func TestBadgeCacheTTLBoundAndETag(t *testing.T) {
	c := NewBadgeCache()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	c.nowFn = func() time.Time { return now }
	c.maxEntries = 2

	if _, _, hit := c.Get("core-api"); hit {
		t.Fatal("empty cache should miss")
	}
	etag := c.Put("core-api", []byte("<svg>up</svg>"))
	if etag == "" || !strings.HasPrefix(etag, "\"") {
		t.Fatalf("expected quoted ETag, got %q", etag)
	}
	svg, etag2, hit := c.Get("core-api")
	if !hit || etag2 != etag || string(svg) != "<svg>up</svg>" {
		t.Fatalf("expected HIT with same ETag, got hit=%v etag=%s body=%s", hit, etag2, svg)
	}
	// TTL expiry.
	now = now.Add(BadgeCacheTTL + time.Second)
	if _, _, hit := c.Get("core-api"); hit {
		t.Fatal("entry should expire after TTL")
	}
	c.Put("core-api", []byte("<svg>v2</svg>"))
	c.Invalidate("core-api")
	if _, _, hit := c.Get("core-api"); hit {
		t.Fatal("invalidated entry should miss")
	}
	// Bound.
	c.Put("a", []byte("a"))
	c.Put("b", []byte("b"))
	c.Put("c", []byte("c"))
	c.mu.RLock()
	n := len(c.entries)
	c.mu.RUnlock()
	if n > 2 {
		t.Fatalf("badge cache grew past bound: %d", n)
	}
}

func TestPublicBadgeHandlerCacheHeaders(t *testing.T) {
	srv := NewServer(Options{})
	svg := []byte(RenderStatusBadgeSVG(model.StatusUp, 99.98))
	etag := srv.badgeCache.Put("core-api", svg)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/badge/core-api.svg", nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("badge status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-Upzo-Cache"); got != "HIT" {
		t.Fatalf("expected X-Upzo-Cache HIT, got %q", got)
	}
	if got := rec.Header().Get("ETag"); got != etag {
		t.Fatalf("expected ETag %s, got %q", etag, got)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/public/badge/core-api.svg", nil)
	req.Header.Set("If-None-Match", etag)
	req.Header.Set("Accept-Encoding", "gzip")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("If-None-Match should yield 304, got %d", rec.Code)
	}
	if rec.Header().Get("Content-Encoding") != "" {
		t.Fatalf("304 must not set Content-Encoding, got %q", rec.Header().Get("Content-Encoding"))
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("304 must have empty body, got %q", rec.Body.String())
	}

	// Weak ETag comparison should also match.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/public/badge/core-api.svg", nil)
	req.Header.Set("If-None-Match", "W/"+etag)
	req.Header.Set("Accept-Encoding", "gzip")
	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("weak If-None-Match should yield 304, got %d", rec.Code)
	}
}

func TestClientIPIgnoresUntrustedHeaders(t *testing.T) {
	prev := trustedProxyCIDRs
	trustedProxyCIDRs = nil
	defer func() { trustedProxyCIDRs = prev }()

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.10:5555"
	req.Header.Set("X-Forwarded-For", "198.51.100.1")
	req.Header.Set("X-Real-IP", "198.51.100.2")
	req.Header.Set("True-Client-IP", "198.51.100.3")
	if got := clientIP(req); got != "203.0.113.10" {
		t.Fatalf("expected RemoteAddr host when no trusted proxies configured, got %q", got)
	}

	// When the immediate peer IS a trusted proxy, walk XFF right-to-left.
	t.Setenv("UPZO_TRUSTED_PROXIES", "10.0.0.0/8")
	trustedProxyCIDRs = loadTrustedProxyCIDRs()
	req.RemoteAddr = "10.1.2.3:8080"
	req.Header.Set("X-Forwarded-For", "198.51.100.99, 203.0.113.42, 10.2.3.4")
	if got := clientIP(req); got != "203.0.113.42" {
		t.Fatalf("expected rightmost untrusted XFF IP, got %q", got)
	}
}

func TestImportHeartbeatGraceRoundTrip(t *testing.T) {
	doc := []byte("version: 1\nmonitors:\n  - name: Cron\n    type: heartbeat\n    target: cron\n    interval_seconds: 300\n    heartbeat_grace_seconds: 120\n")
	mons, err := parseImportMonitors("application/yaml", "", doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(mons) != 1 || mons[0].HeartbeatGraceSeconds != 120 {
		t.Fatalf("expected heartbeat_grace_seconds=120, got %+v", mons)
	}
}

func TestStatusCacheInvalidateDuringRefresh(t *testing.T) {
	cache := NewStatusCache(time.Minute)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	cache.nowFn = func() time.Time { return now }

	cache.store("demo", model.PublicStatusPayload{Page: model.StatusPage{Slug: "demo", Title: "v1"}})
	now = now.Add(2 * time.Minute) // expire

	started := make(chan struct{})
	release := make(chan struct{})
	_, _, state, err := cache.GetOrLoad(context.Background(), "demo", func(context.Context) (model.PublicStatusPayload, error) {
		close(started)
		<-release
		return model.PublicStatusPayload{Page: model.StatusPage{Slug: "demo", Title: "stale-refresh"}}, nil
	})
	if err != nil || state != CacheStale {
		t.Fatalf("expected STALE, got state=%s err=%v", state, err)
	}
	<-started
	cache.Invalidate("demo")
	close(release)
	time.Sleep(30 * time.Millisecond)

	cache.mu.RLock()
	_, exists := cache.entries["demo"]
	cache.mu.RUnlock()
	if exists {
		t.Fatal("stale refresh must not repopulate invalidated slug")
	}
}

func TestCompressUnlessSSE(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
	})
	h := compressUnlessSSE()(inner)

	// JSON path is gzipped when the client accepts it.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/overview", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("expected gzip for JSON, got %q", got)
	}
	gz, err := gzip.NewReader(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != `{"ok":true}` {
		t.Fatalf("decompressed body=%q", plain)
	}

	// SSE path (by URL and by Accept) is never compressed and still flushes.
	for _, tc := range []struct {
		name   string
		path   string
		accept string
	}{
		{"by path", "/api/v1/events", ""},
		{"by accept", "/api/v1/overview", "text/event-stream"},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		if tc.accept != "" {
			req.Header.Set("Accept", tc.accept)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("%s: SSE must not be compressed, got Content-Encoding %q", tc.name, got)
		}
		if !rec.Flushed {
			t.Fatalf("%s: handler flush must reach the client", tc.name)
		}
		if rec.Body.String() != `{"ok":true}` {
			t.Fatalf("%s: body=%q", tc.name, rec.Body.String())
		}
	}
}
