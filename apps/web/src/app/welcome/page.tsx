import type { Metadata } from "next";
import { LandingView } from "@/components/landing/landing-view";

export const metadata: Metadata = {
  title: "Upzo: Open-source uptime monitoring and status pages",
  description:
    "Self-hosted uptime monitoring with multi-region quorum checks, HTTP timing waterfalls, Telegram alerts, and public status pages.",
};

export default function WelcomePage() {
  return <LandingView />;
}
