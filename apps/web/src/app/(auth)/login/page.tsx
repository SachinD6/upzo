"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { ArrowRight } from "lucide-react";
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
    if (!email.trim() || !password) {
      setError("Enter both your email address and password.");
      return;
    }
    setSubmitting(true);
    try {
      const res = await api.login({ email: email.trim(), password });
      setUser(res.user);
      router.replace("/");
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setError("Invalid email or password.");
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
    <div className="min-h-dvh bg-canvas flex flex-col">
      <header className="flex items-center justify-between px-6 py-4">
        <div className="flex items-center gap-2 text-sm font-semibold text-ink">
          <BrandMark size={20} />
          Upzo
        </div>
        <ThemeToggle variant="icon" />
      </header>

      <main className="flex flex-1 items-center justify-center px-4 pb-16">
        <div className="w-full max-w-[380px] rounded-2xl border border-border bg-surface p-7 shadow-[var(--shadow-sm)]">
          {checking ? (
            <div className="space-y-4">
              <Skeleton className="h-6 w-36" />
              <Skeleton className="h-4 w-56" />
              <Skeleton className="h-9 w-full mt-2" />
              <Skeleton className="h-9 w-full" />
              <Skeleton className="h-9 w-full" />
            </div>
          ) : (
            <>
              <div className="mb-6">
                <h1 className="text-lg font-semibold tracking-tight text-ink">
                  Sign in to Upzo
                </h1>
                <p className="mt-1 text-[13px] text-secondary">
                  Monitor services, manage incidents, and publish status pages.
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
                    className="rounded-lg border border-[var(--status-down-border)] bg-[var(--status-down-soft)] px-3 py-2 text-xs text-[var(--status-down)]"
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
            </>
          )}
        </div>
      </main>
    </div>
  );
}
