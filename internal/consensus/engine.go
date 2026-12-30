// Package consensus implements quorum-based state evaluation with
// anti-flapping hysteresis, incident lifecycle management and idempotent
// alert event emission.
package consensus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/SachinD6/upzo/internal/alerter"
	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/queue"
	"github.com/SachinD6/upzo/internal/telemetry"
)

// Transition reports the outcome of processing a single check result.
type Transition struct {
	MonitorID  uuid.UUID           `json:"monitor_id"`
	OldStatus  model.MonitorStatus `json:"old_status"`
	NewStatus  model.MonitorStatus `json:"new_status"`
	Changed    bool                `json:"changed"`
	IncidentID uuid.UUID           `json:"incident_id,omitempty"`
	Alerted    bool                `json:"alerted"`
}

// QuorumInput is the pure, database-free input to EvaluateQuorum.
type QuorumInput struct {
	CurrentStatus        model.MonitorStatus
	Paused               bool
	Maintenance          bool
	RegionStates         []model.RegionState
	QuorumThreshold      int
	MaxLatencyMs         int
	FailureThreshold     int
	RecoveryThreshold    int
	IntervalSeconds      int
	ConsecutiveFailures  int
	ConsecutiveSuccesses int
	Now                  time.Time
}

// QuorumResult is the pure evaluation output used to persist state and decide
// on incidents/alerts.
type QuorumResult struct {
	NextStatus           model.MonitorStatus
	FailingRegions       int
	PassingRegions       int
	StaleIgnored         int
	QuorumFailed         bool
	Degraded             bool
	LatencyDegraded      bool
	ConsecutiveFailures  int
	ConsecutiveSuccesses int
}

// EvaluateQuorum is the deterministic consensus state machine. It ignores
// stale region states, applies maintenance/paused overrides and enforces
// failure/recovery hysteresis thresholds.
func EvaluateQuorum(in QuorumInput) QuorumResult {
	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	if in.Paused {
		return QuorumResult{
			NextStatus:   model.StatusPaused,
			StaleIgnored: countStale(in.RegionStates, now, in.IntervalSeconds),
		}
	}
	if in.Maintenance {
		return QuorumResult{
			NextStatus:   model.StatusMaintenance,
			StaleIgnored: countStale(in.RegionStates, now, in.IntervalSeconds),
		}
	}

	interval := in.IntervalSeconds
	if interval <= 0 {
		interval = 60
	}
	staleAfter := time.Duration(interval) * time.Second * 4
	if staleAfter < 5*time.Minute {
		staleAfter = 5 * time.Minute
	}
	cutoff := now.Add(-staleAfter)

	var failing, passing, staleIgnored int
	latencyDegraded := false
	for _, st := range in.RegionStates {
		if !st.CheckedAt.IsZero() && st.CheckedAt.Before(cutoff) {
			staleIgnored++
			continue
		}
		if !st.Ok {
			failing++
			continue
		}
		passing++
		if in.MaxLatencyMs > 0 && st.LatencyMs > in.MaxLatencyMs {
			latencyDegraded = true
		}
	}

	threshold := in.QuorumThreshold
	if threshold <= 0 {
		threshold = 1
	}
	quorumFailed := failing >= threshold
	partialDegraded := failing > 0 && failing < threshold
	degraded := partialDegraded || latencyDegraded

	consecFailures := in.ConsecutiveFailures
	consecSuccesses := in.ConsecutiveSuccesses
	if quorumFailed {
		consecFailures++
		consecSuccesses = 0
	} else {
		consecFailures = 0
		if failing == 0 && !latencyDegraded {
			consecSuccesses++
		} else {
			consecSuccesses = 0
		}
	}

	failThreshold := in.FailureThreshold
	if failThreshold <= 0 {
		failThreshold = 1
	}
	recThreshold := in.RecoveryThreshold
	if recThreshold <= 0 {
		recThreshold = 1
	}

	next := in.CurrentStatus
	switch in.CurrentStatus {
	case model.StatusDown:
		if consecSuccesses >= recThreshold && failing == 0 && !latencyDegraded {
			next = model.StatusUp
		} else {
			next = model.StatusDown
		}
	case model.StatusDegraded:
		switch {
		case quorumFailed && consecFailures >= failThreshold:
			next = model.StatusDown
		case failing == 0 && !latencyDegraded:
			next = model.StatusUp
		default:
			next = model.StatusDegraded
		}
	default: // up, unknown, empty
		switch {
		case quorumFailed && consecFailures >= failThreshold:
			next = model.StatusDown
		case degraded:
			next = model.StatusDegraded
		case quorumFailed:
			// Below hysteresis threshold: hold previous healthy state.
			if in.CurrentStatus == model.StatusDegraded || in.CurrentStatus == model.StatusDown {
				next = in.CurrentStatus
			} else {
				next = model.StatusUp
			}
		default:
			next = model.StatusUp
		}
	}

	return QuorumResult{
		NextStatus:           next,
		FailingRegions:       failing,
		PassingRegions:       passing,
		StaleIgnored:         staleIgnored,
		QuorumFailed:         quorumFailed,
		Degraded:             degraded,
		LatencyDegraded:      latencyDegraded,
		ConsecutiveFailures:  consecFailures,
		ConsecutiveSuccesses: consecSuccesses,
	}
}

