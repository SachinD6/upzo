import { buildApiUrl } from "./utils";
import type {
  ApiKey,
  ChannelType,
  CheckResult,
  ConfigSyncResult,
  HealthResponse,
  Incident,
  IncidentSeverity,
  IncidentStatus,
  MaintenanceWindow,
  Monitor,
  MonitorDetailResponse,
  MonitorPayload,
  NotificationChannel,
  OverviewResponse,
  ProbeNode,
  PublicStatusPayload,
  StatusPage,
  StatusPagePayload,
  LoginResponse,
  User,
} from "./types";

export class ApiError extends Error {
  readonly status: number;
  readonly body: unknown;

  constructor(message: string, status: number, body?: unknown) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.body = body;
  }
}

interface RequestOptions extends RequestInit {
  raw?: boolean;
}

async function request<T>(
  path: string,
  options: RequestOptions = {},
): Promise<T> {
  const { raw, headers, body, ...rest } = options;
  const reqHeaders = new Headers(headers);
  if (body && typeof body === "string" && !reqHeaders.has("Content-Type")) {
    reqHeaders.set("Content-Type", "application/json");
  }

  const res = await fetch(buildApiUrl(path), {
    ...rest,
    headers: reqHeaders,
    body,
    credentials: "include",
    cache: "no-store",
  });

  if (!res.ok) {
    let message = `Request failed (${res.status})`;
    let payload: unknown = null;
    const text = await res.text().catch(() => "");
    if (text) {
      try {
        payload = JSON.parse(text);
        if (
          payload &&
          typeof payload === "object" &&
          "error" in payload &&
          typeof (payload as { error: unknown }).error === "string"
        ) {
          message = (payload as { error: string }).error;
        } else if (
          payload &&
          typeof payload === "object" &&
          "message" in payload &&
          typeof (payload as { message: unknown }).message === "string"
        ) {
          message = (payload as { message: string }).message;
        }
      } catch {
        message = text.slice(0, 200);
      }
    }
    throw new ApiError(message, res.status, payload);
  }

  if (raw) {
    return (await res.text()) as T;
  }

  if (res.status === 204) {
    return undefined as T;
  }

  const contentType = res.headers.get("content-type") ?? "";
  if (contentType.includes("application/json")) {
    return (await res.json()) as T;
  }
  const text = await res.text();
  if (!text) return undefined as T;
  try {
    return JSON.parse(text) as T;
  } catch {
    return text as T;
  }
}

