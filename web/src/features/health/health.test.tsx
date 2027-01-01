import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Device } from "../../api/types";
import { formatDuration, formatPercent, setFormatLang } from "../../lib/format";
import { blindDevices, type Coverage } from "./coverage";
import { HealthPage } from "./HealthPage";
import { flowRows, perfRows, sortDevices, type HealthData, type PerfData } from "./health";

const MIN = 60_000;
const now = Math.floor(Date.now() / (5 * MIN)) * 5 * MIN;
const dev = (devid: string, o: Partial<Device> = {}): Device => ({
  devid, devname: devid, source_ip: "10.0.0.1", transport: "udp", first_seen: 1, last_seen: now, logs_24h: 1, bytes_24h: 0, eps_1h: 0,
  note: "", status: "active", origin: "auto", key_type: "devid", vendor: "fortinet", ...o,
});
const DEVICES = [dev("Merkez"), dev("Sube", { vendor: "paloalto", last_seen: now - 60 * MIN })];
const HEALTH: HealthData = {
  from: now - 120 * MIN, to: now, step: 5 * MIN, min_gap: 10 * MIN,
  devices: {
    Merkez: { points: [[now - 10 * MIN, 5], [now - 5 * MIN, 7]], errors: 3, silent: 0, gap_count: 0, gaps: [] },
    Sube: { points: [[now - 120 * MIN, 4], [now - 65 * MIN, 2]], errors: 0, silent: 60 * MIN, gap_count: 1, gaps: [{ from: now - 60 * MIN, to: now, open: true }] },
  },
};
const PERF: PerfData = { step: 5 * MIN, devices: { Merkez: { at: now, cpu: 92, mem: 40.5, sessions: 1234, boot: now - 26 * 60 * MIN, points: [[now, 92, 95, 40.5, 1234]] } } };
const COVERAGE: Coverage = { days: 7, devices: { Sube: { traffic: { count: 900, last: now - 50 * MIN }, denied: { count: 4, last: now - 125 * MIN } }, Merkez: { traffic: { count: 5, last: now }, threat: { count: 1, last: now } } } };

function Loc() {
  return <output data-testid="loc">{useLocation().search}</output>;
}
function setup(over: Record<string, () => Response> = {}, url = "/health") {
  const calls: string[] = [];
  const ok = (data: unknown) => new Response(JSON.stringify({ data }), { status: 200 });
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    calls.push(u);
    const path = u.split("?")[0];
    if (over[path]) return over[path]();
    return ok(path === "/api/devices" ? DEVICES : path === "/api/device-health" ? HEALTH : path === "/api/coverage" ? COVERAGE : PERF);
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}><HealthPage /><Loc /></MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => vi.unstubAllGlobals());

describe("Cihaz sağlığı", () => {
  it("kesintili cihazı üstte açar, göndermediği değeri 0 saymaz", async () => {
    setup();
    const rows = await screen.findAllByTestId("health-row");
    expect(rows[0]).toHaveTextContent("Sube");
    expect(rows[0]).toHaveTextContent("1 sa · 1 kez");
    expect(rows[0]).not.toHaveTextContent("%0");
    await waitFor(() => expect(rows[1]).toHaveTextContent("%92"));
    expect(rows[1]).toHaveTextContent("1 gün 2 sa");
    expect(await screen.findByText(/Palo Alto işlemci, bellek/)).toBeInTheDocument();
    expect(within(screen.getByTestId("health-gaps")).getByText("sürüyor")).toBeInTheDocument();
  });

  it("gelmeyen log türünü ve markaya göre nasıl açılacağını gösterir", async () => {
    setup();
    const threat = await screen.findByTestId("cov-threat");
    expect(threat).toHaveTextContent("Kayıt yok");
    expect(threat).toHaveTextContent("Ele geçirilmiş cihaz");
    expect(threat).toHaveTextContent("Vulnerability Protection");
    expect(screen.getByTestId("cov-traffic")).toHaveTextContent("Geliyor");
    expect(screen.getByTestId("cov-traffic")).toHaveTextContent("son 1 saat içinde");
    expect(screen.getByTestId("cov-denied")).toHaveTextContent("2 sa önce");
  });

  it("kör cihaz: trafik var, saldırı kaydı yok, en az bir günlük", () => {
    const ids = (c: Coverage | undefined, o: Partial<Device> = {}) => blindDevices(DEVICES.map((d) => ({ ...d, ...o })), c, now).map((d) => d.devid);
    expect(ids(COVERAGE)).toEqual(["Sube"]);
    expect([ids(undefined), ids(COVERAGE, { first_seen: now - 60 * MIN }), ids(COVERAGE, { status: "blocked" })]).toEqual([[], [], []]);
  });

  it("satır seçilince o cihazın ayrıntısı açılır", async () => {
    setup();
    fireEvent.click(await screen.findByRole("button", { name: /Merkez/ }));
    expect(screen.getByTestId("loc")).toHaveTextContent("dev=Merkez");
    expect(screen.getByRole("region", { name: "Merkez ayrıntıları" })).toBeInTheDocument();
    expect(screen.getByText("Bu aralıkta kesinti yok")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /logları/i })).toHaveAttribute("href", expect.stringContaining("devid=Merkez"));
  });

  it("cihaz filtresine uyar", async () => {
    const calls = setup({}, "/health?devid=Merkez");
    expect(await screen.findAllByTestId("health-row")).toHaveLength(1);
    expect(calls.filter((u) => /device-(health|perf)/.test(u)).every((u) => u.includes("devid=Merkez"))).toBe(true);
  });

  it("performans okunamazsa sayfanın kalanı çalışır", async () => {
    setup({ "/api/device-perf": () => new Response(JSON.stringify({ error: "x" }), { status: 500 }) });
    expect(await screen.findAllByTestId("health-row")).toHaveLength(2);
    expect(await within(screen.getByTestId("health-perf")).findByRole("button")).toBeInTheDocument();
    expect(screen.getByTestId("health-flow")).toBeInTheDocument();
  });

  it("FortiGate performans kaydı göndermiyorsa komutu gösterir", async () => {
    setup({ "/api/device-perf": () => new Response(JSON.stringify({ data: { step: 1, devices: {} } }), { status: 200 }) }, "/health?dev=Merkez");
    expect(await screen.findByText(/sys-perf-log-interval/)).toBeInTheDocument();
  });

  it("boş kovaları 0, eksik ölçümü boşluk yapar", () => {
    const f = flowRows(HEALTH.devices.Sube, HEALTH, now);
    expect(f).toHaveLength(24);
    expect(f[0].logs).toBe(4);
    expect(f[1].logs).toBe(0);
    const p = perfRows({ ...PERF.devices.Merkez, points: [[MIN, 1, 1, 1, 1], [2 * MIN, 2, 2, 2, 2], [9 * MIN, 3, 3, 3, 3]] }, MIN);
    expect(p.map((r) => r.cpu)).toEqual([1, 2, null, 3]);
    expect(sortDevices([dev("Z", { status: "blocked" }), dev("B"), dev("A")], undefined).map((d) => d.devid)).toEqual(["A", "B", "Z"]);
    expect([30_000, 125 * MIN, 1440 * MIN, 1500 * MIN].map(formatDuration)).toEqual(["1 dk", "2 sa 5 dk", "1 gün", "1 gün 1 sa"]);
    expect(formatPercent(79.5)).toBe("%79,5");
    setFormatLang("en");
    expect([formatPercent(79.5), formatDuration(125 * MIN)]).toEqual(["79.5%", "2 h 5 min"]);
    setFormatLang("tr");
  });
});
