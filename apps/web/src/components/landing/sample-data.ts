import type { DailyBar } from "@/lib/types";
import type { TimingPhases } from "@/components/charts/timing-waterfall";

function buildPreviewBars(
  seed: number,
  degradedDays: number[],
  downDays: number[],
  baseLatency: number,
): DailyBar[] {
  const start = Date.UTC(2026, 8, 29);
  const degradedSet = new Set(degradedDays);
  const downSet = new Set(downDays);
  const bars: DailyBar[] = [];

  for (let i = 0; i < 90; i++) {
    const d = new Date(start + i * 86_400_000);
    const wave = Math.sin((i + seed * 7) * 0.65) * 0.5 + 0.5;
    const isDown = downSet.has(i);
    const isDegraded = !isDown && degradedSet.has(i);

    const status: DailyBar["status"] = isDown
      ? "down"
      : isDegraded
        ? "degraded"
        : "up";

    const total = 2880;
    const failed = isDown
      ? 18 + Math.round(wave * 14)
      : isDegraded
        ? 2 + Math.round(wave * 3)
        : 0;
    const uptimePct = Number((((total - failed) / total) * 100).toFixed(3));
    const avgLatencyMs = Math.round(
      baseLatency + wave * 14 + (isDegraded ? 165 : 0) + (isDown ? 290 : 0),
    );

    bars.push({
      date: d.toISOString().slice(0, 10),
      status,
      uptime_pct: uptimePct,
      total_checks: total,
      failed_checks: failed,
      avg_latency_ms: avgLatencyMs,
    });
  }

  return bars;
}

export interface PreviewService {
  id: string;
  name: string;
  target: string;
  type: string;
  status: "up" | "degraded";
  uptime90d: string;
  baseLatencyMs: number;
  bars: DailyBar[];
  timing: TimingPhases;
}

export const PREVIEW_SERVICES: PreviewService[] = [
  {
    id: "core-api",
    name: "Core API",
    target: "api.acme.dev/healthz",
    type: "HTTP",
    status: "up",
    uptime90d: "99.984%",
    baseLatencyMs: 118,
    bars: buildPreviewBars(1, [42, 71], [], 112),
    timing: { dns_ms: 11, tcp_ms: 24, tls_ms: 36, ttfb_ms: 41, transfer_ms: 6, latency_ms: 118 },
  },
  {
    id: "web-app",
    name: "Web App",
    target: "app.acme.dev",
    type: "HTTP",
    status: "up",
    uptime90d: "99.992%",
    baseLatencyMs: 84,
    bars: buildPreviewBars(2, [58], [], 78),
    timing: { dns_ms: 9, tcp_ms: 18, tls_ms: 26, ttfb_ms: 25, transfer_ms: 6, latency_ms: 84 },
  },
  {
    id: "checkout",
    name: "Checkout",
    target: "checkout.acme.dev/status",
    type: "HTTP",
    status: "degraded",
    uptime90d: "99.840%",
    baseLatencyMs: 392,
    bars: buildPreviewBars(3, [23, 61, 88, 89], [62], 148),
    timing: { dns_ms: 14, tcp_ms: 28, tls_ms: 42, ttfb_ms: 294, transfer_ms: 14, latency_ms: 392 },
  },
  {
    id: "primary-dns",
    name: "Primary DNS",
    target: "acme.dev (A record)",
    type: "DNS",
    status: "up",
    uptime90d: "100.00%",
    baseLatencyMs: 19,
    bars: buildPreviewBars(4, [], [], 16),
    timing: { dns_ms: 19, tcp_ms: 0, tls_ms: 0, ttfb_ms: 0, transfer_ms: 0, latency_ms: 19 },
  },
];

export const REGION_WATERFALLS: {
  region: string;
  location: string;
  status: "up" | "degraded";
  timing: TimingPhases;
}[] = [
  {
    region: "us-east-1",
    location: "Virginia",
    status: "up",
    timing: { dns_ms: 8, tcp_ms: 19, tls_ms: 28, ttfb_ms: 34, transfer_ms: 5, latency_ms: 94 },
  },
  {
    region: "eu-central-1",
    location: "Frankfurt",
    status: "degraded",
    timing: { dns_ms: 14, tcp_ms: 31, tls_ms: 46, ttfb_ms: 218, transfer_ms: 11, latency_ms: 320 },
  },
  {
    region: "ap-south-1",
    location: "Mumbai",
    status: "up",
    timing: { dns_ms: 16, tcp_ms: 29, tls_ms: 41, ttfb_ms: 52, transfer_ms: 7, latency_ms: 145 },
  },
];

export const QUICKSTART_SNIPPETS = [
  {
    id: "local",
    label: "Docker Compose",
    caption: "Runs Postgres with TimescaleDB, the Go engine, and the Next.js web app.",
    command: `git clone https://github.com/SachinD6/upzo.git\ncd upzo\ndocker compose up --build -d`,
  },
  {
    id: "tls",
    label: "HTTPS with Caddy",
    caption: "Issues and renews TLS certificates for your main domain and custom status domains.",
    command: `echo "UPZO_DOMAIN=status.example.com" > .env\ndocker compose --profile tls up --build -d`,
  },
  {
    id: "scale",
    label: "Distributed Fleet",
    caption: "Splits API, 2 schedulers, 3 regional probes, NATS JetStream, writer, alerter, Prometheus, and Grafana.",
    command: `docker compose -f docker-compose.scale.yml up --build -d`,
  },
] as const;

export const CHECK_TYPES = [
  "HTTP",
  "TCP",
  "DNS",
  "TLS",
  "Ping",
  "Domain",
  "Heartbeat",
] as const;

export const INCIDENT_STATUS_ACTIONS = [
  {
    id: "investigating",
    label: "Investigating",
    message: "We are investigating this incident.",
  },
  {
    id: "identified",
    label: "Identified",
    message: "The cause of this incident has been identified.",
  },
  {
    id: "monitoring",
    label: "Monitoring",
    message: "A fix is in place and we are monitoring recovery.",
  },
] as const;

export const BENCHMARK_STATS = [
  { label: "Sustained throughput", target: 12102, decimals: 0, unit: "checks/s" },
  { label: "Virtual monitors", target: 10000, decimals: 0, unit: "active" },
  { label: "p99 latency", target: 13.11, decimals: 2, unit: "ms" },
  { label: "Go heap alloc", target: 10.16, decimals: 2, unit: "MB" },
] as const;