func countStale(states []model.RegionState, now time.Time, intervalSeconds int) int {
	if intervalSeconds <= 0 {
		intervalSeconds = 60
	}
	staleAfter := time.Duration(intervalSeconds) * time.Second * 4
	if staleAfter < 5*time.Minute {
		staleAfter = 5 * time.Minute
	}
	cutoff := now.Add(-staleAfter)
	n := 0
	for _, st := range states {
		if !st.CheckedAt.IsZero() && st.CheckedAt.Before(cutoff) {
			n++
		}
	}
	return n
}

const (
	monitorLockStripes        = 256
	maxConcurrentNotifyFanout = 32
)

// Engine applies consensus results and manages incidents and alerts.
type Engine struct {
	pool       *pgxpool.Pool
	queue      queue.Queue
	AppBaseURL string
	Logger     *slog.Logger

	// locks serialize read-modify-write evaluation for the same monitor while
	// letting different monitors proceed concurrently.
	locks [monitorLockStripes]sync.Mutex

	notifyOnce sync.Once
	notifySem  chan struct{}
	subMu      sync.RWMutex
	subCtx     context.Context
	subCancel  context.CancelFunc
	subClosed  bool
	subWG      sync.WaitGroup
}

// NewEngine creates a consensus engine.
func NewEngine(pool *pgxpool.Pool, q queue.Queue) *Engine {
	subCtx, subCancel := context.WithCancel(context.Background())
	return &Engine{
		pool:      pool,
		queue:     q,
		Logger:    slog.Default(),
		notifySem: make(chan struct{}, maxConcurrentNotifyFanout),
		subCtx:    subCtx,
		subCancel: subCancel,
	}
}

// SetContext binds subscriber notification fanout to a cancellable parent
// context. Call before ProcessResult begins.
func (e *Engine) SetContext(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	e.initNotify()
	e.subMu.Lock()
	if e.subCancel != nil {
		e.subCancel()
	}
	e.subCtx, e.subCancel = context.WithCancel(ctx)
	e.subClosed = false
	e.subMu.Unlock()
}

