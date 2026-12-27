"use client";

import { useCallback, useEffect, useState } from "react";
import {
  KeyRound,
  Plus,
  Server,
  Shield,
  Trash2,
} from "lucide-react";
import { api } from "@/lib/api";
import { formatRelativeTime } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Field, Input } from "@/components/ui/input";
import { Switch } from "@/components/ui/switch";
import { CopyButton } from "@/components/ui/copy-button";
import { Modal } from "@/components/ui/modal";
import { StatusPill } from "@/components/ui/status-dot";
import { ThemeToggle } from "@/components/theme-toggle";
import { useToast } from "@/components/ui/toast";
import type { ApiKey, HealthResponse, ProbeNode } from "@/lib/types";

export default function SettingsPage() {
  const toast = useToast();

  const [probes, setProbes] = useState<ProbeNode[]>([]);
  const [keys, setKeys] = useState<ApiKey[]>([]);
  const [health, setHealth] = useState<HealthResponse | null>(null);
  const [loading, setLoading] = useState(true);

  // Probe creation
  const [probeModal, setProbeModal] = useState(false);
  const [probeName, setProbeName] = useState("");
  const [probeRegion, setProbeRegion] = useState("");
  const [probePrivate, setProbePrivate] = useState(false);
  const [creatingProbe, setCreatingProbe] = useState(false);
  const [createdProbeToken, setCreatedProbeToken] = useState<{
    probe: ProbeNode;
    token: string;
  } | null>(null);

  // API key creation
  const [keyModal, setKeyModal] = useState(false);
  const [keyName, setKeyName] = useState("");
  const [creatingKey, setCreatingKey] = useState(false);
  const [createdKeyToken, setCreatedKeyToken] = useState<{
    key: ApiKey;
    token: string;
  } | null>(null);

  const loadAll = useCallback(async () => {
    setLoading(true);
    try {
      const [p, k, h] = await Promise.all([
        api.listProbes().catch(() => ({ probes: [] as ProbeNode[] })),
        api.listApiKeys().catch(() => ({ keys: [] as ApiKey[] })),
        api.health().catch(() => null),
      ]);
      setProbes(p.probes ?? []);
      setKeys(k.keys ?? []);
      setHealth(h);
    } finally {
      setLoading(false);
    }
  }, []);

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

  const handleDeleteProbe = async (p: ProbeNode) => {
    if (!window.confirm(`Revoke probe "${p.name}"?`)) return;
    try {
      await api.deleteProbe(p.id);
      setProbes((prev) => prev.filter((item) => item.id !== p.id));
      toast.success("Probe removed", p.name);
    } catch (err) {
      toast.error(
        "Failed to delete probe",
        err instanceof Error ? err.message : undefined,
      );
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

  const handleDeleteKey = async (k: ApiKey) => {
    if (!window.confirm(`Revoke API key "${k.name}"?`)) return;
    try {
      await api.deleteApiKey(k.id);
      setKeys((prev) => prev.filter((item) => item.id !== k.id));
      toast.success("API key revoked", k.name);
    } catch (err) {
      toast.error(
        "Failed to revoke API key",
        err instanceof Error ? err.message : undefined,
      );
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

  return (
    <div className="space-y-8 max-w-4xl animate-fade-in">
      <div>
        <h1 className="text-xl font-semibold tracking-tight text-ink">
          Settings
        </h1>
        <p className="mt-0.5 text-[13px] text-secondary">
          Manage regional probe nodes, API keys, appearance, and instance health.
        </p>
      </div>

      {/* Probes & VPC Tokens */}
      <section className="rounded-xl border border-border bg-surface overflow-hidden">
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 border-b border-border px-5 py-4">
          <div className="flex items-start gap-2.5">
            <Server className="h-4 w-4 text-secondary mt-0.5" strokeWidth={1.6} />
            <div>
              <h2 className="text-sm font-semibold text-ink">
                Probes & private VPC tokens
              </h2>
              <p className="text-xs text-secondary mt-0.5">
                Deploy lightweight probe agents across cloud regions or inside private networks.
              </p>
            </div>
          </div>
          <Button
            variant="primary"
            size="xs"
            onClick={() => {
              setCreatedProbeToken(null);
              setProbeModal(true);
            }}
          >
            <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
            New probe
          </Button>
        </div>

        {loading ? (
          <div className="px-5 py-8 text-xs text-muted">Loading probes…</div>
        ) : probes.length === 0 ? (
          <div className="px-5 py-10 text-center text-xs text-muted">
            No remote probe nodes registered yet.
          </div>
        ) : (
          <div className="divide-y divide-border">
            {probes.map((p) => (
              <div
                key={p.id}
                className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5"
              >
                <div className="space-y-0.5 min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-[13px] font-medium text-ink">
                      {p.name}
                    </span>
                    <span className="rounded bg-subtle px-1.5 py-0.5 font-mono text-[10px] text-secondary">
                      {p.region}
                    </span>
                    {p.is_private && (
                      <Badge variant="maintenance">
                        <Shield className="h-2.5 w-2.5" strokeWidth={1.7} />
                        VPC
                      </Badge>
                    )}
                  </div>
                  <div className="font-mono text-[11px] text-muted">
                    v{p.version || "—"} · Last seen{" "}
                    {formatRelativeTime(p.last_seen_at)}
                  </div>
                </div>
                <div className="flex items-center gap-2.5">
                  <StatusPill
                    status={p.online ? "up" : "paused"}
                    label={p.online ? "Online" : "Offline"}
                    pulse={p.online}
                  />
                  <Button
                    variant="ghost"
                    size="icon"
                    className="h-7 w-7 hover:text-[var(--status-down)]"
                    onClick={() => handleDeleteProbe(p)}
                    aria-label="Delete probe"
                  >
                    <Trash2 className="h-3.5 w-3.5" strokeWidth={1.5} />
                  </Button>
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      {/* API Keys */}
      <section className="rounded-xl border border-border bg-surface overflow-hidden">
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 border-b border-border px-5 py-4">
          <div className="flex items-start gap-2.5">
            <KeyRound
              className="h-4 w-4 text-secondary mt-0.5"
              strokeWidth={1.6}
            />
            <div>
              <h2 className="text-sm font-semibold text-ink">API keys</h2>
              <p className="text-xs text-secondary mt-0.5">
                Authenticate CI/CD sync scripts and automation using Bearer tokens.
              </p>
            </div>
          </div>
          <Button
            variant="primary"
            size="xs"
            onClick={() => {
              setCreatedKeyToken(null);
              setKeyModal(true);
            }}
          >
            <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
            Create key
          </Button>
        </div>

        {loading ? (
          <div className="px-5 py-8 text-xs text-muted">Loading keys…</div>
        ) : keys.length === 0 ? (
          <div className="px-5 py-10 text-center text-xs text-muted">
            No API keys issued yet.
          </div>
        ) : (
          <div className="divide-y divide-border">
            {keys.map((k) => (
              <div
                key={k.id}
                className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5"
              >
                <div>
                  <div className="text-[13px] font-medium text-ink">
                    {k.name}
                  </div>
                  <div className="mt-0.5 flex items-center gap-2 font-mono text-[11px] text-muted">
                    <span>{k.prefix}••••••••</span>
                    <span>·</span>
                    <span>
                      Last used {formatRelativeTime(k.last_used ?? null)}
                    </span>
                  </div>
                </div>
                <Button
                  variant="ghost"
                  size="icon"
                  className="h-7 w-7 hover:text-[var(--status-down)]"
                  onClick={() => handleDeleteKey(k)}
                  aria-label="Revoke API key"
                >
                  <Trash2 className="h-3.5 w-3.5" strokeWidth={1.5} />
                </Button>
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Appearance & Instance info */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        <section className="rounded-xl border border-border bg-surface p-5 space-y-3">
          <div>
            <h2 className="text-sm font-semibold text-ink">Appearance</h2>
            <p className="text-xs text-secondary mt-0.5">
              Choose your dashboard color scheme.
            </p>
          </div>
          <ThemeToggle variant="segmented" />
        </section>

        <section className="rounded-xl border border-border bg-surface p-5 space-y-3">
          <h2 className="text-sm font-semibold text-ink">Instance info</h2>
          <dl className="grid grid-cols-2 gap-2.5 text-xs">
            <div>
              <dt className="text-muted">Status</dt>
              <dd className="mt-0.5 font-mono text-ink">
                {health?.status ?? "unreachable"}
              </dd>
            </div>
            <div>
              <dt className="text-muted">Version</dt>
              <dd className="mt-0.5 font-mono text-ink">
                {health?.version ?? "—"}
              </dd>
            </div>
            <div>
              <dt className="text-muted">Queue driver</dt>
              <dd className="mt-0.5 font-mono text-ink">
                {health?.queue ?? "—"}
              </dd>
            </div>
            <div>
              <dt className="text-muted">Role</dt>
              <dd className="mt-0.5 font-mono text-ink">
                {health?.role ?? "—"}
              </dd>
            </div>
          </dl>
        </section>
      </div>

      {/* Probe Modal */}
      <Modal
        open={probeModal}
        onClose={() => setProbeModal(false)}
        title={createdProbeToken ? "Probe token created" : "Register probe node"}
        description={
          createdProbeToken
            ? "Save this token now — it will only be shown once."
            : "Generate credentials for a global or private VPC probe."
        }
        className="max-w-lg"
      >
        {createdProbeToken ? (
          <div className="space-y-4">
            <div className="space-y-1.5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-medium text-ink">Probe token</span>
                <CopyButton value={createdProbeToken.token} label="Copy token" />
              </div>
              <pre className="overflow-x-auto rounded-lg border border-border bg-canvas px-3 py-2 font-mono text-xs text-ink break-all">
                {createdProbeToken.token}
              </pre>
            </div>
            <div className="space-y-1.5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-medium text-ink">
                  Docker run command
                </span>
                <CopyButton value={dockerRunSnippet} label="Copy command" />
              </div>
              <pre className="overflow-x-auto rounded-lg border border-border bg-canvas p-3 font-mono text-[11px] text-secondary leading-5">
                {dockerRunSnippet}
              </pre>
              <p className="text-[11px] text-muted">
                Use a URL the VPC host can reach. The agent polls this control plane over HTTPS and{" "}
                needs no inbound ports or database access.
              </p>
            </div>
            <div className="flex justify-end">
              <Button variant="primary" size="sm" onClick={() => setProbeModal(false)}>
                Done
              </Button>
            </div>
          </div>
        ) : (
          <form onSubmit={handleCreateProbe} className="space-y-4">
            <Field label="Probe name" required>
              <Input
                placeholder="Frankfurt Edge 01"
                value={probeName}
                onChange={(e) => setProbeName(e.target.value)}
                autoFocus
              />
            </Field>
            <Field label="Region code" required hint="e.g. eu-central">
              <Input
                placeholder="eu-central"
                className="font-mono text-xs"
                value={probeRegion}
                onChange={(e) => setProbeRegion(e.target.value)}
              />
            </Field>
            <label className="flex items-center justify-between rounded-lg border border-border bg-canvas/50 px-3.5 py-2.5 cursor-pointer">
              <div>
                <div className="text-xs font-medium text-ink">Private VPC probe</div>
                <div className="text-[11px] text-muted">
                  Only connects outbound to control plane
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
              <Button variant="ghost" onClick={() => setProbeModal(false)}>
                Cancel
              </Button>
              <Button type="submit" variant="primary" loading={creatingProbe}>
                Generate token
              </Button>
            </div>
          </form>
        )}
      </Modal>

      {/* API Key Modal */}
      <Modal
        open={keyModal}
        onClose={() => setKeyModal(false)}
        title={createdKeyToken ? "API key created" : "Create API key"}
        description={
          createdKeyToken
            ? "Copy this key now — you will not be able to see it again."
            : "Issue a Bearer token for programmatic access to Upzo."
        }
      >
        {createdKeyToken ? (
          <div className="space-y-4">
            <div className="space-y-1.5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-medium text-ink">Secret token</span>
                <CopyButton value={createdKeyToken.token} label="Copy key" />
              </div>
              <pre className="overflow-x-auto rounded-lg border border-border bg-canvas px-3 py-2 font-mono text-xs text-ink break-all">
                {createdKeyToken.token}
              </pre>
            </div>
            <div className="flex justify-end">
              <Button variant="primary" size="sm" onClick={() => setKeyModal(false)}>
                Done
              </Button>
            </div>
          </div>
        ) : (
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
              <Button variant="ghost" onClick={() => setKeyModal(false)}>
                Cancel
              </Button>
              <Button type="submit" variant="primary" loading={creatingKey}>
                Create key
              </Button>
            </div>
          </form>
        )}
      </Modal>
    </div>
  );
}
