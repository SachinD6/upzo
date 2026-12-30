package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// MonitorType defines the supported probe check types.
type MonitorType string

const (
	MonitorHTTP      MonitorType = "http"
	MonitorTCP       MonitorType = "tcp"
	MonitorDNS       MonitorType = "dns"
	MonitorTLS       MonitorType = "tls"
	MonitorHeartbeat MonitorType = "heartbeat"
	MonitorPing      MonitorType = "ping"
	MonitorDomain    MonitorType = "domain"
)

// MonitorStatus defines the canonical lifecycle states for a monitor.
type MonitorStatus string

const (
	StatusUp          MonitorStatus = "up"
	StatusDegraded    MonitorStatus = "degraded"
	StatusDown        MonitorStatus = "down"
	StatusPaused      MonitorStatus = "paused"
	StatusMaintenance MonitorStatus = "maintenance"
	StatusUnknown     MonitorStatus = "unknown"
)

// IncidentStatus defines the incident timeline states.
type IncidentStatus string

const (
	IncidentInvestigating IncidentStatus = "investigating"
	IncidentIdentified    IncidentStatus = "identified"
	IncidentMonitoring    IncidentStatus = "monitoring"
	IncidentResolved      IncidentStatus = "resolved"
)

// IncidentSeverity defines incident impact levels.
type IncidentSeverity string

const (
	SeverityMinor    IncidentSeverity = "minor"
	SeverityMajor    IncidentSeverity = "major"
	SeverityCritical IncidentSeverity = "critical"
)

// ChannelType defines notification delivery integrations.
type ChannelType string

const (
	ChannelTelegram  ChannelType = "telegram"
	ChannelDiscord   ChannelType = "discord"
	ChannelSlack     ChannelType = "slack"
	ChannelWebhook   ChannelType = "webhook"
	ChannelEmail     ChannelType = "email"
	ChannelPagerDuty ChannelType = "pagerduty"
	ChannelOpsgenie  ChannelType = "opsgenie"
)

// Assertions defines HTTP/API check expectations.
type Assertions struct {
	StatusCodes    []int             `json:"status_codes,omitempty" yaml:"status_codes,omitempty"`
	MaxLatencyMs   int               `json:"max_latency_ms,omitempty" yaml:"max_latency_ms,omitempty"`
	BodyContains   string            `json:"body_contains,omitempty" yaml:"body_contains,omitempty"`
	BodyNotContain string            `json:"body_not_contain,omitempty" yaml:"body_not_contain,omitempty"`
	JSONPath       string            `json:"json_path,omitempty" yaml:"json_path,omitempty"`
	JSONEquals     any               `json:"json_equals,omitempty" yaml:"json_equals,omitempty"`
	HeadersContain map[string]string `json:"headers_contain,omitempty" yaml:"headers_contain,omitempty"`
}

// Monitor is the core configuration and latest state record.
type Monitor struct {
	ID                    uuid.UUID         `json:"id"`
	Slug                  string            `json:"slug"`
	Name                  string            `json:"name"`
	Type                  MonitorType       `json:"type"`
	Target                string            `json:"target"`
	Method                string            `json:"method"`
	Headers               map[string]string `json:"headers"`
	Body                  string            `json:"body"`
	IntervalSeconds       int               `json:"interval_seconds"`
	TimeoutMs             int               `json:"timeout_ms"`
	Assertions            Assertions        `json:"assertions"`
	Regions               []string          `json:"regions"`
	QuorumThreshold       int               `json:"quorum_threshold"`
	FailureThreshold      int               `json:"failure_threshold"`
	RecoveryThreshold     int               `json:"recovery_threshold"`
	FollowRedirects       bool              `json:"follow_redirects"`
	VerifyTLS             bool              `json:"verify_tls"`
	DNSRecordType         string            `json:"dns_record_type"`
	DNSExpected           string            `json:"dns_expected"`
	TLSWarnDays           int               `json:"tls_warn_days"`
	HeartbeatGraceSeconds int               `json:"heartbeat_grace_seconds"`
	HeartbeatToken        *string           `json:"heartbeat_token,omitempty"`
	Tags                  []string          `json:"tags"`
	Status                MonitorStatus     `json:"status"`
	Paused                bool              `json:"paused"`
	ConsecutiveFailures   int               `json:"consecutive_failures"`
	ConsecutiveSuccesses  int               `json:"consecutive_successes"`
	LastCheckedAt         *time.Time        `json:"last_checked_at"`
	LastLatencyMs         *int              `json:"last_latency_ms"`
	LastError             string            `json:"last_error"`
	LastTLSExpiry         *time.Time        `json:"last_tls_expiry"`
	NextRunAt             time.Time         `json:"next_run_at"`
	LeaseOwner            *string           `json:"-"`
	LeaseUntil            *time.Time        `json:"-"`
	LeaseFence            int64             `json:"-"`
	ChannelIDs            []uuid.UUID       `json:"channel_ids,omitempty"`
	Uptime24h             float64           `json:"uptime_24h,omitempty"`
	Uptime30d             float64           `json:"uptime_30d,omitempty"`
	CreatedAt             time.Time         `json:"created_at"`
	UpdatedAt             time.Time         `json:"updated_at"`
}

