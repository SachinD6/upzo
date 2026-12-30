"use client";

import { Suspense, useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import {
  ArrowUpRight,
  Globe,
  Layers,
  Lock,
  Pencil,
  Plus,
  RefreshCw,
  Trash2,
} from "lucide-react";
import { api } from "@/lib/api";
import { cn } from "@/lib/utils";
import { PageHeader } from "@/components/ui/page-header";
import { Surface } from "@/components/ui/surface";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import { EmptyState } from "@/components/ui/empty-state";
import { ErrorState } from "@/components/ui/error-state";
import { StatusPageDrawer } from "@/components/status-pages/status-page-drawer";
import { useToast } from "@/components/ui/toast";
import { useAuth } from "@/components/providers";
import { canMutate } from "@/lib/roles";
import type { StatusPage } from "@/lib/types";

function StatusPagesAdminPageContent() {
  const searchParams = useSearchParams();
  const toast = useToast();
  const { user } = useAuth();
  const writable = canMutate(user?.role);

  const [pages, setPages] = useState<StatusPage[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [editing, setEditing] = useState<StatusPage | null>(null);
  const [confirmTarget, setConfirmTarget] = useState<StatusPage | null>(null);
  const [deleting, setDeleting] = useState(false);

  useEffect(() => {
    if (writable && searchParams.get("new") === "1") {
      setEditing(null);
      setDrawerOpen(true);
    }
  }, [searchParams, writable]);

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

  const handleConfirmDelete = async () => {
    if (!confirmTarget) return;
    setDeleting(true);
    try {
      await api.deleteStatusPage(confirmTarget.id);
      setPages((prev) => prev.filter((item) => item.id !== confirmTarget.id));
      toast.success("Status page deleted", confirmTarget.title);
      setConfirmTarget(null);
    } catch (err) {
      toast.error(
        "Delete failed",
        err instanceof Error ? err.message : undefined,
      );
    } finally {
      setDeleting(false);
    }
  };

  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader
        title="Status Pages"
        badge={
          !loading && pages.length > 0 ? (
            <Badge variant="neutral">{pages.length}</Badge>
          ) : undefined
        }
        description="Publish edge-cached status pages with 90-day uptime history, incident timelines, and subscriber alerts."
        actions={
          <>
            <Button
              variant="outline"
              size="sm"
              onClick={load}
              disabled={loading}
            >
              <RefreshCw
                className={cn("h-3.5 w-3.5", loading && "animate-spin")}
                strokeWidth={1.6}
              />
              Refresh
            </Button>
            {writable && (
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
            )}
          </>
        }
      />

      {error && <ErrorState message={error} onRetry={load} />}

      {loading ? (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          {Array.from({ length: 2 }).map((_, idx) => (
            <Surface key={idx} padding="lg" className="space-y-4">
              <div className="flex items-center justify-between gap-3">
                <div className="flex items-center gap-2.5">
                  <Skeleton className="h-3.5 w-3.5 rounded-full" />
                  <Skeleton className="h-5 w-40" />
                </div>
                <Skeleton className="h-5 w-20 rounded-full" />
              </div>
              <Skeleton className="h-4 w-3/4" />
              <div className="flex gap-2 pt-1">
                <Skeleton className="h-6 w-28 rounded-lg" />
                <Skeleton className="h-6 w-32 rounded-lg" />
              </div>
              <div className="flex items-center justify-between border-t border-border pt-4">
                <Skeleton className="h-7 w-32 rounded-lg" />
                <Skeleton className="h-7 w-24 rounded-lg" />
              </div>
            </Surface>
          ))}
        </div>
      ) : pages.length === 0 ? (
        <EmptyState
          icon={<Globe className="h-5 w-5" strokeWidth={1.5} />}
          title="No status pages yet"
          description="Create a status page to share real-time availability, active incident updates, and RSS feeds with your customers."
          action={
            writable ? (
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
            ) : undefined
          }
        />
      ) : (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          {pages.map((p) => {
            const groupCount = p.groups?.length ?? 0;
            const monitorCount = (p.groups ?? []).reduce(
              (sum, g) => sum + (g.items?.length ?? 0),
              0,
            );
            const accent = p.accent_color || "#0D9488";

            return (
              <Surface
                key={p.id}
                as="article"
                interactive
                padding="lg"
                className="flex flex-col justify-between gap-5"
              >
                <div className="space-y-3.5">
                  <div className="flex items-start justify-between gap-3">
                    <div className="flex items-center gap-2.5 min-w-0">
                      <span
                        aria-hidden="true"
                        className="h-3 w-3 shrink-0 rounded-full ring-2 ring-border"
                        style={{ backgroundColor: accent }}
                      />
                      <h2 className="text-[15px] font-semibold tracking-[-0.015em] text-ink truncate">
                        {p.title}
                      </h2>
                    </div>

                    {!p.is_public ? (
                      <Badge variant="paused" dot>
                        Private
                      </Badge>
                    ) : p.has_password ? (
                      <Badge variant="degraded">
                        <Lock className="h-2.5 w-2.5" strokeWidth={1.8} />
                        Password protected
                      </Badge>
                    ) : (
                      <Badge variant="up" dot>
                        Public
                      </Badge>
                    )}
                  </div>

                  {p.description && (
                    <p className="text-[13px] text-secondary line-clamp-2 leading-5">
                      {p.description}
                    </p>
                  )}

                  <div className="flex flex-wrap items-center gap-2">
                    <span className="inline-flex items-center rounded-lg border border-border bg-subtle/70 px-2.5 py-1 font-mono text-[11.5px] text-ink">
                      /status/{p.slug}
                    </span>
                    {p.custom_domain && (
                      <span className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--status-up-border)] bg-[var(--status-up-soft)] px-2.5 py-1 font-mono text-[11.5px] text-[var(--status-up)]">
                        <Globe className="h-3 w-3 shrink-0" strokeWidth={1.7} />
                        {p.custom_domain}
                      </span>
                    )}
                  </div>

                  <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[12px] text-secondary">
                    <span className="inline-flex items-center gap-1.5">
                      <Layers
                        className="h-3.5 w-3.5 text-muted"
                        strokeWidth={1.6}
                      />
                      <span className="font-mono font-medium text-ink tabular-nums">
                        {groupCount}
                      </span>{" "}
                      {groupCount === 1 ? "group" : "groups"}
                    </span>
                    <span aria-hidden="true" className="text-border-strong">
                      /
                    </span>
                    <span>
                      <span className="font-mono font-medium text-ink tabular-nums">
                        {monitorCount}
                      </span>{" "}
                      {monitorCount === 1 ? "monitor" : "monitors"}
                    </span>
                    {p.theme && (
                      <>
                        <span aria-hidden="true" className="text-border-strong">
                          /
                        </span>
                        <span className="capitalize text-muted">
                          {p.theme} theme
                        </span>
                      </>
                    )}
                  </div>
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border pt-4">
                  <Link
                    href={`/status/${p.slug}`}
                    target="_blank"
                    rel="noreferrer"
                  >
                    <Button variant="outline" size="xs">
                      Open public page
                      <ArrowUpRight className="h-3 w-3" strokeWidth={1.7} />
                    </Button>
                  </Link>

                  {writable && (
                    <div className="flex items-center gap-1">
                      <Button
                        variant="ghost"
                        size="xs"
                        aria-label={`Edit ${p.title}`}
                        onClick={() => {
                          setEditing(p);
                          setDrawerOpen(true);
                        }}
                      >
                        <Pencil className="h-3.5 w-3.5" strokeWidth={1.6} />
                        Edit
                      </Button>
                      <Button
                        variant="ghost"
                        size="xs"
                        aria-label={`Delete ${p.title}`}
                        className="text-secondary hover:text-[var(--status-down)] hover:bg-[var(--status-down-soft)]"
                        onClick={() => setConfirmTarget(p)}
                      >
                        <Trash2 className="h-3.5 w-3.5" strokeWidth={1.6} />
                        Delete
                      </Button>
                    </div>
                  )}
                </div>
              </Surface>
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

      <ConfirmDialog
        open={Boolean(confirmTarget)}
        onClose={() => setConfirmTarget(null)}
        onConfirm={handleConfirmDelete}
        title="Delete status page"
        description={
          confirmTarget ? (
            <>
              Permanently delete{" "}
              <span className="font-semibold text-ink">
                {confirmTarget.title}
              </span>{" "}
              (
              <span className="font-mono text-xs text-ink">
                /status/{confirmTarget.slug}
              </span>
              )? Public links, custom domain routing, and subscriber feeds will
              stop serving immediately.
            </>
          ) : undefined
        }
        confirmLabel="Delete status page"
        variant="danger"
        loading={deleting}
      />
    </div>
  );
}

export default function StatusPagesAdminPage() {
  return (
    <Suspense
      fallback={
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          {Array.from({ length: 2 }).map((_, idx) => (
            <Surface key={idx} padding="lg" className="space-y-4">
              <div className="flex items-center justify-between gap-3">
                <div className="flex items-center gap-2.5">
                  <Skeleton className="h-3.5 w-3.5 rounded-full" />
                  <Skeleton className="h-5 w-40" />
                </div>
                <Skeleton className="h-5 w-20 rounded-full" />
              </div>
              <Skeleton className="h-4 w-3/4" />
            </Surface>
          ))}
        </div>
      }
    >
      <StatusPagesAdminPageContent />
    </Suspense>
  );
}
