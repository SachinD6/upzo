"use client";

import { useEffect, useState } from "react";
import { useTheme } from "next-themes";
import { Monitor, Moon, Sun } from "lucide-react";
import { cn } from "@/lib/utils";

export function ThemeToggle({
  variant = "icon",
  className,
}: {
  variant?: "icon" | "segmented";
  className?: string;
}) {
  const { theme, setTheme, resolvedTheme } = useTheme();
  const [mounted, setMounted] = useState(false);

  useEffect(() => {
    setMounted(true);
  }, []);

  if (variant === "segmented") {
    const options = [
      { id: "light", label: "Light", icon: Sun },
      { id: "dark", label: "Dark", icon: Moon },
      { id: "system", label: "System", icon: Monitor },
    ] as const;

    return (
      <div
        className={cn(
          "inline-flex items-center rounded-lg border border-border bg-subtle p-0.5",
          className,
        )}
        role="group"
        aria-label="Theme preference"
      >
        {options.map((opt) => {
          const Icon = opt.icon;
          const active = mounted && theme === opt.id;
          return (
            <button
              key={opt.id}
              type="button"
              onClick={() => setTheme(opt.id)}
              className={cn(
                "inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-xs font-medium transition-all cursor-pointer",
                active
                  ? "bg-surface text-ink shadow-[var(--shadow-xs)]"
                  : "text-secondary hover:text-ink",
              )}
            >
              <Icon className="h-3.5 w-3.5" strokeWidth={1.5} />
              {opt.label}
            </button>
          );
        })}
      </div>
    );
  }

  const isDark = mounted && resolvedTheme === "dark";

  return (
    <button
      type="button"
      onClick={() => setTheme(isDark ? "light" : "dark")}
      aria-label={isDark ? "Switch to light theme" : "Switch to dark theme"}
      title={isDark ? "Light mode" : "Dark mode"}
      className={cn(
        "inline-flex h-8 w-8 items-center justify-center rounded-md border border-border bg-surface text-secondary hover:text-ink hover:bg-subtle transition-colors cursor-pointer",
        className,
      )}
    >
      {mounted ? (
        isDark ? (
          <Sun className="h-3.5 w-3.5" strokeWidth={1.6} />
        ) : (
          <Moon className="h-3.5 w-3.5" strokeWidth={1.6} />
        )
      ) : (
        <span className="h-3.5 w-3.5" />
      )}
    </button>
  );
}
