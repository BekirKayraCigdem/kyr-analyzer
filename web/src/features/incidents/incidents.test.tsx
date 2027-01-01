import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, Route, Routes } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import * as csv from "../../lib/csv";
import type { Anomaly } from "../anomalies/anomaly";
import { IncidentPage } from "./IncidentPage";
import { IncidentsPage } from "./IncidentsPage";
import { bannable, incidentLogsUrl, tacticsOf, timeline, type Attack, type Incident, type IncidentDetail } from "./incident";

const H = 3_600_000;
const now = Date.now();
const inc = (o: Partial<Incident>): Incident => ({ id: "i1", number: 1, type: "infection", subject: "10.0.0.5", severity: "high", status: "new", resolution: "", assignee: "", kinds: ["beacon"], devids: ["FG1"], findings: 2, first_seen: now - 5 * H, last_seen: now - H, ...o });
const an = (id: string, kind: string, h: number, entity = "10.0.0.5"): Anomaly => ({ id, kind, devid: "FG1", entity, severity: "medium", status: "open", score: 1, observed: 1, expected: 0, details: {}, note: "", updated_by: "", first_seen: now - h * H, last_seen: now - H });
const LIST = [inc({}), inc({ id: "i2", number: 2, type: "attack", subject: "8.8.8.8", severity: "critical", status: "investigating", assignee: "admin", last_seen: now - 3 * H }), inc({ id: "i3", number: 3, type: "admin", subject: "user:ali", status: "closed", resolution: "false_positive" })];
const DETAIL: IncidentDetail = {
  ...inc({ kinds: ["beacon", "port_scan"] }), actors: ["8.8.8.8", "10.0.0.5", "user:ali"], victims: ["10.0.0.5"],
  anomalies: [an("a1", "port_scan", 5, "8.8.8.8"), an("a2", "beacon", 2)],
  previous: [inc({ id: "i9", number: 9, type: "recon", severity: "low", status: "closed", resolution: "quiet" })],
  history: [{ at: now - 5 * H, by: "", kind: "created", text: "" }, { at: now - 4 * H, by: "admin", kind: "note", text: "bakıyorum" }, { at: now - 3 * H, by: "admin", kind: "status", text: "closed:handled" }],
};
const ATTACKS: Attack[] = [{ src: "8.8.8.8", dst: "10.0.0.5", signature: "Log4Shell", severity: "critical", events: 12, passed: 3, first: now - 4 * H, last: now }];

