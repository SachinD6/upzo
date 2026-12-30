import * as React from "react";
import { cn } from "@/lib/utils";

const baseFieldClass =
  "w-full rounded-lg border border-border bg-surface text-[13.5px] text-ink placeholder:text-muted shadow-[var(--shadow-xs)] " +
  "transition-[border-color,box-shadow,background-color] duration-150 " +
  "hover:border-border-strong focus:outline-none focus:border-border-strong focus:ring-2 focus:ring-[var(--ring)] " +
  "disabled:opacity-50 disabled:cursor-not-allowed disabled:hover:border-border";

const errorFieldClass =
  "border-[var(--status-down-border)] hover:border-[var(--status-down)] focus:border-[var(--status-down)]";

export interface InputProps
  extends React.InputHTMLAttributes<HTMLInputElement> {
  error?: boolean;
}

export const Input = React.forwardRef<HTMLInputElement, InputProps>(
  ({ className, error, ...props }, ref) => (
    <input
      ref={ref}
      aria-invalid={error || undefined}
      className={cn(
        baseFieldClass,
        "h-9 px-3",
        error && errorFieldClass,
        className,
      )}
      {...props}
    />
  ),
);
Input.displayName = "Input";

export interface TextareaProps
  extends React.TextareaHTMLAttributes<HTMLTextAreaElement> {
  error?: boolean;
}

export const Textarea = React.forwardRef<HTMLTextAreaElement, TextareaProps>(
  ({ className, error, ...props }, ref) => (
    <textarea
      ref={ref}
      aria-invalid={error || undefined}
      className={cn(
        baseFieldClass,
        "px-3 py-2 min-h-[84px] leading-5 resize-y",
        error && errorFieldClass,
        className,
      )}
      {...props}
    />
  ),
);
Textarea.displayName = "Textarea";

export interface SelectProps
  extends React.SelectHTMLAttributes<HTMLSelectElement> {
  error?: boolean;
}

export const Select = React.forwardRef<HTMLSelectElement, SelectProps>(
  ({ className, children, error, ...props }, ref) => (
    <select
      ref={ref}
      aria-invalid={error || undefined}
      className={cn(
        baseFieldClass,
        "upzo-select h-9 pl-3 pr-8 cursor-pointer",
        error && errorFieldClass,
        className,
      )}
      {...props}
    >
      {children}
    </select>
  ),
);
Select.displayName = "Select";

export interface FieldProps {
  label: string;
  hint?: string;
  error?: string;
  required?: boolean;
  children: React.ReactNode;
  className?: string;
  htmlFor?: string;
}

export function Field({
  label,
  hint,
  error,
  required,
  children,
  className,
  htmlFor,
}: FieldProps) {
  return (
    <label htmlFor={htmlFor} className={cn("block space-y-1.5", className)}>
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-[12px] font-medium text-ink leading-4">
          {label}
          {required && (
            <span className="text-[var(--status-down)] ml-0.5" aria-hidden="true">
              *
            </span>
          )}
        </span>
        {hint && (
          <span className="text-[11.5px] text-muted leading-4">{hint}</span>
        )}
      </div>
      {children}
      {error && (
        <p
          role="alert"
          className="text-[11.5px] font-medium text-[var(--status-down)] leading-4"
        >
          {error}
        </p>
      )}
    </label>
  );
}
