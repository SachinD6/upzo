"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  Activity,
  AlertTriangle,
  Bell,
  CalendarClock,
  ChevronLeft,
  ChevronRight,
  FileCode2,
  Globe,
  LayoutDashboard,
  LogOut,
  Menu,
  PanelLeftOpen,
  Plus,
  Search,
  Settings,
  X,
} from "lucide-react";
import { api } from "@/lib/api";
import { canMutate } from "@/lib/roles";
import { cn } from "@/lib/utils";
import { BrandMark } from "@/components/brand-mark";
import { LandingView } from "@/components/landing/landing-view";
import { ThemeToggle } from "@/components/theme-toggle";
import { CommandPalette } from "@/components/command-palette";
import { useAuth } from "@/components/providers";
import {
  EventsProvider,
  useEventsContext,
  useStreamListener,
} from "@/components/events-context";
import type { StreamState } from "@/lib/use-events";
import { Skeleton } from "@/components/ui/skeleton";

const NAV_GROUPS = [
  {
    label: "Monitoring",
    items: [
      { href: "/", label: "Overview", icon: LayoutDashboard },
      {
        href: "/monitors",
        label: "Monitors",
        icon: Activity,
        countKey: "monitors" as const,
      },
      {
        href: "/incidents",
        label: "Incidents",
        icon: AlertTriangle,
        countKey: "incidents" as const,
      },
      { href: "/maintenance", label: "Maintenance", icon: CalendarClock },
    ],
  },
  {
    label: "Configuration",
    items: [
      { href: "/channels", label: "Channels", icon: Bell },
      { href: "/status-pages", label: "Status Pages", icon: Globe },
      { href: "/config", label: "YAML Config", icon: FileCode2 },
      { href: "/settings", label: "Settings", icon: Settings },
    ],
  },
] as const;

interface Breadcrumb {
  group: string;
  groupHref?: string;
  page: string;
}

function formatSegment(segment: string): string {
  return segment
    .split("-")
    .filter(Boolean)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(" ");
}

function getBreadcrumb(pathname: string): Breadcrumb {
  if (pathname === "/") return { group: "Monitoring", page: "Overview" };
  if (pathname.startsWith("/monitors/")) {
    return { group: "Monitors", groupHref: "/monitors", page: "Monitor Detail" };
  }
  if (pathname.startsWith("/monitors")) {
    return { group: "Monitoring", page: "Monitors" };
  }
  if (pathname.startsWith("/incidents/")) {
    return {
      group: "Incidents",
      groupHref: "/incidents",
      page: "Incident Detail",
    };
  }
  if (pathname.startsWith("/incidents")) {
    return { group: "Monitoring", page: "Incidents" };
  }
  if (pathname.startsWith("/maintenance")) {
    return { group: "Monitoring", page: "Maintenance" };
  }
  if (pathname.startsWith("/channels")) {
    return { group: "Configuration", page: "Channels" };
  }
  if (pathname.startsWith("/status-pages")) {
    return { group: "Configuration", page: "Status Pages" };
  }
  if (pathname.startsWith("/config")) {
    return { group: "Configuration", page: "YAML Config" };
  }
  if (pathname.startsWith("/settings")) {
    return { group: "Configuration", page: "Settings" };
  }
  const firstSegment = pathname.split("/").filter(Boolean)[0];
  return {
    group: "Upzo",
    page: firstSegment ? formatSegment(firstSegment) : "Workspace",
  };
}

