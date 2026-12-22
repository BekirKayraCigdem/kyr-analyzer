import { render, screen, waitFor, within, fireEvent } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { renderWidget } from "./registry";
import { DEFAULT_LAYOUT, type Widget } from "../layout";


const meta = { from: 0, to: 1, source: "raw", step: 60000 };
const env = (data: unknown) => new Response(JSON.stringify({ meta, data }), { status: 200 });
const fail = (msg: string) => new Response(JSON.stringify({ error: msg }), { status: 500 });
const summary = { logs: 16633, sessions: 5, sent_bytes: 3069202, rcvd_bytes: 6781859, blocked: 14710, threats: 0, eps: 0.19 };

function stub(handler: (url: string) => Response) {
  vi.stubGlobal("fetch", vi.fn(async (url: string) => handler(url)));
}
function Loc() {
  const l = useLocation();
  return <div data-testid="loc">{l.pathname + l.search}</div>;
}
function setup(ui: ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={["/?range=24h"]}>
        {ui}
        <Loc />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}
const w = (type: Widget["type"], opts?: Widget["opts"], title?: string): Widget => ({ id: "x1", type, w: 6, opts, title });

afterEach(() => vi.unstubAllGlobals());

describe("widget'lar yeni görsel bileşenlerde", () => {
  it("top: BarList olarak çizilir ve IP anahtarı IP kartı düğmesidir", async () => {
    stub(() => env([{ key: "10.0.0.1", logs: 30, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 }, { key: "10.0.0.2", logs: 10, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 }]));
    setup(renderWidget(w("top", { dim: "srcip", metric: "logs", limit: 5 }, "Kaynaklar")));
    const list = await screen.findByRole("list", { name: "Kaynaklar" });
    expect(within(list).getAllByRole("listitem")).toHaveLength(2);
    expect(within(list).getByRole("button", { name: "10.0.0.1" })).toBeInTheDocument();
    expect(within(list).getByText("30")).toBeInTheDocument();
  });
  it("actions: halka grafik ve yüzde dökümü", async () => {
    stub(() => env([{ key: "accept", logs: 75 }, { key: "deny", logs: 25 }]));
    setup(renderWidget(w("actions")));
    expect(await screen.findByRole("img", { name: "Aksiyon dağılımı" })).toBeInTheDocument();
    expect(screen.getByText(/75% · 75/)).toBeInTheDocument();
    expect(screen.getByText(/25% · 25/)).toBeInTheDocument();
  });
  it("events: Recharts alan grafiği çizilir (ECharts yok)", async () => {
    stub(() => env([{ t: 0, key: "accept", logs: 5 }, { t: 60000, key: "deny", logs: 2 }]));
    setup(renderWidget(w("events")));
    expect(await screen.findByTestId("events-area")).toBeInTheDocument();
  });
});

