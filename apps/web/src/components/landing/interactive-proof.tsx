"use client";

import { useEffect, useState } from "react";
import Image from "next/image";
import {
  BellOff,
  Check,
  CheckCircle2,
  Clock,
  Globe,
  RotateCcw,
  Send,
  ShieldCheck,
  Terminal,
} from "lucide-react";
import { UptimeBars } from "@/components/ui/uptime-bars";
import { TimingWaterfall } from "@/components/charts/timing-waterfall";
import { StatusDot } from "@/components/ui/status-dot";
import { CopyButton } from "@/components/ui/copy-button";
import { cn } from "@/lib/utils";
import { SlidingTabs } from "./motion";
import {
  CHECK_TYPES,
  INCIDENT_STATUS_ACTIONS,
  PREVIEW_SERVICES,
  QUICKSTART_SNIPPETS,
  REGION_WATERFALLS,
} from "./sample-data";

type ShowcaseTab = "overview" | "waterfall" | "status";

const SHOWCASE_TABS: readonly { id: ShowcaseTab; label: string }[] = [
  { id: "overview", label: "Overview" },
  { id: "waterfall", label: "Request timing" },
  { id: "status", label: "Status page" },
];

export function HeroProductShowcase() {
  const [tab, setTab] = useState<ShowcaseTab>("overview");
  const [tick, setTick] = useState(0);

  // Subtle live telemetry heartbeat so the preview feels genuinely alive.
  useEffect(() => {
    const prefersReduced =
      typeof window !== "undefined" &&
      window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (prefersReduced) return;
    const id = window.setInterval(() => {
      setTick((t) => t + 1);
    }, 2800);
    return () => window.clearInterval(id);
  }, []);

  const activeRowIdx = tick % PREVIEW_SERVICES.length;

  const getLiveLatency = (base: number, idx: number) => {
    const delta = Math.round(Math.sin((tick + idx * 1.9) * 1.3) * (idx === 2 ? 18 : 6));
    return Math.max(8, base + delta);
  };

  const liveAvg = Math.round(
    PREVIEW_SERVICES.reduce((sum, svc, idx) => sum + getLiveLatency(svc.baseLatencyMs, idx), 0) /
      PREVIEW_SERVICES.length,
  );

  return (
    <div className="rounded-[22px] border border-border bg-shell p-2 sm:p-2.5 shadow-[var(--shadow-lg)]">
      <div className="overflow-hidden rounded-[16px] border border-border bg-shell">
        {/* Top bar */}
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border/80 bg-shell px-4 py-2.5">
          <div className="flex items-center gap-3 min-w-0">
            <div className="hidden sm:flex items-center gap-1.5" aria-hidden="true">
              <span className="h-2.5 w-2.5 rounded-full bg-border-strong/90" />
              <span className="h-2.5 w-2.5 rounded-full bg-border-strong/90" />
              <span className="h-2.5 w-2.5 rounded-full bg-border-strong/90" />
            </div>
            <SlidingTabs
              items={SHOWCASE_TABS}
              value={tab}
              onChange={setTab}
              ariaLabel="Product preview"
            />
          </div>

          <div className="hidden md:flex items-center gap-2 font-mono text-[11px] text-muted">
            <span className="relative flex h-1.5 w-1.5">
              <span className="animate-upzo-ping absolute inline-flex h-full w-full rounded-full bg-[var(--status-up)] opacity-75" />
              <span className="relative inline-flex h-1.5 w-1.5 rounded-full bg-[var(--status-up)]" />
            </span>
            <span>
              {tab === "status"
                ? "status.acme.dev"
                : tab === "waterfall"
                  ? "core-api / trace"
                  : `live stream / check #${1420 + tick}`}
            </span>
          </div>
        </div>

        {/* Floating inset workspace inside preview */}
        <div className="flex bg-shell p-2.5 sm:p-3 gap-3 min-h-[420px]">
          {/* Miniature left rail mimicking real AppShell */}
          <div className="hidden lg:flex w-[168px] shrink-0 flex-col justify-between py-2 px-1">
            <div className="space-y-4">
              <div className="px-2.5 text-[10px] font-medium uppercase tracking-[0.06em] text-muted">
                Monitoring
              </div>
              <div className="space-y-1">
                {[
                  { label: "Overview", active: tab === "overview", count: undefined },
                  { label: "Monitors", active: tab === "waterfall", count: "7" },
                  { label: "Incidents", active: false, count: "1" },
                  { label: "Maintenance", active: false, count: undefined },
                  { label: "Status Pages", active: tab === "status", count: undefined },
                ].map((nav) => (
                  <div
                    key={nav.label}
                    className={cn(
                      "flex items-center justify-between rounded-[9px] px-2.5 py-1.5 text-[12px] font-medium transition-all",
                      nav.active
                        ? "bg-surface text-ink shadow-[var(--shadow-pill)]"
                        : "text-secondary",
                    )}
                  >
                    <span>{nav.label}</span>
                    {nav.count && (
                      <span
                        className={cn(
                          "font-mono text-[10px] rounded-full px-1.5 py-0 tabular-nums",
                          nav.label === "Incidents"
                            ? "bg-[var(--status-down-soft)] text-[var(--status-down)]"
                            : "bg-ink/[0.06] text-muted",
                        )}
                      >
                        {nav.count}
                      </span>
                    )}
                  </div>
                ))}
              </div>
            </div>

            <div className="rounded-lg border border-border bg-surface/80 px-2.5 py-2 text-[10.5px] text-secondary font-mono">
              3 regions online
            </div>
          </div>

          {/* Crisp white floating inner sheet */}
          <div className="flex-1 min-w-0 rounded-[14px] border border-border bg-canvas p-4 sm:p-5 shadow-[var(--shadow-sheet)]">
            {tab === "overview" && (
              <div key="overview" className="animate-panel-in space-y-4">
                {/* Single calm hero summary card with bar matrix */}
                <div className="rounded-2xl border border-border bg-surface p-4 sm:p-5 shadow-[var(--shadow-xs)]">
                  <div className="flex items-start justify-between gap-3">
                    <div>
                      <div className="text-[11.5px] text-muted">Uptime overview</div>
                      <div className="mt-1.5 font-mono text-[30px] sm:text-[34px] font-semibold tracking-[-0.04em] text-ink tabular-nums leading-none">
                        99.954%
                      </div>
                      <div className="mt-1.5 text-[11.5px] text-secondary">
                        3 of 4 services healthy, {liveAvg} ms avg latency
                      </div>
                    </div>
                    <span className="inline-flex items-center gap-1.5 rounded-full border border-[var(--status-degraded-border)] bg-[var(--status-degraded-soft)] px-2.5 py-0.5 font-mono text-[11px] font-medium text-[var(--status-degraded)]">
                      <StatusDot status="degraded" size="xs" />
                      1 degraded
                    </span>
                  </div>

                  <div className="mt-4 flex items-center gap-[4px]">
                    {Array.from({ length: 24 }).map((_, i) => (
                      <span
                        key={i}
                        className={cn(
                          "h-2.5 flex-1 rounded-[3px] transition-colors duration-300",
                          i === 18
                            ? "bg-[var(--status-degraded)] opacity-90"
                            : "bg-[var(--status-up)] opacity-85",
                        )}
                      />
                    ))}
                  </div>
                </div>

                {/* Clean 2x2 board cards matching Overview */}
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  {PREVIEW_SERVICES.map((svc, idx) => {
                    const isFlashing = idx === activeRowIdx && tick > 0;
                    const lat = getLiveLatency(svc.baseLatencyMs, idx);
                    return (
                      <div
                        key={svc.id}
                        className={cn(
                          "rounded-xl border border-border bg-surface p-3.5 transition-all hover:border-border-strong",
                          isFlashing && "animate-row-flash border-[var(--status-up-border)]",
                        )}
                      >
                        <div className="flex items-center justify-between gap-2">
                          <span className="font-mono text-[10px] uppercase tracking-wider text-muted">
                            {svc.type}
                          </span>
                          <span
                            className={cn(
                              "inline-flex items-center gap-1 rounded-full border px-2 py-0 text-[10px] font-medium",
                              svc.status === "up"
                                ? "border-[var(--status-up-border)] bg-[var(--status-up-soft)] text-[var(--status-up)]"
                                : "border-[var(--status-degraded-border)] bg-[var(--status-degraded-soft)] text-[var(--status-degraded)]",
                            )}
                          >
                            <StatusDot status={svc.status} size="xs" pulse={isFlashing} />
                            {svc.status === "up" ? "Healthy" : "Degraded"}
                          </span>
                        </div>
                        <div className="mt-2 flex items-baseline justify-between gap-2">
                          <div className="min-w-0">
                            <div className="text-[13.5px] font-semibold text-ink truncate">
                              {svc.name}
                            </div>
                            <div className="font-mono text-[10.5px] text-muted truncate">
                              {svc.target}
                            </div>
                          </div>
                          <div className="text-right font-mono tabular-nums shrink-0">
                            <div className="text-[14px] font-semibold text-ink">
                              {lat} ms
                            </div>
                            <div className="text-[10px] text-muted">
                              {svc.uptime90d}
                            </div>
                          </div>
                        </div>
                      </div>
                    );
                  })}
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-border bg-shell/60 px-3.5 py-2 text-[10.5px] font-mono text-muted">
                  <span>7 check types</span>
                  <span>{CHECK_TYPES.join(" / ")}</span>
                </div>
              </div>
            )}

            {tab === "waterfall" && (
              <div key="waterfall" className="animate-panel-in space-y-4">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <div className="flex items-center gap-2">
                      <StatusDot status="up" pulse />
                      <h3 className="text-sm font-semibold text-ink">
                        Core API timing across regions
                      </h3>
                    </div>
                    <p className="mt-0.5 font-mono text-[11px] text-muted">
                      GET https://api.acme.dev/healthz
                    </p>
                  </div>
                  <span className="rounded-full border border-border bg-subtle px-2.5 py-1 font-mono text-[11px] text-secondary">
                    net/http/httptrace
                  </span>
                </div>

                <div className="rounded-xl border border-border bg-surface divide-y divide-border">
                  {REGION_WATERFALLS.map((r) => (
                    <div key={r.region} className="p-4 space-y-2.5">
                      <div className="flex items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <StatusDot status={r.status} />
                          <span className="font-mono text-xs font-medium text-ink">
                            {r.region}
                          </span>
                          <span className="text-xs text-muted">{r.location}</span>
                        </div>
                        <span
                          className={cn(
                            "font-mono text-xs font-medium tabular-nums",
                            r.status === "degraded"
                              ? "text-[var(--status-degraded)]"
                              : "text-ink",
                          )}
                        >
                          {r.timing.latency_ms} ms
                        </span>
                      </div>
                      <div className="animate-bar-grow">
                        <TimingWaterfall timing={r.timing} maxTotalMs={340} />
                      </div>
                    </div>
                  ))}
                </div>
                <p className="text-[11px] text-muted px-0.5">
                  Hover a phase label or bar segment to inspect DNS, TCP, TLS, TTFB, and transfer times.
                </p>
              </div>
            )}

            {tab === "status" && (
              <div key="status" className="animate-panel-in space-y-4">
                <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[var(--status-up-border)] bg-[var(--status-up-soft)] px-4 py-3">
                  <div className="flex items-center gap-2.5">
                    <CheckCircle2
                      className="h-4 w-4 text-[var(--status-up)] shrink-0"
                      strokeWidth={1.8}
                    />
                    <div>
                      <div className="text-[13.5px] font-semibold text-ink">
                        All systems operational
                      </div>
                      <div className="text-[11.5px] text-secondary">
                        Served from cache with ETag support
                      </div>
                    </div>
                  </div>
                  <span className="inline-flex items-center gap-1.5 rounded-full border border-border bg-surface px-2.5 py-1 text-[11px] font-mono text-muted">
                    <Clock className="h-3 w-3" strokeWidth={1.6} />
                    Updated 8s ago
                  </span>
                </div>

                <div className="rounded-xl border border-border bg-surface divide-y divide-border">
                  {PREVIEW_SERVICES.slice(0, 3).map((svc) => (
                    <div key={svc.id} className="p-3.5 space-y-2">
                      <div className="flex items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <span className="text-[13px] font-medium text-ink">
                            {svc.name}
                          </span>
                          <span className="font-mono text-[11px] text-muted tabular-nums">
                            {svc.baseLatencyMs} ms
                          </span>
                        </div>
                        <div className="flex items-center gap-2">
                          <span className="font-mono text-xs text-secondary tabular-nums">
                            {svc.uptime90d}
                          </span>
                          <span
                            className={cn(
                              "inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[10.5px] font-medium",
                              svc.status === "up"
                                ? "border-[var(--status-up-border)] bg-[var(--status-up-soft)] text-[var(--status-up)]"
                                : "border-[var(--status-degraded-border)] bg-[var(--status-degraded-soft)] text-[var(--status-degraded)]",
                            )}
                          >
                            <StatusDot status={svc.status} size="xs" />
                            {svc.status === "up" ? "Operational" : "Degraded"}
                          </span>
                        </div>
                      </div>
                      <UptimeBars bars={svc.bars} days={90} heightClass="h-6" />
                    </div>
                  ))}
                </div>
              </div>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

export function QuorumSimulator() {
  const [regions, setRegions] = useState([
    { id: "us-east-1", ok: true },
    { id: "eu-central-1", ok: false },
    { id: "ap-south-1", ok: true },
  ]);

  const toggleRegion = (id: string) => {
    setRegions((prev) =>
      prev.map((r) => (r.id === id ? { ...r, ok: !r.ok } : r)),
    );
  };

  const failing = regions.filter((r) => !r.ok).length;
  const state = failing >= 2 ? "down" : failing > 0 ? "degraded" : "up";

  return (
    <div className="flex flex-1 flex-col justify-between gap-4 rounded-xl border border-border bg-shell/70 p-4">
      <div className="space-y-3">
        <div className="flex items-center justify-between gap-2 text-[11px]">
          <span className="font-mono text-muted">quorum: 2 of 3</span>
          <span
            className={cn(
              "inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 font-medium transition-all duration-200",
              state === "up" &&
                "border-[var(--status-up-border)] bg-[var(--status-up-soft)] text-[var(--status-up)]",
              state === "degraded" &&
                "border-[var(--status-degraded-border)] bg-[var(--status-degraded-soft)] text-[var(--status-degraded)]",
              state === "down" &&
                "border-[var(--status-down-border)] bg-[var(--status-down-soft)] text-[var(--status-down)]",
            )}
          >
            <StatusDot status={state} size="sm" pulse={state === "down"} />
            {state === "down"
              ? "Alert sent"
              : state === "degraded"
                ? "Quiet degrade"
                : "Healthy"}
          </span>
        </div>

        <div className="grid grid-cols-3 gap-2">
          {regions.map((r) => (
            <button
              key={r.id}
              type="button"
              onClick={() => toggleRegion(r.id)}
              className={cn(
                "rounded-lg border px-2.5 py-2.5 text-left transition-all duration-200 active:scale-[0.97] cursor-pointer",
                r.ok
                  ? "border-border bg-surface hover:border-[var(--status-up-border)]"
                  : "border-[var(--status-down-border)] bg-[var(--status-down-soft)] shadow-[var(--shadow-xs)]",
              )}
            >
              <div className="flex items-center justify-between gap-1">
                <Globe
                  className={cn(
                    "h-3 w-3 transition-colors",
                    r.ok ? "text-[var(--status-up)]" : "text-[var(--status-down)]",
                  )}
                  strokeWidth={1.6}
                />
                <span
                  className={cn(
                    "font-mono text-[10px] font-medium tabular-nums",
                    r.ok ? "text-[var(--status-up)]" : "text-[var(--status-down)]",
                  )}
                >
                  {r.ok ? "200" : "502"}
                </span>
              </div>
              <div className="mt-2 font-mono text-[10.5px] text-ink truncate">
                {r.id}
              </div>
            </button>
          ))}
        </div>
      </div>

      <p className="text-[11px] text-muted border-t border-border pt-2.5">
        Click any region to test quorum ({failing} of 3 failing).
      </p>
    </div>
  );
}

type IncidentStatusActionId = (typeof INCIDENT_STATUS_ACTIONS)[number]["id"];

export function TelegramAlertPreview() {
  const [acked, setAcked] = useState(false);
  const [muted, setMuted] = useState(false);
  const [statusUpdate, setStatusUpdate] = useState<IncidentStatusActionId | null>(null);

  const activeUpdate = INCIDENT_STATUS_ACTIONS.find((a) => a.id === statusUpdate);
  const hasAction = acked || muted || statusUpdate !== null;
  const dotStatus =
    statusUpdate === "monitoring"
      ? "up"
      : acked || statusUpdate !== null
        ? "maintenance"
        : "down";

  return (
    <div className="flex flex-1 flex-col justify-between gap-3 rounded-xl border border-border bg-shell/70 p-4">
      <div className="space-y-2.5">
        <div className="flex items-center justify-between text-[11px] text-muted">
          <span className="inline-flex items-center gap-1.5 font-medium text-secondary">
            <Send className="h-3 w-3" strokeWidth={1.6} />
            Telegram Bot
          </span>
          <span className="font-mono">long-polling</span>
        </div>

        <div className="rounded-lg border border-border bg-surface p-3 space-y-2 text-xs">
          <div className="flex items-center gap-1.5 font-semibold text-ink">
            <StatusDot status={dotStatus} size="sm" pulse={!acked && !statusUpdate} />
            <span>DOWN: Core API</span>
          </div>
          <div className="font-mono text-[11px] text-secondary space-y-0.5 leading-relaxed">
            <div>Target: api.acme.dev/healthz</div>
            <div>Failed: us-east-1, eu-central-1</div>
            <div className="text-[var(--status-down)]">
              TLS handshake timeout (5000ms)
            </div>
          </div>
          {hasAction && (
            <div className="animate-panel-in space-y-1.5 rounded border border-border bg-subtle px-2 py-1.5 text-[11px] text-secondary">
              <div className="flex items-center justify-between gap-2">
                <span className="font-medium text-ink truncate">
                  {acked ? "Acknowledged" : ""}
                  {acked && muted ? ", " : ""}
                  {muted ? "Muted 1h" : ""}
                  {(acked || muted) && activeUpdate ? ", " : ""}
                  {activeUpdate ? activeUpdate.label : ""}
                </span>
                <button
                  type="button"
                  onClick={() => {
                    setAcked(false);
                    setMuted(false);
                    setStatusUpdate(null);
                  }}
                  className="inline-flex items-center gap-1 text-muted hover:text-ink shrink-0 cursor-pointer"
                >
                  <RotateCcw className="h-3 w-3" />
                  Reset
                </button>
              </div>
              {activeUpdate && (
                <div className="text-[10.5px] leading-snug text-secondary">
                  {activeUpdate.message}
                </div>
              )}
            </div>
          )}
        </div>
      </div>

      <div className="space-y-1.5">
        <div className="grid grid-cols-2 gap-1.5">
          <button
            type="button"
            onClick={() => setAcked(true)}
            disabled={acked}
            className={cn(
              "inline-flex items-center justify-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium transition-all duration-150 active:scale-[0.97] cursor-pointer",
              acked
                ? "border-[var(--status-up-border)] bg-[var(--status-up-soft)] text-[var(--status-up)] cursor-default"
                : "border-border bg-surface text-ink hover:bg-subtle",
            )}
          >
            {acked ? (
              <Check className="h-3.5 w-3.5" strokeWidth={1.8} />
            ) : (
              <ShieldCheck className="h-3.5 w-3.5" strokeWidth={1.6} />
            )}
            {acked ? "Acknowledged" : "Acknowledge"}
          </button>
          <button
            type="button"
            onClick={() => setMuted(true)}
            disabled={muted}
            className={cn(
              "inline-flex items-center justify-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium transition-all duration-150 active:scale-[0.97] cursor-pointer",
              muted
                ? "border-[var(--status-maintenance-border)] bg-[var(--status-maintenance-soft)] text-[var(--status-maintenance)] cursor-default"
                : "border-border bg-surface text-ink hover:bg-subtle",
            )}
          >
            <BellOff className="h-3.5 w-3.5" strokeWidth={1.6} />
            {muted ? "Muted 1h" : "Mute 1h"}
          </button>
        </div>

        <div className="grid grid-cols-3 gap-1.5" role="group" aria-label="Post incident status update">
          {INCIDENT_STATUS_ACTIONS.map((action) => {
            const selected = statusUpdate === action.id;
            return (
              <button
                key={action.id}
                type="button"
                onClick={() => setStatusUpdate(action.id)}
                className={cn(
                  "rounded-md border px-1.5 py-1 text-[10.5px] font-medium transition-all duration-150 active:scale-[0.97] cursor-pointer truncate",
                  selected
                    ? "border-[var(--status-maintenance-border)] bg-[var(--status-maintenance-soft)] text-[var(--status-maintenance)]"
                    : "border-border bg-surface text-secondary hover:text-ink hover:bg-subtle",
                )}
              >
                {action.label}
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );
}

const CAPTURE_TABS = [
  {
    id: "dashboard",
    label: "Operator dashboard",
    src: "/images/dashboard.png",
    alt: "Upzo operator dashboard overview",
    width: 1440,
    height: 960,
    caption: "Live KPI strip, service list, slowest monitors, and active incident actions.",
  },
  {
    id: "status",
    label: "Public status page",
    src: "/images/status-page.png",
    alt: "Upzo public status page",
    width: 1440,
    height: 1180,
    caption: "Active incidents, scheduled maintenance banners, and 90-day component uptime bars.",
  },
] as const;

export function DarkScreenshotStage() {
  const [active, setActive] = useState<(typeof CAPTURE_TABS)[number]["id"]>("dashboard");
  const current = CAPTURE_TABS.find((t) => t.id === active) ?? CAPTURE_TABS[0];

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <SlidingTabs
          items={CAPTURE_TABS.map((t) => ({ id: t.id, label: t.label }))}
          value={active}
          onChange={setActive}
          tone="dark"
          ariaLabel="Live application screenshots"
        />
        <p className="text-[13px] text-white/60 max-w-md">{current.caption}</p>
      </div>

      <div className="rounded-[20px] border border-white/10 bg-white/[0.03] p-1.5 shadow-[0_32px_96px_-24px_rgba(0,0,0,0.8)]">
        <div
          key={current.id}
          className="animate-panel-in overflow-hidden rounded-[14px] border border-white/10 bg-[#0B0B0A] aspect-[1440/960]"
        >
          <Image
            src={current.src}
            alt={current.alt}
            width={current.width}
            height={current.height}
            unoptimized
            className="h-full w-full object-cover object-top"
          />
        </div>
      </div>
    </div>
  );
}

export function QuickstartTabs() {
  const [activeId, setActiveId] =
    useState<(typeof QUICKSTART_SNIPPETS)[number]["id"]>("local");
  const active =
    QUICKSTART_SNIPPETS.find((s) => s.id === activeId) ?? QUICKSTART_SNIPPETS[0];

  return (
    <div className="rounded-2xl border border-border dark:border-white/10 bg-[#111110] text-[#F5F5F2] overflow-hidden shadow-[var(--shadow-lg)]">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-white/10 bg-white/[0.03] px-4 py-2.5">
        <SlidingTabs
          items={QUICKSTART_SNIPPETS.map((s) => ({ id: s.id, label: s.label }))}
          value={activeId}
          onChange={setActiveId}
          tone="dark"
          ariaLabel="Quickstart deployment modes"
        />
        <CopyButton
          value={active.command}
          label="Copy"
          className="border-white/15 bg-white/[0.05] text-white/80 hover:bg-white/[0.1] hover:text-white"
        />
      </div>

      <div className="p-5 sm:p-6">
        <div className="flex items-start gap-3">
          <Terminal
            className="h-4 w-4 text-[#14B8A6] mt-1 shrink-0"
            strokeWidth={1.6}
          />
          <pre
            key={active.id}
            className="animate-panel-in font-mono text-[13px] leading-7 text-[#F5F5F2] overflow-x-auto flex-1"
          >
            <code>{active.command}</code>
          </pre>
        </div>
        <p className="mt-4 pt-4 border-t border-white/10 text-xs text-white/55">
          {active.caption}
        </p>
      </div>
    </div>
  );
}
