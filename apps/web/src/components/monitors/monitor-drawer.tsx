"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import {
  Bell,
  CalendarClock,
  Check,
  Globe,
  HeartPulse,
  MapPin,
  Plug,
  Radio,
  Server,
  ShieldCheck,
  SlidersHorizontal,
} from "lucide-react";
import { Drawer } from "@/components/ui/drawer";
import { Button } from "@/components/ui/button";
import { Field, Input, Select, Textarea } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { useToast } from "@/components/ui/toast";
import { api } from "@/lib/api";
import { cn, slugify } from "@/lib/utils";
import type {
  Monitor,
  MonitorPayload,
  MonitorType,
  NotificationChannel,
} from "@/lib/types";

const MONITOR_TYPES: Array<{
  value: MonitorType;
  label: string;
  hint: string;
  icon: React.ComponentType<{ className?: string; strokeWidth?: number }>;
}> = [
  {
    value: "http",
    label: "HTTP",
    hint: "Status, body, JSON, timing",
    icon: Globe,
  },
  {
    value: "tcp",
    label: "TCP",
    hint: "Raw port reachability",
    icon: Plug,
  },
  {
    value: "dns",
    label: "DNS",
    hint: "Record lookup & match",
    icon: Server,
  },
  {
    value: "tls",
    label: "TLS",
    hint: "Certificate & expiry",
    icon: ShieldCheck,
  },
  {
    value: "ping",
    label: "Ping",
    hint: "ICMP echo latency",
    icon: Radio,
  },
  {
    value: "domain",
    label: "Domain",
    hint: "RDAP registration expiry",
    icon: CalendarClock,
  },
  {
    value: "heartbeat",
    label: "Heartbeat",
    hint: "Inbound cron / worker ping",
    icon: HeartPulse,
  },
];

const INTERVAL_PRESETS = [
  { label: "30s", value: "30" },
  { label: "1m", value: "60" },
  { label: "5m", value: "300" },
  { label: "15m", value: "900" },
];

function SectionHeading({
  title,
  description,
  icon,
}: {
  title: string;
  description?: string;
  icon?: React.ReactNode;
}) {
  return (
    <div className="flex items-start gap-2.5">
      {icon && (
        <span className="mt-0.5 flex h-6 w-6 shrink-0 items-center justify-center rounded-md border border-border bg-subtle text-secondary">
          {icon}
        </span>
      )}
      <div className="min-w-0">
        <h3 className="text-[13px] font-semibold tracking-[-0.01em] text-ink leading-4">
          {title}
        </h3>
        {description && (
          <p className="mt-0.5 text-[11.5px] text-muted leading-4">
            {description}
          </p>
        )}
      </div>
    </div>
  );
}

