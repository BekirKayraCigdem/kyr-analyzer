import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AnomaliesPage } from "./AnomaliesPage";
import { KINDS, type Anomaly } from "./anomaly";
import { blockScript } from "./BlockScript";
import { chunks } from "./SecurityLists";
import { tr } from "../../i18n/tr";

const env = (data: unknown, status = 200) => new Response(JSON.stringify({ data }), { status });
const NOW = Date.now();
const item = (o: Partial<Anomaly>): Anomaly => ({
  id: "a1", kind: "beacon", devid: "FG1", entity: "10.0.0.9", severity: "medium", status: "open", score: 40, observed: 40, expected: 0,
  details: { target: "203.0.113.7", interval: 60 }, note: "", updated_by: "", first_seen: NOW - 7_200_000, last_seen: NOW - 60_000, ...o,
});
const ITEMS = [item({}), item({ id: "b2", kind: "brute_force", entity: "198.51.100.4", severity: "high" })];
const ENTRY = { id: "w1", type: "watch", kind: "", devid: "", value: "203.0.113.0/24", note: "not", created_by: "admin", created_at: NOW };

function setup(url: string, o: { role?: string; post?: Response; items?: Anomaly[] } = {}) {
  const calls: { url: string; method: string; body?: unknown }[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string, init?: RequestInit) => {
    const method = init?.method ?? "GET";
    calls.push({ url: u, method, body: init?.body ? JSON.parse(String(init.body)) : undefined });
    if (u === "/api/auth/me") return env({ username: "u", role: o.role ?? "yonetici" });
    if (u === "/api/devices") return env([]);
    if (u === "/api/anomalies/suggestions") return env([]);
    if (method === "POST") return o.post ?? env({ added: 2 }, 201);
    if (method === "DELETE") return new Response(null, { status: 204 });
    if (method === "PATCH") return env({});
    if (u === "/api/security/list") return env([ENTRY]);
    if (u.startsWith("/api/risk/entities")) return env([{ ip: "10.0.0.9", internal: true, score: 72, anomalies: [ITEMS[0]], threats: 7, severe: 3, passed: 1, last: NOW }]);
    if (u.startsWith("/api/logs")) return env({ rows: u.includes("srcip") ? [{ id: "9-z", ts: NOW - 5000, attack: "Log4j", action: "detected", severity: "critical", srcip: "10.0.0.9", dstip: "8.8.4.4" }] : [], next: "" });
    return env({ items: o.items ?? ITEMS, risk: 30, enabled: true, last_scan: NOW, failed: false });
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}><AnomaliesPage /></MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => vi.unstubAllGlobals());

