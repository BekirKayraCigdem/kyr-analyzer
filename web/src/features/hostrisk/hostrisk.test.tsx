import { fireEvent, render, screen, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import * as csv from "../../lib/csv";
import { HostRiskPage } from "./HostRiskPage";
import type { RiskHost } from "./hostrisk";

const now = Date.now();
const host = (o: Partial<RiskHost>): RiskHost => ({
  ip: "10.0.0.9", name: "", users: [], devids: ["FG1"], score: 5, level: "low", reasons: [{ type: "exposed", key: "", severity: "low", count: 1, points: 5, past: false }], incidents: [], anomalies: [],
  services: [{ port: 443, proto: "tcp", ports: 1, service: "HTTPS", risk: "low", answered: true, last: now }], attacks: 0, passed: 0, handled: 0, sent: 0, prev: 0, last: now, ...o,
});
const LIST = [
  host({
    ip: "10.0.0.5", name: "PC-ALI", users: ["ali"], score: 84, level: "high", sent: 2_000_000, prev: 1_000_000, handled: 2, services: [],
    incidents: [{ id: "i1", number: 12, type: "infection", subject: "10.0.0.5", severity: "high", status: "new", resolution: "", assignee: "", kinds: ["beacon"], devids: ["FG1"], findings: 1, first_seen: now, last_seen: now }],
    reasons: [
      { type: "incident", key: "i1", severity: "high", count: 1, points: 60, past: false }, { type: "anomaly", key: "host_sweep", severity: "high", count: 2, points: 16, past: true },
      { type: "threats", key: "src", severity: "medium", count: 7, points: 12, past: false }, { type: "threats", key: "passed", severity: "medium", count: 3, points: 4, past: false },
    ],
    anomalies: [{ id: "a1", kind: "host_sweep", devid: "FG1", entity: "10.0.0.5", severity: "high", status: "resolved", score: 1, observed: 9, expected: 0, details: {}, note: "", updated_by: "", first_seen: now, last_seen: now }],
  }),
  host({}),
];
function setup(url = "/hosts", hosts = LIST) {
  const calls: URL[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    const x = new URL(u, "http://x");
    calls.push(x);
    const out = ({ "/api/devices": [{ devid: "FG1", devname: "Merkez-FG" }], "/api/risk/hosts": { days: 7, hosts, total: hosts.length, counts: { high: 1, medium: 0, incident: 1, exposed: 1 }, has_prev: true } } as Record<string, unknown>)[x.pathname] ?? {};
    return new Response(JSON.stringify({ data: out }));
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}><HostRiskPage /></MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

describe("Riskli iç cihazlar", () => {
  it("puanı ve nedenleri yazar", async () => {
    const calls = setup("/hosts?days=30&devid=FG1");
    const r = await screen.findAllByTestId("host-row");
    for (const x of ["10.0.0.5", "PC-ALI · ali", "84", "Yüksek", "Olay #12: Ele geçirilmiş cihaz şüphesi", "(2) · bitti", "Cihazdan çıkan 7", "ve 1 neden daha"]) expect(r[0]).toHaveTextContent(x);
    expect(r[1]).toHaveTextContent("İnternete açık 1 servis");
    expect(r[1]).toHaveTextContent("Merkez-FG");
    const api = calls.find((c) => c.pathname === "/api/risk/hosts")!;
    expect(api.searchParams.get("days")).toBe("30");
    expect(api.searchParams.getAll("devid")).toEqual(["FG1"]);
  });

  it("ayrıntıda puan dökümü, olay ve servis", async () => {
    setup();
    fireEvent.click(await screen.findByRole("button", { name: "10.0.0.5 ayrıntısı" }));
    const box = screen.getByTestId("host-detail");
    for (const x of ["60 puan", "engellenmeyen 3 saldırı", "2 bulgu puana girmedi", "önceki dönem"]) expect(box).toHaveTextContent(x);
    expect(within(within(box).getByTestId("host-incident")).getByRole("link")).toHaveAttribute("href", "/incidents/i1");
    expect(within(box).getByRole("link", { name: "Cihaza gelen kayıtlar" }).getAttribute("href")).toContain("f=dstip%3A10.0.0.5");
    expect(within(box).getByTestId("host-finding")).toHaveTextContent("Kapandı");
    fireEvent.click(screen.getByRole("button", { name: "10.0.0.9 ayrıntısı" }));
    expect(screen.getByTestId("host-service")).toHaveTextContent("Düşük443/tcpHTTPSyanıt veriyor");
  });

  it("sekme, arama ve CSV", async () => {
    const save = vi.spyOn(csv, "downloadText").mockImplementation(() => {});
    setup("/hosts?tab=exposed");
    expect(await screen.findAllByTestId("host-row")).toHaveLength(1);
    fireEvent.mouseDown(screen.getByRole("tab", { name: /^Tümü/ }), { button: 0 });
    expect(await screen.findAllByTestId("host-row")).toHaveLength(2);
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "ele geçirilmiş" } });
    expect(screen.getAllByTestId("host-row")).toHaveLength(1);
    fireEvent.click(screen.getByRole("button", { name: /CSV/ }));
    expect(save.mock.calls[0][1]).toContain("PC-ALI");
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "yok" } });
    expect(screen.getByText("Aramayla eşleşen cihaz yok")).toBeInTheDocument();
  });

  it("riskli cihaz yoksa söyler", async () => {
    setup("/hosts", []);
    expect(await screen.findByText("Bu dönemde riskli görünen iç cihaz yok")).toBeInTheDocument();
  });
});