// Shutdown cancels pending and in-flight subscriber notifications and waits
// until they finish or ctx expires.
func (e *Engine) Shutdown(ctx context.Context) error {
	e.initNotify()
	e.subMu.Lock()
	e.subClosed = true
	if e.subCancel != nil {
		e.subCancel()
	}
	e.subMu.Unlock()

	done := make(chan struct{})
	go func() {
		e.subWG.Wait()
		close(done)
	}()
	if ctx == nil {
		<-done
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (e *Engine) initNotify() {
	e.notifyOnce.Do(func() {
		if e.notifySem == nil {
			e.notifySem = make(chan struct{}, maxConcurrentNotifyFanout)
		}
		e.subMu.Lock()
		if e.subCtx == nil {
			e.subCtx, e.subCancel = context.WithCancel(context.Background())
		}
		e.subMu.Unlock()
	})
}

func monitorLockStripe(id uuid.UUID) uint32 {
	var h uint32 = 2166136261
	for _, b := range id {
		h ^= uint32(b)
		h *= 16777619
	}
	return h & (monitorLockStripes - 1)
}

type monitorRecord struct {
	id                uuid.UUID
	name              string
	typ               string
	target            string
	status            model.MonitorStatus
	paused            bool
	consecFailures    int
	consecSuccesses   int
	intervalSeconds   int
	assertions        model.Assertions
	quorumThreshold   int
	failureThreshold  int
	recoveryThreshold int
	regions           []string
	tlsWarnDays       int
}

type channelRecord struct {
	id      uuid.UUID
	name    string
	typ     model.ChannelType
	config  json.RawMessage
	events  []string
	enabled bool
}

// ProcessResult updates monitor state from a check result, manages incident
// creation/resolution and publishes idempotent alert events.
func (e *Engine) ProcessResult(ctx context.Context, r model.CheckResult) (Transition, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if e.pool == nil {
		return Transition{}, errors.New("consensus: nil pool")
	}
	mu := &e.locks[monitorLockStripe(r.MonitorID)]
	mu.Lock()
	defer mu.Unlock()
	log := e.Logger
	if log == nil {
		log = slog.Default()
	}

	mon, err := e.loadMonitor(ctx, r.MonitorID)
	if err != nil {
		return Transition{}, err
	}
	now := time.Now().UTC()
	if r.Time.IsZero() {
		r.Time = now
	}
	if r.Region == "" {
		r.Region = "default"
	}
	if mon.typ == string(model.MonitorHeartbeat) {
		r.Region = "inbound"
	}

	maintenance, err := e.isInMaintenance(ctx, r.MonitorID)
	if err != nil {
		return Transition{}, err
	}
	states, err := e.loadRegionStates(ctx, r.MonitorID)
	if err != nil {
		return Transition{}, err
	}
	states = filterConfiguredRegions(states, mon)
	states = mergeResultState(states, r, now)

	eval := EvaluateQuorum(QuorumInput{
		CurrentStatus:        mon.status,
		Paused:               mon.paused,
		Maintenance:          maintenance,
		RegionStates:         states,
		QuorumThreshold:      mon.quorumThreshold,
		MaxLatencyMs:         mon.assertions.MaxLatencyMs,
		FailureThreshold:     mon.failureThreshold,
		RecoveryThreshold:    mon.recoveryThreshold,
		IntervalSeconds:      mon.intervalSeconds,
		ConsecutiveFailures:  mon.consecFailures,
		ConsecutiveSuccesses: mon.consecSuccesses,
		Now:                  now,
	})

	oldStatus := mon.status
	newStatus := eval.NextStatus
	tr := Transition{
		MonitorID: mon.id,
		OldStatus: oldStatus,
		NewStatus: newStatus,
		Changed:   oldStatus != newStatus,
	}

	// Side effects are idempotent, so run them before updating monitor status:
	// if anything fails, the next result retries from the same old state.
	if err := e.applyStatusTransition(ctx, log, &tr, mon, r, states, eval, now); err != nil {
		return tr, err
	}

	if e.maybeExpiryAlert(ctx, log, mon, r, newStatus, states, now) {
		tr.Alerted = true
	}

	if err := e.updateMonitor(ctx, r, mon.id, eval); err != nil {
		return tr, err
	}
	return tr, nil
}

func (e *Engine) loadMonitor(ctx context.Context, id uuid.UUID) (monitorRecord, error) {
	var m monitorRecord
	var assertRaw []byte
	var status string
	var typ string
	err := e.pool.QueryRow(ctx, `
		SELECT id, name, type, target, status, paused, consecutive_failures,
		       consecutive_successes, interval_seconds, assertions,
		       quorum_threshold, failure_threshold, recovery_threshold, regions,
		       tls_warn_days
		FROM monitors WHERE id = $1`, id).Scan(
		&m.id, &m.name, &typ, &m.target, &status, &m.paused,
		&m.consecFailures, &m.consecSuccesses, &m.intervalSeconds, &assertRaw,
		&m.quorumThreshold, &m.failureThreshold, &m.recoveryThreshold, &m.regions,
		&m.tlsWarnDays,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return m, fmt.Errorf("consensus: monitor %s not found", id)
		}
		return m, fmt.Errorf("consensus: load monitor: %w", err)
	}
	m.typ = typ
	m.status = model.MonitorStatus(status)
	if len(assertRaw) > 0 {
		if err := json.Unmarshal(assertRaw, &m.assertions); err != nil {
			return m, fmt.Errorf("consensus: decode assertions: %w", err)
		}
	}
	if m.intervalSeconds <= 0 {
		m.intervalSeconds = 60
	}
	if m.quorumThreshold <= 0 {
		m.quorumThreshold = 1
	}
	if len(m.regions) == 0 {
		m.regions = []string{"default"}
	}
	return m, nil
}

// filterConfiguredRegions drops stored region states that are no longer part of
// the monitor's configured region list (e.g. after editing regions).
func filterConfiguredRegions(states []model.RegionState, mon monitorRecord) []model.RegionState {
	if mon.typ == string(model.MonitorHeartbeat) {
		out := states[:0]
		for _, st := range states {
			if st.Region == "inbound" {
				out = append(out, st)
			}
		}
		return out
	}
	allowed := make(map[string]bool, len(mon.regions))
	for _, region := range mon.regions {
		if region == "" {
			region = "default"
		}
		allowed[region] = true
	}
	out := states[:0]
	for _, st := range states {
		if allowed[st.Region] {
			out = append(out, st)
		}
	}
	return out
}

func (e *Engine) isInMaintenance(ctx context.Context, monitorID uuid.UUID) (bool, error) {
	rows, err := e.pool.Query(ctx, `
		SELECT starts_at, ends_at, recurrence
		FROM maintenance_windows
		WHERE starts_at <= now()
		  AND (recurrence <> '' OR ends_at > now())
		  AND (cardinality(monitor_ids) = 0 OR $1 = ANY(monitor_ids))`, monitorID)
	if err != nil {
		return false, fmt.Errorf("consensus: check maintenance: %w", err)
	}
	defer rows.Close()
	now := time.Now().UTC()
	for rows.Next() {
		var startsAt, endsAt time.Time
		var recurrence string
		if err := rows.Scan(&startsAt, &endsAt, &recurrence); err != nil {
			return false, fmt.Errorf("consensus: scan maintenance: %w", err)
		}
		if model.MaintenanceWindowActive(startsAt, endsAt, recurrence, now) {
			return true, nil
		}
	}
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("consensus: check maintenance: %w", err)
	}
	return false, nil
}