describe("Güvenlik görünümleri", () => {
  it("saldırı aşaması ve arama bulguları süzer", async () => {
    setup("/anomalies");
    const list = await screen.findByTestId("anomaly-list");
    expect(await within(list).findByText("C2 bağlantısı şüphesi (beaconing)")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /Kimlik bilgisi erişimi/ }));
    expect(within(list).queryByText("C2 bağlantısı şüphesi (beaconing)")).toBeNull();
    expect(within(list).getByText("T1110")).toBeInTheDocument();
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "olmayan" } });
    expect(within(list).getByText("Filtreye uyan kayıt yok")).toBeInTheDocument();
  });

  it("ayrıntıdan istisna eklemek kaydı da kapatır", async () => {
    const calls = setup("/anomalies");
    fireEvent.click(await screen.findByRole("button", { name: "C2 bağlantısı şüphesi (beaconing)" }));
    const sheet = await screen.findByRole("dialog");
    expect(within(sheet).getByRole("link", { name: "T1071" })).toHaveAttribute("href", "https://attack.mitre.org/techniques/T1071/");
    expect(sheet).toHaveTextContent('edit "KYR-BLOCK-203.0.113.7"'); // engellenecek olan dış adrestir
    fireEvent.click(within(sheet).getByRole("button", { name: "Yanlış alarm" }));
    fireEvent.click(within(sheet).getByRole("button", { name: "Bir daha hiç bildirme" }));
    await waitFor(() => expect(calls.find((c) => c.method === "PATCH")).toMatchObject({ body: { status: "dismissed" } }));
    expect(calls.find((c) => c.method === "POST")).toMatchObject({ url: "/api/security/list", body: { type: "exception", kind: "beacon", devid: "FG1", values: ["10.0.0.9"] } });
  });

  it("istisna yazılamazsa kayıt kapatılmaz", async () => {
    const calls = setup("/anomalies", { post: new Response(JSON.stringify({ error: "x" }), { status: 503 }) });
    fireEvent.click(await screen.findByRole("button", { name: "C2 bağlantısı şüphesi (beaconing)" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Yanlış alarm" }));
    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Bir daha hiç bildirme" }));
    await waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
    await waitFor(() => expect(within(screen.getByRole("dialog")).getByRole("button", { name: "Bir daha hiç bildirme" })).toBeEnabled());
    expect(calls.some((c) => c.method === "PATCH")).toBe(false);
  });

  it("riskli adres, anomali ve logları tek akışta gösterir", async () => {
    setup("/anomalies?tab=entities");
    fireEvent.click(await screen.findByRole("button", { name: "10.0.0.9" }));
    const line = await screen.findByTestId("entity-timeline");
    await waitFor(() => expect(within(line).getAllByRole("listitem")).toHaveLength(2));
    expect(within(line).getAllByRole("listitem")[0]).toHaveTextContent("Log4j (detected)");
  });

  it("izleme listesine çok satır ekler, onayla siler", async () => {
    const calls = setup("/anomalies?tab=lists");
    const box = await screen.findByTestId("list-watch");
    fireEvent.change(await within(box).findByLabelText("IP, ağ ya da alan adı"), { target: { value: "1.2.3.4\nkotu.com" } });
    fireEvent.click(within(box).getByRole("button", { name: "Listeye ekle" }));
    await waitFor(() => expect(calls.find((c) => c.method === "POST")).toMatchObject({ body: { type: "watch", values: ["1.2.3.4", "kotu.com"] } }));
    fireEvent.click(within(box).getByRole("button", { name: "Kaldır: 203.0.113.0/24" }));
    expect(calls.some((c) => c.method === "DELETE")).toBe(false);
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Sil" }));
    await waitFor(() => expect(calls.find((c) => c.method === "DELETE")?.url).toBe("/api/security/list/w1"));
  });

  it("izleyici listeleri değiştiremez", async () => {
    setup("/anomalies?tab=lists", { role: "izleyici" });
    const box = await screen.findByTestId("list-watch");
    expect(await within(box).findByText("203.0.113.0/24")).toBeInTheDocument();
    expect(within(box).queryByRole("button")).toBeNull();
  });

  it("arama İngilizce terimi de bulur", async () => {
    setup("/anomalies");
    const list = await screen.findByTestId("anomaly-list");
    await within(list).findByText("C2 bağlantısı şüphesi (beaconing)");
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "brute" } });
    expect(within(list).getByText("Kaba kuvvet saldırısı (brute force)")).toBeInTheDocument();
    expect(within(list).queryByText("C2 bağlantısı şüphesi (beaconing)")).toBeNull();
  });

  it("yayılan zararlıda etkilenen cihazları gösterir, imza adını engelletmez", async () => {
    setup("/anomalies", { items: [item({ id: "o1", kind: "outbreak", entity: "W32/Agent.X", severity: "critical", observed: 4, expected: 3, details: { ips: "10.0.0.5, 10.0.0.6", attempts: 9, passed: 2 } })] });
    fireEvent.click(await screen.findByRole("button", { name: "Zararlı yazılım yayılımı (outbreak)" }));
    const sheet = await screen.findByRole("dialog");
    expect(within(sheet).getByText("Etkilenen cihazlar")).toBeInTheDocument();
    expect(sheet).toHaveTextContent("10.0.0.6");
    expect(sheet).not.toHaveTextContent("KYR-BLOCK-");
  });

  it("düşük önemin nedenini ve kaç kez yinelendiğini yazar", async () => {
    setup("/anomalies", { items: [item({ id: "l1", kind: "lateral_movement", entity: "192.168.2.61", severity: "low", details: { target: "445", role: "scanner", repeats: 3 } })] });
    fireEvent.click(await screen.findByRole("button", { name: "Yanal hareket (lateral movement)" }));
    const sheet = await screen.findByRole("dialog");
    expect(sheet).toHaveTextContent("Envanter ya da izleme sunucusu");
    expect(sheet).toHaveTextContent("3 kez");
  });

  it("parola saldırısının adreslerini ve giren hesabı gösterir", async () => {
    setup("/anomalies", { items: [item({ id: "s1", kind: "password_spray", entity: "vpn", severity: "critical", observed: 133, expected: 24,
      details: { sources: 32, names: 133, users: "allene", ips: "198.51.100.1, 198.51.100.2", countries: "US, DE", accounts: "ayse", entered: "ayse", peer: "198.51.100.1", success: true } })] });
    fireEvent.click(await screen.findByRole("button", { name: "Parola püskürtme (password spraying)" }));
    const sheet = await screen.findByRole("dialog");
    expect(within(sheet).getByText("VPN girişi")).toBeInTheDocument();
    expect(within(sheet).getByText("32")).toBeInTheDocument();
    expect(within(sheet).getByText("Giren hesap")).toBeInTheDocument();
    expect(within(sheet).getByRole("link", { name: "Hesabın girişlerini göster" })).toHaveAttribute("href", "/accounts?q=ayse");
    expect(within(sheet).getByRole("link", { name: "İlgili logları aç" }).getAttribute("href")).toContain("tab=vpn");
  });

  it("yardımcılar", () => {
    expect(blockScript("10.0.0.300")).toBeNull();
    expect(blockScript('1.2.3.4"')).toBeNull();
    expect(chunks(Array(400).fill("203.0.113.10")).every((c) => JSON.stringify(c).length < 3800)).toBe(true);
    for (const k of KINDS) for (const x of ["", ".why", ".do"]) expect(tr).toHaveProperty([`anom.k.${k}${x}`]);
  });
});
