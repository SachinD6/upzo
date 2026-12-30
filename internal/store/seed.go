package store

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"time"

	"github.com/SachinD6/upzo/internal/auth"
	"github.com/SachinD6/upzo/internal/model"
	"github.com/google/uuid"
)

const seedAdvisoryLockID int64 = 7283910422

// SeedDemo inserts a realistic, idempotent demo dataset if and only if no monitors exist.
// Users are intentionally NOT seeded so the first-run setup flow remains clean and secure.
func SeedDemo(ctx context.Context, s *Store, regions []string) error {
	if len(regions) == 0 {
		regions = []string{"default"}
	}
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire connection for seed: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, seedAdvisoryLockID); err != nil {
		return fmt.Errorf("acquire seed advisory lock: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, seedAdvisoryLockID)
	}()

	var existing int
	if err := conn.QueryRow(ctx, `SELECT COUNT(*) FROM monitors`).Scan(&existing); err != nil {
		return fmt.Errorf("check existing monitors: %w", err)
	}
	if existing > 0 {
		return nil
	}

	now := time.Now().UTC()
	rng := rand.New(rand.NewSource(42))

	// 1. Seed probes for the configured regions.
	probeDefs := make([]struct {
		name   string
		region string
	}, 0, len(regions))
	for _, region := range regions {
		if region == "" {
			region = "default"
		}
		probeDefs = append(probeDefs, struct {
			name   string
			region string
		}{"edge-" + region, region})
	}
	for _, p := range probeDefs {
		_, hash, err := auth.GenerateProbeToken()
		if err != nil {
			return err
		}
		_, err = s.pool.Exec(ctx, `
			INSERT INTO probes (name, region, is_private, token_hash, version, last_seen_at, metadata)
			VALUES ($1, $2, false, $3, '0.1.0', $4, '{"provider":"upzo-demo"}'::jsonb)
			ON CONFLICT (name) DO NOTHING
		`, p.name, p.region, hash, now.Add(-15*time.Second))
		if err != nil {
			return fmt.Errorf("seed probe %s: %w", p.name, err)
		}
	}

	// 2. Seed sample notification channels (Telegram disabled until token is entered).
	tgCfg := json.RawMessage(`{"bot_token":"","chat_id":""}`)
	if _, err := s.CreateChannel(ctx, model.NotificationChannel{
		Name:    "Ops Telegram (Demo)",
		Type:    model.ChannelTelegram,
		Config:  tgCfg,
		Events:  []string{"down", "recovered", "degraded", "tls_expiring", "domain_expiring"},
		Enabled: false,
	}); err != nil {
		return fmt.Errorf("seed telegram channel: %w", err)
	}
	whCfg := json.RawMessage(`{"url":"https://hooks.example.com/upzo-alerts"}`)
	if _, err := s.CreateChannel(ctx, model.NotificationChannel{
		Name:    "Incident Webhook (Example)",
		Type:    model.ChannelWebhook,
		Config:  whCfg,
		Events:  []string{"down", "recovered"},
		Enabled: false,
	}); err != nil {
		return fmt.Errorf("seed webhook channel: %w", err)
	}

	// 3. Seed 6 realistic monitors.
	regions3 := regions
	quorum := 1
	if len(regions3) > 1 {
		quorum = 2
	}
	primaryRegion := regions3[0]
	tlsRegion := regions3[0]
	tlsExp := now.Add(47 * 24 * time.Hour)

	type seedMon struct {
		mon       model.Monitor
		status    model.MonitorStatus
		baseLatMs int
		group     string
		errMsg    string
		tlsExpiry *time.Time
	}

	hbTok, _ := auth.GenerateHeartbeatToken()
	defs := []seedMon{
		{
			mon: model.Monitor{
				Slug: "core-api", Name: "Core API", Type: model.MonitorHTTP,
				Target: "https://api.upzo.dev/healthz", Method: "GET",
				IntervalSeconds: 30, TimeoutMs: 5000,
				Assertions: model.Assertions{StatusCodes: []int{200}, MaxLatencyMs: 600},
				Regions:    regions3, QuorumThreshold: quorum, FailureThreshold: 2, RecoveryThreshold: 2,
				FollowRedirects: true, VerifyTLS: true, Tags: []string{"prod", "api"},
			},
			status: model.StatusUp, baseLatMs: 42, group: "Core Platform", tlsExpiry: &tlsExp,
		},
		{
			mon: model.Monitor{
				Slug: "web-dashboard", Name: "Web Dashboard", Type: model.MonitorHTTP,
				Target: "https://app.upzo.dev", Method: "GET",
				IntervalSeconds: 60, TimeoutMs: 8000,
				Assertions: model.Assertions{StatusCodes: []int{200}, BodyContains: "Upzo"},
				Regions:    regions3, QuorumThreshold: quorum, FailureThreshold: 2, RecoveryThreshold: 2,
				FollowRedirects: true, VerifyTLS: true, Tags: []string{"prod", "frontend"},
			},
			status: model.StatusUp, baseLatMs: 85, group: "Core Platform", tlsExpiry: &tlsExp,
		},
		{
			mon: model.Monitor{
				Slug: "checkout-service", Name: "Checkout Service", Type: model.MonitorHTTP,
				Target: "https://checkout.upzo.dev/api/status", Method: "GET",
				IntervalSeconds: 30, TimeoutMs: 6000,
				Assertions: model.Assertions{StatusCodes: []int{200}, MaxLatencyMs: 500},
				Regions:    regions3, QuorumThreshold: quorum, FailureThreshold: 2, RecoveryThreshold: 2,
				FollowRedirects: true, VerifyTLS: true, Tags: []string{"prod", "payments"},
			},
			status: model.StatusDegraded, baseLatMs: 640, group: "Core Platform",
			errMsg: fmt.Sprintf("Elevated TTFB latency detected (p95 > 500ms in %s)", primaryRegion), tlsExpiry: &tlsExp,
		},
		{
			mon: model.Monitor{
				Slug: "auth-tls-cert", Name: "Auth TLS Certificate", Type: model.MonitorTLS,
				Target: "auth.upzo.dev:443", IntervalSeconds: 3600, TimeoutMs: 5000,
				Regions: []string{tlsRegion}, QuorumThreshold: 1,
				FailureThreshold: 2, RecoveryThreshold: 1, VerifyTLS: true, TLSWarnDays: 14,
				Tags: []string{"security", "tls"},
			},
			status: model.StatusUp, baseLatMs: 28, group: "Edge & Security", tlsExpiry: &tlsExp,
		},
		{
			mon: model.Monitor{
				Slug: "primary-dns", Name: "Primary DNS", Type: model.MonitorDNS,
				Target: "upzo.dev", IntervalSeconds: 120, TimeoutMs: 4000,
				DNSRecordType: "A", DNSExpected: "104.21.10.5",
				Regions: regions3, QuorumThreshold: quorum, FailureThreshold: 2, RecoveryThreshold: 2,
				Tags: []string{"edge", "dns"},
			},
			status: model.StatusUp, baseLatMs: 14, group: "Edge & Security",
		},
		{
			mon: model.Monitor{
				Slug: "nightly-backup-cron", Name: "Nightly Backup Cron", Type: model.MonitorHeartbeat,
				Target: "heartbeat://nightly-backup-cron", IntervalSeconds: 86400, TimeoutMs: 10000,
				HeartbeatToken: &hbTok, Regions: []string{"default"}, QuorumThreshold: 1,
				FailureThreshold: 1, RecoveryThreshold: 1, Tags: []string{"cron", "backup"},
			},
			status: model.StatusUp, baseLatMs: 0, group: "Background Jobs",
		},
	}

	groupItems := map[string][]StatusPageMonitorInput{}
	createdBySlug := map[string]model.Monitor{}

	for _, d := range defs {
		m, err := s.CreateMonitor(ctx, d.mon)
		if err != nil {
			return fmt.Errorf("seed monitor %s: %w", d.mon.Slug, err)
		}
		createdBySlug[m.Slug] = m
		groupItems[d.group] = append(groupItems[d.group], StatusPageMonitorInput{
			MonitorID:   m.ID,
			DisplayName: m.Name,
			Position:    len(groupItems[d.group]),
		})

		lastLat := d.baseLatMs
		_, err = s.pool.Exec(ctx, `
			UPDATE monitors
			SET status = $2, last_checked_at = $3, last_latency_ms = $4,
			    last_error = $5, last_tls_expiry = $6, consecutive_successes = 12
			WHERE id = $1
		`, m.ID, string(d.status), now.Add(-20*time.Second), lastLat, d.errMsg, d.tlsExpiry)
		if err != nil {
			return fmt.Errorf("update seeded monitor state %s: %w", m.Slug, err)
		}

		// 30 days of hourly rollups.
		if err := seedHourlyRollups(ctx, s, m.ID, d.baseLatMs, d.status, now, rng); err != nil {
			return fmt.Errorf("seed rollups %s: %w", m.Slug, err)
		}

		// Per-region state + 60 recent check_results with DNS/TCP/TLS/TTFB breakdown.
		if m.Type != model.MonitorHeartbeat {
			if err := seedRecentChecks(ctx, s, m.ID, m.Regions, d.baseLatMs, d.status, d.errMsg, d.tlsExpiry, now, rng); err != nil {
				return fmt.Errorf("seed recent checks %s: %w", m.Slug, err)
			}
		} else {
			_, _ = s.pool.Exec(ctx, `
				INSERT INTO monitor_region_state (monitor_id, region, ok, status_code, latency_ms, error_message, checked_at)
				VALUES ($1, 'inbound', true, 200, 0, '', $2)
			`, m.ID, now.Add(-4*time.Hour))
		}
	}

	// 4. Seed 1 resolved past incident on Core API.
	coreAPI := createdBySlug["core-api"]
	pastStart := now.Add(-6 * 24 * time.Hour)
	pastResolved := pastStart.Add(22 * time.Minute)
	var pastIncID uuid.UUID
	evidencePast := json.RawMessage(`{"regions_failed":["us-east-1","eu-central-1"],"http_status":503,"root_cause":"pgbouncer pool exhaustion during deploy"}`)
	if err := s.pool.QueryRow(ctx, `
		INSERT INTO incidents (monitor_id, title, summary, status, severity, source, public, acknowledged_at, acknowledged_by, evidence, started_at, resolved_at, created_at, updated_at)
		VALUES ($1, 'Core API Elevated 503 Responses', 'Brief connection pool exhaustion following a rolling deploy.', 'resolved', 'major', 'auto', true, $2, 'oncall', $3, $4, $5, $4, $5)
		RETURNING id
	`, coreAPI.ID, pastStart.Add(3*time.Minute), evidencePast, pastStart, pastResolved).Scan(&pastIncID); err != nil {
		return fmt.Errorf("seed past incident: %w", err)
	}
	for _, u := range []struct {
		offset time.Duration
		status string
		msg    string
		author string
	}{
		{0, "investigating", "Quorum failure detected across us-east-1 and eu-central-1 (HTTP 503).", "system"},
		{5 * time.Minute, "identified", "Identified saturated database connection pool on primary cluster.", "oncall"},
		{14 * time.Minute, "monitoring", "Rolled back canary config and drained stale connections. Error rate dropping.", "oncall"},
		{22 * time.Minute, "resolved", "All regions passing health checks for 5 consecutive minutes. Incident resolved.", "system"},
	} {
		_, _ = s.pool.Exec(ctx, `
			INSERT INTO incident_updates (incident_id, status, message, author, created_at)
			VALUES ($1, $2, $3, $4, $5)
		`, pastIncID, u.status, u.msg, u.author, pastStart.Add(u.offset))
	}

	// 5. Seed 1 active minor degraded incident on Checkout Service.
	checkout := createdBySlug["checkout-service"]
	actStart := now.Add(-38 * time.Minute)
	var actIncID uuid.UUID
	evidenceAct := json.RawMessage(`{"region":"eu-central-1","p95_latency_ms":910,"threshold_ms":500,"status_code":200}`)
	if err := s.pool.QueryRow(ctx, `
		INSERT INTO incidents (monitor_id, title, summary, status, severity, source, public, evidence, started_at, created_at, updated_at)
		VALUES ($1, 'Checkout Service Latency Spike (EU)', 'Elevated TTFB latency impacting payment validation in eu-central-1.', 'monitoring', 'minor', 'auto', true, $2, $3, $3, $4)
		RETURNING id
	`, checkout.ID, evidenceAct, actStart, now.Add(-12*time.Minute)).Scan(&actIncID); err != nil {
		return fmt.Errorf("seed active incident: %w", err)
	}
	for _, u := range []struct {
		offset time.Duration
		status string
		msg    string
		author string
	}{
		{0, "investigating", "TTFB latency exceeded 500ms assertion threshold in eu-central-1.", "system"},
		{16 * time.Minute, "identified", "Upstream card processor gateway experiencing regional queuing delays.", "oncall"},
		{26 * time.Minute, "monitoring", "Rerouted EU checkout traffic through secondary POP; latency recovering.", "oncall"},
	} {
		_, _ = s.pool.Exec(ctx, `
			INSERT INTO incident_updates (incident_id, status, message, author, created_at)
			VALUES ($1, $2, $3, $4, $5)
		`, actIncID, u.status, u.msg, u.author, actStart.Add(u.offset))
	}

	// 6. Seed 1 upcoming maintenance window.
	if _, err := s.CreateMaintenanceWindow(ctx, model.MaintenanceWindow{
		Title:      "PostgreSQL 16 Minor Upgrade",
		Message:    "Planned zero-downtime failover and minor patch upgrade. Brief elevated latency may occur.",
		MonitorIDs: []uuid.UUID{coreAPI.ID, checkout.ID},
		StartsAt:   now.Add(48 * time.Hour),
		EndsAt:     now.Add(50 * time.Hour),
	}); err != nil {
		return fmt.Errorf("seed maintenance window: %w", err)
	}

	// 7. Seed default public status page.
	if _, err := s.CreateStatusPage(ctx, StatusPageInput{
		Slug:        "default",
		Title:       "Upzo Cloud Status",
		Description: "Real-time availability, latency, and incident history for Upzo infrastructure.",
		AccentColor: "#0D9488",
		Theme:       "system",
		Groups: []StatusPageGroupInput{
			{Name: "Core Platform", Position: 0, Items: groupItems["Core Platform"]},
			{Name: "Edge & Security", Position: 1, Items: groupItems["Edge & Security"]},
			{Name: "Background Jobs", Position: 2, Items: groupItems["Background Jobs"]},
		},
	}); err != nil {
		return fmt.Errorf("seed status page: %w", err)
	}

	return nil
}