func (e *Engine) loadRegionStates(ctx context.Context, monitorID uuid.UUID) ([]model.RegionState, error) {
	rows, err := e.pool.Query(ctx, `
		SELECT region, ok, status_code, latency_ms, dns_ms, tcp_ms, tls_ms,
		       ttfb_ms, transfer_ms, tls_expiry, error_message, checked_at
		FROM monitor_region_state WHERE monitor_id = $1`, monitorID)
	if err != nil {
		return nil, fmt.Errorf("consensus: load region states: %w", err)
	}
	defer rows.Close()
	var out []model.RegionState
	for rows.Next() {
		var st model.RegionState
		st.MonitorID = monitorID
		var tlsExpiry pgtype.Timestamptz
		if err := rows.Scan(
			&st.Region, &st.Ok, &st.StatusCode, &st.LatencyMs, &st.DNSMs,
			&st.TCPMs, &st.TLSMs, &st.TTFBMs, &st.TransferMs, &tlsExpiry,
			&st.ErrorMessage, &st.CheckedAt,
		); err != nil {
			return nil, fmt.Errorf("consensus: scan region state: %w", err)
		}
		if tlsExpiry.Valid {
			t := tlsExpiry.Time
			st.TLSExpiry = &t
		}
		out = append(out, st)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("consensus: iterate region states: %w", err)
	}
	return out, nil
}

func (e *Engine) applyStatusTransition(ctx context.Context, log *slog.Logger, tr *Transition, mon monitorRecord, r model.CheckResult, states []model.RegionState, eval QuorumResult, now time.Time) error {
	oldStatus, newStatus := tr.OldStatus, tr.NewStatus
	switch {
	case oldStatus != model.StatusDown && newStatus == model.StatusDown:
		return e.handleDownTransition(ctx, log, tr, mon, r, states, eval, now)
	case newStatus == model.StatusUp && oldStatus != model.StatusUp:
		return e.handleRecoveryTransition(ctx, log, tr, mon, r, states, now)
	case oldStatus != model.StatusDegraded && oldStatus != model.StatusDown && newStatus == model.StatusDegraded:
		key := fmt.Sprintf("monitor:%s:degraded:%s", mon.id.String(), now.Truncate(time.Hour).Format("2006010215"))
		alerted, aerr := e.emitAlerts(ctx, mon, r, "degraded", nil,
			fmt.Sprintf("Monitor %s is degraded", mon.name),
			firstNonEmpty(r.ErrorMessage, "Partial regional degradation or elevated latency"),
			0, states, key)
		if aerr != nil {
			log.Warn("consensus degraded alert failed", "monitor_id", mon.id, "err", aerr)
		}
		tr.Alerted = alerted
	}
	return nil
}

