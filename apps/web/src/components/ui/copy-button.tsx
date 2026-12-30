"use client";

import { useState } from "react";
import { Check, Copy } from "lucide-react";
import { cn } from "@/lib/utils";

export function CopyButton({
  value,
  label,
  copiedLabel = "Copied",
  className,
  size = "xs",
  variant = "outline",
}: {
  value: string;
  label?: string;
  copiedLabel?: string;
  className?: string;
  size?: "xs" | "sm" | "icon";
  variant?: "outline" | "ghost";
}) {
  const [copied, setCopied] = useState(false);

  const handleCopy = async (e: React.MouseEvent) => {
    e.stopPropagation();
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      setTimeout(() => setCopied(false), 1600);
    } catch {
      const textarea = document.createElement("textarea");
      textarea.value = value;
      textarea.style.position = "fixed";
      textarea.style.opacity = "0";
      document.body.appendChild(textarea);
      textarea.select();
      document.execCommand("copy");
      document.body.removeChild(textarea);
      setCopied(true);
      setTimeout(() => setCopied(false), 1600);
    }
  };

  return (
    <button
      type="button"
      onClick={handleCopy}
      aria-label={label ?? "Copy to clipboard"}
      className={cn(
        "inline-flex items-center justify-center gap-1.5 rounded-lg font-medium transition-all duration-150 cursor-pointer select-none active:scale-[0.985]",
        "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)] focus-visible:ring-offset-1 focus-visible:ring-offset-canvas",
        variant === "outline"
          ? "border border-border bg-surface text-secondary shadow-[var(--shadow-xs)] hover:text-ink hover:bg-subtle hover:border-border-strong"
          : "text-muted hover:text-ink hover:bg-subtle",
        size === "icon" && "h-7 w-7 p-0",
        size === "xs" && "h-7 px-2.5 text-xs",
        size === "sm" && "h-8 px-2.5 text-xs",
        copied &&
          "text-[var(--status-up)] border-[var(--status-up-border)] bg-[var(--status-up-soft)]",
        className,
      )}
    >
      {copied ? (
        <Check className="h-3.5 w-3.5 shrink-0" strokeWidth={1.75} />
      ) : (
        <Copy className="h-3.5 w-3.5 shrink-0" strokeWidth={1.5} />
      )}
      {(label || size !== "icon") && (
        <span>{copied ? copiedLabel : (label ?? "Copy")}</span>
      )}
    </button>
  );
}
