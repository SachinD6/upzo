import * as React from "react";
import { cn } from "@/lib/utils";

export interface EmptyStateProps {
  icon: React.ReactNode;
  title: string;
  description: string;
  action?: React.ReactNode;
  compact?: boolean;
  className?: string;
}

export function EmptyState({
  icon,
  title,
  description,
  action,
  compact = false,
  className,
}: EmptyStateProps) {
  return (
    <div
      className={cn(
        "flex flex-col items-center justify-center rounded-2xl border border-dashed border-border-strong/70 bg-subtle/40 px-6 text-center",
        compact ? "py-10" : "py-14",
        className,
      )}
    >
      <div className="mb-3.5 flex h-11 w-11 items-center justify-center rounded-xl border border-border bg-surface text-secondary shadow-[var(--shadow-xs)]">
        {icon}
      </div>
      <h3 className="text-[14px] font-semibold tracking-[-0.015em] text-ink">
        {title}
      </h3>
      <p className="mt-1 max-w-sm text-[13px] text-secondary leading-5">
        {description}
      </p>
      {action && <div className="mt-5">{action}</div>}
    </div>
  );
}
