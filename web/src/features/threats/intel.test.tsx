import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, expect, it, vi } from "vitest";
import { logsUrl, type Anomaly } from "../anomalies/anomaly";
import { IntelTab } from "./IntelTab";

afterEach(() => vi.unstubAllGlobals());

const src = { id: "feodo", name: "Feodo Tracker", kind: "botnet", home: "https://f.example/", host: "f.example", custom: false, enabled: true, entries: 5, updated: 1_700_000_000_000, error: "" };
const custom = { ...src, id: "c1", name: "Bizim liste", kind: "custom", home: "", custom: true, error: "download failed: HTTP 503" };
const contact = { devid: "FG1", host: "10.0.0.8", user: "ayse", value: "6.6.6.6", domain: false, lists: ["Feodo Tracker"], kind: "botnet", sessions: 2, passed: 0, weak: false, services: "443/TCP", last: 1_700_000_000_000 };
const match = { value: "6.6.6.6", domain: false, lists: ["Feodo Tracker"], kind: "botnet", out: 4, out_passed: 3, in: 0, in_passed: 0, bytes: 10, last: 1_700_000_000_000 };

function setup(role: string, items: unknown[] = [match], lists: unknown[] = [src, custom], contacts?: unknown) {
  const calls: { method: string; url: string; body: string }[] = [];
  vi.stubGlobal("fetch", vi.fn(async (url: string, init?: RequestInit) => {
    calls.push({ method: init?.method ?? "GET", url: String(url), body: String(init?.body ?? "") });
    if (String(url).includes("/auth/me")) return new Response(JSON.stringify({ username: "a", role, data: { username: "a", role } }));
    if (String(url).includes("/matches")) return new Response(JSON.stringify({ meta: {}, data: { items, contacted: items.length, contacted_passed: items.length, inbound: 0, inbound_passed: 0 } }));
    if (String(url).includes("/contacts")) return new Response(JSON.stringify({ meta: {}, data: contacts ?? { items: [], total: 0, weak: 0, clipped: false, seen: {} } }));
    if ((init?.method ?? "GET") !== "GET") return new Response(null, { status: 204 });
    return new Response(JSON.stringify({ data: { enabled: true, running: false, lists } }));
  }));
  render(<QueryClientProvider client={new QueryClient()}><MemoryRouter initialEntries={["/threats?kind=intel"]}><IntelTab /></MemoryRouter></QueryClientProvider>);
  return calls;
}

it("eşleşmeyi, engellenmeyen sayısını ve log bağlantısını gösterir", async () => {
  setup("yonetici");
  const box = await screen.findByTestId("intel-matches");
  expect(await within(box).findByText("3 engellenmedi")).toBeInTheDocument();
  expect(within(box).getByText("Zararlı yazılım sunucusu")).toBeInTheDocument();
  const u = new URL(within(box).getByRole("link", { name: "Logları aç: 6.6.6.6" }).getAttribute("href")!, "http://x");
  expect(u.searchParams.getAll("f")).toEqual(["dstip:6.6.6.6"]);
  expect(screen.getByTestId("intel-entries")).toHaveTextContent("10");
});

it("bağlanan cihazları gösterir; oturum sayısı kayıt sayısının yerine geçer", async () => {
  const ntp = { ...contact, host: "10.0.0.7", user: "", sessions: 5, passed: 5, weak: true, services: "NTP" };
  setup("izleyici", [match], [src], { items: [contact, ntp], total: 2, weak: 1, clipped: false, seen: { "6.6.6.6": { sessions: 2, passed: 0 } } });
  const box = await screen.findByTestId("intel-hosts");
  const rows = await within(box).findAllByRole("row");
  expect(rows[1]).toHaveTextContent(/10\.0\.0\.8.*ayse.*443\/TCP.*Hepsi engellendi/);
  expect(rows[2]).toHaveTextContent(/NTP.*düşük risk.*5 engellenmedi/);
  const u = new URL(within(rows[1]).getByRole("link", { name: /Logları aç/ }).getAttribute("href")!, "http://x");
  expect(u.searchParams.getAll("f")).toEqual(["srcip:10.0.0.8", "dstip:6.6.6.6"]);
  expect(await within(screen.getByTestId("intel-matches")).findByText("Hepsi engellendi")).toBeInTheDocument();
  expect(screen.getByTestId("intel-contacted-passed")).toHaveTextContent("0");
});

it("uzun aralıkta oturumlar kayıt sayısının yerine geçmez", async () => {
  setup("izleyici", [match], [src], { items: [contact], total: 1, weak: 0, clipped: true, seen: { "6.6.6.6": { sessions: 2, passed: 0 } } });
  expect(await screen.findByText(/yalnız son 7 günü/)).toBeInTheDocument();
  expect(await within(await screen.findByTestId("intel-matches")).findByText("3 engellenmedi")).toBeInTheDocument();
});

it("yönetici listeyi kapatır, ekler ve kaldırır; indirme hatası çevrilir", async () => {
  const calls = setup("yonetici");
  expect(await screen.findByText("İndirilemedi: HTTP 503")).toBeInTheDocument();
  fireEvent.click(await screen.findByRole("switch", { name: "Kullan: Feodo Tracker" }));
  await waitFor(() => expect(calls.find((c) => c.method === "PUT")?.body).toBe('{"enabled":true,"lists":{"feodo":false}}'));
  fireEvent.change(screen.getByLabelText("Liste adı"), { target: { value: "Yeni" } });
  fireEvent.change(screen.getByLabelText(/Dosya adresi/), { target: { value: "https://x.example/l.txt" } });
  fireEvent.click(screen.getByRole("button", { name: "Listeyi ekle" }));
  await waitFor(() => expect(calls.find((c) => c.method === "POST")?.body).toBe('{"name":"Yeni","url":"https://x.example/l.txt"}'));
  fireEvent.click(screen.getByRole("button", { name: "Kaldır: Bizim liste" }));
  fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Sil" }));
  await waitFor(() => expect(calls.find((c) => c.method === "DELETE")?.url).toContain("/api/intel/lists/c1"));
});

it("izleyici ayar düğmelerini görmez; liste yokken boş durum açıklanır", async () => {
  setup("izleyici", [], [{ ...src, entries: 0, updated: 0 }]);
  expect(await screen.findByText("Henüz liste yok")).toBeInTheDocument();
  expect(await screen.findByText("Henüz inmedi")).toBeInTheDocument();
  expect(screen.queryByRole("switch")).toBeNull();
  expect(screen.queryByLabelText("Liste adı")).toBeNull();
});

it("bulgunun log bağlantısı yöne göre süzer", () => {
  const a = { kind: "intel_contact", devid: "", entity: "10.0.0.5", first_seen: 1, last_seen: 2, details: { peer: "6.6.6.6", targets: 1 } } as unknown as Anomaly;
  const f = (x: Anomaly) => new URL(logsUrl(x, 9e12), "http://x").searchParams;
  expect(f(a).getAll("f")).toEqual(["srcip:10.0.0.5", "dstip:6.6.6.6"]);
  expect(f({ ...a, kind: "intel_inbound" }).getAll("f")).toEqual(["dstip:10.0.0.5", "srcip:6.6.6.6"]);
  expect(f({ ...a, details: { peer: "a.kotu.example", targets: 1 } }).get("q")).toBe("a.kotu.example");
  expect(f({ ...a, details: { peer: "6.6.6.6", targets: 3 } }).getAll("f")).toEqual(["srcip:10.0.0.5"]);
});