// CheckTask is dispatched from the scheduler to probe workers.
type CheckTask struct {
	TaskID          string            `json:"task_id"`
	MonitorID       uuid.UUID         `json:"monitor_id"`
	MonitorName     string            `json:"monitor_name"`
	Type            MonitorType       `json:"type"`
	Target          string            `json:"target"`
	Method          string            `json:"method"`
	Headers         map[string]string `json:"headers,omitempty"`
	Body            string            `json:"body,omitempty"`
	TimeoutMs       int               `json:"timeout_ms"`
	Assertions      Assertions        `json:"assertions"`
	Region          string            `json:"region"`
	FollowRedirects bool              `json:"follow_redirects"`
	VerifyTLS       bool              `json:"verify_tls"`
	DNSRecordType   string            `json:"dns_record_type,omitempty"`
	DNSExpected     string            `json:"dns_expected,omitempty"`
	TLSWarnDays     int               `json:"tls_warn_days,omitempty"`
	ScheduledAt     time.Time         `json:"scheduled_at"`
	FenceToken      int64             `json:"fence_token"`
	TraceParent     string            `json:"trace_parent,omitempty"`
}

// CheckResult is produced by a probe worker and consumed by the writer + consensus engine.
type CheckResult struct {
	Time         time.Time       `json:"time"`
	MonitorID    uuid.UUID       `json:"monitor_id"`
	Region       string          `json:"region"`
	Ok           bool            `json:"ok"`
	StatusCode   int             `json:"status_code"`
	LatencyMs    int             `json:"latency_ms"`
	DNSMs        int             `json:"dns_ms"`
	TCPMs        int             `json:"tcp_ms"`
	TLSMs        int             `json:"tls_ms"`
	TTFBMs       int             `json:"ttfb_ms"`
	TransferMs   int             `json:"transfer_ms"`
	TLSExpiry    *time.Time      `json:"tls_expiry,omitempty"`
	ErrorMessage string          `json:"error_message,omitempty"`
	Meta         json.RawMessage `json:"meta,omitempty"`
	FenceToken   int64           `json:"fence_token,omitempty"`
	TraceParent  string          `json:"trace_parent,omitempty"`
}

// RegionState holds the latest check result per (monitor, region) for quorum evaluation.
type RegionState struct {
	MonitorID    uuid.UUID  `json:"monitor_id"`
	Region       string     `json:"region"`
	Ok           bool       `json:"ok"`
	StatusCode   int        `json:"status_code"`
	LatencyMs    int        `json:"latency_ms"`
	DNSMs        int        `json:"dns_ms"`
	TCPMs        int        `json:"tcp_ms"`
	TLSMs        int        `json:"tls_ms"`
	TTFBMs       int        `json:"ttfb_ms"`
	TransferMs   int        `json:"transfer_ms"`
	TLSExpiry    *time.Time `json:"tls_expiry,omitempty"`
	ErrorMessage string     `json:"error_message"`
	CheckedAt    time.Time  `json:"checked_at"`
}

// RollupPoint represents an aggregated hourly/daily uptime bar segment.
type RollupPoint struct {
	Bucket       time.Time `json:"bucket"`
	TotalChecks  int       `json:"total_checks"`
	OkChecks     int       `json:"ok_checks"`
	UptimePct    float64   `json:"uptime_pct"`
	AvgLatencyMs float64   `json:"avg_latency_ms"`
	P95LatencyMs float64   `json:"p95_latency_ms"`
	MinLatencyMs int       `json:"min_latency_ms"`
	MaxLatencyMs int       `json:"max_latency_ms"`
}