func (e *Engine) handleDownTransition(ctx context.Context, log *slog.Logger, tr *Transition, mon monitorRecord, r model.CheckResult, states []model.RegionState, eval QuorumResult, now time.Time) error {
	incidentID, err := e.openIncident(ctx, mon, r, states, eval, now)
	if err != nil {
		return err
	}
	tr.IncidentID = incidentID
	summary := firstNonEmpty(r.ErrorMessage, fmt.Sprintf("%d regions failing quorum", eval.FailingRegions))
	e.notifySubscribers(mon.id.String(), incidentID.String(), alerter.SubscriberNotification{
		Event:      "incident.opened",
		IncidentID: incidentID.String(),
		MonitorID:  mon.id.String(),
		Title:      fmt.Sprintf("%s is down", mon.name),
		Summary:    summary,
		Status:     "investigating",
		Severity:   "major",
		OccurredAt: now,
	})
	alerted, err := e.emitAlerts(ctx, mon, r, "down", &incidentID,
		fmt.Sprintf("Monitor %s is down", mon.name), summary, 0, states,
		fmt.Sprintf("incident:%s:down", incidentID.String()))
	if err != nil {
		log.Warn("consensus down alert failed", "monitor_id", mon.id, "err", err)
	}
	tr.Alerted = alerted
	e.refreshActiveIncidents(ctx)
	return nil
}

func (e *Engine) handleRecoveryTransition(ctx context.Context, log *slog.Logger, tr *Transition, mon monitorRecord, r model.CheckResult, states []model.RegionState, now time.Time) error {
	incidentID, durationSec, err := e.resolveIncidents(ctx, mon.id, now)
	if err != nil {
		return err
	}
	if incidentID == uuid.Nil {
		e.refreshActiveIncidents(ctx)
		return nil
	}
	tr.IncidentID = incidentID
	summary := fmt.Sprintf("Recovered after %s", formatDuration(time.Duration(durationSec)*time.Second))
	e.notifySubscribers(mon.id.String(), incidentID.String(), alerter.SubscriberNotification{
		Event:      "incident.resolved",
		IncidentID: incidentID.String(),
		MonitorID:  mon.id.String(),
		Title:      fmt.Sprintf("Monitor %s recovered", mon.name),
		Summary:    summary,
		Status:     "resolved",
		Severity:   "major",
		OccurredAt: now,
	})
	alerted, aerr := e.emitAlerts(ctx, mon, r, "recovered", &incidentID,
		fmt.Sprintf("Monitor %s recovered", mon.name), summary, durationSec, states,
		fmt.Sprintf("incident:%s:recovered", incidentID.String()))
	if aerr != nil {
		log.Warn("consensus recovery alert failed", "monitor_id", mon.id, "err", aerr)
	}
	tr.Alerted = alerted
	e.refreshActiveIncidents(ctx)
	return nil
}

func shouldSendExpiryAlert(mon monitorRecord, r model.CheckResult, newStatus model.MonitorStatus, now time.Time) bool {
	if r.TLSExpiry == nil || newStatus == model.StatusMaintenance || newStatus == model.StatusPaused {
		return false
	}
	// Allow domain_expiring to fire for expiring (not yet expired) domain checks
	// even when failure_threshold==1 pushed the monitor to down.
	if newStatus == model.StatusDown {
		if mon.typ != string(model.MonitorDomain) || !r.TLSExpiry.After(now) {
			return false
		}
	}
	warnDays := mon.tlsWarnDays
	if warnDays <= 0 {
		warnDays = 14
	}
	return r.TLSExpiry.Sub(now) < time.Duration(warnDays)*24*time.Hour
}

