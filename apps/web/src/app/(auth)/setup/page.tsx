"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { ArrowRight, Check, ShieldCheck } from "lucide-react";
import { api, ApiError } from "@/lib/api";
import { cn } from "@/lib/utils";
import { useAuth } from "@/components/providers";
import { BrandMark } from "@/components/brand-mark";
import { ThemeToggle } from "@/components/theme-toggle";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";

const ONBOARDING_STEPS = [
  "1. Create admin account",
  "2. Add your first monitor",
  "3. Connect alerts & status page",
] as const;

export default function SetupPage() {
  const router = useRouter();
  const { setUser } = useAuth();
  const [checking, setChecking] = useState(true);
  const [alreadyConfigured, setAlreadyConfigured] = useState(false);

  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    let active = true;
    api
      .checkSetup()
      .then((res) => {
        if (!active) return;
        if (!res.needs_setup) {
          setAlreadyConfigured(true);
        }
        setChecking(false);
      })
      .catch(() => {
        if (active) setChecking(false);
      });
    return () => {
      active = false;
    };
  }, []);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    if (!name.trim()) {
      setError("Enter your display name.");
      return;
    }
    if (!email.trim() || !email.includes("@")) {
      setError("Enter a valid administrator email address.");
      return;
    }
    if (password.length < 8) {
      setError("Password must be at least 8 characters long.");
      return;
    }
    setSubmitting(true);
    try {
      const res = await api.setup({
        name: name.trim(),
        email: email.trim(),
        password,
      });
      setUser(res.user);
      router.replace("/");
    } catch (err) {
      if (err instanceof ApiError && err.status === 409) {
        setAlreadyConfigured(true);
      } else {
        setError(
          err instanceof Error ? err.message : "Could not complete setup.",
        );
      }
    } finally {
      setSubmitting(false);
    }
  };

  const passwordMet = password.length >= 8;

  return (
    <div className="relative min-h-dvh bg-shell flex flex-col overflow-hidden">
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-x-0 top-0 h-[360px] upzo-grid-bg opacity-65"
      />

      <header className="relative z-10 mx-auto flex w-full max-w-5xl items-center justify-between px-6 py-5">
        <Link
          href="/welcome"
          className="inline-flex items-center gap-2.5 rounded-lg text-[15px] font-semibold tracking-[-0.02em] text-ink hover:opacity-85 transition-opacity focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--ring)]"
        >
          <BrandMark size={22} />
          <span>Upzo</span>
        </Link>
        <ThemeToggle variant="icon" className="rounded-lg" />
      </header>

      <main className="relative z-10 flex flex-1 items-center justify-center px-4 pb-16 pt-4">
        <div className="w-full max-w-[424px] rounded-2xl border border-border bg-surface p-8 shadow-[var(--shadow-lg)] animate-fade-in">
          {checking ? (
            <div className="space-y-4">
              <Skeleton className="h-5 w-28 rounded-full" />
              <Skeleton className="h-6 w-52" />
              <Skeleton className="h-4 w-64" />
              <div className="space-y-3 pt-2">
                <Skeleton className="h-9 w-full rounded-lg" />
                <Skeleton className="h-9 w-full rounded-lg" />
                <Skeleton className="h-9 w-full rounded-lg" />
              </div>
            </div>
          ) : alreadyConfigured ? (
            <div className="space-y-5 animate-panel-in">
              <div className="flex h-10 w-10 items-center justify-center rounded-xl border border-border bg-subtle text-ink shadow-[var(--shadow-xs)]">
                <ShieldCheck className="h-5 w-5" strokeWidth={1.6} />
              </div>
              <div>
                <h1 className="text-[20px] font-semibold tracking-[-0.025em] text-ink leading-tight">
                  Instance already configured
                </h1>
                <p className="mt-1 text-[13px] text-secondary leading-5">
                  An administrator account already exists for this Upzo
                  instance. Sign in to access your workspace.
                </p>
              </div>
              <Link href="/login" className="block">
                <Button variant="primary" size="md" className="w-full">
                  Go to sign in
                  <ArrowRight className="h-3.5 w-3.5" strokeWidth={1.7} />
                </Button>
              </Link>
            </div>
          ) : (
            <div className="space-y-6 animate-panel-in">
              <div>
                <div className="mb-3 inline-flex items-center gap-1.5 rounded-full border border-border bg-subtle px-2.5 py-0.5 text-[11px] font-medium text-secondary">
                  Initial setup
                </div>
                <h1 className="text-[20px] font-semibold tracking-[-0.025em] text-ink leading-tight">
                  Welcome to Upzo
                </h1>
                <p className="mt-1 text-[13px] text-secondary leading-5">
                  Create your primary administrator account to unlock the
                  monitoring control plane.
                </p>
              </div>

              <form onSubmit={handleSubmit} className="space-y-4" noValidate>
                <Field label="Name" required>
                  <Input
                    type="text"
                    autoComplete="name"
                    placeholder="Alex Rivera"
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    autoFocus
                  />
                </Field>

                <Field label="Email" required>
                  <Input
                    type="email"
                    autoComplete="email"
                    placeholder="admin@company.com"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                  />
                </Field>

                <div className="space-y-1.5">
                  <Field label="Password" hint="Min 8 characters" required>
                    <Input
                      type="password"
                      autoComplete="new-password"
                      placeholder="Choose a strong password"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                    />
                  </Field>
                  <div
                    className={cn(
                      "flex items-center gap-1.5 text-[11.5px] transition-colors",
                      passwordMet
                        ? "text-[var(--status-up)] font-medium"
                        : "text-muted",
                    )}
                  >
                    <Check
                      className={cn(
                        "h-3 w-3 shrink-0 transition-opacity",
                        passwordMet ? "opacity-100" : "opacity-45",
                      )}
                      strokeWidth={2}
                    />
                    <span>Min 8 characters</span>
                  </div>
                </div>

                {error && (
                  <div
                    role="alert"
                    className="rounded-xl border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-3.5 py-2.5 text-xs font-medium text-[var(--status-down)]"
                  >
                    {error}
                  </div>
                )}

                <Button
                  type="submit"
                  variant="primary"
                  size="md"
                  loading={submitting}
                  className="w-full"
                >
                  Create workspace
                  <ArrowRight className="h-3.5 w-3.5" strokeWidth={1.7} />
                </Button>
              </form>

              <div className="border-t border-border pt-5">
                <div className="text-[11px] font-semibold uppercase tracking-[0.06em] text-muted">
                  What happens next
                </div>
                <ol className="mt-2.5 space-y-1.5">
                  {ONBOARDING_STEPS.map((step, index) => (
                    <li
                      key={step}
                      className={cn(
                        "flex items-center gap-2 text-[12.5px] leading-5",
                        index === 0
                          ? "font-medium text-ink"
                          : "text-secondary",
                      )}
                    >
                      <span
                        aria-hidden="true"
                        className={cn(
                          "h-1.5 w-1.5 shrink-0 rounded-full",
                          index === 0 ? "bg-[var(--status-up)]" : "bg-border-strong",
                        )}
                      />
                      <span>{step}</span>
                    </li>
                  ))}
                </ol>
              </div>
            </div>
          )}
        </div>
      </main>
    </div>
  );
}
