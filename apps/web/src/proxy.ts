import { NextRequest, NextResponse } from "next/server";

const API_ORIGIN = (process.env.UPZO_API_URL || "http://localhost:8080").replace(
  /\/$/,
  "",
);

const cache = new Map<string, { slug: string | null; expiresAt: number }>();
const CACHE_TTL_MS = 30_000;

function isLocalOrIP(host: string): boolean {
  if (
    host === "localhost" ||
    host === "127.0.0.1" ||
    host === "::1" ||
    host === "[::1]"
  ) {
    return true;
  }
  return /^\d{1,3}(\.\d{1,3}){3}$/.test(host);
}

async function resolveCustomDomain(host: string): Promise<string | null> {
  const now = Date.now();
  const cached = cache.get(host);
  if (cached && cached.expiresAt > now) {
    return cached.slug;
  }
  let slug: string | null = null;
  try {
    const res = await fetch(
      `${API_ORIGIN}/api/v1/public/custom-domain?domain=${encodeURIComponent(host)}`,
      { cache: "no-store" },
    );
    if (res.ok) {
      const data = (await res.json()) as { slug?: unknown };
      if (typeof data.slug === "string" && data.slug) slug = data.slug;
    }
  } catch {
    // API unavailable: do not rewrite; normal app routing handles it.
  }
  if (cache.size > 500) cache.clear();
  cache.set(host, { slug, expiresAt: now + CACHE_TTL_MS });
  return slug;
}

export default async function proxy(request: NextRequest) {
  const hostHeader = request.headers.get("host") ?? "";
  const host = (hostHeader.split(":")[0] ?? "").toLowerCase();
  if (!host || isLocalOrIP(host)) {
    return NextResponse.next();
  }

  const { pathname } = request.nextUrl;
  if (
    pathname.startsWith("/api/") ||
    pathname.startsWith("/_next/") ||
    pathname.startsWith("/status/") ||
    pathname === "/favicon.ico"
  ) {
    return NextResponse.next();
  }

  const slug = await resolveCustomDomain(host);
  if (!slug) {
    return NextResponse.next();
  }

  const url = request.nextUrl.clone();
  url.pathname = `/status/${slug}`;
  return NextResponse.rewrite(url);
}

export const config = {
  matcher: ["/((?!_next/static|_next/image|favicon.ico).*)"],
};
