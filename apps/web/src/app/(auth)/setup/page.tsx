"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { ArrowRight, ShieldCheck } from "lucide-react";
import { api, ApiError } from "@/lib/api";
import { useAuth } from "@/components/providers";
import { BrandMark } from "@/components/brand-mark";
import { ThemeToggle } from "@/components/theme-toggle";
import { Button } from "@/components/ui/button";
import { Field, Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";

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
        <div className="w-full max-w-[400px] rounded-2xl border border-border bg-surface p-7 shadow-[var(--shadow-sm)]">
          {checking ? (
            <div className="space-y-4">
              <Skeleton className="h-6 w-44" />
              <Skeleton className="h-4 w-64" />
              <Skeleton className="h-9 w-full mt-2" />
              <Skeleton className="h-9 w-full" />
              <Skeleton className="h-9 w-full" />
            </div>
          ) : alreadyConfigured ? (
            <div className="space-y-4">
              <div className="flex h-10 w-10 items-center justify-center rounded-lg border border-border bg-subtle text-ink">
                <ShieldCheck className="h-5 w-5" strokeWidth={1.5} />
              </div>
              <div>
                <h1 className="text-lg font-semibold tracking-tight text-ink">
                  Instance already configured
                </h1>
                <p className="mt-1 text-[13px] text-secondary leading-5">
                  An administrator account already exists for this Upzo instance. Sign in to continue.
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
            <>
              <div className="mb-6">
                <div className="mb-3 inline-flex items-center gap-1.5 rounded-full border border-border bg-subtle px-2.5 py-0.5 text-[11px] font-medium text-secondary">
                  Initial setup
                </div>
                <h1 className="text-lg font-semibold tracking-tight text-ink">
                  Create administrator account
                </h1>
                <p className="mt-1 text-[13px] text-secondary leading-5">
                  Set up the first operator account to unlock your monitoring dashboard.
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

                <Field label="Password" hint="Min 8 characters" required>
                  <Input
                    type="password"
                    autoComplete="new-password"
                    placeholder="Choose a strong password"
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
                  Create workspace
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
