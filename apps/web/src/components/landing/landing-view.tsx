"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { ArrowRight, ArrowUpRight, Radio } from "lucide-react";
import { api } from "@/lib/api";
import { BrandMark } from "@/components/brand-mark";
import { ThemeToggle } from "@/components/theme-toggle";
import { CopyButton } from "@/components/ui/copy-button";
import { TimingWaterfall } from "@/components/charts/timing-waterfall";
import {
  CountUp,
  Reveal,
  ScrollProgress,
  SpotlightCard,
} from "./motion";
import {
  DarkScreenshotStage,
  HeroProductShowcase,
  QuickstartTabs,
  QuorumSimulator,
  TelegramAlertPreview,
} from "./interactive-proof";
import { BENCHMARK_STATS } from "./sample-data";

const GITHUB_URL = "https://github.com/SachinD6/upzo";
const HERO_COMMAND =
  "git clone https://github.com/SachinD6/upzo.git && cd upzo && docker compose up --build -d";

function GitHubIcon({ className }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="currentColor"
      aria-hidden="true"
      className={className}
    >
      <path d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2Z" />
    </svg>
  );
}

const CAPABILITIES = [
  {
    index: "01",
    title: "Seven check types",
    detail:
      "HTTP with JSON assertions, TCP, DNS, TLS expiry, ICMP ping, RDAP domain expiry, and heartbeats with configurable grace periods.",
  },
  {
    index: "02",
    title: "Alert routing and Telegram actions",
    detail:
      "Telegram inline buttons (Acknowledge, Mute 1h, Investigating, Identified, Monitoring), PagerDuty, Opsgenie, Discord, Slack, HMAC-signed webhooks, and SMTP email.",
  },
  {
    index: "03",
    title: "Public status pages with custom domains",
    detail:
      "90-day uptime bars, incident timelines, maintenance notices, RSS feeds, SVG badges, and Caddy on-demand TLS.",
  },
  {
    index: "04",
    title: "Password protection and verified subscribers",
    detail:
      "Signed HttpOnly cookies with rate-limited unlock attempts, confirmed email or webhook subscribers, and SSRF protection by default.",
  },
  {
    index: "05",
    title: "Team roles and TOTP 2FA",
    detail:
      "Multi-user workspaces with Admin, Member, and Viewer permissions, plus built-in authenticator-based two-factor login.",
  },
  {
    index: "06",
    title: "Recurring maintenance and bulk import",
    detail:
      "Schedule one-shot, daily, or weekly maintenance windows, and import monitors in bulk via JSON or YAML at POST /api/v1/monitors/import.",
  },
  {
    index: "07",
    title: "Two-way upzo.yaml sync and VPC probes",
    detail:
      "Keep monitors and status pages versioned in git, and run --probe-agent behind NAT with a scoped token and no open inbound ports.",
  },
  {
    index: "08",
    title: "Built-in observability",
    detail:
      "Prometheus metrics on every role, optional OpenTelemetry traces, and a prebuilt Grafana dashboard for scale mode.",
  },
] as const;

const PIPELINE_NODES = [
  { label: "Scheduler", sub: "Lease + fence" },
  { label: "Queue", sub: "Postgres / NATS" },
  { label: "Probe Fleet", sub: "Public + VPC" },
  { label: "Writer", sub: "pgx.CopyFrom" },
  { label: "Consensus", sub: "Quorum rules" },
  { label: "Alerter", sub: "Idempotent" },
] as const;

