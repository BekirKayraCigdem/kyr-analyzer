import { render, screen, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { tr } from "../../i18n/tr";
import type { TKey } from "../../i18n";
import { fillHistory, reasonLink, weekChange, type Posture } from "./posture";
import { PosturePage } from "./PosturePage";

const now = Date.now();
const today = new Date(now).toISOString().slice(0, 10);
const ago = (n: number) => new Date(now - n * 86_400_000).toISOString().slice(0, 10);
const area = (name: Posture["areas"][number]["name"], max: number, points = 0) => ({ name, max, points });
const DATA: Posture = {
  has_data: true, scanning: true, score: 72, level: "weak", critical: true,
  areas: [area("attack", 30, 19), area("accounts", 20), area("exposure", 15, 9), area("data", 15), area("rules", 10), area("devices", 10)],
  reasons: [
    { area: "attack", kind: "compromised_host", severity: "critical", count: 1, points: 19, subjects: [{ name: "10.0.0.5", devid: "FG1" }] },
    { area: "exposure", kind: "exposed_high", severity: "high", count: 5, points: 9, subjects: [{ name: "10.0.0.7:3389", devid: "FG1" }] },
    { area: "devices", kind: "device_silent", severity: "high", count: 1, points: 0, subjects: [{ name: "", devid: "FG2" }] },
  ],
  devices: [{ devid: "FG1", score: 72, level: "weak", top: "compromised_host" }, { devid: "FG2", score: 94, level: "good", top: "" }],
  history: [{ day: ago(7), score: 80 }, { day: today, score: 72 }],
};
const incident = (o: object) => ({ id: "i1", number: 4, type: "malware", subject: "10.0.0.5", severity: "critical", status: "new", resolution: "", assignee: "", kinds: [], devids: ["FG1"], findings: 2, first_seen: now, last_seen: now, ...o });
const anomaly = { id: "a", kind: "beacon" };
function setup(url = "/posture", over: Partial<Posture> = {}) {
  const calls: URL[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    const x = new URL(u, "http://x");
    calls.push(x);
    const out = ({
      "/api/devices": [{ devid: "FG1", devname: "Merkez-FG", first_seen: 1, status: "active" }], "/api/coverage": { days: 7, devices: { FG1: { traffic: { count: 9, last: now } } } }, "/api/posture": { ...DATA, ...over },
      "/api/incidents": [incident({ id: "i0", number: 3, severity: "low" }), incident({}), incident({ id: "i2", number: 9, status: "closed" })],
      "/api/risk/entities": [{ ip: "8.8.8.8", internal: false, score: 90, anomalies: [], threats: 3 }, { ip: "10.0.0.5", internal: true, score: 61, anomalies: [anomaly], threats: 0 }],
      "/api/accounts": { days: 7, accounts: [{ user: "ali", name: "", score: 33, anomalies: [{ id: "b", kind: "odd_hour_login" }] }, { user: "veli", name: "", score: 5, anomalies: [] }] },
    } as Record<string, unknown>)[x.pathname] ?? {};
    return new Response(JSON.stringify({ data: out }));
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}><PosturePage /></MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => vi.unstubAllGlobals());

describe("Güvenlik durumu", () => {
  it("geçmiş ve haftalık fark", () => {
    expect(fillHistory([{ day: "2026-12-30", score: 7 }], 3, "2026-12-31")).toEqual([{ day: "2026-12-29", score: null }, { day: "2026-12-30", score: 7 }, { day: "2026-12-31", score: null }]);
    expect(fillHistory([{ day: "2027-01-01", score: 7 }], 1, "2026-12-31")).toEqual([{ day: "2027-01-01", score: 7 }]); // sunucuda gün dönmüş
    const h = [{ day: "2026-12-20", score: 10 }, { day: "2026-12-23", score: 60 }, { day: "2026-12-26", score: 90 }, { day: "2026-12-31", score: 1 }];
    expect(weekChange(h, 72)).toBe(12);
    expect([weekChange(h.slice(3), 72), weekChange([], 72)]).toEqual([null, null]);
  });

  it("saldırı kaydı göndermeyen cihazı söyler", async () => {
    setup();
    const note = await screen.findByTestId("posture-blind");
    expect(note).toHaveTextContent("Merkez-FG son 7 günde hiç saldırı ya da virüs kaydı göndermedi");
    expect(within(note).getByRole("link")).toHaveAttribute("href", "/health?dev=FG1");
  });

  it("bağlantılar", () => {
    const t = (k: TKey) => tr[k];
    expect(reasonLink("rule_broad", ["A", "B"], t)).toBe("/policies?tab=broad&devid=A&devid=B");
    expect(reasonLink("slow_upload", [], t)).toBe("/uploads");
    expect(new URLSearchParams(reasonLink("beacon", [], t).split("?")[1]).get("q")).toBe(tr["anom.k.beacon"]);
  });

  it("puan, nedenler ve öncelikler", async () => {
    const calls = setup();
    const box = await screen.findByTestId("posture-score");
    expect(await within(box).findByText("Riskli")).toBeInTheDocument();
    expect(box).toHaveTextContent("72");
    expect(box).toHaveTextContent("Geçen haftaya göre 8 puan düştü");
    expect(screen.getAllByTestId("posture-day")).toHaveLength(2);
    const r = screen.getAllByTestId("reason-row");
    expect(r[0]).toHaveTextContent("−19");
    expect(await within(r[0]).findByText(/Merkez-FG/)).toBeInTheDocument();
    expect(r[1]).toHaveTextContent("ve 4 tane daha");
    expect(within(r[1]).getByRole("link")).toHaveAttribute("href", "/exposed");
    expect(r[2]).toHaveTextContent("FG2");
    const inc = screen.getByTestId("posture-incidents");
    const links = (await within(inc).findAllByRole("link")).map((a) => a.getAttribute("href"));
    expect(links).toEqual(["/incidents", "/incidents/i1", "/incidents/i0"]);
    expect(await within(screen.getByTestId("posture-hosts")).findByText("61")).toBeInTheDocument();
    expect(screen.queryByText("8.8.8.8")).toBeNull();
    expect(await within(screen.getByTestId("posture-users")).findByRole("link", { name: "ali" })).toHaveAttribute("href", "/accounts?days=7&q=ali");
    expect(screen.queryByText("veli")).toBeNull();
    expect(screen.getAllByTestId("posture-device")).toHaveLength(2);
    expect(calls.find((c) => c.pathname === "/api/posture")!.searchParams.get("days")).toBe("30");
  });

  it("cihaz seçimi taşınır; tek cihazda karşılaştırma gizlenir", async () => {
    const calls = setup("/posture?devid=FG1&days=90", { devices: [DATA.devices[0]], scanning: false });
    expect(await screen.findByRole("status")).toHaveTextContent("Anomali taraması kapalı");
    expect(screen.queryByTestId("posture-devices")).toBeNull();
    for (const p of ["/api/posture", "/api/incidents", "/api/risk/entities", "/api/accounts"]) expect(calls.find((c) => c.pathname === p)!.searchParams.get("devid")).toBe("FG1");
    expect(within(screen.getAllByTestId("reason-row")[1]).getByRole("link")).toHaveAttribute("href", "/exposed?devid=FG1");
  });

  it("temiz ve verisiz durum", async () => {
    setup("/posture", { score: 100, level: "good", critical: false, reasons: [], history: [] });
    expect(await screen.findByText("Puanı düşüren bir sorun yok")).toBeInTheDocument();
    expect(screen.getByText("İlk puan birkaç dakika içinde kaydedilir")).toBeInTheDocument();
  });

  it("hiç kayıt yoksa puan gösterilmez", async () => {
    setup("/posture", { has_data: false, score: 100, history: [] });
    expect(await screen.findByText("Henüz kayıt gönderen cihaz yok")).toBeInTheDocument();
    expect(screen.queryByTestId("posture-reasons")).toBeNull();
  });
});
