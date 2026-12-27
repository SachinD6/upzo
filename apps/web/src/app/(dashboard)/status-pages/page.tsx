"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import {
  ArrowUpRight,
  Globe,
  Pencil,
  Plus,
  Trash2,
} from "lucide-react";
import { api } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { TableRowsSkeleton } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty-state";
import { ErrorState } from "@/components/ui/error-state";
import { StatusPageDrawer } from "@/components/status-pages/status-page-drawer";
import { useToast } from "@/components/ui/toast";
import type { StatusPage } from "@/lib/types";

export default function StatusPagesAdminPage() {
  const toast = useToast();
  const [pages, setPages] = useState<StatusPage[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editing, setEditing] = useState<StatusPage | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listStatusPages();
      setPages(res.pages ?? []);
      setError(null);
    } catch (err) {
      setError(
        err instanceof Error ? err.message : "Failed to load status pages.",
      );
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const handleDelete = async (p: StatusPage) => {
    if (!window.confirm(`Delete status page "${p.title}"?`)) return;
    setDeletingId(p.id);
    try {
      await api.deleteStatusPage(p.id);
      setPages((prev) => prev.filter((item) => item.id !== p.id));
      toast.success("Status page deleted", p.title);
    } catch (err) {
      toast.error(
        "Delete failed",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setDeletingId(null);
    }
  };

  return (
    <div className="space-y-5 animate-fade-in">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold tracking-tight text-ink">
            Status Pages
          </h1>
          <p className="mt-0.5 text-[13px] text-secondary">
            Publish edge-cached, trustworthy status pages with 90-day uptime bars and subscriptions.
          </p>
        </div>
        <Button
          variant="primary"
          size="sm"
          onClick={() => {
            setEditing(null);
            setDrawerOpen(true);
          }}
        >
          <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
          New status page
        </Button>
      </div>

      {error && <ErrorState message={error} onRetry={load} />}

      {loading ? (
        <TableRowsSkeleton rows={3} />
      ) : pages.length === 0 ? (
        <EmptyState
          icon={<Globe className="h-5 w-5" strokeWidth={1.5} />}
          title="No status pages yet"
          description="Create a public status page to share real-time availability, incident timelines, and RSS updates with customers."
          action={
            <Button
              variant="primary"
              size="sm"
              onClick={() => {
                setEditing(null);
                setDrawerOpen(true);
              }}
            >
              <Plus className="h-3.5 w-3.5" strokeWidth={1.8} />
              Create status page
            </Button>
          }
        />
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {pages.map((p) => {
            const monitorCount = (p.groups ?? []).reduce(
              (sum, g) => sum + (g.items?.length ?? 0),
              0,
            );
            return (
              <div
                key={p.id}
                className="flex flex-col justify-between rounded-xl border border-border bg-surface p-5 gap-4"
              >
                <div className="space-y-2">
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex items-center gap-2.5 min-w-0">
                      <span
                        className="h-3 w-3 rounded-full shrink-0 border border-border"
                        style={{ backgroundColor: p.accent_color || "#0D9488" }}
                      />
                      <h3 className="text-sm font-semibold text-ink truncate">
                        {p.title}
                      </h3>
                    </div>
                    <Badge variant={p.is_public ? "up" : "paused"}>
                      {p.is_public ? "Public" : "Private"}
                    </Badge>
                  </div>
                  {p.description && (
                    <p className="text-xs text-secondary line-clamp-2 leading-5">
                      {p.description}
                    </p>
                  )}
                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1 font-mono text-[11px] text-muted pt-1">
                    <span>/status/{p.slug}</span>
                    {p.custom_domain && <span>· {p.custom_domain}</span>}
                    <span>
                      · {p.groups?.length ?? 0} groups, {monitorCount} monitors
                    </span>
                  </div>
                </div>

                <div className="flex items-center justify-between gap-2 border-t border-border pt-3.5">
                  <Link
                    href={`/status/${p.slug}`}
                    target="_blank"
                    rel="noreferrer"
                  >
                    <Button variant="outline" size="xs">
                      Open public page
                      <ArrowUpRight className="h-3 w-3" strokeWidth={1.6} />
                    </Button>
                  </Link>
                  <div className="flex items-center gap-1">
                    <Button
                      variant="ghost"
                      size="icon"
                      className="h-7 w-7"
                      aria-label="Edit status page"
                      onClick={() => {
                        setEditing(p);
                        setDrawerOpen(true);
                      }}
                    >
                      <Pencil className="h-3.5 w-3.5" strokeWidth={1.5} />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon"
                      className="h-7 w-7 hover:text-[var(--status-down)]"
                      loading={deletingId === p.id}
                      aria-label="Delete status page"
                      onClick={() => handleDelete(p)}
                    >
                      <Trash2 className="h-3.5 w-3.5" strokeWidth={1.5} />
                    </Button>
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      )}

      <StatusPageDrawer
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        page={editing}
        onSaved={() => load()}
      />
    </div>
  );
}
