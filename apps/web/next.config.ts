import type { NextConfig } from "next";

const apiOrigin = (process.env.UPZO_API_URL || "http://localhost:8080").replace(/\/$/, "");

const nextConfig: NextConfig = {
  output: "standalone",
  reactStrictMode: true,
  poweredByHeader: false,
  async rewrites() {
    // Only proxy when NEXT_PUBLIC_API_URL is empty (same-origin cookie mode).
    if (process.env.NEXT_PUBLIC_API_URL) {
      return [];
    }
    return [
      {
        source: "/api/v1/:path*",
        destination: `${apiOrigin}/api/v1/:path*`,
      },
      {
        source: "/healthz",
        destination: `${apiOrigin}/healthz`,
      },
      {
        source: "/readyz",
        destination: `${apiOrigin}/readyz`,
      },
    ];
  },
};

export default nextConfig;
