"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import {
  Activity,
  AlertTriangle,
  Bell,
  CalendarClock,
  FileCode2,
  Globe,
  LayoutDashboard,
  LogOut,
  Menu,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  Settings,
  X,
} from "lucide-react";
import { api } from "@/lib/api";
import { cn } from "@/lib/utils";
import { BrandMark } from "@/components/brand-mark";
import { LandingView } from "@/components/landing/landing-view";
import { ThemeToggle } from "@/components/theme-toggle";
import { CommandPalette } from "@/components/command-palette";
import { useAuth } from "@/components/providers";
import { EventsProvider, useEventsContext } from "@/components/events-context";
import type { StreamState } from "@/lib/use-events";
import { Skeleton } from "@/components/ui/skeleton";

const NAV_GROUPS = [
  {
    label: "Monitoring",
    items: [
      { href: "/", label: "Overview", icon: LayoutDashboard },
      { href: "/monitors", label: "Monitors", icon: Activity },
      { href: "/incidents", label: "Incidents", icon: AlertTriangle },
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

export function LiveStreamBadge({ state }: { state: StreamState }) {
  const isLive = state === "live";
  const isConnecting = state === "connecting" || state === "reconnecting";
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-[11px] font-medium select-none",
        isLive &&
          "border-[var(--status-up-border)] bg-[var(--status-up-soft)] text-[var(--status-up)]",
        isConnecting &&
          "border-[var(--status-degraded-border)] bg-[var(--status-degraded-soft)] text-[var(--status-degraded)]",
        !isLive &&
          !isConnecting &&
          "border-border bg-subtle text-muted",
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
      <div className="flex min-h-dvh bg-canvas">
        <div className="hidden md:flex w-[232px] flex-col border-r border-border bg-surface p-4 gap-4">
          <div className="flex items-center gap-2">
            <BrandMark size={20} />
            <Skeleton className="h-4 w-16" />
          </div>
          <div className="space-y-2 mt-4">
            {Array.from({ length: 7 }).map((_, i) => (
              <Skeleton key={i} className="h-8 w-full rounded-lg" />
            ))}
          </div>
        </div>
        <div className="flex-1 p-6 space-y-5">
          <Skeleton className="h-7 w-48" />
          <div className="grid grid-cols-2 lg:grid-cols-6 gap-3">
            {Array.from({ length: 6 }).map((_, i) => (
              <Skeleton key={i} className="h-24 rounded-xl" />
            ))}
          </div>
          <Skeleton className="h-72 rounded-xl" />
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

  const { state: streamState } = useEventsContext();

  // Global ⌘K / Ctrl+K shortcut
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

  // Close mobile nav on route change
  useEffect(() => {
    setMobileOpen(false);
  }, [pathname]);

  const isActive = (href: string) =>
    href === "/" ? pathname === "/" : pathname.startsWith(href);

  const handleLogout = onLogout;

  const sidebarContent = (isMobile = false) => (
    <div className="flex h-full flex-col">
      {/* Brand header */}
      <div
        className={cn(
          "flex h-14 items-center border-b border-border px-3.5",
          collapsed && !isMobile ? "justify-center" : "justify-between",
        )}
      >
        <Link
          href="/"
          className="flex items-center gap-2.5 text-ink hover:opacity-90 transition-opacity min-w-0"
        >
          <BrandMark size={22} />
          {(!collapsed || isMobile) && (
            <span className="text-[15px] font-semibold tracking-tight truncate">
              Upzo
            </span>
          )}
        </Link>
        {isMobile ? (
          <button
            type="button"
            onClick={() => setMobileOpen(false)}
            aria-label="Close navigation"
            className="flex h-7 w-7 items-center justify-center rounded-md text-muted hover:bg-subtle hover:text-ink cursor-pointer"
          >
            <X className="h-4 w-4" strokeWidth={1.6} />
          </button>
        ) : (
          !collapsed && (
            <button
              type="button"
              onClick={() => setCollapsed(true)}
              aria-label="Collapse sidebar"
              title="Collapse sidebar"
              className="flex h-7 w-7 items-center justify-center rounded-md text-muted hover:bg-subtle hover:text-ink transition-colors cursor-pointer"
            >
              <PanelLeftClose className="h-4 w-4" strokeWidth={1.5} />
            </button>
          )
        )}
      </div>

      {/* Expand button when collapsed */}
      {collapsed && !isMobile && (
        <div className="flex justify-center pt-2">
          <button
            type="button"
            onClick={() => setCollapsed(false)}
            aria-label="Expand sidebar"
            title="Expand sidebar"
            className="flex h-8 w-8 items-center justify-center rounded-md text-muted hover:bg-subtle hover:text-ink transition-colors cursor-pointer"
          >
            <PanelLeftOpen className="h-4 w-4" strokeWidth={1.5} />
          </button>
        </div>
      )}

      {/* Search trigger */}
      {(!collapsed || isMobile) && (
        <div className="px-3 pt-3">
          <button
            type="button"
            onClick={() => setPaletteOpen(true)}
            className="flex h-8 w-full items-center gap-2 rounded-lg border border-border bg-canvas px-2.5 text-xs text-muted hover:border-border-strong hover:text-secondary transition-colors cursor-pointer"
          >
            <Search className="h-3.5 w-3.5 shrink-0" strokeWidth={1.5} />
            <span className="flex-1 text-left">Jump to…</span>
            <kbd className="font-mono text-[10px] rounded border border-border bg-surface px-1 py-0.5 text-muted">
              ⌘K
            </kbd>
          </button>
        </div>
      )}

      {/* Navigation */}
      <nav className="flex-1 overflow-y-auto px-2.5 py-3 space-y-5">
        {NAV_GROUPS.map((group) => (
          <div key={group.label}>
            {(!collapsed || isMobile) && (
              <div className="px-2 pb-1.5 text-[10px] font-medium uppercase tracking-wider text-muted">
                {group.label}
              </div>
            )}
            <div className="space-y-0.5">
              {group.items.map((item) => {
                const Icon = item.icon;
                const active = isActive(item.href);
                return (
                  <Link
                    key={item.href}
                    href={item.href}
                    title={collapsed && !isMobile ? item.label : undefined}
                    className={cn(
                      "flex items-center gap-2.5 rounded-lg px-2.5 py-1.5 text-[13px] font-medium transition-colors",
                      collapsed && !isMobile && "justify-center px-0",
                      active
                        ? "bg-subtle text-ink"
                        : "text-secondary hover:bg-subtle/60 hover:text-ink",
                    )}
                  >
                    <Icon
                      className={cn(
                        "h-4 w-4 shrink-0",
                        active ? "text-ink" : "text-muted",
                      )}
                      strokeWidth={1.5}
                    />
                    {(!collapsed || isMobile) && (
                      <span className="truncate">{item.label}</span>
                    )}
                  </Link>
                );
              })}
            </div>
          </div>
        ))}
      </nav>

      {/* Bottom user footer */}
      <div className="border-t border-border p-2.5 space-y-2">
        {(!collapsed || isMobile) && (
          <div className="flex items-center justify-between px-1.5">
            <LiveStreamBadge state={streamState} />
            <ThemeToggle variant="icon" className="h-7 w-7 border-0 bg-transparent" />
          </div>
        )}
        <div
          className={cn(
            "flex items-center gap-2 rounded-lg px-2 py-1.5",
            collapsed && !isMobile && "justify-center px-0",
          )}
        >
          <div className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full border border-border bg-subtle text-[11px] font-semibold uppercase text-ink">
            {user?.name?.slice(0, 1) || user?.email?.slice(0, 1) || "A"}
          </div>
          {(!collapsed || isMobile) && (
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
                onClick={handleLogout}
                title="Sign out"
                aria-label="Sign out"
                className="flex h-7 w-7 shrink-0 items-center justify-center rounded-md text-muted hover:bg-subtle hover:text-ink transition-colors cursor-pointer"
              >
                <LogOut className="h-3.5 w-3.5" strokeWidth={1.5} />
              </button>
            </>
          )}
        </div>
      </div>
    </div>
  );

  return (
    <div className="flex min-h-dvh bg-canvas">
      {/* Desktop sidebar */}
      <aside
        className={cn(
          "hidden md:flex flex-col shrink-0 border-r border-border bg-surface sticky top-0 h-dvh transition-[width] duration-200 ease-out",
          collapsed ? "w-[60px]" : "w-[232px]",
        )}
      >
        {sidebarContent(false)}
      </aside>

      {/* Mobile drawer nav */}
      {mobileOpen && (
        <div className="fixed inset-0 z-50 md:hidden flex">
          <div
            className="fixed inset-0 bg-black/40 backdrop-blur-[1px] animate-overlay-in"
            onClick={() => setMobileOpen(false)}
          />
          <aside className="relative z-10 flex w-[256px] flex-col border-r border-border bg-surface shadow-[var(--shadow-lg)]">
            {sidebarContent(true)}
          </aside>
        </div>
      )}

      {/* Main area */}
      <div className="flex min-w-0 flex-1 flex-col">
        {/* Mobile topbar */}
        <header className="sticky top-0 z-30 flex h-14 items-center justify-between border-b border-border bg-surface/90 backdrop-blur-sm px-4 md:hidden">
          <div className="flex items-center gap-2.5">
            <button
              type="button"
              onClick={() => setMobileOpen(true)}
              aria-label="Open navigation"
              className="flex h-8 w-8 items-center justify-center rounded-md border border-border bg-surface text-secondary hover:text-ink"
            >
              <Menu className="h-4 w-4" strokeWidth={1.6} />
            </button>
            <Link href="/" className="flex items-center gap-2 font-semibold text-sm text-ink">
              <BrandMark size={20} />
              Upzo
            </Link>
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setPaletteOpen(true)}
              aria-label="Search"
              className="flex h-8 w-8 items-center justify-center rounded-md border border-border bg-surface text-secondary"
            >
              <Search className="h-3.5 w-3.5" strokeWidth={1.6} />
            </button>
            <ThemeToggle variant="icon" />
          </div>
        </header>

        <main className="flex-1 w-full max-w-[1400px] mx-auto px-4 sm:px-6 lg:px-8 py-6 lg:py-7">
          {children}
        </main>
      </div>

      <CommandPalette open={paletteOpen} onClose={() => setPaletteOpen(false)} />
    </div>
  );
}
