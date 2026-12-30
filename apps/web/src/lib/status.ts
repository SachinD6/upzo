import type {
  ChannelType,
  IncidentSeverity,
  IncidentStatus,
  MonitorStatus,
  MonitorType,
  OverallStatus,
} from "./types";

export interface StatusMeta {
  label: string;
  shortLabel: string;
  dotColor: string;
  textColor: string;
  bgColor: string;
  borderColor: string;
  pulse: boolean;
}

export const MONITOR_STATUS_META: Record<MonitorStatus, StatusMeta> = {
  up: {
    label: "Operational",
    shortLabel: "Up",
    dotColor: "bg-[var(--status-up)]",
    textColor: "text-[var(--status-up-text)]",
    bgColor: "bg-[var(--status-up-soft)]",
    borderColor: "border-[var(--status-up-border)]",
    pulse: true,
  },
  degraded: {
    label: "Degraded",
    shortLabel: "Degraded",
    dotColor: "bg-[var(--status-degraded)]",
    textColor: "text-[var(--status-degraded-text)]",
    bgColor: "bg-[var(--status-degraded-soft)]",
    borderColor: "border-[var(--status-degraded-border)]",
    pulse: true,
  },
  down: {
    label: "Down",
    shortLabel: "Down",
    dotColor: "bg-[var(--status-down)]",
    textColor: "text-[var(--status-down-text)]",
    bgColor: "bg-[var(--status-down-soft)]",
    borderColor: "border-[var(--status-down-border)]",
    pulse: true,
  },
  maintenance: {
    label: "Maintenance",
    shortLabel: "Maint.",
    dotColor: "bg-[var(--status-maintenance)]",
    textColor: "text-[var(--status-maintenance-text)]",
    bgColor: "bg-[var(--status-maintenance-soft)]",
    borderColor: "border-[var(--status-maintenance-border)]",
    pulse: false,
  },
  paused: {
    label: "Paused",
    shortLabel: "Paused",
    dotColor: "bg-[var(--status-paused)]",
    textColor: "text-[var(--status-paused-text)]",
    bgColor: "bg-[var(--status-paused-soft)]",
    borderColor: "border-[var(--status-paused-border)]",
    pulse: false,
  },
  unknown: {
    label: "Pending",
    shortLabel: "Unknown",
    dotColor: "bg-[var(--status-paused)]",
    textColor: "text-[var(--status-paused-text)]",
    bgColor: "bg-[var(--status-paused-soft)]",
    borderColor: "border-[var(--status-paused-border)]",
    pulse: false,
  },
};

export const OVERALL_STATUS_META: Record<
  OverallStatus,
  {
    label: string;
    description: string;
    dotColor: string;
    textColor: string;
    bgColor: string;
    borderColor: string;
  }
> = {
  operational: {
    label: "All Systems Operational",
    description: "Every monitored service is responding within expected thresholds.",
    dotColor: "bg-[var(--status-up)]",
    textColor: "text-[var(--status-up-text)]",
    bgColor: "bg-[var(--status-up-soft)]",
    borderColor: "border-[var(--status-up-border)]",
  },
  degraded: {
    label: "Degraded Performance",
    description: "Some services are experiencing elevated latency or intermittent errors.",
    dotColor: "bg-[var(--status-degraded)]",
    textColor: "text-[var(--status-degraded-text)]",
    bgColor: "bg-[var(--status-degraded-soft)]",
    borderColor: "border-[var(--status-degraded-border)]",
  },
  partial_outage: {
    label: "Partial System Outage",
    description: "One or more services are currently unavailable across probe regions.",
    dotColor: "bg-[var(--status-down)]",
    textColor: "text-[var(--status-down-text)]",
    bgColor: "bg-[var(--status-down-soft)]",
    borderColor: "border-[var(--status-down-border)]",
  },
  major_outage: {
    label: "Major Outage",
    description: "Multiple critical services are experiencing disruption. Our team is actively investigating.",
    dotColor: "bg-[var(--status-down)]",
    textColor: "text-[var(--status-down-text)]",
    bgColor: "bg-[var(--status-down-soft)]",
    borderColor: "border-[var(--status-down-border)]",
  },
  maintenance: {
    label: "Scheduled Maintenance",
    description: "Planned maintenance is currently underway on one or more services.",
    dotColor: "bg-[var(--status-maintenance)]",
    textColor: "text-[var(--status-maintenance-text)]",
    bgColor: "bg-[var(--status-maintenance-soft)]",
    borderColor: "border-[var(--status-maintenance-border)]",
  },
};