describe("widget'lar", () => {
  it("threats: başlık ve değerler, IP anahtarı IpLink", async () => {
    stub((u) => (u.startsWith("/api/threats/top") ? env([{ key: "10.0.0.9", logs: 1500 }]) : env([])));
    setup(renderWidget(w("threats", { dim: "srcip", limit: 5 })));
    expect(screen.getByText("Saldırılar")).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "10.0.0.9" })).toBeInTheDocument();
    expect(screen.getByText("1,5 bin")).toBeInTheDocument();
    expect(vi.mocked(fetch).mock.calls.some((c) => String(c[0]).includes("dim=srcip") && String(c[0]).includes("limit=5"))).toBe(true);
  });

  it("logtabs: satırlar doğru sekmeye bağlanır", async () => {
    stub(() =>
      env([
        { type: "traffic", subtype: "forward", count: 100 },
        { type: "event", subtype: "vpn", count: 7 },
        { type: "event", subtype: "system", count: 3 },
      ]),
    );
    setup(renderWidget(w("logtabs")));
    expect(screen.getByText("Log kategorileri")).toBeInTheDocument();
    const vpn = await screen.findByRole("link", { name: /VPN/ });
    expect(vpn).toHaveAttribute("href", "/logs?range=24h&tab=vpn");
    expect(vpn).toHaveTextContent("7");
    expect(screen.getByRole("link", { name: /Trafik/ })).toHaveAttribute("href", "/logs?range=24h&tab=traffic");
    expect(screen.getByRole("link", { name: /Tümü/ })).toHaveAttribute("href", "/logs?range=24h");
    expect(screen.getByText("Son 24 saat")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /Tümü/ })).toHaveTextContent("110");
  });

  it("devices: sayılar ve sessiz kuralı", async () => {
    const now = Date.now();
    const d = (devid: string, last: number, status = "active") => ({ devid, devname: devid, last_seen: last, status });
    stub(() => env([d("fw1", now), d("fw2", now - 3_600_000), d("fw3", now, "blocked")]));
    setup(renderWidget(w("devices")));
    expect(screen.getByText("Cihazlar")).toBeInTheDocument();
    const box = await screen.findByTestId("widget-devices");
    await waitFor(() => expect(within(box).getByText("Toplam").nextSibling).toHaveTextContent("3"));
    expect(within(box).getByText("Etkin").nextSibling).toHaveTextContent("2");
    expect(within(box).getByText("Sessiz").nextSibling).toHaveTextContent("1");
    expect(within(box).getByText("Engelli").nextSibling).toHaveTextContent("1");
    expect(within(box).getByText("fw1")).toBeInTheDocument();
  });

  it("system: disk, toplayıcı ve sayaçlar", async () => {
    stub(() =>
      env({
        disk_total: 1e12, disk_free: 5e11, disk_cap: 2e10, days_left: 12.34, collector_alive: true,
        tables: [{ name: "logs", rows: 1, compressed: 1, uncompressed: 1, on_disk: 5e9 }],
        last_1h: { written: 1200 }, filtered_1h: 30, rejected_1h: 4, geoip_version: "2026-12",
      }),
    );
    setup(renderWidget(w("system")));
    expect(screen.getByText("Sistem durumu")).toBeInTheDocument();
    expect(await screen.findByText("Çalışıyor")).toBeInTheDocument();
    expect(screen.getByText(/5,0\sGB\s\/\s20,0\sGB/)).toBeInTheDocument();
    expect(screen.getByText(/12,3 gün/)).toBeInTheDocument();
    expect(screen.getByText("2026-12")).toBeInTheDocument();
  });

  it("system: toplayıcı durdu", async () => {
    stub(() => env({ disk_cap: 0, days_left: 0, tables: [], collector_alive: false, last_1h: {}, geoip_version: "" }));
    setup(renderWidget(w("system")));
    expect(await screen.findByText("Durdu")).toBeInTheDocument();
  });

  it("recent: satıra tıklayınca sayfadan ayrılmadan ayrıntı açılır", async () => {
    stub((u) => {
      if (u.startsWith("/api/logs/abc-1")) return env({ id: "abc-1", ts: 1, msg: "merhaba" });
      if (u.startsWith("/api/logs?")) {
        return env({ rows: [{ id: "abc-1", ts: 1, devid: "fw1", type: "traffic", srcip: "10.0.0.1", dstip: "8.8.8.8", action: "accept", msg: "merhaba" }], next: "" });
      }
      return env([]);
    });
    setup(renderWidget(w("recent", { limit: 20 })));
    expect(screen.getByText("Son loglar")).toBeInTheDocument();
    const cell = await screen.findByText("accept");
    const call = String(vi.mocked(fetch).mock.calls.find((c) => String(c[0]).startsWith("/api/logs?"))![0]);
    expect(call).toContain("limit=20");
    expect(call).toContain("columns=ts%2Cdevid%2Ctype%2Csrcip%2Cdstip%2Caction%2Cmsg");
    fireEvent.click(cell);
    expect(await screen.findByRole("dialog", { name: "Log ayrıntısı" })).toBeInTheDocument();
    expect(screen.getByTestId("loc")).toHaveTextContent("/?range=24h");
  });

  it("recent: IP bağlantısı ayrıntıyı açmaz", async () => {
    stub((u) => (u.startsWith("/api/logs?") ? env({ rows: [{ id: "a-1", ts: 1, srcip: "10.0.0.1" }], next: "" }) : env([])));
    setup(renderWidget(w("recent", { limit: 10 })));
    fireEvent.click(await screen.findByRole("button", { name: "10.0.0.1" }));
    expect(screen.queryByRole("dialog", { name: "Log ayrıntısı" })).toBeNull();
  });

  it("top with sessions metric formats a count", async () => {
    stub(() => env([{ key: "app1", logs: 1, sessions: 2500, sent_bytes: 0, rcvd_bytes: 0 }]));
    setup(renderWidget(w("top", { dim: "app", metric: "sessions", limit: 5 })));
    expect(await screen.findByText("2,5 bin")).toBeInTheDocument();
    const call = String(vi.mocked(fetch).mock.calls[0][0]);
    expect(call).toContain("limit=5");
    expect(call).toContain("metric=sessions");
  });

  it("özel başlık varsayılan adın yerine geçer", async () => {
    stub(() => env([]));
    setup(renderWidget(w("top", { dim: "app", metric: "logs", limit: 10 }, "Uygulamalar")));
    expect(screen.getByText("Uygulamalar")).toBeInTheDocument();
  });

  it("widget error is isolated", async () => {
    stub((u) => {
      if (u.startsWith("/api/system")) return fail("sistem hatası");
      if (u.startsWith("/api/stats/summary")) return env(summary);
      return env([]);
    });
    setup(
      <>
        {renderWidget({ ...w("system"), id: "a" })}
        {renderWidget({ ...w("kpis"), id: "b" })}
      </>,
    );
    expect(await screen.findByText("sistem hatası")).toBeInTheDocument();
    expect(await screen.findByText("16,6 bin")).toBeInTheDocument();
  });

  it("varsayılan düzen bugünkü sayfanın başlıklarını korur", async () => {
    stub((u) => (u.startsWith("/api/stats/summary") ? env(summary) : env([])));
    setup(<>{DEFAULT_LAYOUT.widgets.map((x) => renderWidget(x))}</>);
    for (const t of ["Olaylar", "Kaynak IP (trafik)", "Hedef IP (trafik)", "Uygulama", "Hedef ülke", "Aksiyon dağılımı"]) {
      expect(screen.getByRole("heading", { name: t })).toBeInTheDocument();
    }
    expect(screen.queryByText("Olay grafiği")).toBeNull();
    expect(await screen.findByText("16,6 bin")).toBeInTheDocument();
  });
});