func (e *Engine) maybeExpiryAlert(ctx context.Context, log *slog.Logger, mon monitorRecord, r model.CheckResult, newStatus model.MonitorStatus, states []model.RegionState, now time.Time) bool {
	if !shouldSendExpiryAlert(mon, r, newStatus, now) {
		return false
	}
	event, title, message := expiryAlert(mon, *r.TLSExpiry)
	key := fmt.Sprintf("monitor:%s:%s:%s", mon.id.String(), event, r.TLSExpiry.UTC().Format("20060102"))
	alerted, aerr := e.emitAlerts(ctx, mon, r, event, nil, title, message, 0, states, key)
	if aerr != nil {
		log.Warn("consensus expiry alert failed", "monitor_id", mon.id, "event", event, "err", aerr)
	}
	return alerted
}

func expiryAlert(mon monitorRecord, expiry time.Time) (event, title, message string) {
	if mon.typ == string(model.MonitorDomain) {
		return "domain_expiring",
			fmt.Sprintf("Domain %s expires soon", mon.name),
			fmt.Sprintf("Domain expires at %s", expiry.UTC().Format(time.RFC3339))
	}
	return "tls_expiring",
		fmt.Sprintf("TLS certificate for %s expires soon", mon.name),
		fmt.Sprintf("Certificate expires at %s", expiry.UTC().Format(time.RFC3339))
}

func mergeResultState(states []model.RegionState, r model.CheckResult, now time.Time) []model.RegionState {
	checkedAt := r.Time
	if checkedAt.IsZero() {
		checkedAt = now
	}
	merged := model.RegionState{
		MonitorID:    r.MonitorID,
		Region:       r.Region,
		Ok:           r.Ok,
		StatusCode:   r.StatusCode,
		LatencyMs:    r.LatencyMs,
		DNSMs:        r.DNSMs,
		TCPMs:        r.TCPMs,
		TLSMs:        r.TLSMs,
		TTFBMs:       r.TTFBMs,
		TransferMs:   r.TransferMs,
		TLSExpiry:    r.TLSExpiry,
		ErrorMessage: r.ErrorMessage,
		CheckedAt:    checkedAt,
	}
	found := false
	for i := range states {
		if states[i].Region != r.Region {
			continue
		}
		found = true
		if states[i].CheckedAt.IsZero() || !checkedAt.Before(states[i].CheckedAt) {
			states[i] = merged
		}
		break
	}
	if !found {
		states = append(states, merged)
	}
	return states
}

func (e *Engine) updateMonitor(ctx context.Context, r model.CheckResult, monitorID uuid.UUID, eval QuorumResult) error {
	var tlsExpiry any
	if r.TLSExpiry != nil {
		tlsExpiry = *r.TLSExpiry
	}
	_, err := e.pool.Exec(ctx, `
		UPDATE monitors
		SET status = $2,
		    consecutive_failures = $3,
		    consecutive_successes = $4,
		    last_checked_at = GREATEST(COALESCE(last_checked_at, to_timestamp(0)), $5),
		    last_latency_ms = $6,
		    last_error = $7,
		    last_tls_expiry = COALESCE($8, last_tls_expiry),
		    updated_at = now()
		WHERE id = $1`,
		monitorID, string(eval.NextStatus), eval.ConsecutiveFailures,
		eval.ConsecutiveSuccesses, r.Time, r.LatencyMs, r.ErrorMessage, tlsExpiry)
	if err != nil {
		return fmt.Errorf("consensus: update monitor: %w", err)
	}
	return nil
}

func (e *Engine) openIncident(ctx context.Context, mon monitorRecord, r model.CheckResult, states []model.RegionState, eval QuorumResult, now time.Time) (uuid.UUID, error) {
	var existing uuid.UUID
	err := e.pool.QueryRow(ctx, `
		SELECT id FROM incidents
		WHERE monitor_id = $1 AND source = 'auto' AND status <> 'resolved'
		ORDER BY started_at DESC LIMIT 1`, mon.id).Scan(&existing)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("consensus: lookup open incident: %w", err)
	}

	evidenceRaw, _ := json.Marshal(map[string]any{
		"monitor_id":       mon.id,
		"target":           mon.target,
		"quorum_threshold": mon.quorumThreshold,
		"failing_regions":  eval.FailingRegions,
		"passing_regions":  eval.PassingRegions,
		"regions":          evidenceRegions(states),
		"error":            r.ErrorMessage,
		"latency_ms":       r.LatencyMs,
		"checked_at":       now,
	})
	title := fmt.Sprintf("%s is down", mon.name)
	summary := firstNonEmpty(r.ErrorMessage, fmt.Sprintf("%d regions failing out of quorum %d", eval.FailingRegions, mon.quorumThreshold))

	var incidentID uuid.UUID
	err = e.pool.QueryRow(ctx, `
		INSERT INTO incidents (monitor_id, title, summary, status, severity, source, public, evidence, started_at)
		VALUES ($1, $2, $3, 'investigating', 'major', 'auto', true, $4, $5)
		RETURNING id`, mon.id, title, summary, evidenceRaw, now).Scan(&incidentID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("consensus: create incident: %w", err)
	}
	msg := fmt.Sprintf("Automated check detected %d failing region(s) (quorum %d). %s",
		eval.FailingRegions, mon.quorumThreshold, firstNonEmpty(r.ErrorMessage, "Health assertions failed."))
	_, err = e.pool.Exec(ctx, `
		INSERT INTO incident_updates (incident_id, status, message, author)
		VALUES ($1, 'investigating', $2, 'system')`, incidentID, msg)
	if err != nil {
		return incidentID, fmt.Errorf("consensus: create incident update: %w", err)
	}
	return incidentID, nil
}

