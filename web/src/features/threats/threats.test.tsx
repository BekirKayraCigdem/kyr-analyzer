import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ThreatsPage } from "./ThreatsPage";
import { logsLink, severityColor } from "./ThreatTable";

function Loc() {
  const l = useLocation();
  return <div data-testid="loc">{l.pathname + l.search}</div>;
}

const meta = { from: 0, to: 1, source: "hour", step: 3600000 };
const env = (data: unknown) => new Response(JSON.stringify({ meta, data }), { status: 200 });

function setup(handler: (u: string) => Response, url = "/threats?range=24h&devid=FGT1") {
  vi.stubGlobal("fetch", vi.fn(async (u: string) => handler(u)));
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[url]}>
        <ThreatsPage />
        <Loc />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

afterEach(() => vi.unstubAllGlobals());

describe("Güvenlik olayları", () => {
  it("saldırı yoksa boş kutular yerine tek açıklama ve politika engeli sayısı yazar", async () => {
    setup((u) => (u.startsWith("/api/stats/summary") ? env({ threats: 4200, attacks: 0 }) : env([])));
    const box = await screen.findByTestId("no-attacks");
    expect(box).toHaveTextContent("Bu aralıkta saldırı kaydı yok");
    expect(box).toHaveTextContent("Politika engeli sayısı: 4,2");
    expect(screen.queryByTestId("threat-signatures")).toBeNull();
  });

  it("politika sekmesi yalnız politika kayıtlarını ister ve adreste kalır", async () => {
    const calls: string[] = [];
    setup((u) => {
      calls.push(u);
      if (u.startsWith("/api/stats/summary")) return env({ threats: 9, attacks: 2 });
      if (u.includes("dim=signature")) return env([{ key: "Steam", logs: 7 }]);
      return env([]);
    });
    const tab = await screen.findByRole("tab", { name: /Politika engelleri\s*7/ });
    calls.length = 0;
    fireEvent.mouseDown(tab);
    await waitFor(() => expect(screen.getByTestId("policy-names")).toHaveTextContent("Steam"));
    expect(screen.getByTestId("loc")).toHaveTextContent("kind=policy");
    const own = calls.filter((c) => /threats\/(top|users)|timeseries|\/api\/logs\?/.test(c));
    expect(own.length).toBeGreaterThan(4);
    for (const c of own) expect(c).toContain("threats=policy");
  });

  it("şiddet renk eşlemesi", () => {
    expect(severityColor("critical")).toBe("var(--danger)");
    expect(severityColor("High")).toBe("var(--danger)");
    expect(severityColor("medium")).toBe("var(--warning)");
    expect(severityColor("low")).toBe("var(--text-muted)");
    expect(severityColor("")).toBe("var(--text-muted)");
  });

  it("önemi yazılmamış saldırılar Bilgi kartında sayılır", async () => {
    setup((u) => {
      if (u.startsWith("/api/stats/summary")) return env({ threats: 5000, attacks: 1000 });
      if (u.includes("dim=severity")) return env([{ key: "critical", logs: 10 }]);
      return env([]);
    });
    const box = await screen.findByTestId("threat-severity");
    await waitFor(() => expect(box.querySelector('[data-sev="info"]')).toHaveTextContent("990"));
    expect(box.querySelector('[data-sev="critical"]')).toHaveTextContent("10");
  });

  it("imza satırı Log Gezgini'ne q ile gider, global filtre korunur", async () => {
    setup((u) => {
      if (u.startsWith("/api/stats/summary")) return env({ threats: 7, attacks: 7 });
      if (u.includes("dim=signature")) return env([{ key: "SQL.Injection", logs: 7 }]);
      return env([]);
    });
    const box = await screen.findByTestId("threat-signatures");
    fireEvent.click(await within(box).findByRole("button", { name: /SQL\.Injection/ }));
    const url = new URL(screen.getByTestId("loc").textContent!, "http://x");
    expect(url.pathname).toBe("/logs");
    expect(url.searchParams.get("range")).toBe("24h");
    expect(url.searchParams.getAll("devid")).toEqual(["FGT1"]);
    expect(url.searchParams.getAll("f")).toEqual(["type:utm"]);
    expect(url.searchParams.get("q")).toBe("SQL.Injection");
  });

  it("IP satırı alan filtresiyle gider", () => {
    const u = new URL(logsLink(new URLSearchParams("range=1h"), "srcip", "10.0.0.1"), "http://x");
    expect(u.searchParams.getAll("f")).toEqual(["type:utm", "srcip:10.0.0.1"]);
    expect(u.searchParams.get("range")).toBe("1h");
  });

  it("özel karakterli imza URL'de bozulmadan gidip gelir", () => {
    const sig = "A&B #1 şüpheli=x:y";
    const href = logsLink(new URLSearchParams("range=1h"), null, sig);
    expect(href).not.toContain("#");
    expect(new URL(href, "http://x").searchParams.get("q")).toBe(sig);
  });

  it("her kapsayıcı hata durumunda yeniden dene gösterir", async () => {
    setup(() => new Response(JSON.stringify({ error: "boom" }), { status: 500 }));
    await waitFor(() => expect(screen.getAllByRole("button", { name: "Tekrar dene" }).length).toBeGreaterThanOrEqual(5));
  });

  it("önem şeridi şiddet sayılarını gösterir", async () => {
    setup((u) => {
      if (u.startsWith("/api/stats/summary")) return env({ threats: 12, attacks: 12 });
      if (u.includes("dim=severity")) return env([{ key: "critical", logs: 5 }, { key: "high", logs: 4 }, { key: "medium", logs: 3 }]);
      return env([]);
    });
    const strip = await screen.findByTestId("threat-severity");
    await waitFor(() => expect(within(strip).getByText("Kritik").closest("[data-sev]")).toHaveTextContent("5"));
    expect(within(strip).getByText("Yüksek").closest("[data-sev]")).toHaveTextContent("4");
  });

  it("harita GeoIP ülke koduyla dolar ve ülkeye tıklayınca aynı kodla Loglar'a gider", async () => {
    setup((u) => (u.startsWith("/api/threats/countries") ? env({ src: [{ cc: "DE", events: 9, blocked: 4 }], dst: [{ cc: "US", events: 2, blocked: 2 }] }) : env([])));
    fireEvent.click(await screen.findByRole("button", { name: /Almanya \(DE\)/ }));
    const u = new URL(screen.getByTestId("loc").textContent!, "http://x");
    expect(u.pathname).toBe("/logs");
    expect(u.searchParams.getAll("f")).toEqual(["src_cc:DE"]);
    expect(u.searchParams.get("range")).toBe("24h");
    expect(u.searchParams.getAll("devid")).toEqual(["FGT1"]);
  });

  it("dış kaynak yoksa harita hedef ülkeleri gösterir ve nedenini yazar", async () => {
    setup((u) => (u.startsWith("/api/threats/countries") ? env({ src: [], dst: [{ cc: "US", events: 2, blocked: 2 }] }) : env([])));
    const map = await screen.findByTestId("threat-map");
    expect(await within(map).findByText("Hedef alınan ülkeler")).toBeInTheDocument();
    expect(map).toHaveTextContent("dışarıdan gelen saldırı kaydı yok");
    fireEvent.click(within(map).getByRole("button", { name: "Kaynak" }));
    expect(within(map).getByText("Dış kaynaklı saldırı ya da engellenen bağlantı yok")).toBeInTheDocument();
  });

  it("zaman çizelgesi utm türüyle group=severity ister ve önem ölçeğine göre yığar ve dilimleri çizer", async () => {
    const calls: string[] = [];
    setup((u) => {
      calls.push(u);
      if (u.startsWith("/api/stats/timeseries")) {
        return env([
          { t: 0, key: "critical", logs: 3, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 },
          { t: 3600000, key: "notice", logs: 2, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 },
        ]);
      }
      return env([]);
    });
    const chart = await screen.findByTestId("threat-timeline-chart");
    expect(chart.getAttribute("data-buckets")).toBe("2");
    const ts = calls.find((c) => c.startsWith("/api/stats/timeseries"))!;
    expect(ts).toContain("threats=attack");
    expect(ts).toContain("group=severity");
    expect(chart.querySelectorAll("[data-sev=critical]")).toHaveLength(2);
    expect(chart.querySelectorAll("[data-sev=low]")).toHaveLength(2);
  });

  it("7 günden geniş aralıkta önem kırılımı istenmez; eylem kırılımı ve ipucu gösterilir", async () => {
    const calls: string[] = [];
    setup((u) => {
      calls.push(u);
      if (u.startsWith("/api/stats/timeseries")) {
        return env([{ t: 0, key: "pass", logs: 3, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 }]);
      }
      return env([]);
    }, "/threats?range=30d");
    const chart = await screen.findByTestId("threat-timeline-chart");
    expect(chart.getAttribute("data-buckets")).toBe("1");
    expect(screen.getByTestId("threat-timeline-hint")).toHaveTextContent("7 güne kadar");
    const ts = calls.filter((c) => c.startsWith("/api/stats/timeseries"));
    expect(ts.length).toBeGreaterThan(0);
    for (const c of ts) {
      expect(c).toContain("group=action");
      expect(c).not.toContain("group=severity");
    }
  });

  it("son tehditler satırı akış panelini açar", async () => {
    setup((u) => {
      if (u.startsWith("/api/logs/")) return env({ id: "1-a", ts: 1, srcip: "10.1.1.1", attack: "SQL.Injection" });
      if (u.startsWith("/api/logs?")) {
        expect(u).toContain("threats=attack");
        return env({ rows: [{ id: "1-a", ts: 1_765_289_109_000, attack: "SQL.Injection", severity: "high", srcip: "10.1.1.1" }], next: "" });
      }
      return env([]);
    });
    const box = await screen.findByTestId("threat-recent");
    const row = await within(box).findByText("SQL.Injection");
    fireEvent.click(row.closest("tr")!);
    expect(await screen.findByRole("dialog", { name: "Log ayrıntısı" })).toBeInTheDocument();
  });
});
