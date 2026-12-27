"use client";

import { useCallback, useEffect, useState } from "react";
import {
  AlertTriangle,
  CheckCircle2,
  Download,
  RefreshCw,
  Upload,
} from "lucide-react";
import { api } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { CopyButton } from "@/components/ui/copy-button";
import { ErrorState } from "@/components/ui/error-state";
import { useToast } from "@/components/ui/toast";
import type { ConfigSyncResult } from "@/lib/types";

export default function ConfigPage() {
  const toast = useToast();
  const [yaml, setYaml] = useState("");
  const [loading, setLoading] = useState(true);
  const [syncing, setSyncing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [result, setResult] = useState<ConfigSyncResult | null>(null);

  const loadCurrent = useCallback(async () => {
    setLoading(true);
    setResult(null);
    try {
      const text = await api.exportYaml();
      setYaml(typeof text === "string" ? text : "");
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
      toast.success(
        "Configuration synced",
        `${res.monitors_synced} monitors · ${res.status_pages_synced} status pages`,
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

  return (
    <div className="space-y-5 animate-fade-in">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight text-ink">
            Config-as-Code
          </h1>
          <p className="mt-0.5 text-[13px] text-secondary">
            Two-way YAML sync for monitors, redacted channels, and status pages.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={loadCurrent}
            loading={loading}
          >
            <RefreshCw className="h-3.5 w-3.5" strokeWidth={1.6} />
            Load current
          </Button>
          <Button
            variant="outline"
            size="sm"
            onClick={handleDownload}
            disabled={!yaml}
          >
            <Download className="h-3.5 w-3.5" strokeWidth={1.6} />
            Download upzo.yaml
          </Button>
          <Button
            variant="primary"
            size="sm"
            onClick={handleSync}
            loading={syncing}
          >
            <Upload className="h-3.5 w-3.5" strokeWidth={1.6} />
            Validate & sync
          </Button>
        </div>
      </div>

      {error && <ErrorState title="Sync error" message={error} onRetry={loadCurrent} />}

      {result && (
        <div className="rounded-xl border border-[var(--status-up-border)] bg-[var(--status-up-soft)] px-4 py-3.5 space-y-2">
          <div className="flex items-center gap-2 text-sm font-medium text-ink">
            <CheckCircle2
              className="h-4 w-4 text-[var(--status-up)] shrink-0"
              strokeWidth={1.7}
            />
            Synced{" "}
            <span className="font-mono">{result.monitors_synced}</span>{" "}
            monitor{result.monitors_synced === 1 ? "" : "s"} and{" "}
            <span className="font-mono">{result.status_pages_synced}</span>{" "}
            status page{result.status_pages_synced === 1 ? "" : "s"}.
          </div>
          {result.warnings?.length > 0 && (
            <div className="space-y-1 border-t border-[var(--status-up-border)] pt-2">
              {result.warnings.map((w, i) => (
                <div
                  key={i}
                  className="flex items-start gap-2 text-xs text-[var(--status-degraded)]"
                >
                  <AlertTriangle className="h-3.5 w-3.5 shrink-0 mt-0.5" />
                  <span>{w}</span>
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      <div className="rounded-xl border border-border bg-surface overflow-hidden">
        <div className="flex items-center justify-between border-b border-border bg-canvas/50 px-4 py-2.5">
          <div className="flex items-center gap-2 font-mono text-xs text-secondary">
            <span>upzo.yaml</span>
            <span className="text-muted">·</span>
            <span className="text-muted">
              {yaml.split("\n").length} lines
            </span>
          </div>
          <CopyButton value={yaml} label="Copy YAML" variant="ghost" />
        </div>
        <textarea
          value={yaml}
          onChange={(e) => setYaml(e.target.value)}
          spellCheck={false}
          aria-label="YAML configuration editor"
          placeholder={
            loading
              ? "Loading current configuration…"
              : "monitors:\n  - name: Production API\n    slug: production-api\n    type: http\n    target: https://api.example.com/health\n"
          }
          className="w-full min-h-[520px] resize-y bg-surface p-4 font-mono text-[12.5px] leading-6 text-ink placeholder:text-muted focus:outline-none"
        />
      </div>
    </div>
  );
}
