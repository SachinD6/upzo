export type MonitorType = "http" | "tcp" | "dns" | "tls" | "heartbeat" | "ping" | "domain";

export type MonitorStatus =
  | "up"
  | "degraded"
  | "down"
  | "paused"
  | "maintenance"
  | "unknown";

export type IncidentStatus =
  | "investigating"
  | "identified"
  | "monitoring"
  | "resolved";

export type IncidentSeverity = "minor" | "major" | "critical";

export type ChannelType =
  | "telegram"
  | "discord"
  | "slack"
  | "webhook"
  | "email"
  | "pagerduty"
  | "opsgenie";

export type OverallStatus =
  | "operational"
  | "degraded"
  | "partial_outage"
  | "major_outage"
  | "maintenance";

export interface Assertions {
  status_codes?: number[];
  max_latency_ms?: number;
  body_contains?: string;
  body_not_contain?: string;
  json_path?: string;
  json_equals?: unknown;
  headers_contain?: Record<string, string>;
}

export interface Monitor {
  id: string;
  slug: string;
  name: string;
  type: MonitorType;
  target: string;
  method: string;
  headers: Record<string, string> | null;
  body: string;
  interval_seconds: number;
  timeout_ms: number;
  assertions: Assertions;
  regions: string[];
  quorum_threshold: number;
  failure_threshold: number;
  recovery_threshold: number;
  follow_redirects: boolean;
  verify_tls: boolean;
  dns_record_type: string;
  dns_expected: string;
  tls_warn_days: number;
  heartbeat_grace_seconds: number;
  heartbeat_token?: string | null;
  tags: string[];
  status: MonitorStatus;
  paused: boolean;
  consecutive_failures: number;
  consecutive_successes: number;
  last_checked_at: string | null;
  last_latency_ms: number | null;
  last_error: string;
  last_tls_expiry: string | null;
  next_run_at: string;
  channel_ids?: string[];
  uptime_24h?: number;
  uptime_30d?: number;
  created_at: string;
  updated_at: string;
}

export interface MonitorPayload {
  slug?: string;
  name: string;
  type: MonitorType;
  target: string;
  method?: string;
  headers?: Record<string, string>;
  body?: string;
  interval_seconds: number;
  timeout_ms: number;
  assertions?: Assertions;
  regions: string[];
  quorum_threshold: number;
  failure_threshold: number;
  recovery_threshold: number;
  follow_redirects?: boolean;
  verify_tls?: boolean;
  dns_record_type?: string;
  dns_expected?: string;
  tls_warn_days?: number;
  heartbeat_grace_seconds?: number;
  paused?: boolean;
  tags?: string[];
  channel_ids?: string[];
}

export interface CheckResult {
  time: string;
  monitor_id: string;
  region: string;
  ok: boolean;
  status_code: number;
  latency_ms: number;
  dns_ms: number;
  tcp_ms: number;
  tls_ms: number;
  ttfb_ms: number;
  transfer_ms: number;
  tls_expiry?: string | null;
  error_message?: string;
  meta?: Record<string, unknown> | null;
  fence_token?: number;
  trace_parent?: string;
}

export interface RegionState {
  monitor_id: string;
  region: string;
  ok: boolean;
  status_code: number;
  latency_ms: number;
  dns_ms: number;
  tcp_ms: number;
  tls_ms: number;
  ttfb_ms: number;
  transfer_ms: number;
  tls_expiry?: string | null;
  error_message: string;
  checked_at: string;
}

export interface RollupPoint {
  bucket: string;
  total_checks: number;
  ok_checks: number;
  uptime_pct: number;
  avg_latency_ms: number;
  p95_latency_ms: number;
  min_latency_ms: number;
  max_latency_ms: number;
}

export interface DailyBar {
  date: string;
  status: "up" | "degraded" | "down" | "maintenance" | "no_data";
  uptime_pct: number;
  total_checks: number;
  failed_checks: number;
  avg_latency_ms: number;
}

export interface IncidentUpdate {
  id: string;
  incident_id: string;
  status: IncidentStatus;
  message: string;
  author: string;
  created_at: string;
}

