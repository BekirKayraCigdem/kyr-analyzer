import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { I18nProvider } from "../../i18n";
import { setFormatLang } from "../../lib/format";
import { SettingsPage } from "./SettingsPage";
import { BackupsTab } from "./BackupsTab";

const def = (key: string, label: string, kind: string, extra: object = {}) => ({
  key, module: "m", label, help: "", kind, default: 0, advanced: false, enum: [], min: 0, max: null, unit: "", ...extra,
});
const defs = [
  def("retention.raw_days", "Ham log saklama süresi", "int", { help: "Bu süreden eski loglar silinir.", unit: "gün" }),
  def("retention.disk_cap_gb", "Disk üst sınırı", "int", { unit: "GB" }),
  def("profile", "Profil", "enum", { enum: [{ value: "long", label: "Uzun saklama" }, { value: "balanced", label: "Dengeli" }] }),
  def("future.setting", "Gelecekteki ayar", "bool", { help: "Sunucu metni" }),
];
const values = { "retention.raw_days": 0, "retention.disk_cap_gb": 100, profile: "balanced", "future.setting": true };
const ctr = { received: 1500, parsed: 9, parse_errors: 1, truncated: 0, written: 9, spooled: 2, spool_replayed: 0, dropped: 0, udp_kernel_drops: 0 };
const system = {
  disk_total: 1e12, disk_free: 5e11, disk_cap: 3e11, tables: [{ name: "logs", rows: 1, compressed: 1000, uncompressed: 5000, on_disk: 50e9 }],
  ratio: 5, oldest_log: 1_765_289_109_000, daily_growth: 1e9, days_left: 40, collector_last: 0, collector_alive: true,
  last_1h: ctr, last_24h: ctr, filtered_1h: 7, filtered_24h: 70, rejected_1h: 5, rejected_24h: 50,
};
const ok = (data: unknown) => new Response(JSON.stringify({ data }), { status: 200 });

beforeEach(() => localStorage.setItem("kyr.lang", "en"));
afterEach(() => {
  cleanup();
  localStorage.clear();
  setFormatLang("tr");
  vi.unstubAllGlobals();
});

const wrap = (ui: React.ReactNode) =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <I18nProvider>
        <MemoryRouter>{ui}</MemoryRouter>
      </I18nProvider>
    </QueryClientProvider>,
  );

describe("Settings (EN)", () => {
  it("maps server labels by key, falls back for unknown keys, translates consequences and errors", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init?: RequestInit) => {
        if (init?.method === "PUT") return new Response(JSON.stringify({ error: "iç hata" }), { status: 500 });
        if (url === "/api/auth/me") return ok({ username: "a", role: "yonetici" });
        if (url === "/api/settings/schema") return ok({ defs, presets: {} });
        if (url === "/api/settings") return ok({ values, applied: {} });
        if (url.startsWith("/api/system")) return ok(system);
        if (url === "/api/geoip") return ok({ sets: { country: { version: "", rows: 0, size: 0, loaded_at: null }, asn: { version: "", rows: 0, size: 0, loaded_at: null }, city: { version: "", rows: 0, size: 0, loaded_at: null } }, running: false, last_check: null, last_error: "" });
        return ok([]);
      }),
    );
    wrap(<SettingsPage />);
    expect(screen.getByRole("heading", { name: "Settings" })).toBeInTheDocument();
    expect(await screen.findByLabelText("Raw log retention period")).toBeInTheDocument();
    expect(screen.getByText("Logs older than this are deleted. 0 means unlimited.")).toBeInTheDocument();
    expect(screen.getByText("days")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Long retention" })).toBeInTheDocument();
    expect(screen.getByLabelText("Gelecekteki ayar")).toBeInTheDocument();
    expect(screen.getByText("Sunucu metni")).toBeInTheDocument();
    for (const n of ["General", "Users", "Backups"]) expect(screen.getByRole("tab", { name: n })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Disk status" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Collector health" })).toBeInTheDocument();
    expect(screen.getByText("Total disk")).toBeInTheDocument();
    expect(screen.getByRole("columnheader", { name: "Last 24 hours" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "IP database (DB-IP Lite)" })).toBeInTheDocument();

    fireEvent.change(screen.getByLabelText("Disk limit"), { target: { value: "5" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Disk limit is below current usage: the oldest days are deleted within ~5 min.")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Confirm and save" }));
    expect(await screen.findByText("internal error")).toBeInTheDocument();
  });

  it("renders the backups tab in English", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => ok([{ name: "b1.tar", size: 2048, created: "2026-12-10T10:00:00Z" }])),
    );
    wrap(<BackupsTab />);
    expect(screen.getByRole("button", { name: "Back up now" })).toBeInTheDocument();
    expect(await screen.findByRole("columnheader", { name: "Download" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Download" })).toBeInTheDocument();
  });
});
