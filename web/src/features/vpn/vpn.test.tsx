import { fireEvent, render, screen, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import * as csv from "../../lib/csv";
import { VpnPage } from "./VpnPage";
import { failSeries, tunnels, type VpnFails, type VpnSession, type VpnSessions } from "./vpn";

const H = 3_600_000;
const now = Date.now();
const ses = (o: Partial<VpnSession>): VpnSession => ({ devid: "FG1", type: "ssl-tunnel", user: "ali", name: "", tunnel: "", remote: "8.8.8.8", cc: "US", inner: "10.0.0.9", reason: "", status: "active", start: now - 2 * H, end: now, duration: 2 * H, bytes: 2048, ...o });
const SESSIONS: VpnSessions = {
  active: 1, count: 3, users: 2, bytes: 1, truncated: false,
  sessions: [
    ses({ name: "Ali Kaya" }),
    ses({ user: "veli", status: "closed", end: now - H, duration: H, bytes: 0, type: "ipsec" }),
    ses({ user: "veli", status: "unknown", start: now - 9 * H, end: now - 9 * H }),
    ses({ user: "", tunnel: "Merkez-Sube", type: "ipsec" }),
    ses({ user: "", tunnel: "Merkez-Sube", type: "ipsec", status: "closed", start: now - 9 * H, end: now - 3 * H }),
    ses({ user: "", tunnel: "Depo", type: "ipsec", status: "closed", end: now - H }),
  ],
};
const FAILS: VpnFails = {
  count: 7, users: 2, ips: 2, from: now - 24 * H, to: now, step: H, series: [],
  by_user: [{ key: "Ali", count: 4, other: 2, last: now }, { key: "", count: 3, other: 1, last: now }],
  by_ip: [{ key: "9.9.9.9", cc: "DE", count: 7, other: 2, last: now }], by_country: [{ key: "DE", count: 7, other: 2, last: now }],
};
function setup(url = "/vpn", over: Record<string, unknown> = {}) {
  const calls: string[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    calls.push(u);
    const p = u.split("?")[0];
    const data = over[p] ?? ({ "/api/devices": [{ devid: "FG1", devname: "Merkez-FG" }], "/api/vpn/sessions": SESSIONS, "/api/vpn/fails": FAILS } as Record<string, unknown>)[p] ?? {};
    if (data === 500) return new Response(JSON.stringify({ error: "x" }), { status: 500 });
    return new Response(JSON.stringify({ data }), { status: 200 });
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}><VpnPage /></MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => vi.unstubAllGlobals());

describe("VPN", () => {
  it("bağlı kullanıcıyı adı, ülkesi ve süresiyle gösterir", async () => {
    const calls = setup("/vpn?devid=FG1");
    const rows = await screen.findAllByTestId("vpn-row");
    expect(rows).toHaveLength(1);
    for (const s of ["Ali Kaya", "Merkez-FG", "SSL VPN", "2 sa", "ABD"]) expect(rows[0]).toHaveTextContent(s === "ABD" ? /Amerika/ : s);
    expect(calls.filter((u) => u.startsWith("/api/vpn/")).every((u) => u.includes("devid=FG1"))).toBe(true);
  });

  it("geçmişte bilinmeyen kapanışa süre uydurmaz, arama süzer", async () => {
    setup("/vpn?tab=history");
    const rows = await screen.findAllByTestId("vpn-row");
    expect(rows).toHaveLength(3);
    expect(rows[2]).toHaveTextContent("kapanış kaydı yok");
    expect(within(rows[2]).getAllByText("–")).toHaveLength(1);
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "VELI" } });
    expect(screen.getAllByTestId("vpn-row")).toHaveLength(2);
    const save = vi.spyOn(csv, "downloadText").mockImplementation(() => {});
    fireEvent.click(screen.getByRole("button", { name: "CSV indir" }));
    const lines = save.mock.calls[0][1].trim().split(/\r?\n/);
    expect(lines).toHaveLength(3);
    expect(lines[0]).toContain("Ülke");
    expect(lines[1]).toMatch(/veli.*8\.8\.8\.8.*Merkez-FG.*IPsec.*1 sa/);
    save.mockRestore();
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "yok" } });
    expect(screen.getByText("Aramayla eşleşen kayıt yok")).toBeInTheDocument();
  });

  it("başarısız girişte gerçek VPN kullanıcısını işaretler", async () => {
    setup("/vpn?tab=fails");
    const users = await screen.findByTestId("vpn-fail-users");
    expect(await within(users).findAllByText("VPN kullanıcısı")).toHaveLength(1);
    expect(within(users).getByText("(ad yok)")).toBeInTheDocument();
    expect(screen.getByTestId("vpn-fail-ips")).toHaveTextContent("Almanya");
  });

  it("tünelleri birleştirir, kapalı olanı üste alır", async () => {
    setup("/vpn?tab=tunnels");
    const rows = await screen.findAllByTestId("vpn-tunnel");
    expect(rows.map((r) => r.textContent!.slice(0, 5))).toEqual(["Depok", "Merke"]);
    expect(rows[1]).toHaveTextContent("açık");
    expect(tunnels(SESSIONS.sessions, now - 2 * H).map((x) => x.drops)).toEqual([1, 0]);
  });

  it("oturumlar okunamazsa başarısız girişler yine açılır", async () => {
    setup("/vpn?tab=fails", { "/api/vpn/sessions": 500 });
    expect(await screen.findByTestId("vpn-fail-users")).toBeInTheDocument();
    expect(failSeries({ ...FAILS, from: 0, to: 4 * H, series: [[H, 5]] }, now)).toEqual([0, 5, 0, 0]);
  });
});
