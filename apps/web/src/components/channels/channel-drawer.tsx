"use client";

import { useEffect, useState } from "react";
import {
  Check,
  Hash,
  Info,
  Mail,
  MessageSquare,
  Send,
  ShieldAlert,
  Siren,
  Webhook,
} from "lucide-react";
import { Drawer } from "@/components/ui/drawer";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { SegmentedControl } from "@/components/ui/tabs";
import { Switch } from "@/components/ui/switch";
import { useToast } from "@/components/ui/toast";
import { api } from "@/lib/api";
import { CHANNEL_TYPE_META } from "@/lib/status";
import { cn } from "@/lib/utils";
import type { ChannelType, NotificationChannel } from "@/lib/types";

const REDACTED_PLACEHOLDER = "••••••••";

const OPSGENIE_US_URL = "https://api.opsgenie.com/v2/alerts";
const OPSGENIE_EU_URL = "https://api.eu.opsgenie.com/v2/alerts";

type OpsgenieRegion = "us" | "eu";

const PROVIDER_ORDER: ChannelType[] = [
  "telegram",
  "pagerduty",
  "opsgenie",
  "discord",
  "slack",
  "webhook",
  "email",
];

const PROVIDER_ICONS: Record<ChannelType, React.ReactNode> = {
  telegram: <Send className="h-4 w-4" strokeWidth={1.6} />,
  pagerduty: <Siren className="h-4 w-4" strokeWidth={1.6} />,
  opsgenie: <ShieldAlert className="h-4 w-4" strokeWidth={1.6} />,
  discord: <MessageSquare className="h-4 w-4" strokeWidth={1.6} />,
  slack: <Hash className="h-4 w-4" strokeWidth={1.6} />,
  webhook: <Webhook className="h-4 w-4" strokeWidth={1.6} />,
  email: <Mail className="h-4 w-4" strokeWidth={1.6} />,
};

const EVENT_OPTIONS = [
  { id: "down", label: "Down" },
  { id: "recovered", label: "Recovered" },
  { id: "degraded", label: "Degraded" },
  { id: "tls_expiring", label: "TLS expiring" },
  { id: "domain_expiring", label: "Domain expiring" },
];

const NAME_PLACEHOLDERS: Record<ChannelType, string> = {
  telegram: "On-call Telegram",
  pagerduty: "On-call PagerDuty",
  opsgenie: "On-call Opsgenie",
  discord: "Ops Discord",
  slack: "#ops-alerts",
  webhook: "Incident webhook",
  email: "SRE mailing list",
};

function readSecretField(
  cfg: Record<string, unknown>,
  keys: string[],
): { value: string; saved: boolean; key?: string } {
  for (const key of keys) {
    const raw = cfg[key];
    if (typeof raw === "string" && raw.length > 0) {
      if (raw === REDACTED_PLACEHOLDER) {
        return { value: "", saved: true, key };
      }
      return { value: raw, saved: false, key };
    }
  }
  return { value: "", saved: false };
}

function readOpsgenieRegion(cfg: Record<string, unknown>): OpsgenieRegion {
  const candidate = String(cfg.api_url ?? cfg.url ?? cfg.region ?? "").toLowerCase();
  if (candidate.includes("eu.opsgenie.com") || candidate === "eu") {
    return "eu";
  }
  return "us";
}

function SetupHint({
  title,
  steps,
}: {
  title: string;
  steps: React.ReactNode[];
}) {
  return (
    <div className="flex items-start gap-2.5 rounded-xl border border-border bg-surface px-3.5 py-3 text-[11.5px] text-secondary leading-5">
      <Info
        className="h-3.5 w-3.5 shrink-0 text-muted mt-0.5"
        strokeWidth={1.7}
      />
      <div className="space-y-1 min-w-0">
        <p className="font-semibold text-ink text-[12px] leading-4">{title}</p>
        <ol className="list-decimal list-inside space-y-0.5">
          {steps.map((step, i) => (
            <li key={i}>{step}</li>
          ))}
        </ol>
      </div>
    </div>
  );
}

