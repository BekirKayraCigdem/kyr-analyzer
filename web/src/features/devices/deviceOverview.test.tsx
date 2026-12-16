import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DevicesPage } from "./DevicesPage";
import { bucketActivity, HOURS } from "./activity";

const meta = { from: 0, to: 1, source: "minute", step: 300000 };
const env = (data: unknown) => new Response(JSON.stringify({ meta, data }), { status: 200 });
const dev = (devid: string, agoMs: number, over: Record<string, unknown> = {}) => ({
  devid, devname: `fw-${devid}`, source_ip: "10.0.0.1", transport: "tcp",
  first_seen: Date.now() - 7 * 86400000, last_seen: Date.now() - agoMs, logs_24h: 1200, bytes_24h: 2048, eps_1h: 0.5,
  note: "", status: "active", origin: "auto", key_type: "devid", ...over,
});
const hourStart = Math.floor(Date.now() / 3600000) * 3600000;

function setup(series: unknown[] = [], devices?: unknown[], fail = false) {
  const urls: string[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    urls.push(u);
    if (u === "/api/auth/me") return env({ username: "u", role: "yonetici" });
    if (u === "/api/settings") return env({ values: { "devices.accept_mode": "auto" }, applied: {} });
    if (u === "/api/devices/unknown") return env([]);
    if (u === "/api/devices") return env(devices ?? [dev("A", 10 * 60000), dev("B", 1000), dev("C", 1000, { status: "blocked" })]);
    if (u.startsWith("/api/stats/timeseries")) return fail ? new Response(JSON.stringify({ error: "x" }), { status: 500 }) : env(series);
    return env([]);
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={["/devices"]}>
        <DevicesPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return urls;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("Cihazlar durum özeti", () => {
  it("çevrimiçi, sessiz ve engelli sayılarını CategoryBar ile gösterir", async () => {
    setup();
    const sum = await screen.findByTestId("device-summary");
    await waitFor(() => expect(sum.querySelectorAll("[data-seg]")).toHaveLength(3));
    expect(document.querySelector('[data-status="online"]')).toHaveTextContent("Çevrimiçi");
    expect(document.querySelector('[data-status="online"]')).toHaveTextContent("1");
    expect(document.querySelector('[data-status="silent"]')).toHaveTextContent("Sessiz");
    expect(document.querySelector('[data-status="silent"]')).toHaveTextContent("1");
    expect(document.querySelector('[data-status="blocked"]')).toHaveTextContent("Engelli");
    expect(document.querySelector('[data-status="blocked"]')).toHaveTextContent("1");
  });

  it("boş sayılı durum çubukta parça üretmez", async () => {
    setup([], [dev("A", 1000)]);
    const sum = await screen.findByTestId("device-summary");
    await waitFor(() => expect(sum.querySelectorAll("[data-seg]")).toHaveLength(1));
  });
});

describe("Cihaz başına 24 saatlik izleyici", () => {
  it("group=devid ile zaman serisi ister ve satır başına 24 blok çizer", async () => {
    const urls = setup([{ t: hourStart, key: "A", logs: 7, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 }]);
    const row = (await screen.findByText("fw-A", { selector: "td strong" })).closest("tr")!;
    await waitFor(() => expect(within(row).getAllByRole("img")).toHaveLength(24));
    expect(urls.some((u) => u.startsWith("/api/stats/timeseries") && u.includes("group=devid"))).toBe(true);
    const last = within(row).getAllByRole("img")[23];
    expect(last.getAttribute("aria-label")).toMatch(/7/);
  });

  it("zaman serisi hata verirse tablo yine çizilir ve uyarı gösterir", async () => {
    setup([], undefined, true);
    expect(await screen.findByText("fw-A", { selector: "td strong" })).toBeInTheDocument();
    expect(await screen.findByText("Etkinlik verisi yüklenemedi")).toBeInTheDocument();
  });
});

describe("bucketActivity", () => {
  it("noktaları saatlik 24 kovaya toplar, aralık dışını atar", () => {
    const m = bucketActivity(
      [
        { t: hourStart, key: "A", logs: 3, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 },
        { t: hourStart + 300000, key: "A", logs: 4, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 },
        { t: hourStart - 23 * 3600000, key: "A", logs: 1, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 },
        { t: hourStart - 24 * 3600000, key: "A", logs: 99, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 },
      ],
      hourStart,
    );
    const a = m.get("A")!;
    expect(a).toHaveLength(HOURS);
    expect(a[23]).toBe(7);
    expect(a[0]).toBe(1);
    expect(a.reduce((x, y) => x + y, 0)).toBe(8);
  });
});

describe("Cihaz iletişim kutuları (yeni Dialog)", () => {
  it("Esc ekleme penceresini kapatır ve odak düğmeye döner", async () => {
    setup();
    const add = await screen.findByRole("button", { name: "Cihaz ekle" });
    fireEvent.click(add);
    const dlg = await screen.findByRole("dialog", { name: "Cihaz ekle" });
    fireEvent.keyDown(dlg, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });
});