export function MonitorDrawer({
  open,
  onClose,
  monitor,
  onSaved,
}: {
  open: boolean;
  onClose: () => void;
  monitor?: Monitor | null;
  onSaved: (saved: Monitor) => void;
}) {
  const toast = useToast();
  const isEditing = Boolean(monitor);

  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [type, setType] = useState<MonitorType>("http");
  const [target, setTarget] = useState("");
  const [method, setMethod] = useState("GET");
  const [intervalSec, setIntervalSec] = useState("60");
  const [timeoutMs, setTimeoutMs] = useState("10000");
  const [statusCodes, setStatusCodes] = useState("200,201,204");
  const [maxLatencyMs, setMaxLatencyMs] = useState("");
  const [bodyContains, setBodyContains] = useState("");
  const [bodyNotContain, setBodyNotContain] = useState("");
  const [jsonPath, setJsonPath] = useState("");
  const [jsonEquals, setJsonEquals] = useState("");
  const [headersContain, setHeadersContain] = useState<
    Record<string, string> | undefined
  >(undefined);
  const [headersJson, setHeadersJson] = useState("");
  const [body, setBody] = useState("");
  const [followRedirects, setFollowRedirects] = useState(true);
  const [verifyTls, setVerifyTls] = useState(true);
  const [dnsRecordType, setDnsRecordType] = useState("A");
  const [dnsExpected, setDnsExpected] = useState("");
  const [tlsWarnDays, setTlsWarnDays] = useState("14");
  const [heartbeatGraceSec, setHeartbeatGraceSec] = useState("0");
  const [regionsInput, setRegionsInput] = useState("default");
  const [availableRegions, setAvailableRegions] = useState<string[]>([
    "default",
  ]);
  const regionsDirtyRef = useRef(false);
  const [quorumThreshold, setQuorumThreshold] = useState("1");
  const [failureThreshold, setFailureThreshold] = useState("2");
  const [recoveryThreshold, setRecoveryThreshold] = useState("2");
  const [tagsInput, setTagsInput] = useState("");
  const [channelIds, setChannelIds] = useState<string[]>([]);
  const [channels, setChannels] = useState<NotificationChannel[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setError(null);
    regionsDirtyRef.current = false;
    let cancelled = false;
    api
      .listChannels()
      .then((res) => {
        if (!cancelled) setChannels(res.channels ?? []);
      })
      .catch(() => {
        if (!cancelled) setChannels([]);
      });
    api
      .listProbes()
      .then((res) => {
        if (cancelled) return;
        const regions = Array.from(
          new Set(
            (res.probes ?? [])
              .map((p) => p.region?.trim())
              .filter((region): region is string => Boolean(region)),
          ),
        ).sort();
        if (regions.length === 0) regions.push("default");
        setAvailableRegions(regions);
        if (!monitor && !regionsDirtyRef.current) {
          setRegionsInput(regions.join(", "));
        }
      })
      .catch(() => {
        if (!cancelled) setAvailableRegions(["default"]);
      });

    if (monitor) {
      setName(monitor.name);
      setSlug(monitor.slug);
      setType(monitor.type);
      setTarget(monitor.target);
      setMethod(monitor.method || "GET");
      setIntervalSec(String(monitor.interval_seconds || 60));
      setTimeoutMs(String(monitor.timeout_ms || 10000));
      setStatusCodes(
        monitor.assertions?.status_codes?.length
          ? monitor.assertions.status_codes.join(",")
          : "200",
      );
      setMaxLatencyMs(
        monitor.assertions?.max_latency_ms
          ? String(monitor.assertions.max_latency_ms)
          : "",
      );
      setBodyContains(monitor.assertions?.body_contains ?? "");
      setBodyNotContain(monitor.assertions?.body_not_contain ?? "");
      setJsonPath(monitor.assertions?.json_path ?? "");
      setJsonEquals(
        monitor.assertions?.json_equals !== undefined
          ? String(monitor.assertions.json_equals)
          : "",
      );
      setHeadersContain(monitor.assertions?.headers_contain);
      setHeadersJson(
        monitor.headers && Object.keys(monitor.headers).length > 0
          ? JSON.stringify(monitor.headers, null, 2)
          : "",
      );
      setBody(monitor.body ?? "");
      setFollowRedirects(monitor.follow_redirects ?? true);
      setVerifyTls(monitor.verify_tls ?? true);
      setDnsRecordType(monitor.dns_record_type || "A");
      setDnsExpected(monitor.dns_expected ?? "");
      setTlsWarnDays(String(monitor.tls_warn_days || 14));
      setHeartbeatGraceSec(String(monitor.heartbeat_grace_seconds ?? 0));
      setRegionsInput(
        monitor.regions?.length ? monitor.regions.join(", ") : "default",
      );
      setQuorumThreshold(String(monitor.quorum_threshold || 1));
      setFailureThreshold(String(monitor.failure_threshold || 2));
      setRecoveryThreshold(String(monitor.recovery_threshold || 2));
      setTagsInput(monitor.tags?.join(", ") ?? "");
      setChannelIds(monitor.channel_ids ?? []);
    } else {
      setName("");
      setSlug("");
      setType("http");
      setTarget("https://");
      setMethod("GET");
      setIntervalSec("60");
      setTimeoutMs("10000");
      setStatusCodes("200,201,204");
      setMaxLatencyMs("");
      setBodyContains("");
      setBodyNotContain("");
      setJsonPath("");
      setJsonEquals("");
      setHeadersContain(undefined);
      setHeadersJson("");
      setBody("");
      setFollowRedirects(true);
      setVerifyTls(true);
      setDnsRecordType("A");
      setDnsExpected("");
      setTlsWarnDays("14");
      setHeartbeatGraceSec("0");
      setRegionsInput("default");
      setQuorumThreshold("1");
      setFailureThreshold("2");
      setRecoveryThreshold("2");
      setTagsInput("");
      setChannelIds([]);
    }
    return () => {
      cancelled = true;
    };
  }, [open, monitor]);

  const toggleChannel = (id: string) => {
    setChannelIds((prev) =>
      prev.includes(id) ? prev.filter((c) => c !== id) : [...prev, id],
    );
  };

  const toggleRegionChip = (region: string) => {
    regionsDirtyRef.current = true;
    const current = regionsInput
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    const next = current.includes(region)
      ? current.filter((r) => r !== region)
      : [...current, region];
    setRegionsInput(next.join(", "));
  };

  const selectedRegions = regionsInput
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);

  const handleSubmit = async (e?: React.FormEvent) => {
    e?.preventDefault();
    setError(null);

    if (!name.trim()) {
      setError("Monitor name is required.");
      return;
    }
    if (type !== "heartbeat" && !target.trim()) {
      setError("Target host or URL is required.");
      return;
    }

    let parsedHeaders: Record<string, string> | undefined;
    if (type === "http" && headersJson.trim()) {
      try {
        const obj = JSON.parse(headersJson) as unknown;
        if (!obj || typeof obj !== "object" || Array.isArray(obj)) {
          setError("Headers must be a valid JSON object.");
          return;
        }
        parsedHeaders = obj as Record<string, string>;
      } catch {
        setError(
          'Headers must be valid JSON (e.g. {"Authorization": "Bearer ..."}).',
        );
        return;
      }
    }

    const parsedCodes = statusCodes
      .split(",")
      .map((s) => parseInt(s.trim(), 10))
      .filter((n) => !Number.isNaN(n) && n >= 100 && n <= 599);

    const parsedJsonEquals = (() => {
      const trimmed = jsonEquals.trim();
      if (!trimmed) return undefined;
      try {
        return JSON.parse(trimmed) as unknown;
      } catch {
        return trimmed;
      }
    })();

    const payload: MonitorPayload = {
      name: name.trim(),
      slug: slug.trim() || slugify(name.trim()) || undefined,
      type,
      target:
        type === "heartbeat"
          ? target.trim() || slugify(name.trim())
          : target.trim(),
      method: type === "http" ? method : undefined,
      headers: parsedHeaders,
      body: type === "http" && body ? body : undefined,
      interval_seconds: Math.max(5, parseInt(intervalSec, 10) || 60),
      timeout_ms: Math.max(500, parseInt(timeoutMs, 10) || 10000),
      assertions:
        type === "http"
          ? {
              status_codes: parsedCodes.length ? parsedCodes : [200],
              max_latency_ms: maxLatencyMs
                ? parseInt(maxLatencyMs, 10) || undefined
                : undefined,
              body_contains: bodyContains.trim() || undefined,
              body_not_contain: bodyNotContain.trim() || undefined,
              json_path: jsonPath.trim() || undefined,
              json_equals: jsonPath.trim() ? parsedJsonEquals : undefined,
              headers_contain: headersContain,
            }
          : {},
      regions: selectedRegions.length ? selectedRegions : availableRegions,
      quorum_threshold: Math.max(1, parseInt(quorumThreshold, 10) || 1),
      failure_threshold: Math.max(1, parseInt(failureThreshold, 10) || 2),
      recovery_threshold: Math.max(1, parseInt(recoveryThreshold, 10) || 2),
      follow_redirects: type === "http" ? followRedirects : undefined,
      verify_tls: type === "http" || type === "tls" ? verifyTls : undefined,
      dns_record_type: type === "dns" ? dnsRecordType : undefined,
      dns_expected:
        type === "dns" ? dnsExpected.trim() || undefined : undefined,
      tls_warn_days:
        type === "http" || type === "tls" || type === "domain"
          ? Math.max(1, parseInt(tlsWarnDays, 10) || 14)
          : undefined,
      heartbeat_grace_seconds:
        type === "heartbeat"
          ? Math.max(0, parseInt(heartbeatGraceSec, 10) || 0)
          : undefined,
      ...(isEditing && monitor ? { paused: monitor.paused } : {}),
      tags: tagsInput
        .split(",")
        .map((t) => t.trim())
        .filter(Boolean),
      channel_ids: channelIds,
    };

    setSubmitting(true);
    try {
      const saved =
        isEditing && monitor
          ? await api.updateMonitor(monitor.id, payload)
          : await api.createMonitor(payload);
      toast.success(
        isEditing ? "Monitor updated" : "Monitor created",
        saved.name,
      );
      onSaved(saved);
      onClose();
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to save monitor.",
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Drawer
      open={open}
      onClose={onClose}
      title={isEditing ? `Edit ${monitor?.name}` : "New monitor"}
      description="Configure probe checks, assertions, quorum rules, and alert routing."
      footer={
        <>
          <Button variant="outline" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="primary"
            size="sm"
            loading={submitting}
            onClick={() => handleSubmit()}
          >
            {isEditing ? "Save changes" : "Create monitor"}
          </Button>
        </>
      }
    >
      <form onSubmit={handleSubmit} className="space-y-6">
        {/* 7-type visual selector grid */}
        <section className="space-y-2.5">
          <SectionHeading
            title="Check type"
            description="Choose how probes verify this service."
          />
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
            {MONITOR_TYPES.map((t) => {
              const Icon = t.icon;
              const active = type === t.value;
              return (
                <button
                  key={t.value}
                  type="button"
                  onClick={() => {
                    setType(t.value);
                    if (!isEditing) {
                      if (t.value === "http" && target === "") {
                        setTarget("https://");
                      } else if (t.value !== "http" && target === "https://") {
                        setTarget("");
                      }
                    }
                  }}
                  className={cn(
                    "group flex flex-col items-start rounded-xl border p-2.5 text-left transition-all duration-150 cursor-pointer",
                    "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]",
                    active
                      ? "border-ink bg-subtle/80 text-ink shadow-[var(--shadow-xs)]"
                      : "border-border bg-surface text-secondary hover:border-border-strong hover:bg-subtle/35",
                  )}
                >
                  <div className="flex w-full items-center justify-between gap-1">
                    <span
                      className={cn(
                        "flex h-6 w-6 items-center justify-center rounded-lg border transition-colors",
                        active
                          ? "border-ink/20 bg-ink text-canvas"
                          : "border-border bg-subtle text-secondary group-hover:text-ink",
                      )}
                    >
                      <Icon className="h-3.5 w-3.5" strokeWidth={1.7} />
                    </span>
                    {active && (
                      <Check
                        className="h-3.5 w-3.5 text-ink"
                        strokeWidth={2}
                      />
                    )}
                  </div>
                  <div className="mt-2 text-[12.5px] font-semibold leading-tight text-ink">
                    {t.label}
                  </div>
                  <div className="mt-0.5 text-[10.5px] text-muted leading-3.5">
                    {t.hint}
                  </div>
                </button>
              );
            })}
          </div>
        </section>

        {/* Target & Schedule */}
        <section className="space-y-4 border-t border-border pt-5">
          <SectionHeading
            title="Target & Schedule"
            description="Endpoint identity, polling cadence, and timeout."
          />

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
            <Field label="Name" required>
              <Input
                placeholder="Production API"
                value={name}
                onChange={(e) => {
                  setName(e.target.value);
                  if (!isEditing) setSlug(slugify(e.target.value));
                }}
              />
            </Field>
            <Field label="Slug" hint="For badges & YAML">
              <Input
                placeholder="production-api"
                className="font-mono text-xs"
                value={slug}
                onChange={(e) => setSlug(e.target.value)}
              />
            </Field>
          </div>

          <Field
            label={
              type === "http"
                ? "Target URL"
                : type === "tcp"
                  ? "Host : Port"
                  : type === "dns"
                    ? "Hostname"
                    : type === "tls"
                      ? "TLS Host (:443)"
                      : type === "ping"
                        ? "Hostname or IP"
                        : type === "domain"
                          ? "Domain"
                          : "Job identifier"
            }
            required={type !== "heartbeat"}
            hint={
              type === "heartbeat"
                ? "Ping URL generated after save"
                : undefined
            }
          >
            <Input
              placeholder={
                type === "http"
                  ? "https://api.example.com/health"
                  : type === "tcp"
                    ? "db.internal:5432"
                    : type === "dns"
                      ? "example.com"
                      : type === "tls"
                        ? "example.com:443"
                        : type === "ping"
                          ? "1.1.1.1"
                          : type === "domain"
                            ? "example.com"
                            : "nightly-backup"
              }
              className="font-mono text-xs"
              value={target}
              onChange={(e) => setTarget(e.target.value)}
            />
          </Field>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
            <div className="space-y-1.5">
              <Field label="Check interval (sec)" hint="Min 5s">
                <Input
                  type="number"
                  min={5}
                  className="font-mono text-xs"
                  value={intervalSec}
                  onChange={(e) => setIntervalSec(e.target.value)}
                />
              </Field>
              <div className="flex items-center gap-1" role="group" aria-label="Interval presets">
                {INTERVAL_PRESETS.map((preset) => (
                  <button
                    key={preset.value}
                    type="button"
                    onClick={() => setIntervalSec(preset.value)}
                    className={cn(
                      "rounded-md border px-2 py-0.5 font-mono text-[10.5px] transition-colors cursor-pointer",
                      intervalSec === preset.value
                        ? "border-ink bg-ink text-canvas"
                        : "border-border bg-subtle/60 text-secondary hover:border-border-strong hover:text-ink",
                    )}
                  >
                    {preset.label}
                  </button>
                ))}
              </div>
            </div>
            <Field label="Timeout (ms)" hint="500–60000ms">
              <Input
                type="number"
                min={500}
                max={60000}
                step={500}
                className="font-mono text-xs"
                value={timeoutMs}
                onChange={(e) => setTimeoutMs(e.target.value)}
              />
            </Field>
          </div>

          <Field label="Tags" hint="Comma-separated">
            <Input
              placeholder="production, payments, critical"
              value={tagsInput}
              onChange={(e) => setTagsInput(e.target.value)}
            />
          </Field>
        </section>

        {/* Type-specific checks & Assertions */}
        <section className="space-y-4 border-t border-border pt-5">
          <SectionHeading
            icon={<SlidersHorizontal className="h-3.5 w-3.5" strokeWidth={1.6} />}
            title={
              type === "http"
                ? "HTTP assertions & options"
                : type === "dns"
                  ? "DNS check options"
                  : type === "tls"
                    ? "TLS certificate options"
                    : type === "domain"
                      ? "Domain expiry options"
                      : type === "heartbeat"
                        ? "Heartbeat timing options"
                        : type === "tcp"
                          ? "TCP probe behavior"
                          : "Ping probe behavior"
            }
            description={
              type === "http"
                ? "Validate response status, latency ceiling, body, and JSON payloads."
                : type === "dns"
                  ? "Choose record type and optional expected answer."
                  : type === "tls"
                    ? "Alert ahead of certificate expiration."
                    : type === "domain"
                      ? "Query RDAP expiration and alert before renewal deadline."
                      : type === "heartbeat"
                        ? "Allow extra grace window after missed inbound pings."
                        : type === "tcp"
                          ? "Probes open a TCP socket and succeed if the handshake completes within timeout."
                          : "Probes send ICMP echo packets and record round-trip latency."
            }
          />

          {type === "http" && (
            <div className="space-y-4 rounded-xl border border-border bg-subtle/30 p-4">
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                <Field label="Method">
                  <Select
                    value={method}
                    onChange={(e) => setMethod(e.target.value)}
                  >
                    <option value="GET">GET</option>
                    <option value="HEAD">HEAD</option>
                    <option value="POST">POST</option>
                    <option value="PUT">PUT</option>
                  </Select>
                </Field>
                <Field label="Expected status" hint="CSV">
                  <Input
                    placeholder="200,201"
                    className="font-mono text-xs"
                    value={statusCodes}
                    onChange={(e) => setStatusCodes(e.target.value)}
                  />
                </Field>
                <Field label="Max latency (ms)">
                  <Input
                    type="number"
                    placeholder="800"
                    className="font-mono text-xs"
                    value={maxLatencyMs}
                    onChange={(e) => setMaxLatencyMs(e.target.value)}
                  />
                </Field>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <Field label="Body contains" hint="Optional substring">
                  <Input
                    placeholder='"status":"ok"'
                    className="font-mono text-xs"
                    value={bodyContains}
                    onChange={(e) => setBodyContains(e.target.value)}
                  />
                </Field>
                <Field label="Body must not contain" hint="Optional substring">
                  <Input
                    placeholder="maintenance"
                    className="font-mono text-xs"
                    value={bodyNotContain}
                    onChange={(e) => setBodyNotContain(e.target.value)}
                  />
                </Field>
              </div>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <Field label="JSON path" hint="e.g. data.healthy">
                  <Input
                    placeholder="status"
                    className="font-mono text-xs"
                    value={jsonPath}
                    onChange={(e) => setJsonPath(e.target.value)}
                  />
                </Field>
                <Field label="Equals value">
                  <Input
                    placeholder="ok"
                    className="font-mono text-xs"
                    value={jsonEquals}
                    onChange={(e) => setJsonEquals(e.target.value)}
                  />
                </Field>
              </div>

              <Field label="Request headers (JSON)" hint="Optional">
                <Textarea
                  rows={2}
                  placeholder='{"Accept": "application/json"}'
                  className="font-mono text-xs min-h-[64px]"
                  value={headersJson}
                  onChange={(e) => setHeadersJson(e.target.value)}
                />
              </Field>

              {(method === "POST" || method === "PUT") && (
                <Field label="Request body">
                  <Textarea
                    rows={2}
                    className="font-mono text-xs min-h-[64px]"
                    value={body}
                    onChange={(e) => setBody(e.target.value)}
                  />
                </Field>
              )}

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 pt-1">
                <Field label="TLS expiry warning (days)" hint="Alerts before expiry">
                  <Input
                    type="number"
                    min={1}
                    max={90}
                    className="font-mono text-xs"
                    value={tlsWarnDays}
                    onChange={(e) => setTlsWarnDays(e.target.value)}
                  />
                </Field>
                <div className="flex flex-col justify-end gap-2.5 pb-1">
                  <label className="flex items-center gap-2 text-xs text-secondary cursor-pointer">
                    <Switch
                      size="sm"
                      checked={followRedirects}
                      onCheckedChange={setFollowRedirects}
                      label="Follow redirects"
                    />
                    Follow redirects
                  </label>
                  <label className="flex items-center gap-2 text-xs text-secondary cursor-pointer">
                    <Switch
                      size="sm"
                      checked={verifyTls}
                      onCheckedChange={setVerifyTls}
                      label="Verify TLS"
                    />
                    Verify TLS certificate
                  </label>
                </div>
              </div>
            </div>
          )}

          {type === "dns" && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5 rounded-xl border border-border bg-subtle/30 p-4">
              <Field label="Record type">
                <Select
                  value={dnsRecordType}
                  onChange={(e) => setDnsRecordType(e.target.value)}
                >
                  <option value="A">A</option>
                  <option value="AAAA">AAAA</option>
                  <option value="CNAME">CNAME</option>
                  <option value="MX">MX</option>
                  <option value="TXT">TXT</option>
                  <option value="NS">NS</option>
                </Select>
              </Field>
              <Field label="Expected value" hint="Optional match">
                <Input
                  placeholder="93.184.216.34"
                  className="font-mono text-xs"
                  value={dnsExpected}
                  onChange={(e) => setDnsExpected(e.target.value)}
                />
              </Field>
            </div>
          )}

          {type === "tls" && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5 rounded-xl border border-border bg-subtle/30 p-4">
              <Field label="TLS expiry warning (days)" hint="Alerts before expiry">
                <Input
                  type="number"
                  min={1}
                  max={90}
                  className="font-mono text-xs"
                  value={tlsWarnDays}
                  onChange={(e) => setTlsWarnDays(e.target.value)}
                />
              </Field>
              <div className="flex items-end pb-2">
                <label className="flex items-center gap-2 text-xs text-secondary cursor-pointer">
                  <Switch
                    size="sm"
                    checked={verifyTls}
                    onCheckedChange={setVerifyTls}
                    label="Verify TLS certificate"
                  />
                  Verify certificate chain
                </label>
              </div>
            </div>
          )}

          {type === "domain" && (
            <div className="rounded-xl border border-border bg-subtle/30 p-4">
              <Field
                label="Domain expiry warning (days)"
                hint="Alerts before RDAP expiration"
              >
                <Input
                  type="number"
                  min={1}
                  max={180}
                  className="font-mono text-xs max-w-[180px]"
                  value={tlsWarnDays}
                  onChange={(e) => setTlsWarnDays(e.target.value)}
                />
              </Field>
            </div>
          )}

          {type === "heartbeat" && (
            <div className="rounded-xl border border-border bg-subtle/30 p-4">
              <Field
                label="Grace period (sec)"
                hint="0 defaults to half the interval"
              >
                <Input
                  type="number"
                  min={0}
                  className="font-mono text-xs max-w-[180px]"
                  value={heartbeatGraceSec}
                  onChange={(e) => setHeartbeatGraceSec(e.target.value)}
                />
              </Field>
            </div>
          )}
        </section>

        {/* Regions & Quorum */}
        {type !== "heartbeat" && (
          <section className="space-y-4 border-t border-border pt-5">
            <SectionHeading
              icon={<MapPin className="h-3.5 w-3.5" strokeWidth={1.6} />}
              title="Regions & Quorum"
              description="Require consensus across probe regions before opening an incident."
            />

            <div className="space-y-3.5 rounded-xl border border-border bg-subtle/30 p-4">
              <div className="flex flex-wrap gap-1.5">
                {Array.from(
                  new Set([...availableRegions, ...selectedRegions]),
                ).map((region) => {
                  const active = selectedRegions.includes(region);
                  return (
                    <button
                      key={region}
                      type="button"
                      onClick={() => toggleRegionChip(region)}
                      className={cn(
                        "rounded-full border px-2.5 py-1 font-mono text-[11px] transition-colors cursor-pointer",
                        active
                          ? "border-ink bg-ink text-canvas"
                          : "border-border bg-surface text-secondary hover:border-border-strong hover:text-ink",
                      )}
                    >
                      {region}
                    </button>
                  );
                })}
              </div>

              <Field label="Probe regions" hint="Comma-separated">
                <Input
                  className="font-mono text-xs"
                  value={regionsInput}
                  onChange={(e) => {
                    regionsDirtyRef.current = true;
                    setRegionsInput(e.target.value);
                  }}
                />
              </Field>

              <div className="grid grid-cols-3 gap-3">
                <Field label="Quorum">
                  <Input
                    type="number"
                    min={1}
                    className="font-mono text-xs"
                    value={quorumThreshold}
                    onChange={(e) => setQuorumThreshold(e.target.value)}
                  />
                </Field>
                <Field label="Fail threshold">
                  <Input
                    type="number"
                    min={1}
                    className="font-mono text-xs"
                    value={failureThreshold}
                    onChange={(e) => setFailureThreshold(e.target.value)}
                  />
                </Field>
                <Field label="Recovery">
                  <Input
                    type="number"
                    min={1}
                    className="font-mono text-xs"
                    value={recoveryThreshold}
                    onChange={(e) => setRecoveryThreshold(e.target.value)}
                  />
                </Field>
              </div>
            </div>
          </section>
        )}

        {/* Alert Channels */}
        <section className="space-y-3 border-t border-border pt-5">
          <SectionHeading
            icon={<Bell className="h-3.5 w-3.5" strokeWidth={1.6} />}
            title="Alert Channels"
            description="Select notification destinations for incident transitions."
          />

          {channels.length === 0 ? (
            <div className="flex items-center justify-between gap-3 rounded-xl border border-dashed border-border-strong/70 bg-subtle/30 px-4 py-3 text-xs text-secondary">
              <span>No notification channels configured yet.</span>
              <Link
                href="/channels?new=1"
                className="font-medium text-ink hover:underline underline-offset-2 shrink-0"
              >
                Add channel
              </Link>
            </div>
          ) : (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
              {channels.map((ch) => {
                const selected = channelIds.includes(ch.id);
                return (
                  <button
                    key={ch.id}
                    type="button"
                    onClick={() => toggleChannel(ch.id)}
                    className={cn(
                      "flex items-center justify-between rounded-xl border px-3 py-2.5 text-left text-xs transition-all cursor-pointer",
                      selected
                        ? "border-ink bg-subtle text-ink shadow-[var(--shadow-xs)]"
                        : "border-border bg-surface text-secondary hover:border-border-strong hover:text-ink",
                    )}
                  >
                    <span className="flex items-center gap-2 min-w-0">
                      <span
                        className={cn(
                          "flex h-4 w-4 shrink-0 items-center justify-center rounded border transition-colors",
                          selected
                            ? "border-ink bg-ink text-canvas"
                            : "border-border-strong bg-surface",
                        )}
                      >
                        {selected && (
                          <Check className="h-2.5 w-2.5" strokeWidth={2.5} />
                        )}
                      </span>
                      <span className="truncate font-medium">{ch.name}</span>
                    </span>
                    <span className="font-mono text-[10px] uppercase tracking-wider text-muted ml-2 shrink-0">
                      {ch.type}
                    </span>
                  </button>
                );
              })}
            </div>
          )}
        </section>

        {error && (
          <div
            role="alert"
            className="rounded-xl border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-3.5 py-2.5 text-xs text-[var(--status-down)]"
          >
            {error}
          </div>
        )}
      </form>
    </Drawer>
  );
}