export function ChannelDrawer({
  open,
  onClose,
  channel,
  onSaved,
}: {
  open: boolean;
  onClose: () => void;
  channel?: NotificationChannel | null;
  onSaved: (ch: NotificationChannel) => void;
}) {
  const toast = useToast();
  const isEditing = Boolean(channel);

  const [name, setName] = useState("");
  const [type, setType] = useState<ChannelType>("telegram");
  const [enabled, setEnabled] = useState(true);
  const [events, setEvents] = useState<string[]>([
    "down",
    "recovered",
    "degraded",
    "tls_expiring",
    "domain_expiring",
  ]);

  // Config fields
  const [botToken, setBotToken] = useState("");
  const [chatId, setChatId] = useState("");
  const [webhookUrl, setWebhookUrl] = useState("");
  const [webhookSecret, setWebhookSecret] = useState("");
  const [emailTo, setEmailTo] = useState("");
  const [smtpHost, setSmtpHost] = useState("");
  const [smtpPort, setSmtpPort] = useState("587");
  const [smtpFrom, setSmtpFrom] = useState("");
  const [smtpUser, setSmtpUser] = useState("");
  const [smtpPass, setSmtpPass] = useState("");
  const [routingKey, setRoutingKey] = useState("");
  const [opsgenieKey, setOpsgenieKey] = useState("");
  const [opsgenieRegion, setOpsgenieRegion] = useState<OpsgenieRegion>("us");

  // Track secrets already persisted on the server (returned as redacted placeholders)
  const [savedSecrets, setSavedSecrets] = useState<Record<string, boolean>>({});
  const [savedSecretKeys, setSavedSecretKeys] = useState<Record<string, string>>({});

  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    setError(null);
    if (channel) {
      setName(channel.name);
      setType(channel.type);
      setEnabled(channel.enabled);
      setEvents(
        channel.events?.length
          ? channel.events
          : ["down", "recovered", "degraded", "tls_expiring", "domain_expiring"],
      );
      const cfg = (channel.config ?? {}) as Record<string, unknown>;
      const bot = readSecretField(cfg, ["bot_token"]);
      const url = readSecretField(cfg, ["url", "webhook_url"]);
      const secret = readSecretField(cfg, ["secret", "signing_secret"]);
      const pass = readSecretField(cfg, ["password", "smtp_pass"]);
      const pdKey = readSecretField(cfg, ["routing_key", "integration_key"]);
      const ogKey = readSecretField(cfg, ["api_key", "genie_key"]);

      setBotToken(bot.value);
      setChatId(String(cfg.chat_id ?? ""));
      setWebhookUrl(url.value);
      setWebhookSecret(secret.value);
      setEmailTo(
        Array.isArray(cfg.to)
          ? cfg.to.join(", ")
          : typeof cfg.to === "string" && cfg.to.length > 0
            ? cfg.to
            : Array.isArray(cfg.recipients)
              ? cfg.recipients.join(", ")
              : String(cfg.recipients ?? ""),
      );
      setSmtpHost(String(cfg.smtp_host ?? cfg.host ?? ""));
      setSmtpPort(String(cfg.smtp_port ?? cfg.port ?? "587"));
      setSmtpFrom(String(cfg.from ?? cfg.from_address ?? ""));
      setSmtpUser(String(cfg.username ?? ""));
      setSmtpPass(pass.value);
      setRoutingKey(pdKey.value);
      setOpsgenieKey(ogKey.value);
      setOpsgenieRegion(readOpsgenieRegion(cfg));

      setSavedSecrets({
        bot_token: bot.saved,
        webhook_url: url.saved,
        secret: secret.saved,
        password: pass.saved,
        routing_key: pdKey.saved,
        api_key: ogKey.saved,
      });
      setSavedSecretKeys({
        ...(bot.key ? { bot_token: bot.key } : {}),
        ...(url.key ? { webhook_url: url.key } : {}),
        ...(secret.key ? { secret: secret.key } : {}),
        ...(pass.key ? { password: pass.key } : {}),
        ...(pdKey.key ? { routing_key: pdKey.key } : {}),
        ...(ogKey.key ? { api_key: ogKey.key } : {}),
      });
    } else {
      setName("");
      setType("telegram");
      setEnabled(true);
      setEvents([
        "down",
        "recovered",
        "degraded",
        "tls_expiring",
        "domain_expiring",
      ]);
      setBotToken("");
      setChatId("");
      setWebhookUrl("");
      setWebhookSecret("");
      setEmailTo("");
      setSmtpHost("");
      setSmtpPort("587");
      setSmtpFrom("");
      setSmtpUser("");
      setSmtpPass("");
      setRoutingKey("");
      setOpsgenieKey("");
      setOpsgenieRegion("us");
      setSavedSecrets({});
      setSavedSecretKeys({});
    }
  }, [open, channel]);

  const sameTypeAsExisting = Boolean(isEditing && channel && channel.type === type);

  const toggleEvent = (id: string) => {
    setEvents((prev) =>
      prev.includes(id) ? prev.filter((e) => e !== id) : [...prev, id],
    );
  };

  const handleSubmit = async (e?: React.FormEvent) => {
    e?.preventDefault();
    setError(null);
    if (!name.trim()) {
      setError("Channel name is required.");
      return;
    }

    const existingCfg = sameTypeAsExisting
      ? ((channel?.config ?? {}) as Record<string, unknown>)
      : {};
    const config: Record<string, unknown> = sameTypeAsExisting
      ? { ...existingCfg }
      : {};

    if (type === "telegram") {
      const hasToken =
        Boolean(botToken.trim()) ||
        (sameTypeAsExisting && Boolean(savedSecrets.bot_token));
      if (!hasToken || !chatId.trim()) {
        setError("Both Bot Token and Chat ID are required for Telegram.");
        return;
      }
      const botKey = sameTypeAsExisting
        ? (savedSecretKeys.bot_token ?? "bot_token")
        : "bot_token";
      config[botKey] = botToken.trim();
      config.chat_id = chatId.trim();
    } else if (type === "discord" || type === "slack") {
      const hasUrl =
        Boolean(webhookUrl.trim()) ||
        (sameTypeAsExisting && Boolean(savedSecrets.webhook_url));
      if (!hasUrl) {
        setError("Webhook URL is required.");
        return;
      }
      if (webhookUrl.trim()) {
        config.webhook_url = webhookUrl.trim();
        config.url = webhookUrl.trim();
      } else if (sameTypeAsExisting) {
        const urlKey = savedSecretKeys.webhook_url ?? "webhook_url";
        config[urlKey] = "";
      }
    } else if (type === "webhook") {
      const hasUrl =
        Boolean(webhookUrl.trim()) ||
        (sameTypeAsExisting && Boolean(savedSecrets.webhook_url));
      if (!hasUrl) {
        setError("Endpoint URL is required.");
        return;
      }
      if (webhookUrl.trim()) {
        config.url = webhookUrl.trim();
        if (sameTypeAsExisting && "webhook_url" in existingCfg) {
          config.webhook_url = webhookUrl.trim();
        }
      } else if (sameTypeAsExisting) {
        const urlKey = savedSecretKeys.webhook_url ?? "url";
        config[urlKey] = "";
      }
      const secretKey = sameTypeAsExisting
        ? (savedSecretKeys.secret ?? "secret")
        : "secret";
      if (webhookSecret.trim()) {
        config[secretKey] = webhookSecret.trim();
      } else if (sameTypeAsExisting && savedSecrets.secret) {
        // Explicit empty string tells the server mergeChannelConfig to preserve existing secret
        config[secretKey] = "";
      }
    } else if (type === "email") {
      if (!emailTo.trim()) {
        setError("Enter at least one recipient email address.");
        return;
      }
      const parsedTo = emailTo
        .split(",")
        .map((s) => s.trim())
        .filter(Boolean);
      const initialRecipientsStr = Array.isArray(existingCfg.recipients)
        ? existingCfg.recipients.join(", ")
        : String(existingCfg.recipients ?? "");
      if (
        !sameTypeAsExisting ||
        !("recipients" in existingCfg) ||
        "to" in existingCfg ||
        emailTo.trim() !== initialRecipientsStr.trim()
      ) {
        config.to = parsedTo;
      }
      config.smtp_host = smtpHost.trim();
      config.smtp_port = parseInt(smtpPort, 10) || 587;
      const initialFrom = String(
        existingCfg.from ?? existingCfg.from_address ?? "",
      );
      if (
        !sameTypeAsExisting ||
        !("from_address" in existingCfg) ||
        "from" in existingCfg ||
        smtpFrom.trim() !== initialFrom.trim()
      ) {
        config.from = smtpFrom.trim();
      }
      config.username = smtpUser.trim();
      const passKey = sameTypeAsExisting
        ? (savedSecretKeys.password ?? "password")
        : "password";
      config[passKey] = smtpPass;
    } else if (type === "pagerduty") {
      const hasKey =
        Boolean(routingKey.trim()) ||
        (sameTypeAsExisting && Boolean(savedSecrets.routing_key));
      if (!hasKey) {
        setError("PagerDuty routing key is required.");
        return;
      }
      const pdKeyName = sameTypeAsExisting
        ? (savedSecretKeys.routing_key ?? "routing_key")
        : "routing_key";
      config[pdKeyName] = routingKey.trim();
    } else if (type === "opsgenie") {
      const hasKey =
        Boolean(opsgenieKey.trim()) ||
        (sameTypeAsExisting && Boolean(savedSecrets.api_key));
      if (!hasKey) {
        setError("Opsgenie API key is required.");
        return;
      }
      const ogKeyName = sameTypeAsExisting
        ? (savedSecretKeys.api_key ?? "api_key")
        : "api_key";
      config[ogKeyName] = opsgenieKey.trim();
      const initialOpsgenieRegion = sameTypeAsExisting
        ? readOpsgenieRegion(existingCfg)
        : opsgenieRegion;
      const hasExistingApiUrl =
        sameTypeAsExisting &&
        typeof existingCfg.api_url === "string" &&
        existingCfg.api_url.trim().length > 0;
      if (!hasExistingApiUrl || opsgenieRegion !== initialOpsgenieRegion) {
        config.api_url =
          opsgenieRegion === "eu" ? OPSGENIE_EU_URL : OPSGENIE_US_URL;
      }
    }

    setSubmitting(true);
    try {
      const payload = {
        name: name.trim(),
        type,
        config,
        events: events.length ? events : ["down", "recovered"],
        enabled,
      };
      const saved =
        isEditing && channel
          ? await api.updateChannel(channel.id, payload)
          : await api.createChannel(payload);
      toast.success(
        isEditing ? "Channel updated" : "Channel created",
        saved.name,
      );
      onSaved(saved);
      onClose();
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to save channel.",
      );
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Drawer
      open={open}
      onClose={onClose}
      title={isEditing ? `Edit ${channel?.name}` : "Add alert channel"}
      description="Route downtime, recovery, degraded, and TLS expiry alerts."
      widthClass="max-w-lg"
      footer={
        <>
          <Button variant="ghost" size="sm" onClick={onClose}>
            Cancel
          </Button>
          <Button
            variant="primary"
            size="sm"
            loading={submitting}
            onClick={() => handleSubmit()}
          >
            {isEditing ? "Save channel" : "Create channel"}
          </Button>
        </>
      }
    >
      <form onSubmit={handleSubmit} className="space-y-5">
        {/* Visual provider picker grid */}
        <div className="space-y-2">
          <span className="block text-[12px] font-medium text-ink leading-4">
            Provider
          </span>
          <div className="grid grid-cols-2 sm:grid-cols-3 gap-2">
            {PROVIDER_ORDER.map((key) => {
              const active = type === key;
              return (
                <button
                  key={key}
                  type="button"
                  aria-pressed={active}
                  onClick={() => setType(key)}
                  className={cn(
                    "relative flex items-center gap-2.5 rounded-xl border px-3 py-2.5 text-left transition-all duration-150 cursor-pointer",
                    "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]",
                    active
                      ? "border-ink bg-subtle text-ink shadow-[var(--shadow-pill)]"
                      : "border-border bg-surface text-secondary hover:border-border-strong hover:text-ink",
                  )}
                >
                  <span
                    className={cn(
                      "flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border transition-colors",
                      active
                        ? "border-border-strong bg-surface text-ink"
                        : "border-border bg-subtle/60 text-muted",
                    )}
                  >
                    {PROVIDER_ICONS[key]}
                  </span>
                  <span className="text-[12.5px] font-medium truncate">
                    {CHANNEL_TYPE_META[key].label}
                  </span>
                </button>
              );
            })}
          </div>
          <p className="text-[11.5px] text-muted leading-4">
            {CHANNEL_TYPE_META[type].description}
          </p>
        </div>

        <Field label="Channel name" required>
          <Input
            placeholder={NAME_PLACEHOLDERS[type]}
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
        </Field>

        {/* Telegram */}
        {type === "telegram" && (
          <div className="space-y-3.5 rounded-2xl border border-border bg-subtle/40 p-4">
            <SetupHint
              title="2-step Telegram setup"
              steps={[
                <>
                  Message{" "}
                  <span className="font-mono text-ink">@BotFather</span> to
                  create a bot and paste the token below, then add it to your
                  chat or DM it once.
                </>,
                <>
                  Paste your numeric Chat ID (via{" "}
                  <span className="font-mono text-ink">@userinfobot</span> or{" "}
                  <span className="font-mono text-ink">/getUpdates</span>).
                  Inline{" "}
                  <span className="font-medium text-ink">Ack / Mute / status</span>{" "}
                  buttons work via long-polling with no public webhook.
                </>,
              ]}
            />

            <Field
              label="Bot token"
              required={!(sameTypeAsExisting && savedSecrets.bot_token)}
              hint={
                sameTypeAsExisting && savedSecrets.bot_token
                  ? "Saved, leave blank to keep"
                  : undefined
              }
            >
              <Input
                type="password"
                placeholder={
                  sameTypeAsExisting && savedSecrets.bot_token
                    ? "Leave blank to keep existing token"
                    : "123456789:AAH..."
                }
                className="font-mono text-xs"
                value={botToken}
                onChange={(e) => setBotToken(e.target.value)}
              />
            </Field>
            <Field label="Chat ID" required hint="e.g. -1001234567890">
              <Input
                placeholder="-1001234567890"
                className="font-mono text-xs"
                value={chatId}
                onChange={(e) => setChatId(e.target.value)}
              />
            </Field>
          </div>
        )}

        {/* Discord / Slack / Webhook */}
        {(type === "discord" || type === "slack" || type === "webhook") && (
          <div className="space-y-3.5 rounded-2xl border border-border bg-subtle/40 p-4">
            {type === "webhook" && (
              <SetupHint
                title="2-step signed webhook setup"
                steps={[
                  <>
                    Enter an HTTPS endpoint that accepts{" "}
                    <span className="font-mono text-ink">POST</span> JSON event
                    payloads.
                  </>,
                  <>
                    Optionally add a signing secret to verify deliveries using
                    the HMAC signature header.
                  </>,
                ]}
              />
            )}
            <Field
              label={
                type === "discord"
                  ? "Discord webhook URL"
                  : type === "slack"
                    ? "Slack incoming webhook URL"
                    : "Webhook endpoint URL"
              }
              required={!(sameTypeAsExisting && savedSecrets.webhook_url)}
              hint={
                sameTypeAsExisting && savedSecrets.webhook_url
                  ? "Saved, leave blank to keep"
                  : undefined
              }
            >
              <Input
                placeholder={
                  sameTypeAsExisting && savedSecrets.webhook_url
                    ? "Leave blank to keep existing URL"
                    : "https://..."
                }
                className="font-mono text-xs"
                value={webhookUrl}
                onChange={(e) => setWebhookUrl(e.target.value)}
              />
            </Field>
            {type === "webhook" && (
              <Field
                label="HMAC signing secret"
                hint={
                  sameTypeAsExisting && savedSecrets.secret
                    ? "Saved, leave blank to keep"
                    : "Optional"
                }
              >
                <Input
                  type="password"
                  placeholder={
                    sameTypeAsExisting && savedSecrets.secret
                      ? "Leave blank to keep existing secret"
                      : "whsec_..."
                  }
                  className="font-mono text-xs"
                  value={webhookSecret}
                  onChange={(e) => setWebhookSecret(e.target.value)}
                />
              </Field>
            )}
          </div>
        )}

        {/* PagerDuty */}
        {type === "pagerduty" && (
          <div className="space-y-3.5 rounded-2xl border border-border bg-subtle/40 p-4">
            <SetupHint
              title="2-step PagerDuty setup"
              steps={[
                <>
                  In PagerDuty, add an{" "}
                  <span className="font-medium text-ink">Events API v2</span>{" "}
                  integration to your service.
                </>,
                <>
                  Paste the generated 32-character routing key below. Upzo
                  automatically triggers on down and resolves on recovery.
                </>,
              ]}
            />
            <Field
              label="Routing key"
              required={!(sameTypeAsExisting && savedSecrets.routing_key)}
              hint={
                sameTypeAsExisting && savedSecrets.routing_key
                  ? "Saved, leave blank to keep"
                  : "Events API v2"
              }
            >
              <Input
                type="password"
                placeholder={
                  sameTypeAsExisting && savedSecrets.routing_key
                    ? "Leave blank to keep existing key"
                    : "PagerDuty integration routing key"
                }
                className="font-mono text-xs"
                value={routingKey}
                onChange={(e) => setRoutingKey(e.target.value)}
              />
            </Field>
          </div>
        )}

        {/* Opsgenie */}
        {type === "opsgenie" && (
          <div className="space-y-3.5 rounded-2xl border border-border bg-subtle/40 p-4">
            <SetupHint
              title="2-step Opsgenie setup"
              steps={[
                <>
                  Create an API integration in Opsgenie and grant{" "}
                  <span className="font-medium text-ink">Create & Update</span>{" "}
                  alert permissions.
                </>,
                <>
                  Choose your account region (US or EU) and paste the API key.
                  Recovery events close alerts by alias.
                </>,
              ]}
            />
            <div className="space-y-1.5">
              <span className="block text-[12px] font-medium text-ink leading-4">
                Region
              </span>
              <SegmentedControl<OpsgenieRegion>
                ariaLabel="Opsgenie region"
                fullWidth
                size="sm"
                value={opsgenieRegion}
                onChange={setOpsgenieRegion}
                options={[
                  { id: "us", label: "US (api.opsgenie.com)" },
                  { id: "eu", label: "EU (api.eu.opsgenie.com)" },
                ]}
              />
            </div>
            <Field
              label="API key"
              required={!(sameTypeAsExisting && savedSecrets.api_key)}
              hint={
                sameTypeAsExisting && savedSecrets.api_key
                  ? "Saved, leave blank to keep"
                  : "GenieKey"
              }
            >
              <Input
                type="password"
                placeholder={
                  sameTypeAsExisting && savedSecrets.api_key
                    ? "Leave blank to keep existing key"
                    : "Opsgenie API key"
                }
                className="font-mono text-xs"
                value={opsgenieKey}
                onChange={(e) => setOpsgenieKey(e.target.value)}
              />
            </Field>
          </div>
        )}

        {/* Email / SMTP */}
        {type === "email" && (
          <div className="space-y-3.5 rounded-2xl border border-border bg-subtle/40 p-4">
            <SetupHint
              title="2-step Email / SMTP setup"
              steps={[
                <>Add one or more comma-separated recipient email addresses.</>,
                <>
                  Fill in your SMTP relay host, port (usually 587 for STARTTLS),
                  sender address, and credentials.
                </>,
              ]}
            />
            <Field label="Recipients" hint="Comma-separated" required>
              <Input
                placeholder="oncall@company.com, ops@company.com"
                value={emailTo}
                onChange={(e) => setEmailTo(e.target.value)}
              />
            </Field>
            <div className="grid grid-cols-3 gap-2.5">
              <Field label="SMTP host" className="col-span-2">
                <Input
                  placeholder="smtp.resend.com"
                  className="font-mono text-xs"
                  value={smtpHost}
                  onChange={(e) => setSmtpHost(e.target.value)}
                />
              </Field>
              <Field label="Port">
                <Input
                  className="font-mono text-xs tabular-nums"
                  value={smtpPort}
                  onChange={(e) => setSmtpPort(e.target.value)}
                />
              </Field>
            </div>
            <Field label="From address">
              <Input
                placeholder="alerts@company.com"
                value={smtpFrom}
                onChange={(e) => setSmtpFrom(e.target.value)}
              />
            </Field>
            <div className="grid grid-cols-2 gap-2.5">
              <Field label="Username">
                <Input
                  value={smtpUser}
                  onChange={(e) => setSmtpUser(e.target.value)}
                />
              </Field>
              <Field
                label="Password"
                hint={
                  sameTypeAsExisting && savedSecrets.password
                    ? "Saved"
                    : undefined
                }
              >
                <Input
                  type="password"
                  placeholder={
                    sameTypeAsExisting && savedSecrets.password
                      ? "Leave blank to keep"
                      : undefined
                  }
                  value={smtpPass}
                  onChange={(e) => setSmtpPass(e.target.value)}
                />
              </Field>
            </div>
          </div>
        )}

        {/* Events */}
        <div className="space-y-2">
          <div className="flex items-baseline justify-between gap-2">
            <span className="text-[12px] font-medium text-ink leading-4">
              Events to send
            </span>
            <span className="text-[11px] font-mono text-muted tabular-nums">
              {events.length} selected
            </span>
          </div>
          <div className="flex flex-wrap gap-1.5">
            {EVENT_OPTIONS.map((ev) => {
              const active = events.includes(ev.id);
              return (
                <button
                  key={ev.id}
                  type="button"
                  aria-pressed={active}
                  onClick={() => toggleEvent(ev.id)}
                  className={cn(
                    "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[12px] font-medium transition-all duration-150 cursor-pointer select-none active:scale-[0.98]",
                    active
                      ? "border-ink bg-ink text-canvas shadow-[var(--shadow-xs)]"
                      : "border-border bg-surface text-secondary hover:border-border-strong hover:text-ink",
                  )}
                >
                  {active && <Check className="h-3 w-3 shrink-0" strokeWidth={2.2} />}
                  {ev.label}
                </button>
              );
            })}
          </div>
        </div>

        {/* Enabled toggle */}
        <label className="flex items-center justify-between gap-4 rounded-xl border border-border bg-subtle/40 px-4 py-3 cursor-pointer transition-colors hover:border-border-strong">
          <div className="min-w-0">
            <div className="text-[12.5px] font-medium text-ink">
              Channel enabled
            </div>
            <div className="mt-0.5 text-[11.5px] text-muted">
              Temporarily pause delivery without deleting credentials
            </div>
          </div>
          <Switch
            checked={enabled}
            onCheckedChange={setEnabled}
            label="Enable channel"
          />
        </label>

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
