import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import * as csv from "../../lib/csv";
import { AccountsPage } from "./AccountsPage";
import type { Account } from "./accounts";

const now = Date.now();
const acc = (o: Partial<Account>): Account => ({ user: "ayse", name: "", kinds: ["vpn"], devids: ["FG1"], countries: ["TR"], ok: 20, days: 12, srcs: 2, fail: 0, fail_srcs: 0, last: now, last_src: "81.1.1.1", last_cc: "TR", score: 0, anomalies: [], ...o });
const travel = { id: "a1", kind: "impossible_travel", devid: "FG1", entity: "ali", severity: "high", status: "open", score: 9000, observed: 110, expected: 0, details: { from_cc: "TR", cc: "BR", peer: "177.1.1.1", source: "81.1.1.1" }, note: "", updated_by: "", first_seen: now, last_seen: now } as const;
const LIST = [
  acc({ user: "ali", name: "Ali Yılmaz", score: 72, countries: ["BR", "TR"], anomalies: [travel] }),
  acc({}),
  acc({ user: "admin", kinds: ["admin"], countries: [], fail: 30, score: 10, last_src: "10.0.0.9", last_cc: "" }),
];
function setup(url = "/accounts", accounts = LIST) {
  const calls: URL[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    const x = new URL(u, "http://x");
    calls.push(x);
    const hours = Array.from({ length: 24 }, (_, h) => (h === 9 ? 5 : 0));
    const out = ({ "/api/devices": [{ devid: "FG1", devname: "Merkez-FG" }], "/api/accounts": { days: 30, accounts }, "/api/accounts/logins": { hours, limit: 200, logins: [{ devid: "FG1", kind: "vpn", src: "177.1.1.1", cc: "BR", ok: 1, fail: 0, at: now }] } } as Record<string, unknown>)[x.pathname] ?? {};
    return new Response(JSON.stringify({ data: out }));
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}><AccountsPage /></MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

describe("Hesap güvenliği", () => {
  it("riskli hesabı nedeniyle yazar", async () => {
    setup();
    const r = await screen.findAllByTestId("account-row");
    expect(r).toHaveLength(3);
    for (const x of ["Ali Yılmaz", "ali", "Yüksek · 72", "İki uzak ülkeden giriş", "Brezilya"]) expect(r[0]).toHaveTextContent(x);
    expect(r[1]).toHaveTextContent("Bulgu yok");
    expect(r[2]).toHaveTextContent("Yönetici");
  });

  it("ayrıntıda girişler, saatler ve bulgunun ülkeleri", async () => {
    const calls = setup("/accounts?devid=FG1&days=90");
    fireEvent.click(await screen.findByRole("button", { name: "Ali Yılmaz" }));
    const box = await screen.findByTestId("account-detail");
    expect(await within(box).findByTestId("login-row")).toHaveTextContent("Merkez-FG");
    expect(box).toHaveTextContent(/Türkiye → .*Brezilya/);
    expect(within(box).getByRole("img", { name: /09:00: 5/ })).toBeInTheDocument();
    const p = calls.find((c) => c.pathname === "/api/accounts/logins")!.searchParams;
    expect([p.get("user"), p.get("days"), p.get("devid")]).toEqual(["ali", "90", "FG1"]);
  });

  it("sekmeler, arama ve CSV", async () => {
    const dl = vi.spyOn(csv, "downloadText").mockImplementation(() => {});
    setup("/accounts?tab=tried");
    expect(await screen.findAllByTestId("account-row")).toHaveLength(1);
    fireEvent.click(screen.getByRole("button", { name: "CSV indir" }));
    expect(dl.mock.calls[0][1].trim().split("\r\n")).toHaveLength(2);
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "yok" } });
    expect(await screen.findByText("Aramayla eşleşen hesap yok")).toBeInTheDocument();
  });

  it("boş liste", async () => {
    setup("/accounts", []);
    await waitFor(() => expect(screen.getByText("Bu dönemde VPN ya da yönetici girişi yok")).toBeInTheDocument());
  });
});
