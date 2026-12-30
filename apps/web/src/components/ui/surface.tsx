import * as React from "react";
import { cn } from "@/lib/utils";

type SurfacePadding = "none" | "sm" | "md" | "lg";

const paddingClasses: Record<SurfacePadding, string> = {
  none: "",
  sm: "p-4",
  md: "p-5",
  lg: "p-5 sm:p-6",
};

export interface SurfaceProps extends React.HTMLAttributes<HTMLElement> {
  as?: "div" | "section" | "article";
  padded?: boolean;
  padding?: SurfacePadding;
  interactive?: boolean;
}

export function Surface({
  as: Tag = "section",
  padded = false,
  padding,
  interactive = false,
  className,
  children,
  ...props
}: SurfaceProps) {
  const resolvedPadding = padding ?? (padded ? "md" : "none");

  return (
    <Tag
      className={cn(
        "rounded-2xl border border-border bg-surface shadow-[var(--shadow-xs)]",
        interactive &&
          "transition-[border-color,box-shadow,background-color] duration-150 hover:border-border-strong hover:shadow-[var(--shadow-sm)]",
        paddingClasses[resolvedPadding],
        className,
      )}
      {...props}
    >
      {children}
    </Tag>
  );
}

export interface SurfaceHeaderProps {
  title: React.ReactNode;
  description?: React.ReactNode;
  icon?: React.ReactNode;
  badge?: React.ReactNode;
  actions?: React.ReactNode;
  className?: string;
}

export function SurfaceHeader({
  title,
  description,
  icon,
  badge,
  actions,
  className,
}: SurfaceHeaderProps) {
  return (
    <div
      className={cn(
        "flex flex-wrap items-center justify-between gap-3 border-b border-border px-5 py-3.5",
        className,
      )}
    >
      <div className="flex items-center gap-2.5 min-w-0">
        {icon && (
          <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-border bg-subtle text-ink">
            {icon}
          </span>
        )}
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-[14px] font-semibold tracking-[-0.015em] text-ink leading-5 truncate">
              {title}
            </h2>
            {badge}
          </div>
          {description && (
            <p className="mt-0.5 text-[12px] text-secondary leading-4">
              {description}
            </p>
          )}
        </div>
      </div>
      {actions && (
        <div className="flex flex-wrap items-center gap-2 shrink-0">
          {actions}
        </div>
      )}
    </div>
  );
}

export interface SurfaceSectionProps
  extends React.HTMLAttributes<HTMLDivElement> {
  divided?: boolean;
  subtle?: boolean;
  padding?: SurfacePadding;
}

export function SurfaceSection({
  divided = false,
  subtle = false,
  padding = "md",
  className,
  children,
  ...props
}: SurfaceSectionProps) {
  return (
    <div
      className={cn(
        divided && "border-t border-border",
        subtle && "bg-subtle/40",
        paddingClasses[padding],
        className,
      )}
      {...props}
    >
      {children}
    </div>
  );
}

export type StatTileTone =
  | "default"
  | "up"
  | "degraded"
  | "down"
  | "maintenance";

const statToneClasses: Record<StatTileTone, string> = {
  default: "text-ink",
  up: "text-[var(--status-up)]",
  degraded: "text-[var(--status-degraded)]",
  down: "text-[var(--status-down)]",
  maintenance: "text-[var(--status-maintenance)]",
};

export interface StatTileProps {
  label: string;
  value: React.ReactNode;
  hint?: React.ReactNode;
  icon?: React.ReactNode;
  tone?: StatTileTone;
  className?: string;
}

export function StatTile({
  label,
  value,
  hint,
  icon,
  tone = "default",
  className,
}: StatTileProps) {
  return (
    <div
      className={cn(
        "rounded-2xl border border-border bg-surface p-4 shadow-[var(--shadow-xs)]",
        className,
      )}
    >
      <div className="flex items-start justify-between gap-2">
        <span className="text-[11.5px] font-medium text-muted leading-4">
          {label}
        </span>
        {icon && (
          <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg border border-border bg-subtle text-secondary">
            {icon}
          </span>
        )}
      </div>
      <div
        className={cn(
          "mt-2 font-mono text-[22px] font-semibold tracking-[-0.03em] tabular-nums leading-tight",
          statToneClasses[tone],
        )}
      >
        {value}
      </div>
      {hint && (
        <div className="mt-1.5 text-[11.5px] text-secondary leading-4">
          {hint}
        </div>
      )}
    </div>
  );
}
