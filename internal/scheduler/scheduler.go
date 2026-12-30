// Package scheduler implements a distributed, lease-based check scheduler
// backed by PostgreSQL row leases (with fencing tokens) and a queue.
package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/queue"
	"github.com/SachinD6/upzo/internal/telemetry"
)

// Config tunes the scheduler loop and lease behaviour.
type Config struct {
	NodeID            string
	Interval          time.Duration
	BatchSize         int
	MaxBatchesPerTick int
	LeaseTTL          time.Duration
	DefaultRegion     string
}

// Scheduler claims due monitors across nodes and dispatches CheckTasks.
type Scheduler struct {
	pool   *pgxpool.Pool
	queue  queue.Queue
	cfg    Config
	Logger *slog.Logger

	leaseMu   sync.Mutex
	lastLease time.Time

	// Optional unexported hooks used by unit tests to exercise TickOnce
	// batch-draining logic without a live PostgreSQL server.
	heartbeatFn      func(ctx context.Context) error
	privateRegionsFn func(ctx context.Context) (map[string]bool, error)
	dispatchDueFn    func(ctx context.Context, privateRegions map[string]bool) (int, error)
	staleHeartbeatFn func(ctx context.Context) (int, error)
}

// NewScheduler creates a scheduler with defaults applied.
func NewScheduler(pool *pgxpool.Pool, q queue.Queue, cfg Config) *Scheduler {
	if cfg.NodeID == "" {
		host, _ := os.Hostname()
		if host == "" {
			host = "upzo"
		}
		cfg.NodeID = fmt.Sprintf("%s-%s", host, uuid.NewString()[:8])
	}
	if cfg.Interval <= 0 {
		cfg.Interval = time.Second
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 200
	}
	if cfg.MaxBatchesPerTick <= 0 {
		cfg.MaxBatchesPerTick = 10
	}
	if cfg.LeaseTTL <= 0 {
		cfg.LeaseTTL = 15 * time.Second
	}
	if cfg.DefaultRegion == "" {
		cfg.DefaultRegion = "default"
	}
	return &Scheduler{
		pool:   pool,
		queue:  q,
		cfg:    cfg,
		Logger: slog.Default(),
	}
}

// Config returns the normalized scheduler configuration.
func (s *Scheduler) Config() Config { return s.cfg }

