import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { I18nProvider } from "../../i18n";
import { AnomaliesPage } from "./AnomaliesPage";
import { current, type Anomaly } from "./anomaly";
import { missingFamily, topShare, type RuleQuality } from "./quality";

vi.mock("../../components/ui/viz/SparkArea", () => ({ SparkArea: (p: { data: number[] }) => <i data-testid="spark">{p.data.join()}</i> }));

const NOW = Date.now();
const MIN = 60_000;
const env = (data: unknown) => new Response(JSON.stringify({ data }), { status: 200 });
const rule = (o: Partial<RuleQuality>): RuleQuality => ({ kind: "port_scan", verdict: "review", total: 0, active: 0, false_alarm: 0, handled: 0, closed: 0, repeats: 0, subjects: 0, top_entity: "", top_count: 0, exceptions: 0, last: 0, daily: [0, 0, 0, 0, 0, 0, 0], ...o });
const RULES = [
  rule({ verdict: "noisy", total: 10, active: 1, false_alarm: 4, handled: 1, closed: 4, top_entity: "10.0.0.9", top_count: 8, exceptions: 2, last: NOW - 5 * MIN, daily: [1, 2, 0, 0, 0, 0, 4] }),
  rule({ kind: "password_spray", verdict: "busy", total: 30, closed: 30, top_entity: "vpn", top_count: 30, last: NOW }),
  rule({ kind: "beacon", verdict: "quiet" }),
  rule({ kind: "outbreak", verdict: "quiet" }),
  rule({ kind: "resource_high", verdict: "quiet" }),
  rule({ kind: "host_sweep", verdict: "off", exceptions: 1 }),
];
const item = (o: Partial<Anomaly>): Anomaly => ({
  id: "a1", kind: "deny_spike", devid: "FG1", entity: "", severity: "critical", status: "open", score: 14, observed: 2752, expected: 195,
  details: {}, note: "", updated_by: "", first_seen: NOW - 120 * MIN, last_seen: NOW - MIN, ...o,
});

function Loc() {
  return <output data-testid="loc">{useLocation().search}</output>;
}
function setup(url: string, items: Anomaly[] = []) {
  const calls: string[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    calls.push(u);
    const path = u.split("?")[0];
    if (path === "/api/auth/me") return env({ username: "u", role: "izleyici" });
    if (path === "/api/devices") return env([{ devid: "FG1", devname: "Merkez", vendor: "paloalto" }]);
    if (path === "/api/coverage") return env({ days: 7, devices: { FG1: { traffic: { count: 1, last: NOW } } } });
    if (path === "/api/anomalies/quality") return env({ days: 30, rules: RULES });
    return env({ items, risk: 5, enabled: true, last_scan: NOW, failed: false });
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <I18nProvider><MemoryRouter initialEntries={[url]}><AnomaliesPage /><Loc /></MemoryRouter></I18nProvider>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => vi.unstubAllGlobals());

describe("Kural kalitesi", () => {
  it("karneyi, nedenini ve gürültünün kaynağını gösterir", async () => {
    const calls = setup("/anomalies?tab=quality&devid=FG1");
    const noisy = await screen.findByTestId("q-port_scan");
    expect(noisy).toHaveTextContent("Gürültülü");
    expect(noisy).toHaveTextContent("Karar verdiğiniz 5 kaydın 4 tanesi yanlış alarm.");
    expect(noisy).toHaveTextContent("Kayıtların %80 kadarı tek konudan: 10.0.0.9. Olağan işiyse istisna ekleyin.");
    expect(noisy).toHaveTextContent("2 istisna tanımlı.");
    expect(noisy).toHaveTextContent("7 yeni, son 24 saatte 1");
    expect(within(noisy).getByTestId("spark")).toHaveTextContent("4,0,0,0,0,2,1"); // eskiden yeniye
    expect(screen.getByTestId("q-password_spray")).toHaveTextContent("VPN girişi");
    expect(screen.getByTestId("q-password_spray")).not.toHaveTextContent("istisna ekleyin");
    expect(calls).toContain("/api/anomalies/quality?devid=FG1"); // zaman aralığı gönderilmez
  });

  it("sessiz kuralı logu gelmeyen ve kapatılmış kuraldan ayırır", async () => {
    setup("/anomalies?tab=quality");
    const box = await screen.findByTestId("quality-silent");
    await waitFor(() => expect(within(box).getByTestId("q-outbreak")).toHaveTextContent("Log gelmiyor: Saldırı ve virüs"));
    await waitFor(() => expect(within(box).getByTestId("q-resource_high")).toHaveTextContent("Palo Alto göndermez"));
    expect(within(box).getByTestId("q-beacon")).toHaveTextContent("Durum görülmedi");
    expect(within(box).getByTestId("q-host_sweep")).toHaveTextContent("İstisnayla kapatılmış");
  });

  it("kurala tıklanınca son 30 günün kapanmış kayıtları da açılır", async () => {
    setup("/anomalies?tab=quality&range=24h", [item({ id: "p", kind: "port_scan", entity: "10.0.0.9", status: "dismissed" }), item({ id: "d" })]);
    fireEvent.click(await screen.findByRole("button", { name: "Port taraması (port scan)" }));
    const list = await screen.findByTestId("anomaly-list");
    expect(await within(list).findByText("Port taraması (port scan)")).toBeInTheDocument();
    expect(within(list).queryByText("Engellenen trafikte ani artış")).toBeNull();
    expect(screen.getByTestId("loc")).toHaveTextContent("?range=30d");
  });

  it("eksik log türünü ve tek konunun payını bulur", () => {
    const c = { days: 7, devices: { A: { traffic: { count: 1, last: 1 } }, B: { threat: { count: 1, last: 1 }, traffic: { count: 1, last: 1 } } } };
    expect([missingFamily("outbreak", c, ["A"]), missingFamily("outbreak", c, []), missingFamily("port_scan", c, []), missingFamily("outbreak", undefined, [])]).toEqual(["threat", null, null, null]);
    expect([topShare(rule({ total: 3, top_entity: "x", top_count: 3 })), topShare(rule({ total: 10, top_entity: "x", top_count: 4 })), topShare(rule({ total: 10, top_count: 9 }))]).toEqual([0, 0, 0]);
  });
});

describe("En kötü an ve şu an", () => {
  it("yalnız durum değiştiyse söyler", () => {
    const cur = (o: Partial<Anomaly>, scan = NOW) => current(item(o), scan);
    expect(cur({ details: { now: 300, now_severity: "low" } })).toEqual({ value: 300, severity: "low", gone: false });
    expect(cur({ last_seen: NOW - 6 * MIN, details: { now: 2752 } })?.gone).toBe(true);
    expect([cur({ details: { now: 2752, now_severity: "critical" } }), cur({}), cur({ last_seen: NOW - 6 * MIN }, 0), cur({ status: "resolved", details: { now: 1 } }), cur({ kind: "beacon", details: { now: 1 } })]).toEqual([null, null, null, null, null]);
  });

  it("listede ve ayrıntıda görünür", async () => {
    setup("/anomalies?range=24h", [item({ details: { now: 300, now_severity: "low", peak_at: NOW - 60 * MIN } })]);
    const list = await screen.findByTestId("anomaly-list");
    expect(await within(list).findByText("Şu an: 300")).toBeInTheDocument();
    fireEvent.click(within(list).getByRole("button", { name: "Engellenen trafikte ani artış" }));
    const sheet = await screen.findByRole("dialog");
    expect(within(sheet).getByText("En kötü an")).toBeInTheDocument();
    expect(within(sheet).getByText("Düşük")).toBeInTheDocument();
  });
});
