import type { Metadata } from "next";
import { LandingView } from "@/components/landing/landing-view";

export const metadata: Metadata = {
  title: "Upzo: Open-source uptime monitoring and status pages",
  description:
    "Self-hosted uptime monitoring across HTTP, TCP, DNS, TLS, ICMP ping, domain expiry, and heartbeats with multi-region quorum, PagerDuty and Opsgenie routing, Telegram incident actions, team roles with TOTP 2FA, and public status pages.",
};

export default function WelcomePage() {
  return <LandingView />;
}