// Run loops TickOnce every Interval until ctx is canceled.
func (s *Scheduler) Run(ctx context.Context) error {
	if s.pool == nil || s.queue == nil {
		return errors.New("scheduler: nil pool or queue")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	log := s.Logger
	if log == nil {
		log = slog.Default()
	}
	if err := s.TickOnce(ctx); err != nil && ctx.Err() == nil {
		log.Warn("scheduler tick failed", "node_id", s.cfg.NodeID, "err", err)
	}
	ticker := time.NewTicker(s.cfg.Interval)
	defer ticker.Stop()
	log.Info("scheduler started", "node_id", s.cfg.NodeID, "interval", s.cfg.Interval, "batch_size", s.cfg.BatchSize)
	for {
		select {
		case <-ctx.Done():
			log.Info("scheduler stopped", "node_id", s.cfg.NodeID)
			return nil
		case <-ticker.C:
			if err := s.TickOnce(ctx); err != nil && ctx.Err() == nil {
				log.Warn("scheduler tick failed", "node_id", s.cfg.NodeID, "err", err)
			}
		}
	}
}

// TickOnce claims and dispatches due monitors plus stale heartbeat monitors,
// draining up to MaxBatchesPerTick full batches per tick. Safe to call in tests.
func (s *Scheduler) TickOnce(ctx context.Context) error {
	if (s.pool == nil || s.queue == nil) && s.dispatchDueFn == nil {
		return errors.New("scheduler: nil pool or queue")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	log := s.Logger
	if log == nil {
		log = slog.Default()
	}
	heartbeat := s.heartbeatLease
	if s.heartbeatFn != nil {
		heartbeat = s.heartbeatFn
	}
	if err := heartbeat(ctx); err != nil && ctx.Err() == nil {
		log.Warn("scheduler lease heartbeat failed", "node_id", s.cfg.NodeID, "err", err)
	}
	var errs []error
	loadPrivateRegions := s.privateProbeRegions
	if s.privateRegionsFn != nil {
		loadPrivateRegions = s.privateRegionsFn
	}
	privateRegions, err := loadPrivateRegions(ctx)
	if err != nil {
		errs = append(errs, err)
		privateRegions = map[string]bool{}
	}
	// Drain backlog over several batches per tick, bounded so shutdown and
	// other scheduler duties are never starved.
	maxBatches := s.cfg.MaxBatchesPerTick
	if maxBatches <= 0 {
		maxBatches = 10
	}
	dispatchDue := s.dispatchDueMonitors
	if s.dispatchDueFn != nil {
		dispatchDue = s.dispatchDueFn
	}
	for i := 0; i < maxBatches; i++ {
		if ctx.Err() != nil {
			break
		}
		claimed, err := dispatchDue(ctx, privateRegions)
		if err != nil {
			errs = append(errs, err)
			break
		}
		if claimed < s.cfg.BatchSize {
			break
		}
	}
	checkStale := s.checkStaleHeartbeats
	if s.staleHeartbeatFn != nil {
		checkStale = s.staleHeartbeatFn
	}
	for i := 0; i < maxBatches; i++ {
		if ctx.Err() != nil {
			break
		}
		claimed, err := checkStale(ctx)
		if err != nil {
			errs = append(errs, err)
			break
		}
		if claimed < s.cfg.BatchSize {
			break
		}
	}
	return errors.Join(errs...)
}

func (s *Scheduler) heartbeatLease(ctx context.Context) error {
	s.leaseMu.Lock()
	if !s.lastLease.IsZero() && time.Since(s.lastLease) < s.cfg.LeaseTTL/3 {
		s.leaseMu.Unlock()
		return nil
	}
	s.lastLease = time.Now()
	s.leaseMu.Unlock()

	_, err := s.pool.Exec(ctx, `
		INSERT INTO scheduler_leases (name, owner, fence_token, expires_at, updated_at)
		VALUES ('scheduler_heartbeat', $1, 1, now() + make_interval(secs => $2), now())
		ON CONFLICT (name) DO UPDATE
		SET owner = EXCLUDED.owner,
		    expires_at = EXCLUDED.expires_at,
		    updated_at = now()`,
		s.cfg.NodeID, s.cfg.LeaseTTL.Seconds())
	if err != nil {
		s.leaseMu.Lock()
		s.lastLease = time.Time{}
		s.leaseMu.Unlock()
		return err
	}
	return nil
}

type claimedMonitor struct {
	id           uuid.UUID
	name         string
	typ          string
	target       string
	method       string
	headersRaw   []byte
	body         string
	intervalSec  int
	timeoutMs    int
	assertRaw    []byte
	regions      []string
	followRedir  bool
	verifyTLS    bool
	dnsRecordTyp string
	dnsExpected  string
	tlsWarnDays  int
	leaseFence   int64
	nextRunAt    time.Time
	dueAt        time.Time
}

func (s *Scheduler) privateProbeRegions(ctx context.Context) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT region FROM probes WHERE is_private = true`)
	if err != nil {
		return nil, fmt.Errorf("load private probe regions: %w", err)
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var region string
		if err := rows.Scan(&region); err != nil {
			return nil, err
		}
		if region != "" {
			out[region] = true
		}
	}
	return out, rows.Err()
}

func (s *Scheduler) dispatchDueMonitors(ctx context.Context, privateRegions map[string]bool) (int, error) {
	rows, err := s.pool.Query(ctx, `
		WITH due AS (
			SELECT m.id, m.next_run_at AS due_at
			FROM monitors m
			WHERE m.paused = false
			  AND m.type <> 'heartbeat'
			  AND m.next_run_at <= now()
			  AND (m.lease_owner IS NULL OR m.lease_until < now())
			ORDER BY m.next_run_at ASC
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE monitors m
		SET lease_owner = $2,
		    lease_until = now() + make_interval(secs => $3),
		    lease_fence = m.lease_fence + 1,
		    next_run_at = now() + make_interval(
		        secs => GREATEST(m.interval_seconds, 5)::float8 *
		            (1.0 + ((abs(mod(hashtext(m.id::text || ':' || (m.lease_fence + 1)::text), 1001))::float8 / 1000.0) - 0.5) * 0.10)
		    ),
		    updated_at = now()
		FROM due
		WHERE m.id = due.id
		RETURNING m.id, m.name, m.type, m.target, m.method, m.headers, m.body,
		          m.interval_seconds, m.timeout_ms, m.assertions, m.regions,
		          m.follow_redirects, m.verify_tls, m.dns_record_type, m.dns_expected,
		          m.tls_warn_days, m.lease_fence, m.next_run_at, due.due_at`,
		s.cfg.BatchSize, s.cfg.NodeID, s.cfg.LeaseTTL.Seconds())
	if err != nil {
		return 0, fmt.Errorf("claim due monitors: %w", err)
	}
	monitors, err := pgx.CollectRows(rows, scanClaimedMonitor)
	if err != nil {
		return 0, fmt.Errorf("scan claimed monitors: %w", err)
	}
	var errs []error
	now := time.Now()
	for _, m := range monitors {
		if jitter := now.Sub(m.dueAt); jitter >= 0 {
			telemetry.SchedulerJitterSeconds.Observe(jitter.Seconds())
		} else {
			telemetry.SchedulerJitterSeconds.Observe(0)
		}
		if err := s.dispatchMonitor(ctx, m, privateRegions); err != nil {
			errs = append(errs, err)
		}
	}
	return len(monitors), errors.Join(errs...)
}

func scanClaimedMonitor(row pgx.CollectableRow) (claimedMonitor, error) {
	var m claimedMonitor
	err := row.Scan(
		&m.id, &m.name, &m.typ, &m.target, &m.method, &m.headersRaw, &m.body,
		&m.intervalSec, &m.timeoutMs, &m.assertRaw, &m.regions,
		&m.followRedir, &m.verifyTLS, &m.dnsRecordTyp, &m.dnsExpected,
		&m.tlsWarnDays, &m.leaseFence, &m.nextRunAt, &m.dueAt,
	)
	return m, err
}

func (s *Scheduler) dispatchMonitor(ctx context.Context, m claimedMonitor, privateRegions map[string]bool) error {
	headers := map[string]string{}
	if len(m.headersRaw) > 0 {
		_ = json.Unmarshal(m.headersRaw, &headers)
	}
	var assertions model.Assertions
	if len(m.assertRaw) > 0 {
		_ = json.Unmarshal(m.assertRaw, &assertions)
	}
	regions := m.regions
	if len(regions) == 0 {
		regions = []string{s.cfg.DefaultRegion}
	}
	var errs []error
	for _, region := range regions {
		if region == "" {
			region = s.cfg.DefaultRegion
		}
		if privateRegions[region] {
			// Private probe agents pull configuration and execute checks themselves.
			continue
		}
		task := model.CheckTask{
			TaskID:          uuid.NewString(),
			MonitorID:       m.id,
			MonitorName:     m.name,
			Type:            model.MonitorType(m.typ),
			Target:          m.target,
			Method:          m.method,
			Headers:         headers,
			Body:            m.body,
			TimeoutMs:       m.timeoutMs,
			Assertions:      assertions,
			Region:          region,
			FollowRedirects: m.followRedir,
			VerifyTLS:       m.verifyTLS,
			DNSRecordType:   m.dnsRecordTyp,
			DNSExpected:     m.dnsExpected,
			TLSWarnDays:     m.tlsWarnDays,
			ScheduledAt:     m.dueAt,
			FenceToken:      m.leaseFence,
		}
		taskCtx, span := telemetry.Tracer().Start(ctx, "scheduler.dispatch")
		telemetry.InjectTaskTrace(taskCtx, &task)
		err := s.queue.PublishTask(taskCtx, task)
		span.End()
		if err != nil {
			errs = append(errs, fmt.Errorf("publish task monitor=%s region=%s: %w", m.id, region, err))
			continue
		}
		telemetry.SchedulerDispatchedTotal.WithLabelValues(region).Inc()
	}
	return errors.Join(errs...)
}

type staleHeartbeat struct {
	id         uuid.UUID
	name       string
	target     string
	regions    []string
	leaseFence int64
}

func (s *Scheduler) checkStaleHeartbeats(ctx context.Context) (int, error) {
	// heartbeat_grace_seconds = 0 defaults to half the interval of grace, which
	// keeps the legacy 1.5x interval miss threshold without migrating values.
	rows, err := s.pool.Query(ctx, `
		WITH stale AS (
			SELECT m.id
			FROM monitors m
			WHERE m.type = 'heartbeat'
			  AND m.paused = false
			  AND COALESCE(m.last_checked_at, m.created_at) + make_interval(
			      secs => GREATEST(m.interval_seconds, 5)::float8 + CASE
			          WHEN m.heartbeat_grace_seconds > 0 THEN m.heartbeat_grace_seconds::float8
			          ELSE GREATEST(m.interval_seconds, 5)::float8 * 0.5
			      END
			  ) < now()
			ORDER BY m.id
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE monitors m
		SET last_checked_at = now(),
		    lease_owner = $2,
		    lease_until = now() + make_interval(secs => $3),
		    lease_fence = m.lease_fence + 1,
		    next_run_at = now() + make_interval(secs => GREATEST(m.interval_seconds, 5)::float8),
		    updated_at = now()
		FROM stale
		WHERE m.id = stale.id
		RETURNING m.id, m.name, m.target, m.regions, m.lease_fence`,
		s.cfg.BatchSize, s.cfg.NodeID, s.cfg.LeaseTTL.Seconds())
	if err != nil {
		return 0, fmt.Errorf("claim stale heartbeats: %w", err)
	}
	beats, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (staleHeartbeat, error) {
		var h staleHeartbeat
		err := row.Scan(&h.id, &h.name, &h.target, &h.regions, &h.leaseFence)
		return h, err
	})
	if err != nil {
		return 0, fmt.Errorf("scan stale heartbeats: %w", err)
	}
	var errs []error
	now := time.Now().UTC()
	for _, h := range beats {
		// Heartbeats are evaluated as a single synthetic "inbound" region so a
		// missed ping and a later ping update the same region state.
		region := "inbound"
		res := model.CheckResult{
			Time:         now,
			MonitorID:    h.id,
			Region:       region,
			Ok:           false,
			ErrorMessage: "heartbeat missed: expected ping within interval plus grace period",
			Meta:         json.RawMessage(`{"heartbeat":true,"reason":"missed"}`),
			FenceToken:   h.leaseFence,
			TraceParent:  telemetry.InjectTraceParent(ctx),
		}
		if err := s.queue.PublishResult(ctx, res); err != nil {
			errs = append(errs, fmt.Errorf("publish heartbeat failure monitor=%s region=%s: %w", h.id, region, err))
			continue
		}
		telemetry.ChecksTotal.WithLabelValues(region, string(model.MonitorHeartbeat), "false").Inc()
	}
	return len(beats), errors.Join(errs...)
}
