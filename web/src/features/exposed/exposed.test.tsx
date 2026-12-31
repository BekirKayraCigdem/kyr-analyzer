import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import * as csv from "../../lib/csv";
import { logsUrl, splitHost } from "../anomalies/anomaly";
import { ExposedPage } from "./ExposedPage";
import { logParams, type Service } from "./exposed";

const now = Date.now();
const svc = (o: Partial<Service>): Service => ({
  devid: "FG1", vd: "root", local: false, ip: "10.0.0.7", port: 443, proto: "tcp", ports: 1, public: ["10.0.0.7:443"], services: ["HTTPS"], apps: [], policies: [{ id: 12, name: "web" }], countries: ["Brazil"],
  sessions: 50, answered: 40, bytes: 2048, srcs: 9, attacks: 0, attacks_passed: 0, signatures: [], group: "", risk: "low", new: false, first: now - 9e9, last: now, ...o,
});
const LIST = [
  svc({}),
  svc({ ip: "10.0.0.5", port: 3389, public: ["203.0.113.5:50389"], services: ["tcp/50389"], group: "remote", risk: "high", new: true, attacks: 3, attacks_passed: 1, signatures: ["RDP.Deneme"] }),
  svc({ ip: "203.0.113.1", port: 10443, public: ["203.0.113.1:10443"], local: true, policies: [] }),
  svc({ ip: "10.0.0.30", port: 0, proto: "", ports: 20, public: [], services: [], answered: 0, sessions: 20 }),
];
function setup(url = "/exposed", services = LIST) {
  const calls: URL[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    const x = new URL(u, "http://x");
    calls.push(x);
    const out = ({ "/api/devices": [{ devid: "FG1", devname: "Merkez-FG" }], "/api/exposed": { days: 30, services }, "/api/stats/top": [{ key: "198.51.100.9", logs: 1, sessions: 7, sent_bytes: 0, rcvd_bytes: 0 }] } as Record<string, unknown>)[x.pathname] ?? {};
    return new Response(JSON.stringify({ data: out }));
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}><ExposedPage /></MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

describe("Dışa açık servisler", () => {
  it("en riskliyi üste alır, dış adresi, nedeni ve yanıtsız portları yazar", async () => {
    setup();
    const r = await screen.findAllByTestId("exposed-row");
    expect(r).toHaveLength(4);
    for (const x of ["10.0.0.5", "Dışarıdan: 203.0.113.5:50389", "3389/tcp", "Yüksek", "Yeni", "Uzak yönetim servisi", "Engellenmeyen saldırı var"]) expect(r[0]).toHaveTextContent(x);
    expect(r[1]).not.toHaveTextContent("Dışarıdan");
    expect(r[3]).toHaveTextContent("20 port");
    expect(r[3]).toHaveTextContent("Yanıt yok");
    expect(screen.getByText("Açık servis").closest("div")).toHaveTextContent("23");
    await waitFor(() => expect(r[0]).toHaveTextContent("Merkez-FG"));
  });

  it("sekme, arama ve dönem", async () => {
    const calls = setup("/exposed?tab=own&days=7&devid=FG1");
    const r = await screen.findAllByTestId("exposed-row");
    expect(r).toHaveLength(1);
    expect(r[0]).toHaveTextContent("Güvenlik duvarı");
    const api = calls.find((c) => c.pathname === "/api/exposed")!.searchParams;
    expect([api.get("days"), api.get("devid")]).toEqual(["7", "FG1"]);
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "yok" } });
    expect(await screen.findByText("Aramayla eşleşen servis yok")).toBeInTheDocument();
  });

  it("ayrıntıda kimlerin bağlandığı ve kuralın değişiklikleri", async () => {
    const calls = setup();
    fireEvent.click(await screen.findByRole("button", { name: "10.0.0.5 3389/tcp ayrıntısı" }));
    const box = await screen.findByTestId("exposed-detail");
    expect(await within(box).findByText("198.51.100.9")).toBeInTheDocument();
    expect(box).toHaveTextContent("RDP.Deneme");
    expect(within(box).getByRole("link", { name: "Değişiklikleri" }).getAttribute("href")).toMatch(/path=firewall\.policy&obj=12$/);
    const top = calls.find((c) => c.pathname === "/api/stats/top")!.searchParams;
    expect(top.getAll("f")).toEqual(["dstip:203.0.113.5", "dstport:50389", "type:traffic"]);
  });

  it("CSV", async () => {
    const dl = vi.spyOn(csv, "downloadText").mockImplementation(() => {});
    setup("/exposed?tab=risky");
    await screen.findAllByTestId("exposed-row");
    fireEvent.click(screen.getByRole("button", { name: "CSV indir" }));
    const text = dl.mock.calls[0][1];
    expect(text.trim().split("\r\n")).toHaveLength(2);
    expect(text).toContain("203.0.113.5:50389");
  });

  it("boş liste ve IPv6 adresleri", async () => {
    setup("/exposed", []);
    expect(await screen.findByText("Bu dönemde internetten içeri geçen bağlantı görülmedi")).toBeInTheDocument();
    expect(logParams(svc({ public: ["[2001:db8::1]:443"] })).getAll("f")).toContain("dstip:2001:db8::1");
    expect(logParams(svc({ ports: 20, port: 0, public: [], ip: "10.0.0.30" })).getAll("f")).toEqual(["dstip:10.0.0.30", "type:traffic"]);
    expect(splitHost("[2001:db8::1]:53/udp")).toEqual({ ip: "2001:db8::1", port: "53" });
    expect(splitHost("2001:db8::1")).toEqual({ ip: "2001:db8::1", port: "" });
    const a = { kind: "new_exposure", entity: "10.0.0.5:3389", devid: "FG1", first_seen: now, last_seen: now, details: {} } as unknown as Parameters<typeof logsUrl>[0];
    expect(logsUrl(a, now)).toContain("q=10.0.0.5");
  });
});
