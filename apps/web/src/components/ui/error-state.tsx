import { AlertTriangle, RotateCcw } from "lucide-react";
import { Button } from "./button";
import { cn } from "@/lib/utils";

export interface ErrorStateProps {
  title?: string;
  message?: string;
  onRetry?: () => void;
  variant?: "banner" | "card";
  className?: string;
}

export function ErrorState({
  title = "Unable to load data",
  message,
  onRetry,
  variant = "banner",
  className,
}: ErrorStateProps) {
  if (variant === "card") {
    return (
      <div
        role="alert"
        className={cn(
          "flex flex-col items-center justify-center rounded-2xl border border-dashed border-[var(--status-down-border)] bg-[var(--status-down-soft)]/60 px-6 py-12 text-center",
          className,
        )}
      >
        <div className="mb-3.5 flex h-11 w-11 items-center justify-center rounded-xl border border-[var(--status-down-border)] bg-surface text-[var(--status-down)] shadow-[var(--shadow-xs)]">
          <AlertTriangle className="h-4.5 w-4.5" strokeWidth={1.7} />
        </div>
        <h3 className="text-[14px] font-semibold tracking-[-0.015em] text-ink">
          {title}
        </h3>
        {message && (
          <p className="mt-1 max-w-sm text-[13px] text-secondary leading-5">
            {message}
          </p>
        )}
        {onRetry && (
          <div className="mt-5">
            <Button variant="outline" size="sm" onClick={onRetry}>
              <RotateCcw className="h-3.5 w-3.5" strokeWidth={1.6} />
              Try again
            </Button>
          </div>
        )}
      </div>
    );
  }

  return (
    <div
      role="alert"
      className={cn(
        "flex flex-col sm:flex-row sm:items-center justify-between gap-4 rounded-2xl border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-4 py-3.5",
        className,
      )}
    >
      <div className="flex items-start gap-3 min-w-0">
        <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg border border-[var(--status-down-border)] bg-surface/80 text-[var(--status-down)]">
          <AlertTriangle className="h-4 w-4" strokeWidth={1.7} />
        </span>
        <div className="min-w-0 pt-0.5">
          <p className="text-[13px] font-semibold text-ink leading-4">
            {title}
          </p>
          {message && (
            <p className="mt-1 text-xs text-secondary leading-5">{message}</p>
          )}
        </div>
      </div>
      {onRetry && (
        <Button
          variant="outline"
          size="xs"
          onClick={onRetry}
          className="shrink-0"
        >
          <RotateCcw className="h-3 w-3" strokeWidth={1.6} />
          Retry
        </Button>
      )}
    </div>
  );
}