export interface Incident {
  id: string;
  monitor_id?: string | null;
  monitor_name?: string;
  title: string;
  summary: string;
  status: IncidentStatus;
  severity: IncidentSeverity;
  source: string;
  public: boolean;
  acknowledged_at?: string | null;
  acknowledged_by?: string;
  evidence?: Record<string, unknown> | unknown[] | null;
  started_at: string;
  resolved_at?: string | null;
  updates?: IncidentUpdate[];
  created_at: string;
  updated_at: string;
}

export interface MaintenanceWindow {
  id: string;
  title: string;
  message: string;
  monitor_ids: string[];
  starts_at: string;
  ends_at: string;
  recurrence?: "" | "daily" | "weekly";
  active: boolean;
  created_at: string;
}

export interface NotificationChannel {
  id: string;
  name: string;
  type: ChannelType;
  config: Record<string, unknown>;
  events: string[];
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface StatusPageMonitor {
  monitor_id: string;
  display_name: string;
  position: number;
  status?: MonitorStatus;
  uptime_90d?: number;
  avg_latency_ms?: number;
  last_checked_at?: string | null;
  bars?: DailyBar[];
}

export interface StatusPageGroup {
  id: string;
  name: string;
  position: number;
  items: StatusPageMonitor[];
}

export interface StatusPage {
  id: string;
  slug: string;
  title: string;
  description: string;
  custom_domain?: string | null;
  logo_url: string;
  accent_color: string;
  theme: string;
  is_public: boolean;
  has_password: boolean;
  show_latency: boolean;
  groups?: StatusPageGroup[];
  created_at: string;
  updated_at: string;
}

export interface StatusPagePayload {
  slug: string;
  title: string;
  description: string;
  custom_domain?: string | null;
  logo_url?: string;
  accent_color?: string;
  theme?: string;
  is_public: boolean;
  password?: string;
  show_latency: boolean;
  groups: Array<{
    name: string;
    position: number;
    items: Array<{
      monitor_id: string;
      display_name: string;
      position: number;
    }>;
  }>;
}

export interface PublicStatusPayload {
  page: StatusPage;
  overall_status: OverallStatus;
  overall_label: string;
  groups: StatusPageGroup[];
  active_incidents: Incident[];
  past_incidents: Incident[];
  maintenance: MaintenanceWindow[];
  cached_at: string;
  stale: boolean;
}

export interface ProbeNode {
  id: string;
  name: string;
  region: string;
  is_private: boolean;
  version: string;
  last_seen_at: string | null;
  online: boolean;
  metadata?: Record<string, unknown> | null;
  created_at: string;
}

export interface ApiKey {
  id: string;
  name: string;
  prefix: string;
  last_used?: string | null;
  created_at: string;
}

export interface User {
  id: string;
  email: string;
  name: string;
  role: string;
  totp_enabled?: boolean;
  created_at: string;
}

export type LoginResponse =
  | { user: User; needs_2fa?: false }
  | { needs_2fa: true; pending_token: string };

export interface OverviewStats {
  total_monitors: number;
  up_count: number;
  degraded_count: number;
  down_count: number;
  paused_count: number;
  maintenance_count: number;
  active_incidents: number;
  checks_last_24h: number;
  avg_latency_ms: number;
  global_uptime_24h: number;
  online_probes: number;
}

export interface OverviewResponse extends OverviewStats {
  recent_incidents: Incident[];
  slowest_monitors: Monitor[];
}

export interface MonitorDetailResponse {
  monitor: Monitor;
  regions: RegionState[];
  bars: DailyBar[];
  rollups: RollupPoint[];
  recent_results: CheckResult[];
  incidents: Incident[];
}

export interface HealthResponse {
  status: string;
  queue: string;
  role: string;
  version: string;
}

export interface ConfigSyncResult {
  monitors_synced: number;
  status_pages_synced: number;
  warnings: string[];
}

export interface UpzoStreamEvent {
  type: "check_result" | "monitor_status" | "incident_updated" | string;
  data: unknown;
}