function setup(url: string, o: { role?: string; over?: Record<string, unknown> } = {}) {
  const calls: { method: string; url: string; body?: unknown }[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string, init?: RequestInit) => {
    calls.push({ method: init?.method ?? "GET", url: u, body: init?.body ? JSON.parse(String(init.body)) : undefined });
    const p = u.split("?")[0];
    if (p.endsWith("/pdf")) return new Response("%PDF-", { headers: { "Content-Disposition": 'attachment; filename="kyr-olay-1.pdf"' } });
    const data = o.over?.[p] ?? ({
      "/api/auth/me": { username: "admin", role: o.role ?? "yonetici" }, "/api/users": [{ username: "admin", role: "yonetici", disabled: false }, { username: "eski", role: "izleyici", disabled: true }],
      "/api/devices": [{ devid: "FG1", devname: "Merkez-FG" }], "/api/incidents": LIST, "/api/incidents/i1": DETAIL, "/api/incidents/i1/attacks": ATTACKS,
    } as Record<string, unknown>)[p] ?? {};
    if (typeof data === "number") return new Response(JSON.stringify({ error: "incident not found" }), { status: data });
    return new Response(JSON.stringify({ data }), { status: 200 });
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}>
        <Routes>
          <Route path="/incidents" element={<IncidentsPage />} />
          <Route path="/incidents/:id" element={<IncidentPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => vi.unstubAllGlobals());

describe("Olaylar", () => {
  it("açık olayları ağırlığa göre sıralar, görünüm ve arama süzer", async () => {
    setup("/incidents");
    let rows = await screen.findAllByTestId("incident-row");
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent("Saldırı girişimi");
    expect(rows[1]).toHaveTextContent("Ele geçirilmiş cihaz şüphesi");
    expect(await within(rows[1]).findByText("Merkez-FG")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Bana atanan" }));
    await waitFor(() => expect(screen.getAllByTestId("incident-row")).toHaveLength(1));
    fireEvent.click(screen.getByRole("button", { name: "Kapanan" }));
    rows = screen.getAllByTestId("incident-row");
    expect(rows).toHaveLength(1);
    expect(rows[0]).toHaveTextContent("Kapandı: Yanlış alarm");
    expect(rows[0]).toHaveTextContent("#3 · ali");
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "yok böyle" } });
    expect(screen.getByText("Aramayla eşleşen olay yok")).toBeInTheDocument();
  });

  it("çizelgede bulguları ve saldırıları sırayla gösterir, bulguyu açar", async () => {
    setup("/incidents/i1");
    const tl = await screen.findByTestId("incident-timeline");
    await waitFor(() => expect(within(tl).getAllByRole("listitem")).toHaveLength(3));
    const text = within(tl).getAllByRole("listitem").map((x) => x.textContent);
    expect(text[0]).toContain("Port taraması");
    expect(text[1]).toMatch(/Log4Shell.*12 kayıt.*3 tanesi engellenmedi/);
    expect(screen.getByTestId("incident-history")).toHaveTextContent("Kapandı: Gereği yapıldı");
    expect(screen.getByTestId("incident-scope")).toHaveTextContent("Keşif");
    fireEvent.click(within(tl).getByRole("button", { name: "Port taraması (port scan)" }));
    expect(await screen.findByRole("dialog")).toHaveTextContent("Port taraması");
  });

  it("aynı adresin önceki olayını ve otomatik kapanışın nedenini gösterir", async () => {
    setup("/incidents/i1", { over: { "/api/incidents/i1": { ...DETAIL, status: "closed", resolution: "quiet" } } });
    const prev = await screen.findByTestId("incident-previous");
    expect(within(prev).getByRole("link", { name: "#9 Keşif aşaması" })).toHaveAttribute("href", "/incidents/i9");
    expect(prev).toHaveTextContent("Kapandı: Etkinlik durdu");
    expect(screen.getByText(/3 gün boyunca yeni bulgu gelmedi/)).toBeInTheDocument();
  });

  it("incelemeye alırken sorumluyu atar, not ekler ve sonuçla kapatır", async () => {
    const calls = setup("/incidents/i1");
    const patches = () => calls.filter((c) => c.method === "PATCH").map((c) => c.body);
    fireEvent.click(await screen.findByRole("button", { name: "İncelemeye al" }));
    await waitFor(() => expect(patches()).toEqual([{ status: "investigating", assignee: "admin" }]));
    const box = screen.getByLabelText("Not");
    fireEvent.change(box, { target: { value: " sunucu ayrıldı " } });
    await waitFor(() => expect(screen.getByRole("button", { name: "Not ekle" })).toBeEnabled());
    fireEvent.click(screen.getByRole("button", { name: "Not ekle" }));
    await waitFor(() => expect(patches()[1]).toEqual({ note: "sunucu ayrıldı" }));
    await waitFor(() => expect(box).toHaveValue(""));
    expect(within(screen.getByLabelText("Sorumlu")).queryByText("eski")).toBeNull();
    await waitFor(() => expect(screen.getByRole("button", { name: "Kapat" })).toBeEnabled());
    fireEvent.click(screen.getByRole("button", { name: "Kapat" }));
    const dlg = await screen.findByRole("dialog");
    fireEvent.click(within(dlg).getByRole("button", { name: "Yanlış alarm" }));
    expect(dlg).toHaveTextContent("7 gün");
    fireEvent.click(within(dlg).getByRole("button", { name: "Olayı kapat" }));
    await waitFor(() => expect(patches()[2]).toEqual({ status: "closed", resolution: "false_positive", note: "" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("engelleme penceresine yalnız dış adresi yazar, PDF indirir", async () => {
    const calls = setup("/incidents/i1");
    const save = vi.spyOn(csv, "downloadBlob").mockImplementation(() => {});
    fireEvent.click(await screen.findByRole("button", { name: "PDF indir" }));
    await waitFor(() => expect(save).toHaveBeenCalledWith("kyr-olay-1.pdf", expect.anything()));
    expect(calls.some((c) => c.url === "/api/incidents/i1/pdf?lang=tr")).toBe(true);
    fireEvent.click(await screen.findByRole("button", { name: "Adresi engelle" }));
    expect(within(await screen.findByRole("dialog")).getAllByRole("textbox")[0]).toHaveValue("8.8.8.8");
    save.mockRestore();
  });

  it("izleyiciye işlem göstermez; saldırı kaydı okunamazsa bulgular kalır", async () => {
    const calls = setup("/incidents/i1", { role: "izleyici", over: { "/api/incidents/i1/attacks": 500 } });
    expect(await screen.findByText(/Saldırı kayıtları okunamadı/)).toBeInTheDocument();
    expect(within(screen.getByTestId("incident-timeline")).getAllByRole("listitem")).toHaveLength(2);
    expect(screen.getByTestId("incident-track")).toHaveTextContent("Atanmadı");
    expect(screen.queryByRole("button", { name: "Adresi engelle" })).toBeNull();
    expect(calls.some((c) => c.url.startsWith("/api/users"))).toBe(false);
  });

  it("cihazın alışılmış davranışını ve açıkta kalan bulguyu gösterir", async () => {
    const habit = { ip: "10.0.0.5", role: "scanner", days: 6, targets: 160, today: 150, clients: 0, surged: false, covered: ["lateral_movement"], open: ["beacon"] };
    setup("/incidents/i1", { over: { "/api/incidents/i1/habits": [habit, { ...habit, ip: "10.0.0.6", role: "", targets: 7, today: 7, surged: true, covered: [] }] } });
    const box = await screen.findByTestId("incident-habits");
    const [a, b] = within(box).getAllByRole("listitem");
    expect(a).toHaveTextContent("Envanter ya da izleme sunucusu");
    expect(a).toHaveTextContent("İşinin gereği olabilir: Yanal hareket");
    expect(a).toHaveTextContent("Bu davranış açıklamaz, inceleyin: C2 bağlantısı şüphesi");
    expect(a).not.toHaveTextContent("Son 24 saatte");
    expect(b).toHaveTextContent("Bilinen bir sunucu gibi davranmıyor");
    expect(b).toHaveTextContent("Son 24 saatte 7 cihaz yokladı, alışılandan çok fazla.");
  });

  it("olmayan olayı söyler", async () => {
    setup("/incidents/i1", { over: { "/api/incidents/i1": 404 } });
    expect((await screen.findAllByText("Olay bulunamadı")).length).toBeGreaterThan(0);
  });

  it("yardımcılar", () => {
    expect(bannable(["10.0.0.5", "user:a"])).toEqual(["10.0.0.5"]);
    expect(tacticsOf(["beacon", "port_scan", "log_spike"])).toEqual(["discovery", "c2"]);
    expect(timeline([an("a", "beacon", 1)], ATTACKS).map((x) => x.key)).toEqual(["s0", "a"]);
    expect(incidentLogsUrl(inc({ subject: "user:ali" }), now)).toMatch(/devid=FG1&q=ali$/);
    expect(incidentLogsUrl(inc({}), now)).toContain("f=srcip%3A10.0.0.5");
  });
});