export const INCIDENT_STATUS_META: Record<
  IncidentStatus,
  { label: string; dotColor: string; textColor: string; bgColor: string; borderColor: string }
> = {
  investigating: {
    label: "Investigating",
    dotColor: "bg-[var(--status-down)]",
    textColor: "text-[var(--status-down-text)]",
    bgColor: "bg-[var(--status-down-soft)]",
    borderColor: "border-[var(--status-down-border)]",
  },
  identified: {
    label: "Identified",
    dotColor: "bg-[var(--status-degraded)]",
    textColor: "text-[var(--status-degraded-text)]",
    bgColor: "bg-[var(--status-degraded-soft)]",
    borderColor: "border-[var(--status-degraded-border)]",
  },
  monitoring: {
    label: "Monitoring",
    dotColor: "bg-[var(--status-maintenance)]",
    textColor: "text-[var(--status-maintenance-text)]",
    bgColor: "bg-[var(--status-maintenance-soft)]",
    borderColor: "border-[var(--status-maintenance-border)]",
  },
  resolved: {
    label: "Resolved",
    dotColor: "bg-[var(--status-up)]",
    textColor: "text-[var(--status-up-text)]",
    bgColor: "bg-[var(--status-up-soft)]",
    borderColor: "border-[var(--status-up-border)]",
  },
};

export const INCIDENT_SEVERITY_META: Record<
  IncidentSeverity,
  { label: string; textColor: string; bgColor: string; borderColor: string }
> = {
  minor: {
    label: "Minor",
    textColor: "text-[var(--status-degraded-text)]",
    bgColor: "bg-[var(--status-degraded-soft)]",
    borderColor: "border-[var(--status-degraded-border)]",
  },
  major: {
    label: "Major",
    textColor: "text-[var(--status-down-text)]",
    bgColor: "bg-[var(--status-down-soft)]",
    borderColor: "border-[var(--status-down-border)]",
  },
  critical: {
    label: "Critical",
    textColor: "text-[var(--status-down-text)]",
    bgColor: "bg-[var(--status-down-soft)]",
    borderColor: "border-[var(--status-down-border)]",
  },
};

export const MONITOR_TYPE_LABELS: Record<MonitorType, string> = {
  http: "HTTP(S)",
  tcp: "TCP",
  dns: "DNS",
  tls: "TLS / SSL",
  heartbeat: "Heartbeat",
  ping: "Ping",
  domain: "Domain expiry",
};

export const CHANNEL_TYPE_META: Record<
  ChannelType,
  { label: string; description: string }
> = {
  telegram: {
    label: "Telegram",
    description: "Instant alerts with inline Ack / Mute buttons via bot long-polling.",
  },
  discord: {
    label: "Discord",
    description: "Rich incident embeds sent to a Discord channel webhook.",
  },
  slack: {
    label: "Slack",
    description: "Block Kit notifications posted via incoming webhook URL.",
  },
  webhook: {
    label: "Webhook",
    description: "Signed JSON payloads delivered to any HTTP endpoint.",
  },
  email: {
    label: "Email",
    description: "SMTP alerts dispatched to individuals or on-call distribution lists.",
  },
  pagerduty: {
    label: "PagerDuty",
    description: "Trigger and resolve incidents through a PagerDuty Events API routing key.",
  },
  opsgenie: {
    label: "Opsgenie",
    description: "Create and close alerts through an Opsgenie API key.",
  },
};

export function getMonitorStatusMeta(status?: string): StatusMeta {
  if (!status) return MONITOR_STATUS_META.unknown;
  return (
    MONITOR_STATUS_META[status as MonitorStatus] ?? MONITOR_STATUS_META.unknown
  );
}