func seedHourlyRollups(ctx context.Context, s *Store, monitorID uuid.UUID, baseLat int, status model.MonitorStatus, now time.Time, rng *rand.Rand) error {
	startHour := now.Truncate(time.Hour).Add(-30 * 24 * time.Hour)
	hours := 30 * 24

	for h := 0; h < hours; h++ {
		bucket := startHour.Add(time.Duration(h) * time.Hour)
		total := 60
		ok := total
		latMult := 1.0

		// Sprinkle a realistic past blip ~6 days ago (144 hours from now)
		hoursAgo := hours - h
		if hoursAgo == 144 || hoursAgo == 145 {
			ok = 46
			latMult = 2.1
		} else if status == model.StatusDegraded && hoursAgo <= 2 {
			ok = 54
			latMult = 1.45
		} else if rng.Float64() < 0.01 {
			ok = total - 1
		}

		avg := math.Max(0, float64(baseLat)*latMult*(0.85+rng.Float64()*0.3))
		p95 := avg * (1.25 + rng.Float64()*0.25)
		minLat := int(math.Max(0, avg*0.65))
		maxLat := int(p95 * 1.15)

		if _, err := s.pool.Exec(ctx, `
			INSERT INTO monitor_hourly_rollups (bucket, monitor_id, total_checks, ok_checks, avg_latency_ms, p95_latency_ms, min_latency_ms, max_latency_ms)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (monitor_id, bucket) DO NOTHING
		`, bucket, monitorID, total, ok, round2(avg), round2(p95), minLat, maxLat); err != nil {
			return err
		}
	}
	return nil
}

