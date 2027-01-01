import { fireEvent, render, screen, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import * as csv from "../../lib/csv";
import { AttackersPage } from "./AttackersPage";
import { byNet, type Attacker } from "./attackers";

const now = Date.now();
const atk = (o: Partial<Attacker>): Attacker => ({
  ip: "198.51.100.9", net: "198.51.100.0/24", cc: "NL", asn: 1, org: "Örnek Barındırma", devids: ["FG1"], level: "low", methods: ["scan"], reach: "", banned: false, lists: [],
  denied: 120, attacks: 0, passed: 0, fails: 0, answered: 0, taken: 0, ports: [22, 23, 80, 443, 3389, 8080], open_ports: [], targets: 1, users: [], signatures: [], days: 2, first: now - 86_400_000, last: now, anomalies: [], ...o,
});
const LIST = [
  atk({ ip: "203.0.113.5", net: "203.0.113.0/24", cc: "RU", level: "high", methods: ["password"], reach: "login", fails: 40, denied: 0, ports: [], users: ["ali", "root", "test", "guest"], lists: ["Blocklist.de"] }),
  atk({ ip: "198.51.100.7", level: "medium", methods: ["exploit", "scan"], attacks: 3, signatures: ["Log4j"], banned: true }),
  atk({}),
];
function setup(url = "/attackers", attackers = LIST, role = "yonetici") {
  const calls: URL[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    const x = new URL(u, "http://x");
    calls.push(x);
    const day = Math.floor(now / 86_400_000) * 86_400_000;
    const out = ({
      "/api/auth/me": { username: "a", role }, "/api/devices": [{ devid: "FG1", devname: "Merkez-FG" }], "/api/attackers": { days: 7, attackers, total: attackers.length, counts: { in: 1, exploit: 1, password: 1, scan: 2, banned: 1, nets: 1 }, more: false, skipped: 4 },
      "/api/attackers/detail": {
        daily: [{ day, denied: 7, attacks: 2, passed: 1, answered: 0 }], signatures: [{ name: "Log4j", severity: "high", count: 2, passed: 1 }],
        targets: [{ ip: "90.0.0.1", port: 22, proto: "tcp", service: "SSH", denied: 7, answered: 0, last: now }],
        logins: [{ kind: "vpn", user: "ali", fail: 5, ok: 1, real: true, last: now }],
      },
    } as Record<string, unknown>)[x.pathname] ?? {};
    return new Response(JSON.stringify({ data: out }));
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}><AttackersPage /></MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

describe("Saldırganlar", () => {
  it("yöntemi, sonucu ve kaynağı yazar", async () => {
    setup();
    const r = await screen.findAllByTestId("attacker-row");
    expect(r).toHaveLength(3);
    for (const x of ["203.0.113.5", "Yüksek", "Giriş yaptı", "Parola denemesi", "Rusya", "Hesaplar: ali, root, test …", "Tehdit listesinde"]) expect(r[0]).toHaveTextContent(x);
    expect(r[1]).toHaveTextContent("Log4j");
    expect(r[1]).toHaveTextContent("Engelli");
    expect(r[2]).toHaveTextContent("Hepsi engellendi");
    expect(r[2]).toHaveTextContent("6 port: 22, 23, 80, 443, 3389 …");
    expect(screen.getByText(/4 adres listelenmedi/)).toBeInTheDocument();
  });

  it("ayrıntıda hedefler, imzalar ve denenen hesaplar", async () => {
    const calls = setup("/attackers?days=30&devid=FG1");
    fireEvent.click(await screen.findByRole("button", { name: "203.0.113.5 ayrıntısı" }));
    const box = await screen.findByTestId("attacker-detail");
    expect(await within(box).findByTestId("target-row")).toHaveTextContent("22/tcpSSH");
    expect(within(box).getByTestId("sig-row")).toHaveTextContent("1 tanesi engellenmedi");
    expect(within(box).getByTestId("login-row")).toHaveTextContent("Gerçek hesap");
    expect(within(box).getByRole("img", { name: /Günlük deneme.*, 9/ })).toBeInTheDocument();
    const p = calls.find((c) => c.pathname === "/api/attackers/detail")!.searchParams;
    expect([p.get("ip"), p.get("days"), p.get("devid")]).toEqual(["203.0.113.5", "30", "FG1"]);
  });

  it("ağa göre toplar ve ağı engellemeyi önerir", async () => {
    setup("/attackers?view=net");
    const r = await screen.findAllByTestId("net-row");
    expect(r).toHaveLength(2);
    for (const x of ["198.51.100.0/24", "Orta", "1/2 adres engelli"]) expect(r[1]).toHaveTextContent(x);
    fireEvent.click(await within(r[1]).findByRole("button", { name: "Engelle: 198.51.100.0/24" }));
    expect(await screen.findByRole("textbox", { name: /adresi ya da ağ/ })).toHaveValue("198.51.100.0/24");
  });

  it("ağdan adreslerine geçer", async () => {
    setup("/attackers?view=net");
    fireEvent.click(await screen.findByRole("button", { name: "198.51.100.0/24 ayrıntısı" }));
    fireEvent.click(await screen.findByRole("button", { name: "Bu ağın adreslerini listele" }));
    expect(await screen.findAllByTestId("attacker-row")).toHaveLength(2);
  });

  it("izleyici engelleyemez; sekme, arama ve CSV", async () => {
    const dl = vi.spyOn(csv, "downloadText").mockImplementation(() => {});
    setup("/attackers?tab=in", LIST, "izleyici");
    expect(await screen.findAllByTestId("attacker-row")).toHaveLength(1);
    expect(screen.queryByRole("button", { name: /^Engelle/ })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "CSV indir" }));
    expect(dl.mock.calls[0][1].trim().split("\r\n")).toHaveLength(2);
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "yok" } });
    expect(await screen.findByText("Aramayla eşleşen adres yok")).toBeInTheDocument();
  });

  it("uzun liste parça parça", async () => {
    setup("/attackers", Array.from({ length: 105 }, (_, i) => atk({ ip: `198.51.100.${i}` })));
    expect(await screen.findAllByTestId("attacker-row")).toHaveLength(100);
    fireEvent.click(screen.getByText("Daha fazla göster (5)"));
    expect(screen.getAllByTestId("attacker-row")).toHaveLength(105);
  });

  it("yalnız parola deneyen engellenmiş sayılmaz", async () => {
    setup("/attackers", [atk({ methods: ["password"], fails: 9, denied: 0 })]);
    expect(await screen.findByTestId("attacker-row")).toHaveTextContent("Giriş yapamadı");
    expect(screen.getByRole("tab", { name: /^Tarama ?2$/ })).toBeInTheDocument(); // sayı sunucudan gelir
  });

  it("ağın düzeyi en ağır adresidir", () => {
    const n = byNet(LIST);
    expect(n.map((x) => [x.net, x.level, x.list.length, x.tries])).toEqual([["203.0.113.0/24", "high", 1, 40], ["198.51.100.0/24", "medium", 2, 243]]);
  });
});
