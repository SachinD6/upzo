"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowLeft, ArrowRight, ShieldCheck } from "lucide-react";
import { api, ApiError } from "@/lib/api";
import { useAuth } from "@/components/providers";
import { BrandMark } from "@/components/brand-mark";
import { ThemeToggle } from "@/components/theme-toggle";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";

export default function LoginPage() {
  const router = useRouter();
  const { setUser } = useAuth();
  const [checking, setChecking] = useState(true);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [pendingToken, setPendingToken] = useState<string | null>(null);
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    let active = true;
    api
      .checkSetup()
      .then((res) => {
        if (!active) return;
        if (res.needs_setup) {
          router.replace("/setup");
          return;
        }
        setChecking(false);
      })
      .catch(() => {
        if (active) setChecking(false);
      });
    return () => {
      active = false;
    };
  }, [router]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);

    if (!pendingToken && (!email.trim() || !password)) {
      setError("Enter both your email address and password.");
      return;
    }

    setSubmitting(true);
    try {
      if (pendingToken) {
        const cleanCode = code.replace(/[\s-]+/g, "").slice(0, 6);
        if (!cleanCode) {
          setError("Enter the 6-digit code from your authenticator app.");
          setSubmitting(false);
          return;
        }
        const res = await api.verify2FA({
          pending_token: pendingToken,
          code: cleanCode,
        });
        setUser(res.user);
        router.replace("/");
        return;
      }

      const res = await api.login({ email: email.trim(), password });
      if ("needs_2fa" in res && res.needs_2fa) {
        setPendingToken(res.pending_token);
        setCode("");
        return;
      }
      setUser(res.user);
      router.replace("/");
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setError(
          pendingToken
            ? "Invalid or expired authenticator code."
            : "Invalid email or password.",
        );
      } else {
        setError(
          err instanceof Error ? err.message : "Unable to sign in right now.",
        );
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="relative min-h-dvh bg-shell flex flex-col overflow-hidden">
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-x-0 top-0 h-[340px] upzo-grid-bg opacity-65"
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
        <div className="w-full max-w-[400px] rounded-2xl border border-border bg-surface p-8 shadow-[var(--shadow-lg)] animate-fade-in">
          {checking ? (
            <div className="space-y-4">
              <Skeleton className="h-6 w-40" />
              <Skeleton className="h-4 w-60" />
              <div className="space-y-3 pt-2">
                <Skeleton className="h-9 w-full rounded-lg" />
                <Skeleton className="h-9 w-full rounded-lg" />
                <Skeleton className="h-9 w-full rounded-lg" />
              </div>
            </div>
          ) : pendingToken ? (
            <div key="totp-step" className="space-y-6 animate-panel-in">
              <div className="space-y-3">
                <div className="flex h-10 w-10 items-center justify-center rounded-xl border border-border bg-subtle text-ink shadow-[var(--shadow-xs)]">
                  <ShieldCheck className="h-5 w-5" strokeWidth={1.6} />
                </div>
                <div>
                  <h1 className="text-[20px] font-semibold tracking-[-0.025em] text-ink leading-tight">
                    Authenticator code
                  </h1>
                  <p className="mt-1 text-[13px] text-secondary leading-5">
                    Enter the 6-digit verification code from your authenticator
                    app for{" "}
                    <span className="font-medium text-ink">{email.trim()}</span>
                    .
                  </p>
                </div>
              </div>

              <form onSubmit={handleSubmit} className="space-y-4" noValidate>
                <Field label="6-digit code" required>
                  <Input
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    placeholder="000000"
                    className="h-11 font-mono text-lg tracking-[0.3em] text-center"
                    value={code}
                    onChange={(e) =>
                      setCode(e.target.value.replace(/[\s-]+/g, "").slice(0, 6))
                    }
                    autoFocus
                  />
                </Field>

                {error && (
                  <div
                    role="alert"
                    className="rounded-xl border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-3.5 py-2.5 text-xs font-medium text-[var(--status-down)]"
                  >
                    {error}
                  </div>
                )}

                <div className="space-y-2 pt-0.5">
                  <Button
                    type="submit"
                    variant="primary"
                    size="md"
                    loading={submitting}
                    className="w-full"
                  >
                    Verify & sign in
                    <ArrowRight className="h-3.5 w-3.5" strokeWidth={1.7} />
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={submitting}
                    className="w-full"
                    onClick={() => {
                      setPendingToken(null);
                      setCode("");
                      setError(null);
                    }}
                  >
                    <ArrowLeft className="h-3.5 w-3.5" strokeWidth={1.6} />
                    Back to sign in
                  </Button>
                </div>
              </form>
            </div>
          ) : (
            <div key="credentials-step" className="space-y-6 animate-panel-in">
              <div>
                <h1 className="text-[20px] font-semibold tracking-[-0.025em] text-ink leading-tight">
                  Sign in to Upzo
                </h1>
                <p className="mt-1 text-[13px] text-secondary leading-5">
                  Monitor services, coordinate incidents, and publish status
                  pages.
                </p>
              </div>

              <form onSubmit={handleSubmit} className="space-y-4" noValidate>
                <Field label="Email" required>
                  <Input
                    type="email"
                    autoComplete="email"
                    placeholder="you@company.com"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    autoFocus
                  />
                </Field>

                <Field label="Password" required>
                  <Input
                    type="password"
                    autoComplete="current-password"
                    placeholder="••••••••••••"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                  />
                </Field>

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
                  Continue
                  <ArrowRight className="h-3.5 w-3.5" strokeWidth={1.7} />
                </Button>
              </form>
            </div>
          )}
        </div>
      </main>
    </div>
  );
}