func (e *Engine) resolveIncidents(ctx context.Context, monitorID uuid.UUID, now time.Time) (uuid.UUID, int64, error) {
	rows, err := e.pool.Query(ctx, `
		UPDATE incidents
		SET status = 'resolved', resolved_at = $2, updated_at = $2
		WHERE monitor_id = $1 AND source = 'auto' AND status <> 'resolved'
		RETURNING id, started_at`, monitorID, now)
	if err != nil {
		return uuid.Nil, 0, fmt.Errorf("consensus: resolve incidents: %w", err)
	}
	type resolved struct {
		id        uuid.UUID
		startedAt time.Time
	}
	var list []resolved
	for rows.Next() {
		var item resolved
		if err := rows.Scan(&item.id, &item.startedAt); err != nil {
			rows.Close()
			return uuid.Nil, 0, fmt.Errorf("consensus: scan resolved incident: %w", err)
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return uuid.Nil, 0, fmt.Errorf("consensus: iterate resolved incidents: %w", err)
	}
	rows.Close()
	if len(list) == 0 {
		return uuid.Nil, 0, nil
	}
	first := list[0]
	duration := now.Sub(first.startedAt)
	if duration < 0 {
		duration = 0
	}
	durationSec := int64(duration.Seconds())
	for _, item := range list {
		msg := fmt.Sprintf("Monitor recovered. Downtime: %s", formatDuration(now.Sub(item.startedAt)))
		if _, err := e.pool.Exec(ctx, `
			INSERT INTO incident_updates (incident_id, status, message, author)
			VALUES ($1, 'resolved', $2, 'system')`, item.id, msg); err != nil {
			return first.id, durationSec, fmt.Errorf("consensus: create recovery update: %w", err)
		}
	}
	return first.id, durationSec, nil
}

func evidenceRegions(states []model.RegionState) []map[string]any {
	out := make([]map[string]any, 0, len(states))
	for _, st := range states {
		out = append(out, map[string]any{
			"region":        st.Region,
			"ok":            st.Ok,
			"status_code":   st.StatusCode,
			"latency_ms":    st.LatencyMs,
			"dns_ms":        st.DNSMs,
			"tcp_ms":        st.TCPMs,
			"tls_ms":        st.TLSMs,
			"ttfb_ms":       st.TTFBMs,
			"tls_expiry":    st.TLSExpiry,
			"error_message": st.ErrorMessage,
			"checked_at":    st.CheckedAt,
		})
	}
	return out
}

func (e *Engine) emitAlerts(ctx context.Context, mon monitorRecord, r model.CheckResult, event string, incidentID *uuid.UUID, title, message string, durationSec int64, states []model.RegionState, baseKey string) (bool, error) {
	if e.queue == nil {
		return false, nil
	}
	channels, err := e.loadChannels(ctx, mon.id, event)
	if err != nil {
		return false, err
	}
	if len(channels) == 0 {
		return false, nil
	}
	payloadRaw, _ := json.Marshal(map[string]any{
		"region":      r.Region,
		"ok":          r.Ok,
		"status_code": r.StatusCode,
		"latency_ms":  r.LatencyMs,
		"error":       r.ErrorMessage,
		"tls_expiry":  r.TLSExpiry,
	})
	monitorID := mon.id
	alerted := false
	for _, ch := range channels {
		chID := ch.id
		key := baseKey + ":" + ch.id.String()
		ev := model.AlertEvent{
			ID:             uuid.New(),
			IdempotencyKey: key,
			ChannelID:      &chID,
			IncidentID:     incidentID,
			MonitorID:      &monitorID,
			MonitorName:    mon.name,
			MonitorTarget:  mon.target,
			Event:          event,
			Title:          title,
			Message:        message,
			ErrorMessage:   r.ErrorMessage,
			Regions:        states,
			DurationSec:    durationSec,
			Payload:        payloadRaw,
		}
		evRaw, _ := json.Marshal(ev)
		var deliveryID uuid.UUID
		err := e.pool.QueryRow(ctx, `
			INSERT INTO alert_deliveries (idempotency_key, channel_id, incident_id, monitor_id, event, payload, status)
			VALUES ($1, $2, $3, $4, $5, $6, 'pending')
			ON CONFLICT (idempotency_key) DO NOTHING
			RETURNING id`, key, ch.id, incidentID, mon.id, event, evRaw).Scan(&deliveryID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				// Already enqueued earlier: idempotent no-op.
				continue
			}
			return alerted, fmt.Errorf("consensus: enqueue alert delivery: %w", err)
		}
		if err := e.queue.PublishAlert(ctx, ev); err != nil {
			_, _ = e.pool.Exec(ctx, `DELETE FROM alert_deliveries WHERE id = $1`, deliveryID)
			return alerted, fmt.Errorf("consensus: publish alert: %w", err)
		}
		alerted = true
	}
	return alerted, nil
}

