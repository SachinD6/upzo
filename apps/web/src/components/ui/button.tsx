import * as React from "react";
import { Loader2 } from "lucide-react";
import { cn } from "@/lib/utils";

export type ButtonVariant =
  | "primary"
  | "secondary"
  | "ghost"
  | "danger"
  | "outline";
export type ButtonSize = "xs" | "sm" | "md" | "lg" | "icon";

export interface ButtonProps
  extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  loading?: boolean;
}

const variantClasses: Record<ButtonVariant, string> = {
  primary:
    "bg-accent text-accent-fg border border-transparent shadow-[var(--shadow-xs)] hover:bg-accent/90 hover:shadow-[var(--shadow-sm)]",
  secondary:
    "bg-subtle text-ink border border-border/80 hover:bg-border/60 hover:border-border-strong",
  outline:
    "bg-surface text-ink border border-border shadow-[var(--shadow-xs)] hover:bg-subtle hover:border-border-strong",
  ghost:
    "bg-transparent text-secondary border border-transparent hover:bg-subtle hover:text-ink",
  danger:
    "bg-[var(--status-down-soft)] text-[var(--status-down)] border border-[var(--status-down-border)] shadow-[var(--shadow-xs)] hover:bg-[var(--status-down)] hover:text-white hover:border-transparent",
};

const sizeClasses: Record<ButtonSize, string> = {
  xs: "h-7 px-2.5 text-[12px] gap-1.5 rounded-lg",
  sm: "h-8 px-3 text-[13px] gap-1.5 rounded-lg",
  md: "h-9 px-3.5 text-[13.5px] gap-2 rounded-lg",
  lg: "h-10 px-4 text-sm gap-2 rounded-lg",
  icon: "h-8 w-8 rounded-lg p-0",
};

export const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(
  (
    {
      className,
      variant = "outline",
      size = "sm",
      loading = false,
      disabled,
      children,
      type = "button",
      ...props
    },
    ref,
  ) => {
    return (
      <button
        ref={ref}
        type={type}
        disabled={disabled || loading}
        className={cn(
          "inline-flex items-center justify-center font-medium whitespace-nowrap transition-all duration-150 select-none cursor-pointer [&_svg]:shrink-0",
          "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)] focus-visible:ring-offset-1 focus-visible:ring-offset-canvas",
          "disabled:opacity-50 disabled:pointer-events-none active:scale-[0.985]",
          variantClasses[variant],
          sizeClasses[size],
          className,
        )}
        {...props}
      >
        {loading && <Loader2 className="h-3.5 w-3.5 animate-spin shrink-0" />}
        {children}
      </button>
    );
  },
);

Button.displayName = "Button";