func seedRecentChecks(
	ctx context.Context,
	s *Store,
	monitorID uuid.UUID,
	regions []string,
	baseLat int,
	status model.MonitorStatus,
	errMsg string,
	tlsExpiry *time.Time,
	now time.Time,
	rng *rand.Rand,
) error {
	for i := 59; i >= 0; i-- {
		region := regions[i%len(regions)]
		checkedAt := now.Add(-time.Duration(i) * time.Minute)
		jitter := 0.8 + rng.Float64()*0.45
		lat := int(math.Max(4, float64(baseLat)*jitter))
		if status == model.StatusDegraded && region == "eu-central-1" && i < 35 {
			lat = int(float64(lat) * 1.4)
		}

		dnsMs := max(1, int(float64(lat)*0.12))
		tcpMs := max(1, int(float64(lat)*0.18))
		tlsMs := max(0, int(float64(lat)*0.22))
		ttfbMs := max(1, int(float64(lat)*0.40))
		transferMs := max(0, lat-dnsMs-tcpMs-tlsMs-ttfbMs)

		ok := true
		code := 200
		msg := ""
		if status == model.StatusDegraded && region == "eu-central-1" && i%6 == 0 && i < 35 {
			ok = false
			msg = errMsg
		}

		if _, err := s.pool.Exec(ctx, `
			INSERT INTO check_results (time, monitor_id, region, ok, status_code, latency_ms, dns_ms, tcp_ms, tls_ms, ttfb_ms, transfer_ms, tls_expiry, error_message)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		`, checkedAt, monitorID, region, ok, code, lat, dnsMs, tcpMs, tlsMs, ttfbMs, transferMs, tlsExpiry, msg); err != nil {
			return err
		}

		if i < len(regions) {
			if _, err := s.pool.Exec(ctx, `
				INSERT INTO monitor_region_state (monitor_id, region, ok, status_code, latency_ms, dns_ms, tcp_ms, tls_ms, ttfb_ms, transfer_ms, tls_expiry, error_message, checked_at)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
				ON CONFLICT (monitor_id, region) DO UPDATE SET
					ok = EXCLUDED.ok, status_code = EXCLUDED.status_code, latency_ms = EXCLUDED.latency_ms,
					dns_ms = EXCLUDED.dns_ms, tcp_ms = EXCLUDED.tcp_ms, tls_ms = EXCLUDED.tls_ms,
					ttfb_ms = EXCLUDED.ttfb_ms, transfer_ms = EXCLUDED.transfer_ms, tls_expiry = EXCLUDED.tls_expiry,
					error_message = EXCLUDED.error_message, checked_at = EXCLUDED.checked_at
			`, monitorID, region, ok, code, lat, dnsMs, tcpMs, tlsMs, ttfbMs, transferMs, tlsExpiry, msg, checkedAt); err != nil {
				return err
			}
		}
	}
	return nil
}