export function LiveStreamBadge({ state }: { state: StreamState }) {
  const isLive = state === "live";
  const isConnecting = state === "connecting" || state === "reconnecting";
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[11px] font-medium select-none transition-colors duration-150",
        isLive &&
          "border-[var(--status-up-border)] bg-[var(--status-up-soft)] text-[var(--status-up)]",
        isConnecting &&
          "border-[var(--status-degraded-border)] bg-[var(--status-degraded-soft)] text-[var(--status-degraded)]",
        !isLive && !isConnecting && "border-border bg-subtle text-muted",
      )}
      title={`Event stream: ${state}`}
    >
      <span className="relative flex h-1.5 w-1.5">
        {isLive && (
          <span className="animate-upzo-ping absolute inline-flex h-full w-full rounded-full bg-[var(--status-up)] opacity-75" />
        )}
        <span
          className={cn(
            "relative inline-flex h-1.5 w-1.5 rounded-full",
            isLive
              ? "bg-[var(--status-up)]"
              : isConnecting
                ? "bg-[var(--status-degraded)]"
                : "bg-[var(--status-paused)]",
          )}
        />
      </span>
      {isLive ? "Live" : isConnecting ? "Syncing" : "Offline"}
    </span>
  );
}

export function AppShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const { user, refreshUser, logout } = useAuth();
  const [authChecked, setAuthChecked] = useState(false);
  const [showLanding, setShowLanding] = useState(false);
  const [needsSetup, setNeedsSetup] = useState(false);

  useEffect(() => {
    let active = true;
    const check = async () => {
      const current = await refreshUser();
      if (!active) return;
      if (current) {
        setShowLanding(false);
        setAuthChecked(true);
        return;
      }
      let setupNeeded = false;
      try {
        const setup = await api.checkSetup();
        if (!active) return;
        setupNeeded = setup.needs_setup;
        setNeedsSetup(setupNeeded);
      } catch {
        // Backend unreachable or offline
      }
      if (pathname === "/") {
        setShowLanding(true);
        setAuthChecked(true);
        return;
      }
      if (setupNeeded) {
        router.replace("/setup");
        return;
      }
      router.replace("/login");
    };
    check();
    return () => {
      active = false;
    };
  }, [pathname, refreshUser, router]);

  if (!authChecked) {
    if (pathname === "/") {
      return <LandingView needsSetup={needsSetup} />;
    }
    return (
      <div className="flex min-h-dvh bg-shell md:p-2.5 gap-2.5">
        <div className="hidden md:flex w-[228px] flex-col p-3 gap-4">
          <div className="flex items-center gap-2 px-1">
            <BrandMark size={22} />
            <Skeleton className="h-4 w-14" />
          </div>
          <div className="space-y-1.5 mt-2">
            {Array.from({ length: 7 }).map((_, i) => (
              <Skeleton key={i} className="h-9 w-full rounded-[10px]" />
            ))}
          </div>
        </div>
        <div className="flex-1 md:rounded-[18px] bg-canvas border border-border p-6 space-y-5 shadow-[var(--shadow-sheet)]">
          <Skeleton className="h-6 w-40" />
          <Skeleton className="h-44 w-full rounded-2xl" />
          <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
            <Skeleton className="h-32 rounded-2xl" />
            <Skeleton className="h-32 rounded-2xl" />
            <Skeleton className="h-32 rounded-2xl" />
          </div>
        </div>
      </div>
    );
  }

  if (showLanding) {
    return <LandingView needsSetup={needsSetup} />;
  }

  return (
    <EventsProvider enabled={Boolean(user)}>
      <AppShellInner
        pathname={pathname}
        user={user}
        onLogout={async () => {
          await logout();
          router.replace("/login");
        }}
      >
        {children}
      </AppShellInner>
    </EventsProvider>
  );
}