func (e *Engine) loadChannels(ctx context.Context, monitorID uuid.UUID, event string) ([]channelRecord, error) {
	rows, err := e.pool.Query(ctx, `
		SELECT c.id, c.name, c.type, c.config, c.events, c.enabled
		FROM notification_channels c
		WHERE c.enabled = true
		  AND $2 = ANY(c.events)
		  AND (
		    NOT EXISTS (SELECT 1 FROM monitor_channels mc WHERE mc.monitor_id = $1)
		    OR EXISTS (
		      SELECT 1 FROM monitor_channels mc
		      WHERE mc.monitor_id = $1 AND mc.channel_id = c.id
		    )
		  )
		ORDER BY c.id`, monitorID, event)
	if err != nil {
		return nil, fmt.Errorf("consensus: load notification channels: %w", err)
	}
	defer rows.Close()
	var out []channelRecord
	for rows.Next() {
		var c channelRecord
		var typ string
		if err := rows.Scan(&c.id, &c.name, &typ, &c.config, &c.events, &c.enabled); err != nil {
			return nil, fmt.Errorf("consensus: scan channel: %w", err)
		}
		c.typ = model.ChannelType(typ)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("consensus: iterate channels: %w", err)
	}
	return out, nil
}

func (e *Engine) notifySubscribers(monitorID, incidentID string, n alerter.SubscriberNotification) {
	if e.pool == nil {
		return
	}
	e.initNotify()
	e.subMu.RLock()
	subCtx := e.subCtx
	e.subMu.RUnlock()

	select {
	case e.notifySem <- struct{}{}:
	case <-subCtx.Done():
		return
	}

	e.subMu.RLock()
	if e.subClosed || e.subCtx.Err() != nil {
		e.subMu.RUnlock()
		<-e.notifySem
		return
	}
	e.subWG.Add(1)
	runCtx := e.subCtx
	e.subMu.RUnlock()

	ids := []uuid.UUID{}
	if parsed, err := uuid.Parse(monitorID); err == nil {
		ids = append(ids, parsed)
	}
	base := e.AppBaseURL
	pool := e.pool
	go func() {
		defer e.subWG.Done()
		defer func() { <-e.notifySem }()
		ctx, cancel := context.WithTimeout(runCtx, 25*time.Second)
		defer cancel()
		alerter.NotifyStatusSubscribers(ctx, pool, base, ids, n)
	}()
}

func (e *Engine) refreshActiveIncidents(ctx context.Context) {
	var count int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM incidents WHERE status <> 'resolved'`).Scan(&count); err != nil {
		return
	}
	telemetry.ActiveIncidents.Set(float64(count))
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd%02dh", int(d.Hours())/24, int(d.Hours())%24)
}