export const api = {
  // Health
  health: () => request<HealthResponse>("/healthz"),

  // Auth
  checkSetup: () => request<{ needs_setup: boolean }>("/api/v1/auth/setup"),
  setup: (payload: { email: string; name: string; password: string }) =>
    request<{ user: User }>("/api/v1/auth/setup", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  login: (payload: { email: string; password: string }) =>
    request<LoginResponse>("/api/v1/auth/login", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  verify2FA: (payload: { pending_token: string; code: string }) =>
    request<{ user: User }>("/api/v1/auth/2fa/verify", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  setup2FA: () =>
    request<{ secret: string; otpauth_url: string }>("/api/v1/auth/2fa/setup", {
      method: "POST",
    }),
  enable2FA: (code: string) =>
    request<{ ok: boolean; totp_enabled: boolean }>("/api/v1/auth/2fa/enable", {
      method: "POST",
      body: JSON.stringify({ code }),
    }),
  disable2FA: (code: string) =>
    request<{ ok: boolean; totp_enabled: boolean }>("/api/v1/auth/2fa/disable", {
      method: "POST",
      body: JSON.stringify({ code }),
    }),
  logout: () =>
    request<void>("/api/v1/auth/logout", {
      method: "POST",
    }),
  me: () => request<{ user: User }>("/api/v1/auth/me"),

  listUsers: () => request<{ users: User[] }>("/api/v1/users"),
  createUser: (payload: {
    email: string;
    name: string;
    password: string;
    role: string;
  }) =>
    request<{ user: User }>("/api/v1/users", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  deleteUser: (id: string) =>
    request<void>(`/api/v1/users/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),

  // Overview
  overview: () => request<OverviewResponse>("/api/v1/overview"),

  // Monitors
  listMonitors: (params?: { status?: string; tag?: string; q?: string }) => {
    const sp = new URLSearchParams();
    if (params?.status) sp.set("status", params.status);
    if (params?.tag) sp.set("tag", params.tag);
    if (params?.q) sp.set("q", params.q);
    const qs = sp.toString();
    return request<{ monitors: Monitor[] }>(
      `/api/v1/monitors${qs ? `?${qs}` : ""}`,
    );
  },
  getMonitor: (id: string) =>
    request<MonitorDetailResponse>(`/api/v1/monitors/${encodeURIComponent(id)}`),
  createMonitor: (payload: MonitorPayload) =>
    request<Monitor>("/api/v1/monitors", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  updateMonitor: (id: string, payload: Partial<MonitorPayload>) =>
    request<Monitor>(`/api/v1/monitors/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: JSON.stringify(payload),
    }),
  deleteMonitor: (id: string) =>
    request<void>(`/api/v1/monitors/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  pauseMonitor: (id: string, paused: boolean) =>
    request<Monitor>(`/api/v1/monitors/${encodeURIComponent(id)}/pause`, {
      method: "POST",
      body: JSON.stringify({ paused }),
    }),
  runCheck: (id: string) =>
    request<CheckResult>(`/api/v1/monitors/${encodeURIComponent(id)}/check`, {
      method: "POST",
    }),
  importMonitors: (payload: {
    monitors?: MonitorPayload[] | unknown;
    format?: "yaml";
    yaml?: string;
  }) =>
    request<{ created: Monitor[]; errors: Array<{ index: number; slug?: string; error: string }> }>(
      "/api/v1/monitors/import",
      {
        method: "POST",
        body: JSON.stringify(payload),
      },
    ),

  // Incidents
  listIncidents: (status?: string) => {
    const qs = status ? `?status=${encodeURIComponent(status)}` : "";
    return request<{ incidents: Incident[] }>(`/api/v1/incidents${qs}`);
  },
  getIncident: (id: string) =>
    request<Incident>(`/api/v1/incidents/${encodeURIComponent(id)}`),
  createIncident: (payload: {
    monitor_id?: string | null;
    title: string;
    summary: string;
    severity: IncidentSeverity;
    status?: IncidentStatus;
    public?: boolean;
  }) =>
    request<Incident>("/api/v1/incidents", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  addIncidentUpdate: (
    id: string,
    payload: { status: IncidentStatus; message: string },
  ) =>
    request<Incident>(`/api/v1/incidents/${encodeURIComponent(id)}/updates`, {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  ackIncident: (id: string, by?: string) =>
    request<Incident>(`/api/v1/incidents/${encodeURIComponent(id)}/ack`, {
      method: "POST",
      body: JSON.stringify(by ? { by } : {}),
    }),

  // Maintenance Windows
  listMaintenance: () =>
    request<{ windows: MaintenanceWindow[] }>("/api/v1/maintenance"),
  createMaintenance: (payload: {
    title: string;
    message: string;
    monitor_ids: string[];
    starts_at: string;
    ends_at: string;
    recurrence?: "" | "daily" | "weekly";
  }) =>
    request<MaintenanceWindow>("/api/v1/maintenance", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  deleteMaintenance: (id: string) =>
    request<void>(`/api/v1/maintenance/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),

  // Channels
  listChannels: () =>
    request<{ channels: NotificationChannel[] }>("/api/v1/channels"),
  createChannel: (payload: {
    name: string;
    type: ChannelType;
    config: Record<string, unknown>;
    events: string[];
    enabled: boolean;
  }) =>
    request<NotificationChannel>("/api/v1/channels", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  updateChannel: (
    id: string,
    payload: {
      name: string;
      type: ChannelType;
      config: Record<string, unknown>;
      events: string[];
      enabled: boolean;
    },
  ) =>
    request<NotificationChannel>(`/api/v1/channels/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: JSON.stringify(payload),
    }),
  deleteChannel: (id: string) =>
    request<void>(`/api/v1/channels/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),
  testChannel: (id: string) =>
    request<{ ok: boolean; error?: string }>(
      `/api/v1/channels/${encodeURIComponent(id)}/test`,
      { method: "POST" },
    ),

  // Status Pages (Admin)
  listStatusPages: () =>
    request<{ pages: StatusPage[] }>("/api/v1/status-pages"),
  createStatusPage: (payload: StatusPagePayload) =>
    request<StatusPage>("/api/v1/status-pages", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  updateStatusPage: (id: string, payload: StatusPagePayload) =>
    request<StatusPage>(`/api/v1/status-pages/${encodeURIComponent(id)}`, {
      method: "PUT",
      body: JSON.stringify(payload),
    }),
  deleteStatusPage: (id: string) =>
    request<void>(`/api/v1/status-pages/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),

  // Public Status Page (inspects X-Upzo-Cache + supports ETag/304)
  getPublicStatus: async (
    slug: string,
    etag?: string | null,
  ): Promise<{
    notModified: boolean;
    data: PublicStatusPayload | null;
    cacheHeader: string | null;
    etag: string | null;
  }> => {
    const headers: Record<string, string> = {};
    if (etag) headers["If-None-Match"] = etag;
    const res = await fetch(
      buildApiUrl(`/api/v1/public/status/${encodeURIComponent(slug)}`),
      { headers, credentials: "include", cache: "no-cache" },
    );
    const cacheHeader = res.headers.get("X-Upzo-Cache");
    const nextEtag = res.headers.get("ETag");

    if (res.status === 304) {
      return { notModified: true, data: null, cacheHeader, etag: nextEtag ?? etag ?? null };
    }
    if (!res.ok) {
      let msg = `Status page unavailable (${res.status})`;
      try {
        const json = (await res.json()) as { error?: string };
        if (json?.error) msg = json.error;
      } catch {
        // ignore parse errors
      }
      throw new ApiError(msg, res.status);
    }
    const data = (await res.json()) as PublicStatusPayload;
    return { notModified: false, data, cacheHeader, etag: nextEtag };
  },
  unlockStatusPage: (slug: string, password: string) =>
    request<{ ok: boolean }>(
      `/api/v1/public/status/${encodeURIComponent(slug)}/unlock`,
      {
        method: "POST",
        body: JSON.stringify({ password }),
      },
    ),
  subscribeStatusPage: (
    slug: string,
    payload: { type: "email" | "webhook"; target: string },
  ) =>
    request<{ ok: boolean; verification?: string }>(
      `/api/v1/public/status/${encodeURIComponent(slug)}/subscribe`,
      {
        method: "POST",
        body: JSON.stringify(payload),
      },
    ),

  // Probes
  listProbes: () => request<{ probes: ProbeNode[] }>("/api/v1/probes"),
  createProbe: (payload: {
    name: string;
    region: string;
    is_private: boolean;
  }) =>
    request<{ probe: ProbeNode; token: string }>("/api/v1/probes", {
      method: "POST",
      body: JSON.stringify(payload),
    }),
  deleteProbe: (id: string) =>
    request<void>(`/api/v1/probes/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),

  // API Keys
  listApiKeys: () => request<{ keys: ApiKey[] }>("/api/v1/api-keys"),
  createApiKey: (name: string) =>
    request<{ key: ApiKey; token: string }>("/api/v1/api-keys", {
      method: "POST",
      body: JSON.stringify({ name }),
    }),
  deleteApiKey: (id: string) =>
    request<void>(`/api/v1/api-keys/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),

  // Config-as-Code YAML
  exportYaml: () => request<string>("/api/v1/config/yaml", { raw: true }),
  importYaml: (yamlText: string) =>
    request<ConfigSyncResult>("/api/v1/config/yaml", {
      method: "POST",
      headers: { "Content-Type": "text/yaml" },
      body: yamlText,
    }),
};
