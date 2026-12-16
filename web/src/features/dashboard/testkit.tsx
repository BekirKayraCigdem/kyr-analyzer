import { render } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { vi } from "vitest";
import { I18nProvider } from "../../i18n";
import { DashboardPage } from "./DashboardPage";

// Test yardımcıları: durumlu sahte API + DashboardPage çizimi.
export const meta = { from: 0, to: 1, source: "hour", step: 3600000 };
export const env = (data: unknown) => new Response(JSON.stringify({ meta, data }), { status: 200 });
export const fail = (msg = "sorgu zaman aşımı") => new Response(JSON.stringify({ error: msg }), { status: 500 });

export type Call = { url: string; method: string; body?: unknown };

export const dev = (devid: string, agoMs: number, over: Record<string, unknown> = {}) => ({
  devid, devname: `fw-${devid}`, source_ip: `10.0.0.${devid.charCodeAt(0) - 64}`, transport: "tcp",
  first_seen: Date.now() - 86400000, last_seen: Date.now() - agoMs, logs_24h: 1200, bytes_24h: 2048, eps_1h: 0.5,
  note: "", status: "active", origin: "auto", key_type: "devid", ...over,
});

export type Opts = {
  role?: string;
  devices?: Record<string, unknown>[];
  summary?: Record<string, number>;
  series?: unknown[];
  seriesType?: unknown[]; // group=type (tehdit serisi)
  feed?: { active: unknown[]; events: unknown[] };
  top?: unknown[];
  fail?: Partial<Record<"summary" | "series" | "seriesType" | "feed" | "devices", () => boolean>>;
  patch?: (c: Call) => Response | undefined;
  hang?: Partial<Record<"summary" | "series" | "feed" | "devices", boolean>>;
};

export const SUMMARY = { logs: 16633, sessions: 5, sent_bytes: 1, rcvd_bytes: 1, blocked: 14710, threats: 3, eps: 0.19 };

export function stubApi(o: Opts = {}) {
  const calls: Call[] = [];
  const devices = o.devices ?? [dev("A", 60_000), dev("B", 10 * 60_000), dev("C", 1000, { status: "blocked" })];
  const hang = () => new Promise<Response>(() => {});
  vi.stubGlobal(
    "fetch",
    vi.fn(async (u: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      const call: Call = { url: u, method, body: init?.body ? JSON.parse(String(init.body)) : undefined };
      calls.push(call);
      if (method === "PATCH") {
        const custom = o.patch?.(call);
        if (custom) return custom;
        const id = decodeURIComponent(u.split("/").pop()!);
        const d = devices.find((x) => x.devid === id);
        if (d) d.status = (call.body as { status: string }).status;
        return new Response(null, { status: 204 });
      }
      if (u === "/api/auth/me") return env({ username: "u", role: o.role ?? "yonetici" });
      if (u.startsWith("/api/stats/summary")) return o.hang?.summary ? hang() : o.fail?.summary?.() ? fail() : env(o.summary ?? SUMMARY);
      if (u.startsWith("/api/stats/timeseries") && u.includes("group=type")) return o.fail?.seriesType?.() ? fail() : env(o.seriesType ?? []);
      if (u.startsWith("/api/stats/timeseries")) return o.hang?.series ? hang() : o.fail?.series?.() ? fail() : env(o.series ?? []);
      if (u.startsWith("/api/stats/top")) return env(o.top ?? [{ key: "A", logs: 900 }, { key: "B", logs: 12 }]);
      if (u === "/api/alerts/feed") return o.hang?.feed ? hang() : o.fail?.feed?.() ? fail() : env(o.feed ?? { active: [], events: [] });
      if (u === "/api/devices") return o.hang?.devices ? hang() : o.fail?.devices?.() ? fail() : env(devices);
      return env([]);
    }),
  );
  return { calls, devices };
}

export function Loc() {
  const l = useLocation();
  return <div data-testid="loc">{l.pathname + l.search}</div>;
}

export function renderDashboard(entry = "/?range=24h") {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <I18nProvider>
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={[entry]}>
          <DashboardPage />
          <Loc />
        </MemoryRouter>
      </QueryClientProvider>
    </I18nProvider>,
  );
}
