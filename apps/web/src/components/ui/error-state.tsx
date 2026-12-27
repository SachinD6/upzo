import { AlertTriangle, RotateCcw } from "lucide-react";
import { Button } from "./button";
import { cn } from "@/lib/utils";

export function ErrorState({
  title = "Unable to load data",
  message,
  onRetry,
  className,
}: {
  title?: string;
  message?: string;
  onRetry?: () => void;
  className?: string;
}) {
  return (
    <div
      role="alert"
      className={cn(
        "flex flex-col sm:flex-row sm:items-center justify-between gap-4 rounded-xl border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-4 py-3.5",
        className,
      )}
    >
      <div className="flex items-start gap-3">
        <AlertTriangle
          className="h-4 w-4 shrink-0 text-[var(--status-down)] mt-0.5"
          strokeWidth={1.6}
        />
        <div>
          <p className="text-sm font-medium text-ink">{title}</p>
          {message && (
            <p className="mt-0.5 text-xs text-secondary leading-5">{message}</p>
          )}
        </div>
      </div>
      {onRetry && (
        <Button variant="outline" size="xs" onClick={onRetry} className="shrink-0">
          <RotateCcw className="h-3 w-3" strokeWidth={1.6} />
          Retry
        </Button>
      )}
    </div>
  );
}