// DailyBar is a compact 90-day bar entry for status pages and detail views.
type DailyBar struct {
	Date         string  `json:"date"`   // YYYY-MM-DD
	Status       string  `json:"status"` // up | degraded | down | maintenance | no_data
	UptimePct    float64 `json:"uptime_pct"`
	TotalChecks  int     `json:"total_checks"`
	FailedChecks int     `json:"failed_checks"`
	AvgLatencyMs float64 `json:"avg_latency_ms"`
}

// Incident represents an auto-detected or manual outage event.
type Incident struct {
	ID             uuid.UUID        `json:"id"`
	MonitorID      *uuid.UUID       `json:"monitor_id,omitempty"`
	MonitorName    string           `json:"monitor_name,omitempty"`
	Title          string           `json:"title"`
	Summary        string           `json:"summary"`
	Status         IncidentStatus   `json:"status"`
	Severity       IncidentSeverity `json:"severity"`
	Source         string           `json:"source"`
	Public         bool             `json:"public"`
	AcknowledgedAt *time.Time       `json:"acknowledged_at,omitempty"`
	AcknowledgedBy string           `json:"acknowledged_by,omitempty"`
	Evidence       json.RawMessage  `json:"evidence,omitempty"`
	StartedAt      time.Time        `json:"started_at"`
	ResolvedAt     *time.Time       `json:"resolved_at,omitempty"`
	Updates        []IncidentUpdate `json:"updates,omitempty"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
}

// IncidentUpdate is a timestamped status note inside an incident timeline.
type IncidentUpdate struct {
	ID         uuid.UUID      `json:"id"`
	IncidentID uuid.UUID      `json:"incident_id"`
	Status     IncidentStatus `json:"status"`
	Message    string         `json:"message"`
	Author     string         `json:"author"`
	CreatedAt  time.Time      `json:"created_at"`
}

// MaintenanceWindow defines scheduled downtime that suppresses noisy alerts.
type MaintenanceWindow struct {
	ID         uuid.UUID   `json:"id"`
	Title      string      `json:"title"`
	Message    string      `json:"message"`
	MonitorIDs []uuid.UUID `json:"monitor_ids"`
	StartsAt   time.Time   `json:"starts_at"`
	EndsAt     time.Time   `json:"ends_at"`
	Recurrence string      `json:"recurrence"`
	Active     bool        `json:"active"`
	CreatedAt  time.Time   `json:"created_at"`
}

// MaintenanceWindowActive reports whether a window covers now.
// Empty recurrence is a one-shot [starts_at, ends_at) interval.
// daily repeats every 24h from starts_at for the same duration; weekly every 7d.
func MaintenanceWindowActive(startsAt, endsAt time.Time, recurrence string, now time.Time) bool {
	if !endsAt.After(startsAt) || now.Before(startsAt) {
		return false
	}
	var periodSec int64
	switch recurrence {
	case "daily":
		periodSec = 24 * 3600
	case "weekly":
		periodSec = 7 * 24 * 3600
	default:
		return now.Before(endsAt)
	}

	// Compute duration and elapsed offset via Unix seconds + nanoseconds so
	// windows started more than ~292 years ago cannot clamp time.Duration.
	durSec, durNano := diffUnix(endsAt, startsAt)
	if durSec >= periodSec {
		return true
	}
	elSec, elNano := diffUnix(now, startsAt)
	remSec := elSec % periodSec
	if remSec < 0 {
		remSec += periodSec
	}
	if remSec != durSec {
		return remSec < durSec
	}
	return elNano < durNano
}

func diffUnix(a, b time.Time) (sec int64, nsec int64) {
	sec = a.Unix() - b.Unix()
	nsec = int64(a.Nanosecond() - b.Nanosecond())
	if nsec < 0 {
		sec--
		nsec += 1e9
	}
	return sec, nsec
}

// ValidMaintenanceRecurrence reports whether recurrence is ”, daily, or weekly.
func ValidMaintenanceRecurrence(recurrence string) bool {
	switch recurrence {
	case "", "daily", "weekly":
		return true
	default:
		return false
	}
}

// NotificationChannel represents a configured alerting destination.
type NotificationChannel struct {
	ID        uuid.UUID       `json:"id"`
	Name      string          `json:"name"`
	Type      ChannelType     `json:"type"`
	Config    json.RawMessage `json:"config"`
	Events    []string        `json:"events"`
	Enabled   bool            `json:"enabled"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// AlertEvent is an idempotent notification job processed by the alerter.
type AlertEvent struct {
	ID             uuid.UUID       `json:"id"`
	IdempotencyKey string          `json:"idempotency_key"`
	ChannelID      *uuid.UUID      `json:"channel_id,omitempty"`
	IncidentID     *uuid.UUID      `json:"incident_id,omitempty"`
	MonitorID      *uuid.UUID      `json:"monitor_id,omitempty"`
	MonitorName    string          `json:"monitor_name"`
	MonitorTarget  string          `json:"monitor_target"`
	Event          string          `json:"event"` // down | recovered | degraded | tls_expiring | domain_expiring | test
	Title          string          `json:"title"`
	Message        string          `json:"message"`
	ErrorMessage   string          `json:"error_message,omitempty"`
	Regions        []RegionState   `json:"regions,omitempty"`
	DurationSec    int64           `json:"duration_sec,omitempty"`
	Payload        json.RawMessage `json:"payload,omitempty"`
}

// StatusPage defines a public or password-protected status page.
type StatusPage struct {
	ID           uuid.UUID         `json:"id"`
	Slug         string            `json:"slug"`
	Title        string            `json:"title"`
	Description  string            `json:"description"`
	CustomDomain *string           `json:"custom_domain,omitempty"`
	LogoURL      string            `json:"logo_url"`
	AccentColor  string            `json:"accent_color"`
	Theme        string            `json:"theme"`
	IsPublic     bool              `json:"is_public"`
	HasPassword  bool              `json:"has_password"`
	ShowLatency  bool              `json:"show_latency"`
	Groups       []StatusPageGroup `json:"groups,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// StatusPageGroup groups monitors on a status page.
type StatusPageGroup struct {
	ID       uuid.UUID           `json:"id"`
	Name     string              `json:"name"`
	Position int                 `json:"position"`
	Items    []StatusPageMonitor `json:"items"`
}

// StatusPageMonitor attaches a monitor to a status page.
type StatusPageMonitor struct {
	MonitorID   uuid.UUID     `json:"monitor_id"`
	DisplayName string        `json:"display_name"`
	Position    int           `json:"position"`
	Status      MonitorStatus `json:"status,omitempty"`
	Uptime90d   float64       `json:"uptime_90d,omitempty"`
	AvgLatMs    float64       `json:"avg_latency_ms,omitempty"`
	LastCheck   *time.Time    `json:"last_checked_at,omitempty"`
	Bars        []DailyBar    `json:"bars,omitempty"`
}

// PublicStatusPayload is the cached, edge-resilient response for /api/public/status/{slug}.
type PublicStatusPayload struct {
	Page            StatusPage          `json:"page"`
	OverallStatus   string              `json:"overall_status"` // operational | degraded | partial_outage | major_outage | maintenance
	OverallLabel    string              `json:"overall_label"`
	Groups          []StatusPageGroup   `json:"groups"`
	ActiveIncidents []Incident          `json:"active_incidents"`
	PastIncidents   []Incident          `json:"past_incidents"`
	Maintenance     []MaintenanceWindow `json:"maintenance"`
	CachedAt        time.Time           `json:"cached_at"`
	Stale           bool                `json:"stale"`
}

// ProbeNode represents a registered global or private VPC probe agent.
type ProbeNode struct {
	ID         uuid.UUID       `json:"id"`
	Name       string          `json:"name"`
	Region     string          `json:"region"`
	IsPrivate  bool            `json:"is_private"`
	Version    string          `json:"version"`
	LastSeenAt *time.Time      `json:"last_seen_at"`
	Online     bool            `json:"online"`
	Metadata   json.RawMessage `json:"metadata,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
}

// User represents an authenticated dashboard user.
type User struct {
	ID          uuid.UUID `json:"id"`
	Email       string    `json:"email"`
	Name        string    `json:"name"`
	Role        string    `json:"role"`
	TOTPEnabled bool      `json:"totp_enabled"`
	CreatedAt   time.Time `json:"created_at"`
}

// OverviewStats powers the main dashboard KPI strip.
type OverviewStats struct {
	TotalMonitors    int     `json:"total_monitors"`
	UpCount          int     `json:"up_count"`
	DegradedCount    int     `json:"degraded_count"`
	DownCount        int     `json:"down_count"`
	PausedCount      int     `json:"paused_count"`
	MaintenanceCount int     `json:"maintenance_count"`
	ActiveIncidents  int     `json:"active_incidents"`
	ChecksLast24h    int64   `json:"checks_last_24h"`
	AvgLatencyMs     float64 `json:"avg_latency_ms"`
	GlobalUptime24h  float64 `json:"global_uptime_24h"`
	OnlineProbes     int     `json:"online_probes"`
}