function CollapsedTooltip({
  label,
  count,
  isAlert,
}: {
  label: string;
  count?: number;
  isAlert?: boolean;
}) {
  return (
    <span
      role="tooltip"
      className={cn(
        "pointer-events-none absolute left-full top-1/2 z-40 ml-2.5 -translate-y-1/2 whitespace-nowrap",
        "inline-flex items-center gap-2 rounded-lg border border-border bg-elevated px-2.5 py-1.5 text-xs font-medium text-ink shadow-[var(--shadow-md)]",
        "opacity-0 -translate-x-1 transition-all duration-150 group-hover:opacity-100 group-hover:translate-x-0 group-focus-visible:opacity-100 group-focus-visible:translate-x-0",
      )}
    >
      <span>{label}</span>
      {count !== undefined && count > 0 && (
        <span
          className={cn(
            "inline-flex h-4 min-w-[16px] items-center justify-center rounded-full px-1 font-mono text-[10px] font-medium tabular-nums",
            isAlert
              ? "bg-[var(--status-down-soft)] text-[var(--status-down)] border border-[var(--status-down-border)]"
              : "bg-subtle text-muted",
          )}
        >
          {count}
        </span>
      )}
    </span>
  );
}

function AppShellInner({
  children,
  pathname,
  user,
  onLogout,
}: {
  children: React.ReactNode;
  pathname: string;
  user: ReturnType<typeof useAuth>["user"];
  onLogout: () => Promise<void>;
}) {
  const [collapsed, setCollapsed] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [counts, setCounts] = useState<{ monitors: number; incidents: number }>({
    monitors: 0,
    incidents: 0,
  });

  const { state: streamState } = useEventsContext();
  const crumb = getBreadcrumb(pathname);
  const writable = canMutate(user?.role);

  useEffect(() => {
    let active = true;
    const fetchCounts = async () => {
      try {
        const ov = await api.overview();
        if (!active) return;
        setCounts({
          monitors: ov.total_monitors ?? 0,
          incidents: ov.active_incidents ?? 0,
        });
      } catch {
        // Silent in sidebar
      }
    };
    fetchCounts();
    return () => {
      active = false;
    };
  }, [pathname]);

  useStreamListener((evt) => {
    if (evt.type === "monitor_status" || evt.type === "incident_updated") {
      api
        .overview()
        .then((ov) =>
          setCounts({
            monitors: ov.total_monitors ?? 0,
            incidents: ov.active_incidents ?? 0,
          }),
        )
        .catch(() => {});
    }
  });

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPaletteOpen((prev) => !prev);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  useEffect(() => {
    setMobileOpen(false);
  }, [pathname]);

  useEffect(() => {
    if (!mobileOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setMobileOpen(false);
    };
    window.addEventListener("keydown", onKey);
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    return () => {
      window.removeEventListener("keydown", onKey);
      document.body.style.overflow = prev;
    };
  }, [mobileOpen]);

  const isActive = (href: string) =>
    href === "/" ? pathname === "/" : pathname.startsWith(href);

  const sidebarContent = (isMobile = false) => {
    const isCollapsed = collapsed && !isMobile;

    return (
      <div className="flex h-full flex-col">
        {/* Brand header */}
        <div
          className={cn(
            "flex h-14 shrink-0 items-center px-3",
            isCollapsed ? "justify-center" : "justify-between",
          )}
        >
          <Link
            href="/"
            className="flex items-center gap-2.5 text-ink hover:opacity-85 transition-opacity min-w-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)] rounded-lg"
          >
            <BrandMark size={24} />
            {!isCollapsed && (
              <span className="text-[15px] font-semibold tracking-[-0.02em] truncate">
                Upzo
              </span>
            )}
          </Link>
          {isMobile ? (
            <button
              type="button"
              onClick={() => setMobileOpen(false)}
              aria-label="Close navigation"
              className="flex h-7 w-7 items-center justify-center rounded-lg border border-border bg-surface text-muted hover:text-ink hover:border-border-strong shadow-[var(--shadow-xs)] transition-all duration-150 cursor-pointer"
            >
              <X className="h-3.5 w-3.5" strokeWidth={1.7} />
            </button>
          ) : (
            !isCollapsed && (
              <button
                type="button"
                onClick={() => setCollapsed(true)}
                aria-label="Collapse sidebar"
                title="Collapse sidebar"
                className="flex h-7 w-7 items-center justify-center rounded-lg border border-border bg-surface text-muted hover:text-ink hover:border-border-strong shadow-[var(--shadow-xs)] transition-all duration-150 active:scale-[0.985] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)] cursor-pointer"
              >
                <ChevronLeft className="h-3.5 w-3.5" strokeWidth={1.7} />
              </button>
            )
          )}
        </div>

        {isCollapsed && (
          <div className="flex justify-center pb-2">
            <button
              type="button"
              onClick={() => setCollapsed(false)}
              aria-label="Expand sidebar"
              className="group relative flex h-8 w-8 items-center justify-center rounded-lg border border-border bg-surface text-muted hover:text-ink hover:border-border-strong shadow-[var(--shadow-xs)] transition-all duration-150 active:scale-[0.985] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)] cursor-pointer"
            >
              <PanelLeftOpen className="h-3.5 w-3.5" strokeWidth={1.6} />
              <CollapsedTooltip label="Expand sidebar" />
            </button>
          </div>
        )}

        {/* Navigation with floating white active pill */}
        <nav
          aria-label="Primary navigation"
          className={cn(
            "flex-1 px-2.5 py-2 space-y-5",
            isCollapsed ? "overflow-visible" : "overflow-y-auto",
          )}
        >
          {NAV_GROUPS.map((group) => (
            <div key={group.label}>
              {!isCollapsed && (
                <div className="px-2.5 pb-1.5 text-[10.5px] font-medium uppercase tracking-[0.06em] text-muted">
                  {group.label}
                </div>
              )}
              <div className="space-y-0.5">
                {group.items.map((item) => {
                  const Icon = item.icon;
                  const active = isActive(item.href);
                  const countKey =
                    "countKey" in item ? item.countKey : undefined;
                  const countVal = countKey ? counts[countKey] : 0;
                  const isAlertCount =
                    countKey === "incidents" && countVal > 0;
                  return (
                    <Link
                      key={item.href}
                      href={item.href}
                      aria-label={isCollapsed ? item.label : undefined}
                      className={cn(
                        "group relative flex items-center gap-2.5 rounded-[10px] px-2.5 py-2 text-[13px] font-medium transition-all duration-150",
                        "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]",
                        isCollapsed && "justify-center px-0",
                        active
                          ? "bg-surface text-ink shadow-[var(--shadow-pill)]"
                          : "text-secondary hover:bg-ink/[0.035] hover:text-ink",
                      )}
                    >
                      <span className="relative inline-flex shrink-0">
                        <Icon
                          className={cn(
                            "h-[15px] w-[15px] shrink-0 transition-colors",
                            active ? "text-ink" : "text-muted",
                          )}
                          strokeWidth={active ? 1.85 : 1.55}
                        />
                        {isCollapsed && isAlertCount && (
                          <span
                            aria-hidden="true"
                            className="absolute -right-1 -top-1 h-2 w-2 rounded-full bg-[var(--status-down)] ring-2 ring-shell"
                          />
                        )}
                      </span>
                      {!isCollapsed && (
                        <>
                          <span className="flex-1 truncate">{item.label}</span>
                          {countKey && countVal > 0 && (
                            <span
                              className={cn(
                                "inline-flex h-5 min-w-[20px] items-center justify-center rounded-full px-1.5 font-mono text-[10.5px] font-medium tabular-nums",
                                isAlertCount
                                  ? "bg-[var(--status-down-soft)] text-[var(--status-down)] border border-[var(--status-down-border)]"
                                  : "bg-ink/[0.05] text-muted",
                              )}
                            >
                              {countVal}
                            </span>
                          )}
                        </>
                      )}
                      {isCollapsed && (
                        <CollapsedTooltip
                          label={item.label}
                          count={countKey ? countVal : undefined}
                          isAlert={isAlertCount}
                        />
                      )}
                    </Link>
                  );
                })}
              </div>
            </div>
          ))}
        </nav>

        {/* Bottom footer */}
        <div className="p-2.5 space-y-2">
          {!isCollapsed && (
            <div className="flex items-center justify-between px-1.5">
              <LiveStreamBadge state={streamState} />
              <ThemeToggle
                variant="icon"
                className="h-7 w-7 rounded-lg border-0 bg-transparent hover:bg-ink/[0.04]"
              />
            </div>
          )}
          <div
            className={cn(
              "group relative flex items-center gap-2.5 rounded-xl p-2 transition-colors",
              !isCollapsed &&
                "bg-surface/80 border border-border shadow-[var(--shadow-xs)]",
              isCollapsed && "justify-center p-1",
            )}
          >
            <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-accent text-accent-fg text-[11px] font-semibold uppercase">
              {user?.name?.slice(0, 1) || user?.email?.slice(0, 1) || "A"}
            </div>
            {!isCollapsed ? (
              <>
                <div className="min-w-0 flex-1">
                  <div className="truncate text-xs font-medium text-ink leading-4">
                    {user?.name || "Operator"}
                  </div>
                  <div className="truncate text-[11px] text-muted leading-4">
                    {user?.email}
                  </div>
                </div>
                <button
                  type="button"
                  onClick={onLogout}
                  title="Sign out"
                  aria-label="Sign out"
                  className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-muted hover:bg-subtle hover:text-ink transition-colors duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)] cursor-pointer"
                >
                  <LogOut className="h-3.5 w-3.5" strokeWidth={1.6} />
                </button>
              </>
            ) : (
              <CollapsedTooltip
                label={user?.name || user?.email || "Operator"}
              />
            )}
          </div>
        </div>
      </div>
    );
  };

  return (
    <div className="flex min-h-dvh bg-shell">
      {/* Desktop rail sitting seamlessly on soft shell */}
      <aside
        className={cn(
          "hidden md:flex flex-col shrink-0 sticky top-0 z-20 h-dvh transition-[width] duration-200 ease-out",
          collapsed ? "w-[68px]" : "w-[236px]",
        )}
      >
        {sidebarContent(false)}
      </aside>

      {/* Mobile drawer nav */}
      {mobileOpen && (
        <div
          className="fixed inset-0 z-50 md:hidden flex"
          role="dialog"
          aria-modal="true"
          aria-label="Navigation menu"
        >
          <div
            className="fixed inset-0 bg-black/30 dark:bg-black/65 backdrop-blur-[2px] animate-overlay-in"
            onClick={() => setMobileOpen(false)}
          />
          <aside className="relative z-10 flex w-[272px] max-w-[85vw] flex-col rounded-r-2xl border-r border-border bg-shell shadow-[var(--shadow-lg)] animate-sidebar-in">
            {sidebarContent(true)}
          </aside>
        </div>
      )}

      {/* Floating inset workspace sheet */}
      <div className="flex min-w-0 flex-1 flex-col md:py-2.5 md:pr-2.5">
        <div className="flex min-h-[calc(100dvh-20px)] flex-1 flex-col bg-canvas md:rounded-[18px] md:border md:border-border md:shadow-[var(--shadow-sheet)] overflow-x-clip">
          {/* Desktop quiet breadcrumb bar */}
          <header className="hidden md:flex h-13 shrink-0 items-center justify-between gap-4 border-b border-border/80 px-6 lg:px-8">
            <nav
              aria-label="Breadcrumb"
              className="flex items-center gap-2 text-[13px] min-w-0"
            >
              {crumb.groupHref ? (
                <Link
                  href={crumb.groupHref}
                  className="text-muted hover:text-ink transition-colors duration-150 truncate"
                >
                  {crumb.group}
                </Link>
              ) : (
                <span className="text-muted truncate">{crumb.group}</span>
              )}
              <ChevronRight
                className="h-3.5 w-3.5 shrink-0 text-muted/70"
                strokeWidth={1.6}
              />
              <span className="font-medium text-ink truncate">
                {crumb.page}
              </span>
            </nav>
            <div className="flex items-center gap-2 shrink-0">
              <button
                type="button"
                onClick={() => setPaletteOpen(true)}
                className="flex h-8 w-52 items-center gap-2 rounded-lg border border-border bg-subtle/60 px-2.5 text-xs text-muted hover:bg-subtle hover:border-border-strong hover:text-secondary transition-all duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)] cursor-pointer"
              >
                <Search className="h-3.5 w-3.5 shrink-0" strokeWidth={1.6} />
                <span className="flex-1 text-left">Search or jump...</span>
                <kbd className="font-mono text-[10px] rounded border border-border bg-surface px-1 py-0.5 text-muted">
                  ⌘K
                </kbd>
              </button>
              {writable && (
                <Link
                  href="/monitors?new=1"
                  className="inline-flex h-8 items-center gap-1.5 rounded-lg border border-border bg-surface px-2.5 text-xs font-medium text-ink shadow-[var(--shadow-xs)] hover:bg-subtle hover:border-border-strong transition-all duration-150 active:scale-[0.985] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]"
                >
                  <Plus className="h-3.5 w-3.5 shrink-0" strokeWidth={1.8} />
                  <span>New monitor</span>
                </Link>
              )}
            </div>
          </header>

          {/* Mobile topbar */}
          <header className="sticky top-0 z-30 flex h-14 items-center justify-between gap-2 border-b border-border bg-canvas/95 backdrop-blur-sm px-4 md:hidden">
            <div className="flex items-center gap-2.5 min-w-0">
              <button
                type="button"
                onClick={() => setMobileOpen(true)}
                aria-label="Open navigation"
                className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-border bg-surface text-secondary hover:text-ink hover:border-border-strong shadow-[var(--shadow-xs)] transition-all duration-150 active:scale-[0.985] cursor-pointer"
              >
                <Menu className="h-4 w-4" strokeWidth={1.6} />
              </button>
              <Link
                href="/"
                className="flex items-center gap-2 font-semibold text-sm text-ink shrink-0"
              >
                <BrandMark size={20} />
                <span>Upzo</span>
              </Link>
              {crumb.page !== "Overview" && (
                <>
                  <ChevronRight
                    className="h-3.5 w-3.5 shrink-0 text-muted/70"
                    strokeWidth={1.6}
                  />
                  <span className="truncate text-[13px] font-medium text-secondary">
                    {crumb.page}
                  </span>
                </>
              )}
            </div>
            <div className="flex items-center gap-1.5 shrink-0">
              {writable && (
                <Link
                  href="/monitors?new=1"
                  aria-label="New monitor"
                  title="New monitor"
                  className="flex h-8 w-8 items-center justify-center rounded-lg bg-accent text-accent-fg shadow-[var(--shadow-xs)] hover:bg-accent/90 transition-all duration-150 active:scale-[0.985]"
                >
                  <Plus className="h-4 w-4" strokeWidth={1.8} />
                </Link>
              )}
              <button
                type="button"
                onClick={() => setPaletteOpen(true)}
                aria-label="Open command palette"
                className="flex h-8 w-8 items-center justify-center rounded-lg border border-border bg-surface text-secondary hover:text-ink hover:border-border-strong shadow-[var(--shadow-xs)] transition-all duration-150 cursor-pointer"
              >
                <Search className="h-3.5 w-3.5" strokeWidth={1.6} />
              </button>
              <ThemeToggle variant="icon" className="rounded-lg" />
            </div>
          </header>

          <main className="flex-1 w-full max-w-[1280px] mx-auto px-4 sm:px-6 lg:px-8 py-6 lg:py-8">
            {children}
          </main>
        </div>
      </div>

      <CommandPalette
        open={paletteOpen}
        onClose={() => setPaletteOpen(false)}
      />
    </div>
  );
}
