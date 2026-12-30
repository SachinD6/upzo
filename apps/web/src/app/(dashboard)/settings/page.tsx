"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import {
  Activity,
  ArrowUpRight,
  Bell,
  CheckCircle2,
  FileCode2,
  Globe,
  KeyRound,
  Palette,
  Plus,
  QrCode,
  RefreshCw,
  Server,
  Shield,
  ShieldCheck,
  SlidersHorizontal,
  Trash2,
  Users,
  X,
} from "lucide-react";
import { api } from "@/lib/api";
import { isAdmin } from "@/lib/roles";
import { cn, formatRelativeTime, formatShortDate } from "@/lib/utils";
import { PageHeader } from "@/components/ui/page-header";
import {
  Surface,
  SurfaceHeader,
  SurfaceSection,
} from "@/components/ui/surface";
import { SegmentedControl, UnderlineTabs } from "@/components/ui/tabs";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Button } from "@/components/ui/button";
import { Badge, type BadgeVariant } from "@/components/ui/badge";
import { Field, Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { CopyButton } from "@/components/ui/copy-button";
import { Modal } from "@/components/ui/modal";
import { StatusPill } from "@/components/ui/status-dot";
import { Skeleton } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty-state";
import { ThemeToggle } from "@/components/theme-toggle";
import { useToast } from "@/components/ui/toast";
import { useAuth } from "@/components/providers";
import type { ApiKey, HealthResponse, ProbeNode, User } from "@/lib/types";

type SettingsTab = "general" | "security" | "team" | "probes" | "api-keys";
type RoleOption = "admin" | "member" | "viewer";

const ROLE_META: Record<
  RoleOption,
  { label: string; badge: BadgeVariant; summary: string }
> = {
  admin: {
    label: "Admin",
    badge: "maintenance",
    summary: "Full workspace control including team users, probes, and API keys.",
  },
  member: {
    label: "Member",
    badge: "up",
    summary: "Create and manage monitors, incidents, channels, and status pages.",
  },
  viewer: {
    label: "Viewer",
    badge: "neutral",
    summary: "Read-only access to dashboards, monitors, and incident timelines.",
  },
};

export default function SettingsPage() {
  const toast = useToast();
  const { user, refreshUser } = useAuth();
  const admin = isAdmin(user?.role);

  const [activeTab, setActiveTab] = useState<SettingsTab>("general");
  const [probes, setProbes] = useState<ProbeNode[]>([]);
  const [keys, setKeys] = useState<ApiKey[]>([]);
  const [users, setUsers] = useState<User[]>([]);
  const [health, setHealth] = useState<HealthResponse | null>(null);
  const [loading, setLoading] = useState(true);

  // 2FA TOTP state
  const [totpSecret, setTotpSecret] = useState<string | null>(null);
  const [totpURL, setTotpURL] = useState<string | null>(null);
  const [totpCode, setTotpCode] = useState("");
  const [totpBusy, setTotpBusy] = useState(false);

  // Team member creation & deletion
  const [userModal, setUserModal] = useState(false);
  const [userEmail, setUserEmail] = useState("");
  const [userName, setUserName] = useState("");
  const [userPassword, setUserPassword] = useState("");
  const [userRole, setUserRole] = useState<RoleOption>("member");
  const [creatingUser, setCreatingUser] = useState(false);
  const [confirmUserTarget, setConfirmUserTarget] = useState<User | null>(null);
  const [deletingUser, setDeletingUser] = useState(false);

  // Probe creation & deletion
  const [probeModal, setProbeModal] = useState(false);
  const [probeName, setProbeName] = useState("");
  const [probeRegion, setProbeRegion] = useState("");
  const [probePrivate, setProbePrivate] = useState(false);
  const [creatingProbe, setCreatingProbe] = useState(false);
  const [createdProbeToken, setCreatedProbeToken] = useState<{
    probe: ProbeNode;
    token: string;
  } | null>(null);
  const [confirmProbeTarget, setConfirmProbeTarget] =
    useState<ProbeNode | null>(null);
  const [deletingProbe, setDeletingProbe] = useState(false);

  // API key creation & revocation
  const [keyModal, setKeyModal] = useState(false);
  const [keyName, setKeyName] = useState("");
  const [creatingKey, setCreatingKey] = useState(false);
  const [createdKeyToken, setCreatedKeyToken] = useState<{
    key: ApiKey;
    token: string;
  } | null>(null);
  const [confirmKeyTarget, setConfirmKeyTarget] = useState<ApiKey | null>(null);
  const [deletingKey, setDeletingKey] = useState(false);

  const loadAll = useCallback(async () => {
    setLoading(true);
    try {
      const [p, k, h, u] = await Promise.all([
        api.listProbes().catch(() => ({ probes: [] as ProbeNode[] })),
        api.listApiKeys().catch(() => ({ keys: [] as ApiKey[] })),
        api.health().catch(() => null),
        admin
          ? api.listUsers().catch(() => ({ users: [] as User[] }))
          : Promise.resolve({ users: [] as User[] }),
      ]);
      setProbes(p.probes ?? []);
      setKeys(k.keys ?? []);
      setUsers(u.users ?? []);
      setHealth(h);
    } finally {
      setLoading(false);
    }
  }, [admin]);

  useEffect(() => {
    loadAll();
  }, [loadAll]);

  const handleCreateProbe = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!probeName.trim() || !probeRegion.trim()) return;
    setCreatingProbe(true);
    try {
      const res = await api.createProbe({
        name: probeName.trim(),
        region: probeRegion.trim(),
        is_private: probePrivate,
      });
      setProbes((prev) => [res.probe, ...prev]);
      setCreatedProbeToken(res);
      setProbeName("");
      setProbeRegion("");
      setProbePrivate(false);
      setProbeModal(false);
      toast.success("Probe node registered", res.probe.name);
    } catch (err) {
      toast.error(
        "Failed to create probe",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setCreatingProbe(false);
    }
  };

  const handleConfirmDeleteProbe = async () => {
    if (!confirmProbeTarget) return;
    setDeletingProbe(true);
    try {
      await api.deleteProbe(confirmProbeTarget.id);
      setProbes((prev) =>
        prev.filter((item) => item.id !== confirmProbeTarget.id),
      );
      if (createdProbeToken?.probe.id === confirmProbeTarget.id) {
        setCreatedProbeToken(null);
      }
      toast.success("Probe removed", confirmProbeTarget.name);
      setConfirmProbeTarget(null);
    } catch (err) {
      toast.error(
        "Failed to delete probe",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setDeletingProbe(false);
    }
  };

  const handleCreateKey = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!keyName.trim()) return;
    setCreatingKey(true);
    try {
      const res = await api.createApiKey(keyName.trim());
      setKeys((prev) => [res.key, ...prev]);
      setCreatedKeyToken(res);
      setKeyName("");
      setKeyModal(false);
      toast.success("API key created", res.key.name);
    } catch (err) {
      toast.error(
        "Failed to create API key",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setCreatingKey(false);
    }
  };

  const handleConfirmDeleteKey = async () => {
    if (!confirmKeyTarget) return;
    setDeletingKey(true);
    try {
      await api.deleteApiKey(confirmKeyTarget.id);
      setKeys((prev) => prev.filter((item) => item.id !== confirmKeyTarget.id));
      if (createdKeyToken?.key.id === confirmKeyTarget.id) {
        setCreatedKeyToken(null);
      }
      toast.success("API key revoked", confirmKeyTarget.name);
      setConfirmKeyTarget(null);
    } catch (err) {
      toast.error(
        "Failed to revoke API key",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setDeletingKey(false);
    }
  };

  const handleStart2FA = async () => {
    setTotpBusy(true);
    try {
      const res = await api.setup2FA();
      setTotpSecret(res.secret);
      setTotpURL(res.otpauth_url);
      setTotpCode("");
    } catch (err) {
      toast.error(
        "Failed to start 2FA setup",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setTotpBusy(false);
    }
  };

  const handleEnable2FA = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!totpCode.trim()) return;
    setTotpBusy(true);
    try {
      await api.enable2FA(totpCode.trim());
      setTotpSecret(null);
      setTotpURL(null);
      setTotpCode("");
      await refreshUser();
      toast.success("Two-factor authentication enabled");
    } catch (err) {
      toast.error(
        "Could not enable 2FA",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setTotpBusy(false);
    }
  };

  const handleDisable2FA = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!totpCode.trim()) return;
    setTotpBusy(true);
    try {
      await api.disable2FA(totpCode.trim());
      setTotpCode("");
      await refreshUser();
      toast.success("Two-factor authentication disabled");
    } catch (err) {
      toast.error(
        "Could not disable 2FA",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setTotpBusy(false);
    }
  };

  const openAddUserModal = (prefillRole: RoleOption = "member") => {
    setUserName("");
    setUserEmail("");
    setUserPassword("");
    setUserRole(prefillRole);
    setUserModal(true);
  };

  const handleCreateUser = async (e: React.FormEvent) => {
    e.preventDefault();
    setCreatingUser(true);
    try {
      const res = await api.createUser({
        email: userEmail.trim(),
        name: userName.trim(),
        password: userPassword,
        role: userRole,
      });
      setUsers((prev) => [...prev, res.user]);
      setUserModal(false);
      setUserEmail("");
      setUserName("");
      setUserPassword("");
      setUserRole("member");
      toast.success("Team member added", res.user.email);
    } catch (err) {
      toast.error(
        "Failed to create user",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setCreatingUser(false);
    }
  };

  const handleConfirmDeleteUser = async () => {
    if (!confirmUserTarget) return;
    setDeletingUser(true);
    try {
      await api.deleteUser(confirmUserTarget.id);
      setUsers((prev) =>
        prev.filter((item) => item.id !== confirmUserTarget.id),
      );
      toast.success("User removed", confirmUserTarget.email);
      setConfirmUserTarget(null);
    } catch (err) {
      toast.error(
        "Failed to delete user",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setDeletingUser(false);
    }
  };

  const controlPlaneURL =
    typeof window !== "undefined" &&
    window.location.hostname !== "localhost" &&
    window.location.hostname !== "127.0.0.1"
      ? window.location.origin
      : "https://status.example.com";

  const dockerRunSnippet = createdProbeToken
    ? `docker build -f deploy/Dockerfile.backend -t upzo-agent https://github.com/SachinD6/upzo.git#main\n` +
      `docker run -d --restart=unless-stopped \\\n  -e UPZO_CONTROL_PLANE_URL="${controlPlaneURL}" \\\n  -e UPZO_PROBE_TOKEN="${createdProbeToken.token}" \\\n  upzo-agent --probe-agent`
    : "";

  const onlineProbeCount = probes.filter((p) => p.online).length;
  const formattedTotpSecret = totpSecret
    ? totpSecret.replace(/(.{4})/g, "$1 ").trim()
    : "";

  const getRoleMeta = (role?: string) => {
    if (role === "admin" || role === "member" || role === "viewer") {
      return ROLE_META[role];
    }
    return {
      label: role || "Member",
      badge: "neutral" as BadgeVariant,
      summary: "",
    };
  };

  return (
    <div className="space-y-6 max-w-5xl animate-fade-in">
      <PageHeader
        title="Settings"
        badge={
          user?.role ? (
            <Badge variant={getRoleMeta(user.role).badge}>
              {getRoleMeta(user.role).label}
            </Badge>
          ) : undefined
        }
        description="Configure appearance, account security, team access, remote probe nodes, and API keys."
        actions={
          <Button
            variant="outline"
            size="sm"
            onClick={loadAll}
            disabled={loading}
          >
            <RefreshCw
              className={cn("h-3.5 w-3.5", loading && "animate-spin")}
              strokeWidth={1.6}
            />
            Refresh
          </Button>
        }
      />

      <UnderlineTabs<SettingsTab>
        ariaLabel="Settings sections"
        value={activeTab}
        onChange={setActiveTab}
        items={[
          {
            id: "general",
            label: "General",
            icon: <SlidersHorizontal className="h-3.5 w-3.5" strokeWidth={1.6} />,
          },
          {
            id: "security",
            label: "Security",
            icon: <ShieldCheck className="h-3.5 w-3.5" strokeWidth={1.6} />,
          },
          {
            id: "team",
            label: "Team",
            icon: <Users className="h-3.5 w-3.5" strokeWidth={1.6} />,
            count: admin ? users.length : undefined,
          },
          {
            id: "probes",
            label: "Probes",
            icon: <Server className="h-3.5 w-3.5" strokeWidth={1.6} />,
            count: probes.length || undefined,
            countVariant: onlineProbeCount > 0 ? "up" : "neutral",
          },
          {
            id: "api-keys",
            label: "API Keys",
            icon: <KeyRound className="h-3.5 w-3.5" strokeWidth={1.6} />,
            count: keys.length || undefined,
          },
        ]}
      />

      {/* TAB 1: GENERAL */}
      {activeTab === "general" && (
        <div className="space-y-5 animate-panel-in">
          <Surface>
            <SurfaceHeader
              icon={<Palette className="h-4 w-4" strokeWidth={1.6} />}
              title="Appearance"
              description="Choose the color theme for your operator dashboard."
            />
            <SurfaceSection className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
              <div className="space-y-0.5">
                <div className="text-[13px] font-medium text-ink">
                  Interface theme
                </div>
                <p className="text-[12px] text-secondary">
                  Sync automatically with your operating system or lock to light
                  or dark mode.
                </p>
              </div>
              <ThemeToggle variant="segmented" />
            </SurfaceSection>
          </Surface>

          <Surface>
            <SurfaceHeader
              icon={<Activity className="h-4 w-4" strokeWidth={1.6} />}
              title="Instance health & runtime"
              description="Control-plane status, version, and background worker queue."
              badge={
                loading ? undefined : (
                  <StatusPill
                    status={health?.status === "ok" ? "up" : "degraded"}
                    label={
                      health?.status === "ok"
                        ? "Healthy"
                        : (health?.status ?? "Unreachable")
                    }
                    pulse={false}
                  />
                )
              }
            />
            <SurfaceSection>
              {loading ? (
                <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
                  {Array.from({ length: 4 }).map((_, i) => (
                    <Skeleton key={i} className="h-16 rounded-xl" />
                  ))}
                </div>
              ) : (
                <dl className="grid grid-cols-2 sm:grid-cols-4 gap-3">
                  <div className="rounded-xl border border-border bg-subtle/40 p-3.5">
                    <dt className="text-[11.5px] font-medium text-muted">
                      Control plane
                    </dt>
                    <dd className="mt-1 font-mono text-[14px] font-semibold text-ink">
                      {health?.status ?? "unreachable"}
                    </dd>
                  </div>
                  <div className="rounded-xl border border-border bg-subtle/40 p-3.5">
                    <dt className="text-[11.5px] font-medium text-muted">
                      Version
                    </dt>
                    <dd className="mt-1 font-mono text-[14px] font-semibold text-ink">
                      {health?.version || "dev"}
                    </dd>
                  </div>
                  <div className="rounded-xl border border-border bg-subtle/40 p-3.5">
                    <dt className="text-[11.5px] font-medium text-muted">
                      Queue driver
                    </dt>
                    <dd className="mt-1 font-mono text-[14px] font-semibold text-ink">
                      {health?.queue || "memory"}
                    </dd>
                  </div>
                  <div className="rounded-xl border border-border bg-subtle/40 p-3.5">
                    <dt className="text-[11.5px] font-medium text-muted">
                      Runtime role
                    </dt>
                    <dd className="mt-1 font-mono text-[14px] font-semibold text-ink">
                      {health?.role || "all-in-one"}
                    </dd>
                  </div>
                </dl>
              )}
            </SurfaceSection>
          </Surface>

          <Surface>
            <SurfaceHeader
              title="Quick links"
              description="Jump directly to common operational workflows."
            />
            <SurfaceSection>
              <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
                {[
                  {
                    href: "/monitors",
                    label: "Monitors",
                    desc: "HTTP, TCP, DNS, TLS & heartbeat checks",
                    icon: Activity,
                  },
                  {
                    href: "/channels",
                    label: "Alert channels",
                    desc: "Slack, Discord, Telegram & webhooks",
                    icon: Bell,
                  },
                  {
                    href: "/status-pages",
                    label: "Status pages",
                    desc: "Public availability & incident feeds",
                    icon: Globe,
                  },
                  {
                    href: "/config",
                    label: "YAML Config",
                    desc: "Two-way declarative config sync",
                    icon: FileCode2,
                  },
                ].map((item) => {
                  const Icon = item.icon;
                  return (
                    <Link
                      key={item.href}
                      href={item.href}
                      className="group flex flex-col justify-between rounded-xl border border-border bg-subtle/30 p-3.5 transition-all duration-150 hover:border-border-strong hover:bg-subtle/60"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="flex h-7 w-7 items-center justify-center rounded-lg border border-border bg-surface text-ink shadow-[var(--shadow-xs)]">
                          <Icon className="h-3.5 w-3.5" strokeWidth={1.6} />
                        </span>
                        <ArrowUpRight
                          className="h-3.5 w-3.5 text-muted transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5 group-hover:text-ink"
                          strokeWidth={1.6}
                        />
                      </div>
                      <div className="mt-3">
                        <div className="text-[13px] font-semibold text-ink">
                          {item.label}
                        </div>
                        <p className="mt-0.5 text-[11.5px] text-secondary leading-4">
                          {item.desc}
                        </p>
                      </div>
                    </Link>
                  );
                })}
              </div>
            </SurfaceSection>
          </Surface>
        </div>
      )}

      {/* TAB 2: SECURITY */}
      {activeTab === "security" && (
        <div className="space-y-5 animate-panel-in">
          <Surface>
            <SurfaceHeader
              icon={<ShieldCheck className="h-4 w-4" strokeWidth={1.6} />}
              title="Two-factor authentication"
              description="Require a time-based 6-digit authenticator code (TOTP) whenever you sign in."
              badge={
                user?.totp_enabled ? (
                  <Badge variant="up" dot>
                    Enabled
                  </Badge>
                ) : (
                  <Badge variant="neutral">Disabled</Badge>
                )
              }
            />

            <SurfaceSection>
              {user?.totp_enabled ? (
                <div className="space-y-5">
                  <div className="flex items-start gap-3 rounded-xl border border-[var(--status-up-border)] bg-[var(--status-up-soft)] px-4 py-3.5">
                    <CheckCircle2
                      className="mt-0.5 h-4 w-4 shrink-0 text-[var(--status-up)]"
                      strokeWidth={1.8}
                    />
                    <div className="text-[13px] text-ink leading-5">
                      <span className="font-semibold">
                        Two-factor authentication is active
                      </span>{" "}
                      for{" "}
                      <span className="font-mono text-xs">{user.email}</span>.
                      Keep your authenticator app accessible before signing out.
                    </div>
                  </div>

                  <form
                    onSubmit={handleDisable2FA}
                    className="rounded-xl border border-border bg-subtle/30 p-4 space-y-3.5 max-w-md"
                  >
                    <div>
                      <h3 className="text-[13px] font-semibold text-ink">
                        Disable two-factor authentication
                      </h3>
                      <p className="mt-0.5 text-[12px] text-secondary">
                        Confirm a current 6-digit code from your authenticator
                        app to remove 2FA protection.
                      </p>
                    </div>
                    <Field label="6-digit authenticator code" required>
                      <Input
                        inputMode="numeric"
                        autoComplete="one-time-code"
                        placeholder="000000"
                        className="font-mono text-sm tracking-[0.28em] max-w-[200px]"
                        value={totpCode}
                        onChange={(e) =>
                          setTotpCode(
                            e.target.value.replace(/[\s-]+/g, "").slice(0, 6),
                          )
                        }
                      />
                    </Field>
                    <Button
                      type="submit"
                      variant="danger"
                      size="sm"
                      loading={totpBusy}
                      disabled={!totpCode.trim()}
                    >
                      Disable 2FA
                    </Button>
                  </form>
                </div>
              ) : totpSecret ? (
                <div className="space-y-5 max-w-2xl">
                  <div className="rounded-xl border border-border bg-subtle/40 p-4 space-y-4">
                    <div className="flex items-start gap-3">
                      <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-border bg-surface text-ink shadow-[var(--shadow-xs)]">
                        <QrCode className="h-4 w-4" strokeWidth={1.6} />
                      </span>
                      <div>
                        <h3 className="text-[13.5px] font-semibold text-ink">
                          1. Register setup key in your authenticator
                        </h3>
                        <p className="mt-0.5 text-[12px] text-secondary leading-5">
                          Open 1Password, Authy, Google Authenticator, or Apple
                          Passwords and add a new time-based key using the
                          secret or provisioning link below.
                        </p>
                      </div>
                    </div>

                    <div className="space-y-1.5">
                      <div className="flex items-center justify-between gap-2">
                        <span className="text-[11.5px] font-medium text-secondary">
                          Base32 setup secret
                        </span>
                        <CopyButton
                          value={totpSecret}
                          label="Copy secret"
                          size="xs"
                        />
                      </div>
                      <div className="rounded-lg border border-border bg-surface px-3.5 py-2.5 font-mono text-[13px] font-medium tracking-wider text-ink select-all break-all">
                        {formattedTotpSecret}
                      </div>
                    </div>

                    {totpURL && (
                      <div className="space-y-1.5">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <span className="text-[11.5px] font-medium text-secondary">
                            Provisioning URI (otpauth)
                          </span>
                          <div className="flex items-center gap-2">
                            <a
                              href={totpURL}
                              className="inline-flex h-7 items-center gap-1 rounded-lg border border-border bg-surface px-2.5 text-xs font-medium text-secondary hover:text-ink hover:bg-subtle transition-colors"
                            >
                              Open in app
                              <ArrowUpRight
                                className="h-3 w-3"
                                strokeWidth={1.6}
                              />
                            </a>
                            <CopyButton
                              value={totpURL}
                              label="Copy URI"
                              size="xs"
                            />
                          </div>
                        </div>
                        <div className="rounded-lg border border-border bg-surface px-3 py-2 font-mono text-[11px] text-secondary break-all">
                          {totpURL}
                        </div>
                      </div>
                    )}
                  </div>

                  <form
                    onSubmit={handleEnable2FA}
                    className="rounded-xl border border-border bg-surface p-4 space-y-4"
                  >
                    <div>
                      <h3 className="text-[13.5px] font-semibold text-ink">
                        2. Verify 6-digit code
                      </h3>
                      <p className="mt-0.5 text-[12px] text-secondary">
                        Enter the current code generated by your authenticator
                        to finish enabling 2FA.
                      </p>
                    </div>

                    <Field label="Verification code" required>
                      <Input
                        inputMode="numeric"
                        autoComplete="one-time-code"
                        placeholder="123456"
                        className="h-10 max-w-[220px] font-mono text-base tracking-[0.3em] text-center"
                        value={totpCode}
                        onChange={(e) =>
                          setTotpCode(
                            e.target.value.replace(/[\s-]+/g, "").slice(0, 6),
                          )
                        }
                        autoFocus
                      />
                    </Field>

                    <div className="flex flex-wrap items-center gap-2">
                      <Button
                        type="submit"
                        variant="primary"
                        size="sm"
                        loading={totpBusy}
                        disabled={!totpCode.trim()}
                      >
                        Verify & enable 2FA
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        disabled={totpBusy}
                        onClick={() => {
                          setTotpSecret(null);
                          setTotpURL(null);
                          setTotpCode("");
                        }}
                      >
                        Cancel
                      </Button>
                    </div>
                  </form>
                </div>
              ) : (
                <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
                  <div className="space-y-1 max-w-xl">
                    <div className="text-[13.5px] font-medium text-ink">
                      Add an extra layer of sign-in security
                    </div>
                    <p className="text-[12.5px] text-secondary leading-5">
                      Generate a TOTP secret compatible with any standard
                      authenticator app. Once verified, signing in will require
                      both your password and a rotating 6-digit code.
                    </p>
                  </div>
                  <Button
                    variant="primary"
                    size="sm"
                    loading={totpBusy}
                    onClick={() => void handleStart2FA()}
                    className="shrink-0"
                  >
                    <Shield className="h-3.5 w-3.5" strokeWidth={1.7} />
                    Set up 2FA
                  </Button>
                </div>
              )}
            </SurfaceSection>
          </Surface>
        </div>
      )}

      {/* TAB 3: TEAM */}
      {activeTab === "team" && (
        <div className="space-y-5 animate-panel-in">
          {!admin ? (
            <Surface>
              <SurfaceHeader
                icon={<Users className="h-4 w-4" strokeWidth={1.6} />}
                title="Team access"
                badge={<Badge variant="paused">Admin only</Badge>}
                description="Workspace user accounts and role assignments are managed by administrators."
              />
              <SurfaceSection className="flex flex-wrap items-center justify-between gap-3">
                <div>
                  <div className="text-[13.5px] font-medium text-ink">
                    {user?.name || "Signed-in operator"}
                  </div>
                  <div className="mt-0.5 font-mono text-xs text-muted">
                    {user?.email}
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  {user?.totp_enabled && <Badge variant="up">2FA active</Badge>}
                  <Badge variant={getRoleMeta(user?.role).badge}>
                    {getRoleMeta(user?.role).label}
                  </Badge>
                </div>
              </SurfaceSection>
            </Surface>
          ) : (
            <Surface className="overflow-hidden">
              <SurfaceHeader
                icon={<Users className="h-4 w-4" strokeWidth={1.6} />}
                title="Team members"
                badge={
                  users.length > 0 ? (
                    <Badge variant="neutral">{users.length}</Badge>
                  ) : undefined
                }
                description="Admins manage workspace access. Members operate monitors and incidents. Viewers have read-only visibility."
                actions={
                  <Button
                    variant="primary"
                    size="xs"
                    onClick={() => openAddUserModal("member")}
                  >
                    <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
                    Add team member
                  </Button>
                }
              />

              {loading ? (
                <div className="p-5 space-y-3">
                  {Array.from({ length: 3 }).map((_, i) => (
                    <Skeleton key={i} className="h-12 w-full rounded-xl" />
                  ))}
                </div>
              ) : users.length === 0 ? (
                <div className="p-5">
                  <EmptyState
                    compact
                    icon={<Users className="h-5 w-5" strokeWidth={1.5} />}
                    title="No team members loaded"
                    description="Invite operators and assign Admin, Member, or Viewer permissions."
                    action={
                      <Button
                        variant="primary"
                        size="sm"
                        onClick={() => openAddUserModal("member")}
                      >
                        <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
                        Add team member
                      </Button>
                    }
                  />
                </div>
              ) : (
                <div className="divide-y divide-border">
                  {users.map((u) => {
                    const roleInfo = getRoleMeta(u.role);
                    const isSelf = u.id === user?.id;
                    return (
                      <div
                        key={u.id}
                        className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5"
                      >
                        <div className="flex items-center gap-3 min-w-0">
                          <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-border bg-subtle text-xs font-semibold uppercase text-ink">
                            {(u.name || u.email || "U").slice(0, 1)}
                          </div>
                          <div className="min-w-0">
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="text-[13.5px] font-medium text-ink truncate">
                                {u.name}
                              </span>
                              {isSelf && <Badge variant="neutral">You</Badge>}
                            </div>
                            <div className="mt-0.5 flex flex-wrap items-center gap-2 font-mono text-[11.5px] text-muted">
                              <span className="truncate">{u.email}</span>
                              {u.created_at && (
                                <>
                                  <span>·</span>
                                  <span>
                                    Joined {formatShortDate(u.created_at)}
                                  </span>
                                </>
                              )}
                            </div>
                          </div>
                        </div>

                        <div className="flex items-center gap-2 shrink-0">
                          {u.totp_enabled && (
                            <Badge variant="up">2FA</Badge>
                          )}
                          <Badge variant={roleInfo.badge}>
                            {roleInfo.label}
                          </Badge>
                          {!isSelf && (
                            <Button
                              variant="ghost"
                              size="icon"
                              className="h-7 w-7 text-muted hover:text-[var(--status-down)] hover:bg-[var(--status-down-soft)]"
                              onClick={() => setConfirmUserTarget(u)}
                              aria-label={`Remove ${u.email}`}
                            >
                              <Trash2
                                className="h-3.5 w-3.5"
                                strokeWidth={1.5}
                              />
                            </Button>
                          )}
                        </div>
                      </div>
                    );
                  })}
                </div>
              )}

              <div className="border-t border-border bg-subtle/40 px-5 py-2.5 text-[11.5px] text-muted">
                Roles are bound when an account is provisioned. To change an
                existing member&apos;s role, remove and re-create their account
                with the updated role.
              </div>
            </Surface>
          )}
        </div>
      )}

      {/* TAB 4: PROBES */}
      {activeTab === "probes" && (
        <div className="space-y-5 animate-panel-in">
          {createdProbeToken && (
            <Surface className="overflow-hidden border-[var(--status-up-border)] bg-[var(--status-up-soft)]/50 animate-panel-in">
              <div className="flex items-start justify-between gap-3 border-b border-[var(--status-up-border)] px-5 py-3.5">
                <div className="flex items-center gap-2.5 min-w-0">
                  <CheckCircle2
                    className="h-4 w-4 shrink-0 text-[var(--status-up)]"
                    strokeWidth={1.8}
                  />
                  <div>
                    <div className="text-[13.5px] font-semibold text-ink">
                      One-time probe token for {createdProbeToken.probe.name}
                    </div>
                    <p className="text-[12px] text-secondary">
                      Save this token now. For security, it cannot be retrieved
                      again after you leave this page.
                    </p>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => setCreatedProbeToken(null)}
                  aria-label="Dismiss probe token banner"
                  className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-secondary hover:bg-surface/80 hover:text-ink transition-colors cursor-pointer"
                >
                  <X className="h-4 w-4" strokeWidth={1.6} />
                </button>
              </div>

              <div className="p-5 space-y-4 bg-surface/80">
                <div className="space-y-1.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-medium text-ink">
                      Probe bearer token
                    </span>
                    <CopyButton
                      value={createdProbeToken.token}
                      label="Copy token"
                      size="xs"
                    />
                  </div>
                  <pre className="overflow-x-auto rounded-xl border border-border bg-subtle/60 px-3.5 py-2.5 font-mono text-xs text-ink break-all">
                    {createdProbeToken.token}
                  </pre>
                </div>

                <div className="space-y-1.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs font-medium text-ink">
                      Docker build & run command
                    </span>
                    <CopyButton
                      value={dockerRunSnippet}
                      label="Copy Docker command"
                      size="xs"
                    />
                  </div>
                  <pre className="overflow-x-auto rounded-xl border border-border bg-subtle/60 p-3.5 font-mono text-[11.5px] text-secondary leading-5">
                    {dockerRunSnippet}
                  </pre>
                  <p className="text-[11.5px] text-muted">
                    Ensure the target host can reach{" "}
                    <span className="font-mono text-secondary">
                      {controlPlaneURL}
                    </span>
                    . The probe agent polls outbound over HTTPS and requires no
                    inbound firewall ports or direct database access.
                  </p>
                </div>
              </div>
            </Surface>
          )}

          <Surface className="overflow-hidden">
            <SurfaceHeader
              icon={<Server className="h-4 w-4" strokeWidth={1.6} />}
              title="Region & private VPC probes"
              badge={
                probes.length > 0 ? (
                  <Badge variant={onlineProbeCount > 0 ? "up" : "neutral"}>
                    {onlineProbeCount}/{probes.length} online
                  </Badge>
                ) : undefined
              }
              description="Deploy lightweight probe agents across cloud regions or inside private VPC networks."
              actions={
                admin ? (
                  <Button
                    variant="primary"
                    size="xs"
                    onClick={() => setProbeModal(true)}
                  >
                    <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
                    New probe
                  </Button>
                ) : undefined
              }
            />

            {loading ? (
              <div className="p-5 space-y-3">
                {Array.from({ length: 2 }).map((_, i) => (
                  <Skeleton key={i} className="h-14 w-full rounded-xl" />
                ))}
              </div>
            ) : probes.length === 0 ? (
              <div className="p-5">
                <EmptyState
                  compact
                  icon={<Server className="h-5 w-5" strokeWidth={1.5} />}
                  title="No remote probes registered"
                  description="Generate a probe token to run synthetic checks from global cloud regions or isolated private VPCs."
                  action={
                    admin ? (
                      <Button
                        variant="primary"
                        size="sm"
                        onClick={() => setProbeModal(true)}
                      >
                        <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
                        Register probe node
                      </Button>
                    ) : undefined
                  }
                />
              </div>
            ) : (
              <div className="divide-y divide-border">
                {probes.map((p) => (
                  <div
                    key={p.id}
                    className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5"
                  >
                    <div className="space-y-1 min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-[13.5px] font-medium text-ink">
                          {p.name}
                        </span>
                        <span className="rounded-md border border-border bg-subtle px-2 py-0.5 font-mono text-[10.5px] text-secondary">
                          {p.region}
                        </span>
                        {p.is_private && (
                          <Badge variant="maintenance">
                            <Shield
                              className="h-2.5 w-2.5"
                              strokeWidth={1.7}
                            />
                            Private VPC
                          </Badge>
                        )}
                      </div>
                      <div className="font-mono text-[11.5px] text-muted">
                        v{p.version || "0.1.0"} · Last seen{" "}
                        {formatRelativeTime(p.last_seen_at)}
                      </div>
                    </div>

                    <div className="flex items-center gap-2.5 shrink-0">
                      <StatusPill
                        status={p.online ? "up" : "paused"}
                        label={p.online ? "Online" : "Offline"}
                        pulse={p.online}
                      />
                      {admin && (
                        <Button
                          variant="ghost"
                          size="icon"
                          className="h-7 w-7 text-muted hover:text-[var(--status-down)] hover:bg-[var(--status-down-soft)]"
                          onClick={() => setConfirmProbeTarget(p)}
                          aria-label={`Delete probe ${p.name}`}
                        >
                          <Trash2 className="h-3.5 w-3.5" strokeWidth={1.5} />
                        </Button>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </Surface>
        </div>
      )}

      {/* TAB 5: API KEYS */}
      {activeTab === "api-keys" && (
        <div className="space-y-5 animate-panel-in">
          {createdKeyToken && (
            <Surface className="overflow-hidden border-[var(--status-up-border)] bg-[var(--status-up-soft)]/50 animate-panel-in">
              <div className="flex items-start justify-between gap-3 border-b border-[var(--status-up-border)] px-5 py-3.5">
                <div className="flex items-center gap-2.5 min-w-0">
                  <CheckCircle2
                    className="h-4 w-4 shrink-0 text-[var(--status-up)]"
                    strokeWidth={1.8}
                  />
                  <div>
                    <div className="text-[13.5px] font-semibold text-ink">
                      API key created: {createdKeyToken.key.name}
                    </div>
                    <p className="text-[12px] text-secondary">
                      Copy this secret token now. You will not be able to view
                      it again once dismissed.
                    </p>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => setCreatedKeyToken(null)}
                  aria-label="Dismiss API key banner"
                  className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-secondary hover:bg-surface/80 hover:text-ink transition-colors cursor-pointer"
                >
                  <X className="h-4 w-4" strokeWidth={1.6} />
                </button>
              </div>

              <div className="p-5 space-y-2 bg-surface/80">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-xs font-medium text-ink">
                    Bearer secret token
                  </span>
                  <CopyButton
                    value={createdKeyToken.token}
                    label="Copy API key"
                    size="xs"
                  />
                </div>
                <pre className="overflow-x-auto rounded-xl border border-border bg-subtle/60 px-3.5 py-2.5 font-mono text-xs text-ink break-all">
                  {createdKeyToken.token}
                </pre>
              </div>
            </Surface>
          )}

          <Surface className="overflow-hidden">
            <SurfaceHeader
              icon={<KeyRound className="h-4 w-4" strokeWidth={1.6} />}
              title="API keys"
              badge={
                keys.length > 0 ? (
                  <Badge variant="neutral">{keys.length}</Badge>
                ) : undefined
              }
              description="Authenticate CI/CD YAML sync pipelines and automation scripts with Bearer tokens."
              actions={
                admin ? (
                  <Button
                    variant="primary"
                    size="xs"
                    onClick={() => setKeyModal(true)}
                  >
                    <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
                    Create key
                  </Button>
                ) : undefined
              }
            />

            {loading ? (
              <div className="p-5 space-y-3">
                {Array.from({ length: 2 }).map((_, i) => (
                  <Skeleton key={i} className="h-14 w-full rounded-xl" />
                ))}
              </div>
            ) : keys.length === 0 ? (
              <div className="p-5">
                <EmptyState
                  compact
                  icon={<KeyRound className="h-5 w-5" strokeWidth={1.5} />}
                  title="No API keys issued"
                  description="Create a scoped Bearer key to automate config-as-code deployments or query the REST API."
                  action={
                    admin ? (
                      <Button
                        variant="primary"
                        size="sm"
                        onClick={() => setKeyModal(true)}
                      >
                        <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
                        Create API key
                      </Button>
                    ) : undefined
                  }
                />
              </div>
            ) : (
              <div className="divide-y divide-border">
                {keys.map((k) => (
                  <div
                    key={k.id}
                    className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5"
                  >
                    <div className="space-y-1 min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-[13.5px] font-medium text-ink">
                          {k.name}
                        </span>
                        <span className="rounded-md border border-border bg-subtle px-2 py-0.5 font-mono text-[11px] text-secondary">
                          {k.prefix}••••••••
                        </span>
                      </div>
                      <div className="font-mono text-[11.5px] text-muted">
                        Last used {formatRelativeTime(k.last_used ?? null)}
                        {k.created_at
                          ? ` · Created ${formatShortDate(k.created_at)}`
                          : ""}
                      </div>
                    </div>

                    {admin && (
                      <Button
                        variant="ghost"
                        size="xs"
                        className="text-secondary hover:text-[var(--status-down)] hover:bg-[var(--status-down-soft)]"
                        onClick={() => setConfirmKeyTarget(k)}
                        aria-label={`Revoke API key ${k.name}`}
                      >
                        <Trash2 className="h-3.5 w-3.5" strokeWidth={1.5} />
                        Revoke
                      </Button>
                    )}
                  </div>
                ))}
              </div>
            )}
          </Surface>
        </div>
      )}

      {/* Register Probe Modal */}
      <Modal
        open={probeModal}
        onClose={() => setProbeModal(false)}
        title="Register probe node"
        description="Generate a one-time authentication token for a cloud region or private VPC probe agent."
      >
        <form onSubmit={handleCreateProbe} className="space-y-4">
          <Field label="Probe name" required>
            <Input
              placeholder="Frankfurt Edge 01"
              value={probeName}
              onChange={(e) => setProbeName(e.target.value)}
              autoFocus
            />
          </Field>
          <Field label="Region code" required hint="e.g. eu-central, us-east">
            <Input
              placeholder="eu-central"
              className="font-mono text-xs"
              value={probeRegion}
              onChange={(e) => setProbeRegion(e.target.value)}
            />
          </Field>
          <label className="flex items-center justify-between gap-3 rounded-xl border border-border bg-subtle/40 px-3.5 py-3 cursor-pointer">
            <div>
              <div className="text-[12.5px] font-medium text-ink">
                Private VPC probe
              </div>
              <div className="text-[11.5px] text-muted">
                Polls outbound to this control plane with zero inbound ports
              </div>
            </div>
            <Switch
              size="sm"
              checked={probePrivate}
              onCheckedChange={setProbePrivate}
              label="Private VPC probe"
            />
          </label>
          <div className="flex justify-end gap-2 pt-1">
            <Button
              variant="ghost"
              onClick={() => setProbeModal(false)}
              disabled={creatingProbe}
            >
              Cancel
            </Button>
            <Button type="submit" variant="primary" loading={creatingProbe}>
              Generate token
            </Button>
          </div>
        </form>
      </Modal>

      {/* Create API Key Modal */}
      <Modal
        open={keyModal}
        onClose={() => setKeyModal(false)}
        title="Create API key"
        description="Issue a Bearer token for CI/CD sync jobs or programmatic API calls."
      >
        <form onSubmit={handleCreateKey} className="space-y-4">
          <Field label="Key name" required>
            <Input
              placeholder="GitHub Actions YAML sync"
              value={keyName}
              onChange={(e) => setKeyName(e.target.value)}
              autoFocus
            />
          </Field>
          <div className="flex justify-end gap-2 pt-1">
            <Button
              variant="ghost"
              onClick={() => setKeyModal(false)}
              disabled={creatingKey}
            >
              Cancel
            </Button>
            <Button type="submit" variant="primary" loading={creatingKey}>
              Create key
            </Button>
          </div>
        </form>
      </Modal>

      {/* Add Team Member Modal */}
      <Modal
        open={userModal}
        onClose={() => setUserModal(false)}
        title="Add team member"
        description="Provision a workspace login and assign role-based permissions."
      >
        <form onSubmit={handleCreateUser} className="space-y-4">
          <Field label="Display name" required>
            <Input
              placeholder="Jordan Patel"
              value={userName}
              onChange={(e) => setUserName(e.target.value)}
              autoFocus
            />
          </Field>
          <Field label="Email address" required>
            <Input
              type="email"
              placeholder="jordan@company.com"
              value={userEmail}
              onChange={(e) => setUserEmail(e.target.value)}
            />
          </Field>
          <Field label="Temporary password" required hint="Min 8 characters">
            <Input
              type="password"
              autoComplete="new-password"
              placeholder="At least 8 characters"
              value={userPassword}
              onChange={(e) => setUserPassword(e.target.value)}
            />
          </Field>
          <div className="space-y-2">
            <span className="block text-[12px] font-medium text-ink leading-4">
              Workspace role
            </span>
            <SegmentedControl<RoleOption>
              ariaLabel="Workspace role"
              value={userRole}
              onChange={setUserRole}
              size="md"
              fullWidth
              options={[
                { id: "member", label: "Member" },
                { id: "viewer", label: "Viewer" },
                { id: "admin", label: "Admin" },
              ]}
            />
            <p className="text-[11.5px] text-secondary leading-4">
              {ROLE_META[userRole].summary}
            </p>
          </div>
          <div className="flex justify-end gap-2 pt-1">
            <Button
              variant="ghost"
              onClick={() => setUserModal(false)}
              disabled={creatingUser}
            >
              Cancel
            </Button>
            <Button type="submit" variant="primary" loading={creatingUser}>
              Add member
            </Button>
          </div>
        </form>
      </Modal>

      {/* Confirm Delete Probe */}
      <ConfirmDialog
        open={Boolean(confirmProbeTarget)}
        onClose={() => setConfirmProbeTarget(null)}
        onConfirm={handleConfirmDeleteProbe}
        title="Revoke probe node"
        description={
          confirmProbeTarget ? (
            <>
              Revoke credentials and remove{" "}
              <span className="font-semibold text-ink">
                {confirmProbeTarget.name}
              </span>{" "}
              (
              <span className="font-mono text-xs text-ink">
                {confirmProbeTarget.region}
              </span>
              )? Any running agent using its token will disconnect immediately.
            </>
          ) : undefined
        }
        confirmLabel="Revoke probe"
        variant="danger"
        loading={deletingProbe}
      />

      {/* Confirm Revoke API Key */}
      <ConfirmDialog
        open={Boolean(confirmKeyTarget)}
        onClose={() => setConfirmKeyTarget(null)}
        onConfirm={handleConfirmDeleteKey}
        title="Revoke API key"
        description={
          confirmKeyTarget ? (
            <>
              Permanently revoke{" "}
              <span className="font-semibold text-ink">
                {confirmKeyTarget.name}
              </span>{" "}
              (
              <span className="font-mono text-xs text-ink">
                {confirmKeyTarget.prefix}••••••••
              </span>
              )? Pipelines or scripts authenticating with this key will receive
              401 responses immediately.
            </>
          ) : undefined
        }
        confirmLabel="Revoke key"
        variant="danger"
        loading={deletingKey}
      />

      {/* Confirm Delete Team User */}
      <ConfirmDialog
        open={Boolean(confirmUserTarget)}
        onClose={() => setConfirmUserTarget(null)}
        onConfirm={handleConfirmDeleteUser}
        title="Remove team member"
        description={
          confirmUserTarget ? (
            <>
              Remove{" "}
              <span className="font-semibold text-ink">
                {confirmUserTarget.name}
              </span>{" "}
              (
              <span className="font-mono text-xs text-ink">
                {confirmUserTarget.email}
              </span>
              ) from this workspace? Their active sessions will be terminated
              immediately.
            </>
          ) : undefined
        }
        confirmLabel="Remove user"
        variant="danger"
        loading={deletingUser}
      />
    </div>
  );
}