export function LandingView({
  needsSetup: initialNeedsSetup,
  isAuthenticated = false,
}: {
  needsSetup?: boolean;
  isAuthenticated?: boolean;
}) {
  const [needsSetup, setNeedsSetup] = useState(Boolean(initialNeedsSetup));

  useEffect(() => {
    if (isAuthenticated || initialNeedsSetup !== undefined) return;
    let active = true;
    api
      .checkSetup()
      .then((res) => {
        if (active) setNeedsSetup(res.needs_setup);
      })
      .catch(() => {
        // Static or offline preview keeps default target.
      });
    return () => {
      active = false;
    };
  }, [initialNeedsSetup, isAuthenticated]);

  const primaryHref = isAuthenticated ? "/" : needsSetup ? "/setup" : "/login";
  const primaryLabel = isAuthenticated
    ? "Open dashboard"
    : needsSetup
      ? "Set up instance"
      : "Get started";

  return (
    <div className="min-h-dvh bg-shell text-ink">
      {/* Sticky top navigation with 1px scroll progress rule */}
      <header className="sticky top-0 z-40 border-b border-border/80 bg-shell/85 backdrop-blur-md">
        <div className="mx-auto flex h-14 max-w-[1160px] items-center justify-between gap-4 px-5 sm:px-6">
          <Link
            href={isAuthenticated ? "/" : "/welcome"}
            className="flex items-center gap-2 text-[15px] font-semibold tracking-tight text-ink hover:opacity-85 transition-opacity"
          >
            <BrandMark size={20} />
            <span>Upzo</span>
          </Link>

          <nav
            aria-label="Primary"
            className="hidden md:flex items-center gap-6 text-[13px] text-secondary"
          >
            <a href="#features" className="hover:text-ink transition-colors">
              Features
            </a>
            <a href="#captures" className="hover:text-ink transition-colors">
              Interface
            </a>
            <a href="#architecture" className="hover:text-ink transition-colors">
              Architecture
            </a>
            <a href="#quickstart" className="hover:text-ink transition-colors">
              Quickstart
            </a>
          </nav>

          <div className="flex items-center gap-2">
            <ThemeToggle variant="icon" />
            <a
              href={GITHUB_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="hidden sm:inline-flex h-8 items-center gap-1.5 rounded-md border border-border bg-surface px-2.5 text-xs font-medium text-secondary hover:text-ink hover:border-border-strong transition-colors"
            >
              <GitHubIcon className="h-3.5 w-3.5" />
              GitHub
            </a>
            <Link
              href={primaryHref}
              className="group inline-flex h-8 items-center gap-1.5 rounded-md bg-accent px-3 text-xs font-medium text-accent-fg hover:opacity-90 transition-all shadow-[var(--shadow-xs)]"
            >
              {primaryLabel}
              <ArrowRight
                className="h-3 w-3 transition-transform duration-200 group-hover:translate-x-0.5"
                strokeWidth={1.8}
              />
            </Link>
          </div>
        </div>
        <ScrollProgress />
      </header>

      <main>
        {/* Centered Hero with subtle masked architectural grid */}
        <section className="relative overflow-hidden">
          <div
            aria-hidden="true"
            className="upzo-grid-bg pointer-events-none absolute inset-x-0 top-0 h-[620px] opacity-60"
          />

          <div className="relative mx-auto max-w-[1160px] px-5 sm:px-6 pt-16 sm:pt-24 pb-16 sm:pb-20">
            <div className="mx-auto max-w-[780px] text-center">
              <div
                className="animate-hero-in inline-flex items-center gap-2 rounded-full border border-border bg-surface px-3 py-1 font-mono text-[11px] text-secondary shadow-[var(--shadow-xs)]"
                style={{ animationDelay: "40ms" }}
              >
                <span className="relative flex h-1.5 w-1.5">
                  <span className="animate-upzo-ping absolute inline-flex h-full w-full rounded-full bg-[var(--status-up)] opacity-75" />
                  <span className="relative inline-flex h-1.5 w-1.5 rounded-full bg-[var(--status-up)]" />
                </span>
                <span>Open source, Apache-2.0, self-hosted</span>
              </div>

              <h1
                className="animate-hero-in mt-7 text-[42px] sm:text-[62px] lg:text-[74px] font-semibold tracking-[-0.04em] leading-[1.0] text-ink text-balance"
                style={{ animationDelay: "120ms" }}
              >
                Know first when something breaks.
              </h1>

              <p
                className="animate-hero-in mx-auto mt-6 max-w-[590px] text-[16px] sm:text-[18px] leading-[1.6] text-secondary text-balance"
                style={{ animationDelay: "200ms" }}
              >
                Self-hosted uptime monitoring across 7 check types with
                multi-region quorum, team roles, 2FA, public status pages, and
                Telegram alerts you can act on in one tap.
              </p>

              <div
                className="animate-hero-in mt-8 flex flex-wrap items-center justify-center gap-3"
                style={{ animationDelay: "270ms" }}
              >
                <Link
                  href={primaryHref}
                  className="group inline-flex h-10 items-center gap-2 rounded-lg bg-accent px-5 text-sm font-medium text-accent-fg hover:opacity-90 active:scale-[0.98] transition-all shadow-[var(--shadow-sm)]"
                >
                  {primaryLabel}
                  <ArrowRight
                    className="h-4 w-4 transition-transform duration-200 group-hover:translate-x-0.5"
                    strokeWidth={1.75}
                  />
                </Link>
                <a
                  href={GITHUB_URL}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="group inline-flex h-10 items-center gap-2 rounded-lg border border-border bg-surface px-5 text-sm font-medium text-ink hover:bg-subtle hover:border-border-strong active:scale-[0.98] transition-all shadow-[var(--shadow-xs)]"
                >
                  <GitHubIcon className="h-4 w-4" />
                  Star on GitHub
                  <ArrowUpRight
                    className="h-3.5 w-3.5 text-muted transition-transform duration-200 group-hover:translate-x-0.5 group-hover:-translate-y-0.5"
                    strokeWidth={1.7}
                  />
                </a>
              </div>

              <div
                className="animate-hero-in mt-7 flex justify-center"
                style={{ animationDelay: "340ms" }}
              >
                <div className="inline-flex max-w-full items-center gap-3 rounded-lg border border-border bg-surface pl-3.5 pr-1.5 py-1.5 shadow-[var(--shadow-xs)]">
                  <span className="font-mono text-xs text-muted select-none shrink-0">
                    $
                  </span>
                  <code className="font-mono text-[11.5px] sm:text-xs text-ink whitespace-nowrap overflow-x-auto">
                    {HERO_COMMAND}
                  </code>
                  <CopyButton value={HERO_COMMAND} size="xs" className="shrink-0" />
                </div>
              </div>
            </div>

            {/* Interactive Product Stage */}
            <div
              className="animate-hero-in mt-14 sm:mt-16"
              style={{ animationDelay: "430ms" }}
            >
              <HeroProductShowcase />
            </div>
          </div>
        </section>

        {/* Three interactive craft spotlights */}
        <section
          id="features"
          className="border-t border-border bg-canvas scroll-mt-14"
        >
          <div className="mx-auto max-w-[1160px] px-5 sm:px-6 py-20 sm:py-28">
            <Reveal className="max-w-[540px]">
              <div className="font-mono text-[11px] uppercase tracking-[0.08em] text-muted">
                Why Upzo
              </div>
              <h2 className="mt-3 text-[30px] sm:text-[38px] font-semibold tracking-[-0.03em] leading-[1.1] text-ink">
                Less noise when things go wrong.
              </h2>
              <p className="mt-3.5 text-[15px] leading-[1.6] text-secondary">
                Most monitors page on the first dropped packet with no context.
                Upzo confirms failures across regions, records exact timings,
                and lets you reply right from Telegram.
              </p>
            </Reveal>

            <div className="mt-12 grid grid-cols-1 lg:grid-cols-3 gap-5">
              <Reveal delay={40} className="flex">
                <SpotlightCard className="p-5 flex flex-col w-full">
                  <div className="mb-5">
                    <span className="font-mono text-[11px] text-muted">01</span>
                    <h3 className="mt-1.5 text-[16px] font-semibold tracking-tight text-ink">
                      Confirm before paging
                    </h3>
                    <p className="mt-1.5 text-[13.5px] leading-[1.55] text-secondary">
                      Require N-of-M regions to fail with retry thresholds before
                      opening an incident.
                    </p>
                  </div>
                  <QuorumSimulator />
                </SpotlightCard>
              </Reveal>

              <Reveal delay={120} className="flex">
                <SpotlightCard className="p-5 flex flex-col w-full">
                  <div className="mb-5">
                    <span className="font-mono text-[11px] text-muted">02</span>
                    <h3 className="mt-1.5 text-[16px] font-semibold tracking-tight text-ink">
                      Find the slow millisecond
                    </h3>
                    <p className="mt-1.5 text-[13.5px] leading-[1.55] text-secondary">
                      Every HTTP check splits DNS, TCP, TLS, TTFB, and transfer
                      time so bottlenecks stand out.
                    </p>
                  </div>
                  <div className="flex flex-1 flex-col justify-between gap-4 rounded-xl border border-border bg-shell/70 p-4">
                    <div className="space-y-3">
                      <div className="flex items-center justify-between text-[11px]">
                        <span className="font-mono text-muted">eu-central-1</span>
                        <span className="font-mono font-medium text-[var(--status-degraded)] tabular-nums">
                          320 ms
                        </span>
                      </div>
                      <TimingWaterfall
                        timing={{
                          dns_ms: 14,
                          tcp_ms: 31,
                          tls_ms: 46,
                          ttfb_ms: 218,
                          transfer_ms: 11,
                          latency_ms: 320,
                        }}
                      />
                    </div>
                    <p className="text-[11px] text-muted border-t border-border pt-2.5">
                      Response snippets save only on failure to keep storage lean.
                    </p>
                  </div>
                </SpotlightCard>
              </Reveal>

              <Reveal delay={200} className="flex">
                <SpotlightCard className="p-5 flex flex-col w-full">
                  <div className="mb-5">
                    <span className="font-mono text-[11px] text-muted">03</span>
                    <h3 className="mt-1.5 text-[16px] font-semibold tracking-tight text-ink">
                      Handle alerts in Telegram
                    </h3>
                    <p className="mt-1.5 text-[13.5px] leading-[1.55] text-secondary">
                      Acknowledge, mute, or post Investigating, Identified, and
                      Monitoring updates from inline buttons. Polling works on
                      localhost.
                    </p>
                  </div>
                  <TelegramAlertPreview />
                </SpotlightCard>
              </Reveal>
            </div>
          </div>
        </section>

        {/* Dedicated Dark Showcase Band so dark captures sit natively */}
        <section
          id="captures"
          className="bg-[#0C0C0B] text-[#F5F5F2] border-y border-border dark:border-white/10 scroll-mt-14"
        >
          <div className="mx-auto max-w-[1160px] px-5 sm:px-6 py-20 sm:py-28">
            <Reveal className="max-w-[540px] mb-10">
              <div className="font-mono text-[11px] uppercase tracking-[0.08em] text-[#14B8A6]">
                Interface
              </div>
              <h2 className="mt-3 text-[30px] sm:text-[38px] font-semibold tracking-[-0.03em] leading-[1.1] text-white">
                Calm for operators. Clear for customers.
              </h2>
              <p className="mt-3.5 text-[15px] leading-[1.6] text-white/60">
                Real captures from the running app. Full light and dark modes
                built on the same token system.
              </p>
            </Reveal>

            <Reveal delay={100}>
              <DarkScreenshotStage />
            </Reveal>
          </div>
        </section>

        {/* Architecture + living signal flow */}
        <section
          id="architecture"
          className="mx-auto max-w-[1160px] px-5 sm:px-6 py-20 sm:py-28 scroll-mt-14"
        >
          <Reveal className="flex flex-col md:flex-row md:items-end justify-between gap-6">
            <div className="max-w-[540px]">
              <div className="font-mono text-[11px] uppercase tracking-[0.08em] text-muted">
                Architecture
              </div>
              <h2 className="mt-3 text-[30px] sm:text-[38px] font-semibold tracking-[-0.03em] leading-[1.1] text-ink">
                One binary. Easy mode or fleet mode.
              </h2>
              <p className="mt-3.5 text-[15px] leading-[1.6] text-secondary">
                Run everything in one container on a small server. When traffic
                grows, split the exact same Go binary into separate roles over
                NATS JetStream.
              </p>
            </div>
            <a
              href={`${GITHUB_URL}/blob/main/docs/ARCHITECTURE.md`}
              target="_blank"
              rel="noopener noreferrer"
              className="group inline-flex items-center gap-1.5 text-[13px] font-medium text-ink hover:opacity-75 transition-opacity shrink-0"
            >
              Read architecture docs
              <ArrowUpRight
                className="h-3.5 w-3.5 text-muted transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5"
                strokeWidth={1.7}
              />
            </a>
          </Reveal>

          {/* Animated pipeline track */}
          <Reveal delay={80} className="mt-12">
            <div className="relative rounded-2xl border border-border bg-surface p-6 overflow-x-auto">
              <div className="relative min-w-[700px]">
                {/* Connecting track with moving signal pulse */}
                <div
                  aria-hidden="true"
                  className="pointer-events-none absolute left-8 right-8 top-1/2 -translate-y-1/2 h-px bg-border overflow-hidden"
                >
                  <div className="animate-signal-flow h-full w-16 bg-gradient-to-r from-transparent via-[var(--status-up)] to-transparent" />
                </div>

                <div className="relative grid grid-cols-6 gap-3">
                  {PIPELINE_NODES.map((node) => (
                    <div
                      key={node.label}
                      className="rounded-xl border border-border bg-shell/80 px-3 py-3.5 text-center shadow-[var(--shadow-xs)] transition-colors hover:border-border-strong"
                    >
                      <div className="text-[12.5px] font-semibold text-ink">
                        {node.label}
                      </div>
                      <div className="mt-0.5 font-mono text-[10.5px] text-muted">
                        {node.sub}
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          </Reveal>

          {/* Clean hairline split for modes */}
          <Reveal delay={140} className="mt-8 grid grid-cols-1 md:grid-cols-2 border-y border-border divide-y md:divide-y-0 md:divide-x divide-border">
            <div className="py-8 md:pr-10">
              <div className="flex items-center justify-between gap-2">
                <h3 className="text-[16px] font-semibold text-ink">
                  Single container
                </h3>
                <span className="font-mono text-[11px] text-muted">
                  --role=all
                </span>
              </div>
              <p className="mt-2.5 text-[14px] leading-[1.6] text-secondary">
                API, scheduler, probe, writer, consensus, and alerter run
                together in one container backed by Postgres.
              </p>
              <ul className="mt-5 space-y-2 text-[13px] text-secondary">
                <li className="flex items-center gap-2">
                  <Radio className="h-3.5 w-3.5 text-[var(--status-up)] shrink-0" strokeWidth={1.6} />
                  Uses Postgres <code className="font-mono text-xs text-ink">SKIP LOCKED</code> queue
                </li>
                <li className="flex items-center gap-2">
                  <Radio className="h-3.5 w-3.5 text-[var(--status-up)] shrink-0" strokeWidth={1.6} />
                  Optional <code className="font-mono text-xs text-ink">--profile tls</code> for Caddy HTTPS
                </li>
              </ul>
            </div>

            <div className="py-8 md:pl-10">
              <div className="flex items-center justify-between gap-2">
                <h3 className="text-[16px] font-semibold text-ink">
                  Distributed fleet
                </h3>
                <span className="font-mono text-[11px] text-[var(--status-up)]">
                  scale compose
                </span>
              </div>
              <p className="mt-2.5 text-[14px] leading-[1.6] text-secondary">
                Separate containers communicate over NATS JetStream with durable
                acks, Prometheus scraping, and a Grafana dashboard.
              </p>
              <ul className="mt-5 space-y-2 text-[13px] text-secondary">
                <li className="flex items-center gap-2">
                  <Radio className="h-3.5 w-3.5 text-[var(--status-up)] shrink-0" strokeWidth={1.6} />
                  2 lease-coordinated schedulers with fencing tokens
                </li>
                <li className="flex items-center gap-2">
                  <Radio className="h-3.5 w-3.5 text-[var(--status-up)] shrink-0" strokeWidth={1.6} />
                  3 regional probes and batched <code className="font-mono text-xs text-ink">pgx.CopyFrom</code> writer
                </li>
              </ul>
            </div>
          </Reveal>
        </section>

        {/* Honest measured benchmark strip (open typography, zero card clutter) */}
        <section className="border-y border-border bg-canvas">
          <div className="mx-auto max-w-[1160px] px-5 sm:px-6 py-16 sm:py-20">
            <Reveal>
              <div className="grid grid-cols-2 lg:grid-cols-4 gap-y-10 divide-x-0 lg:divide-x divide-border">
                {BENCHMARK_STATS.map((stat, idx) => (
                  <div
                    key={stat.label}
                    className={idx === 0 ? "lg:pr-8" : "lg:px-8"}
                  >
                    <div className="flex items-baseline gap-1.5">
                      <span className="font-mono text-[32px] sm:text-[40px] font-semibold tracking-[-0.03em] text-ink leading-none">
                        <CountUp target={stat.target} decimals={stat.decimals} />
                      </span>
                      <span className="font-mono text-xs text-[var(--status-up)]">
                        {stat.unit}
                      </span>
                    </div>
                    <div className="mt-2.5 text-[13px] text-secondary">
                      {stat.label}
                    </div>
                  </div>
                ))}
              </div>
              <p className="mt-8 pt-6 border-t border-border text-xs text-muted">
                Loopback measurement from{" "}
                <code className="font-mono text-ink">cmd/bench</code> against a
                local mock target (10ms latency with 2ms jitter, 1% synthetic
                503s, 128 workers, 5s run). Reproduce with{" "}
                <code className="font-mono text-ink">make bench-target</code>{" "}
                and <code className="font-mono text-ink">make bench-load</code>.
              </p>
            </Reveal>
          </div>
        </section>

        {/* Quiet typographic capability index */}
        <section className="mx-auto max-w-[1160px] px-5 sm:px-6 py-20 sm:py-28">
          <Reveal className="max-w-[520px]">
            <div className="font-mono text-[11px] uppercase tracking-[0.08em] text-muted">
              Capabilities
            </div>
            <h2 className="mt-3 text-[30px] sm:text-[38px] font-semibold tracking-[-0.03em] leading-[1.1] text-ink">
              Everything required, nothing wasted.
            </h2>
          </Reveal>

          <Reveal delay={80} className="mt-12 grid grid-cols-1 md:grid-cols-2 gap-x-12 border-t border-border">
            {CAPABILITIES.map((cap) => (
              <div
                key={cap.index}
                className="flex gap-5 border-b border-border py-5"
              >
                <span className="font-mono text-xs text-muted pt-0.5 shrink-0">
                  {cap.index}
                </span>
                <div>
                  <h3 className="text-[14.5px] font-semibold text-ink">
                    {cap.title}
                  </h3>
                  <p className="mt-1 text-[13.5px] leading-[1.55] text-secondary">
                    {cap.detail}
                  </p>
                </div>
              </div>
            ))}
          </Reveal>
        </section>

        {/* Quickstart band */}
        <section
          id="quickstart"
          className="border-t border-border bg-canvas scroll-mt-14"
        >
          <div className="mx-auto max-w-[1160px] px-5 sm:px-6 py-20 sm:py-28">
            <Reveal className="grid grid-cols-1 lg:grid-cols-12 gap-10 items-start">
              <div className="lg:col-span-5">
                <div className="font-mono text-[11px] uppercase tracking-[0.08em] text-muted">
                  Quickstart
                </div>
                <h2 className="mt-3 text-[30px] sm:text-[38px] font-semibold tracking-[-0.03em] leading-[1.1] text-ink">
                  Start monitoring in a minute.
                </h2>
                <p className="mt-3.5 text-[14.5px] leading-[1.6] text-secondary">
                  No cloud signup and no vendor lock-in. Keep every check result
                  and status page in your own Postgres database.
                </p>
                <div className="mt-7 flex flex-wrap items-center gap-3">
                  <Link
                    href={primaryHref}
                    className="group inline-flex h-9 items-center gap-1.5 rounded-lg bg-accent px-4 text-[13px] font-medium text-accent-fg hover:opacity-90 active:scale-[0.98] transition-all"
                  >
                    {primaryLabel}
                    <ArrowRight
                      className="h-3.5 w-3.5 transition-transform group-hover:translate-x-0.5"
                      strokeWidth={1.7}
                    />
                  </Link>
                  <a
                    href={`${GITHUB_URL}/blob/main/docs/API_CONTRACT.md`}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="group inline-flex h-9 items-center gap-1.5 rounded-lg border border-border bg-surface px-4 text-[13px] font-medium text-ink hover:bg-subtle transition-colors"
                  >
                    API Docs
                    <ArrowUpRight
                      className="h-3.5 w-3.5 text-muted transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5"
                      strokeWidth={1.6}
                    />
                  </a>
                </div>
              </div>

              <div className="lg:col-span-7">
                <QuickstartTabs />
              </div>
            </Reveal>
          </div>
        </section>
      </main>

      {/* Minimal footer */}
      <footer className="border-t border-border bg-shell">
        <div className="mx-auto flex flex-col sm:flex-row max-w-[1160px] items-start sm:items-center justify-between gap-4 px-5 sm:px-6 py-8">
          <div className="flex items-center gap-3">
            <div className="flex items-center gap-2 text-sm font-semibold text-ink">
              <BrandMark size={18} />
              Upzo
            </div>
            <span className="text-xs text-muted">
              Apache-2.0 open source
            </span>
          </div>

          <div className="flex flex-wrap items-center gap-5 text-xs text-secondary">
            <a
              href={GITHUB_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="hover:text-ink transition-colors"
            >
              GitHub
            </a>
            <a
              href={`${GITHUB_URL}/blob/main/docs/ARCHITECTURE.md`}
              target="_blank"
              rel="noopener noreferrer"
              className="hover:text-ink transition-colors"
            >
              Architecture
            </a>
            <a
              href={`${GITHUB_URL}/blob/main/docs/API_CONTRACT.md`}
              target="_blank"
              rel="noopener noreferrer"
              className="hover:text-ink transition-colors"
            >
              API Docs
            </a>
            <Link href={primaryHref} className="hover:text-ink transition-colors">
              {primaryLabel}
            </Link>
          </div>
        </div>
      </footer>
    </div>
  );
}
