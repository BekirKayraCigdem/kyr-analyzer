import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { EventsChart } from "../EventsChart";
import { loadPrefs } from "../events";
import { CATALOG, type WidgetType } from "../layout";
import { renderWidget } from "./registry";

const user = { key: "ayse", name: "Ayşe Yılmaz", department: "BT", host: "", ips: ["10.0.0.5"], count: 9, blocked: 1, users: 1, sites: 2, bytes: 1, last: 1, cat: "" };
const DATA: Record<string, unknown> = {
  "/api/web/overview": { users: [user], sites: [{ ...user, key: "ornek.com" }], cats: [] },
  "/api/threats/users": [{ ...user, events: 7, blocked: 6, passed: 1, severe: 0, signature: "TikTok", signatures: 3 }],
  "/api/risk/entities": [{ ip: "10.0.0.9", internal: true, score: 80, reasons: [] }],
  "/api/anomalies": { items: [{ id: "a", kind: "port_scan", entity: "10.0.0.9", severity: "high", status: "open", last_seen: 1 }, { id: "b", kind: "beacon", entity: "10.0.0.8", severity: "low", status: "resolved", last_seen: 1 }] },
  "/api/bans": { active: [{ id: "x", ip: "5.5.5.5", kind: "", note: "elle", expires_at: 0 }] },
};
const ACTIONS = ["accept", "close", "deny", "blocked", "dns", "FSSO-logon", "timeout", "client-rst"];

function setup(node: React.ReactNode) {
  const calls: string[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    calls.push(u);
    const path = u.split("?")[0];
    const data = path === "/api/stats/timeseries" ? ACTIONS.map((key, i) => ({ t: 60_000, key, logs: 100 - i * 10 })) : (DATA[path] ?? []);
    return new Response(JSON.stringify({ meta: { from: 0, to: 120_000, step: 60_000, source: "raw" }, data }), { status: 200 });
  }));
  const Loc = () => { const l = useLocation(); return <output data-testid="loc">{l.pathname + l.search}</output>; };
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter>{node}<Loc /></MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
const w = (type: WidgetType, opts = {}) => renderWidget({ id: "w", type, w: 6, opts });
afterEach(() => { localStorage.clear(); vi.unstubAllGlobals(); });

describe("Olay grafiği", () => {
  it("sonuçla başlar; eylem görünümünde ilk beş ve Diğer açıktır, seçim hatırlanır", async () => {
    const calls = setup(<EventsChart />);
    const group = await screen.findByRole("group", { name: "Gösterilecekler" });
    expect(within(group).getAllByRole("button").map((b) => b.textContent)).toEqual([expect.stringContaining("İzin verilen"), expect.stringContaining("Engellenen"), expect.stringContaining("Sistem olayları")]);
    fireEvent.click(screen.getByRole("button", { name: "Eylem" }));
    const on = () => within(screen.getByRole("group", { name: "Gösterilecekler" })).getAllByRole("button", { pressed: true }).map((b) => b.textContent!.replace(/[\d.,]+$/, ""));
    await waitFor(() => expect(on()).toEqual(["accept", "close", "deny", "blocked", "dns", "Diğer"]));
    fireEvent.click(screen.getByRole("button", { name: /^close/ }));
    fireEvent.click(screen.getByRole("button", { name: /^timeout/ }));
    expect(on()).toEqual(["accept", "deny", "blocked", "dns", "timeout", "Diğer"]);
    expect(loadPrefs().view).toBe("action");
    fireEvent.click(screen.getByRole("button", { name: "Varsayılan seçim" }));
    expect(on()).toContain("close");
    fireEvent.click(screen.getByRole("button", { name: "Log türü" }));
    await waitFor(() => expect(calls.some((u) => u.includes("group=type"))).toBe(true));
  });

  it("bozuk kayıtlı seçim varsayılana döner", () => {
    localStorage.setItem("kyr.events", '{"view":"yok","picked":{"type":[1,"utm"]}}');
    expect(loadPrefs()).toEqual({ view: "result", picked: { type: ["utm"] } });
    localStorage.setItem("kyr.events", "{");
    expect(loadPrefs().view).toBe("result");
  });
});

describe("Güvenlik widget'ları", () => {
  it("web kullanıcısı tıklanınca Web kullanımı o kişiyle açılır", async () => {
    setup(w("web", { dim: "who" }));
    fireEvent.click(await screen.findByRole("button", { name: "Ayşe Yılmaz" }));
    expect(screen.getByTestId("loc").textContent).toMatch(/^\/web\?.*who=ayse/);
  });

  it("tehdit kullanıcıları, risk, anomali ve engeller satırlarını gösterir", async () => {
    setup(<>{w("people")}{w("risk")}{w("anoms")}{w("bans")}</>);
    const p = await screen.findByTestId("threat-users");
    expect(await within(p).findByRole("link", { name: "Ayşe Yılmaz" })).toHaveAttribute("href", expect.stringContaining("q=ayse"));
    expect(p).toHaveTextContent("TikTok +2 tür");
    expect(await screen.findByTestId("widget-risk")).toHaveTextContent("10.0.0.9");
    const a = await screen.findByTestId("widget-anoms");
    expect(within(a).getAllByRole("listitem")).toHaveLength(1); // kapananlar sayılmaz
    expect(await screen.findByTestId("widget-bans")).toHaveTextContent("5.5.5.5");
  });

  it("katalogdaki her tür çizilir", () => {
    for (const k of Object.keys(CATALOG) as WidgetType[]) expect(w(k, CATALOG[k].defaultOpts)).toBeTruthy();
  });
});
