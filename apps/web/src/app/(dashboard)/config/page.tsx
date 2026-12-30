"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import {
  AlertTriangle,
  CheckCircle2,
  Download,
  FileCode2,
  RefreshCw,
  Upload,
} from "lucide-react";
import { api } from "@/lib/api";
import { PageHeader } from "@/components/ui/page-header";
import { Surface, SurfaceHeader } from "@/components/ui/surface";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { CopyButton } from "@/components/ui/copy-button";
import { ErrorState } from "@/components/ui/error-state";
import { useToast } from "@/components/ui/toast";
import { useAuth } from "@/components/providers";
import { canMutate } from "@/lib/roles";
import type { ConfigSyncResult } from "@/lib/types";

export default function ConfigPage() {
  const toast = useToast();
  const { user } = useAuth();
  const writable = canMutate(user?.role);

  const [yaml, setYaml] = useState("");
  const [savedYaml, setSavedYaml] = useState("");
  const [loading, setLoading] = useState(true);
  const [syncing, setSyncing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<ConfigSyncResult | null>(null);

  const loadCurrent = useCallback(async () => {
    setLoading(true);
    setResult(null);
    try {
      const text = await api.exportYaml();
      const normalized = typeof text === "string" ? text : "";
      setYaml(normalized);
      setSavedYaml(normalized);
      setError(null);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to export YAML config.",
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadCurrent();
  }, [loadCurrent]);

  const handleSync = async () => {
    if (!yaml.trim()) {
      setError("YAML configuration cannot be empty.");
      return;
    }
    setSyncing(true);
    setError(null);
    setResult(null);
    try {
      const res = await api.importYaml(yaml);
      setResult(res);
      setSavedYaml(yaml);
      toast.success(
        "Configuration synced",
        `${res.monitors_synced} monitors, ${res.status_pages_synced} status pages`,
      );
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "YAML validation or sync failed.",
      );
    } finally {
      setSyncing(false);
    }
  };

  const handleDownload = () => {
    const blob = new Blob([yaml], { type: "text/yaml;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = "upzo.yaml";
    a.click();
    URL.revokeObjectURL(url);
  };

  const lineCount = useMemo(
    () => (yaml ? yaml.split("\n").length : 0),
    [yaml],
  );
  const isDirty = !loading && yaml !== savedYaml;

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader
        title="Config-as-Code"
        badge={
          !writable ? (
            <Badge variant="paused">Read-only</Badge>
          ) : isDirty ? (
            <Badge variant="degraded" dot>
              Unsaved edits
            </Badge>
          ) : (
            <Badge variant="neutral">YAML v1</Badge>
          )
        }
        description="Declarative two-way YAML configuration for monitors, redacted notification channels, and status pages."
      />

      {error && (
        <ErrorState
          title="Configuration sync error"
          message={error}
          onRetry={loadCurrent}
        />
      )}

      {result && (
        <Surface className="overflow-hidden border-[var(--status-up-border)] bg-[var(--status-up-soft)]/55 animate-panel-in">
          <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-4">
            <div className="flex items-center gap-3 min-w-0">
              <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-[var(--status-up-border)] bg-surface text-[var(--status-up)] shadow-[var(--shadow-xs)]">
                <CheckCircle2 className="h-4 w-4" strokeWidth={1.75} />
              </span>
              <div className="min-w-0">
                <div className="text-[13.5px] font-semibold text-ink leading-5">
                  Configuration validated and applied
                </div>
                <p className="text-[12px] text-secondary leading-4">
                  Synced{" "}
                  <span className="font-mono font-medium text-ink tabular-nums">
                    {result.monitors_synced}
                  </span>{" "}
                  {result.monitors_synced === 1 ? "monitor" : "monitors"} and{" "}
                  <span className="font-mono font-medium text-ink tabular-nums">
                    {result.status_pages_synced}
                  </span>{" "}
                  {result.status_pages_synced === 1
                    ? "status page"
                    : "status pages"}{" "}
                  with the control plane.
                </p>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2 shrink-0">
              <Badge variant="up">
                <span className="font-mono font-semibold tabular-nums">
                  {result.monitors_synced}
                </span>
                {result.monitors_synced === 1 ? "monitor" : "monitors"}
              </Badge>
              <Badge variant="up">
                <span className="font-mono font-semibold tabular-nums">
                  {result.status_pages_synced}
                </span>
                {result.status_pages_synced === 1
                  ? "status page"
                  : "status pages"}
              </Badge>
            </div>
          </div>

          {(result.warnings?.length ?? 0) > 0 && (
            <div className="border-t border-[var(--status-up-border)] bg-surface/80 px-5 py-3.5 space-y-2">
              <div className="text-[11px] font-semibold uppercase tracking-wider text-[var(--status-degraded)]">
                Warnings ({result.warnings.length})
              </div>
              <ul className="space-y-1.5">
                {result.warnings.map((w, i) => (
                  <li
                    key={i}
                    className="flex items-start gap-2 text-[12.5px] text-secondary leading-5"
                  >
                    <AlertTriangle
                      className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[var(--status-degraded)]"
                      strokeWidth={1.7}
                    />
                    <span>{w}</span>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </Surface>
      )}

      <Surface className="overflow-hidden">
        <SurfaceHeader
          icon={<FileCode2 className="h-4 w-4" strokeWidth={1.6} />}
          title={<span className="font-mono text-[13.5px]">upzo.yaml</span>}
          badge={
            <Badge variant="neutral">
              <span className="font-mono tabular-nums">{lineCount}</span>{" "}
              {lineCount === 1 ? "line" : "lines"}
            </Badge>
          }
          description="Live declarative export. Edit resources below and sync to update your workspace."
          actions={
            <>
              <Button
                variant="outline"
                size="xs"
                onClick={loadCurrent}
                loading={loading}
              >
                <RefreshCw className="h-3.5 w-3.5" strokeWidth={1.6} />
                Reload
              </Button>
              <CopyButton
                value={yaml}
                label="Copy"
                size="xs"
                variant="outline"
              />
              <Button
                variant="outline"
                size="xs"
                onClick={handleDownload}
                disabled={!yaml}
              >
                <Download className="h-3.5 w-3.5" strokeWidth={1.6} />
                Download upzo.yaml
              </Button>
              {writable && (
                <Button
                  variant="primary"
                  size="xs"
                  onClick={handleSync}
                  loading={syncing}
                  disabled={loading || !yaml.trim()}
                >
                  <Upload className="h-3.5 w-3.5" strokeWidth={1.7} />
                  Validate & sync
                </Button>
              )}
            </>
          }
        />

        <textarea
          value={yaml}
          onChange={(e) => setYaml(e.target.value)}
          readOnly={!writable}
          spellCheck={false}
          aria-label="YAML configuration editor"
          placeholder={
            loading
              ? "Loading current configuration..."
              : "monitors:\n  - name: Production API\n    slug: production-api\n    type: http\n    target: https://api.example.com/health\n"
          }
          className="block w-full min-h-[520px] resize-y bg-subtle/20 px-5 py-4 font-mono text-[12.5px] leading-6 text-ink placeholder:text-muted focus:bg-surface focus:outline-none transition-colors"
        />

        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border bg-subtle/40 px-5 py-2.5 text-[11.5px] text-muted">
          <span>
            Supported blocks:{" "}
            <code className="font-mono text-secondary">monitors</code>,{" "}
            <code className="font-mono text-secondary">channels</code>,{" "}
            <code className="font-mono text-secondary">status_pages</code>
          </span>
          <span className="font-mono tabular-nums">
            {yaml.length.toLocaleString("en-US")} chars · UTF-8
          </span>
        </div>
      </Surface>
    </div>
  );
}
