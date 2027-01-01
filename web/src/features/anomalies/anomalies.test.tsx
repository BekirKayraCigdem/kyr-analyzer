import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { I18nProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { tr, type TKey } from "../../i18n/tr";
import { setFormatLang } from "../../lib/format";
import { AnomaliesPage } from "./AnomaliesPage";
import { feedTitle, formatObserved, logsUrl, type Anomaly } from "./anomaly";

const env = (data: unknown) => new Response(JSON.stringify({ data }), { status: 200 });
const NOW = Date.now();
const item = (o: Partial<Anomaly>): Anomaly => ({
  id: "a1", kind: "deny_spike", devid: "FG1", entity: "", severity: "critical", status: "open", score: 14, observed: 2752, expected: 195,
  details: { ratio: 14.11 }, note: "", updated_by: "", first_seen: NOW - 7_200_000, last_seen: NOW - 60_000, ...o,
});
const ITEMS = [item({}), item({ id: "b2", kind: "port_scan", entity: "10.0.0.9", severity: "medium", status: "resolved", observed: 60, expected: 25, details: { target: "10.0.0.1", attempts: 90 } })];

function setup(o: { role?: string; items?: Anomaly[]; enabled?: boolean; patch?: Response; suggestions?: unknown[] } = {}) {
  const calls: { url: string; method: string; body?: unknown }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      calls.push({ url, method, body: init?.body ? JSON.parse(String(init.body)) : undefined });
      if (url === "/api/auth/me") return env({ username: "u", role: o.role ?? "yonetici" });
      if (url === "/api/devices") return env([{ devid: "FG1", devname: "Merkez" }]);
      if (url === "/api/anomalies/suggestions") return env(o.suggestions ?? []);
      if (method === "PATCH") return o.patch ?? env({});
      if (method === "POST") return new Response(null, { status: 204 });
      return env({ items: o.items ?? ITEMS, risk: 55, enabled: o.enabled ?? true, last_scan: NOW - 60_000, failed: false });
    }),
  );
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <I18nProvider>
        <MemoryRouter initialEntries={["/anomalies?range=24h"]}>
          <AnomaliesPage />
        </MemoryRouter>
      </I18nProvider>
    </QueryClientProvider>,
  );
  return calls;
}

afterEach(() => {
  localStorage.clear();
  setFormatLang("tr");
  vi.unstubAllGlobals();
});

describe("Anomaliler", () => {
  it("yalnız etkin kayıtları, risk puanını ve önem sayılarını gösterir; görünüm değişince diğerleri çıkar", async () => {
    setup();
    const list = await screen.findByTestId("anomaly-list");
    expect(await within(list).findByText("Engellenen trafikte ani artış")).toBeInTheDocument();
    expect(within(list).queryByText("Port taraması (port scan)")).toBeNull();
    expect(screen.getByRole("progressbar", { name: "Risk puanı" })).toHaveAttribute("aria-valuenow", "55");
    expect(screen.getByTestId("anom-critical")).toHaveTextContent("1");
    expect(screen.getByTestId("anom-medium")).toHaveTextContent("0"); // kapanan kayıt sayılmaz
    fireEvent.click(screen.getByRole("button", { name: "Tümü" }));
    expect(within(list).getByText("Port taraması (port scan)")).toBeInTheDocument();
  });

  const SUG = { entity: "192.168.2.61", role: "scanner", kinds: [{ kind: "lateral_movement", count: 47 }, { kind: "port_scan", count: 2 }], days: 7, targets: 169, clients: 0, last: NOW };

  it("öneriyi yönetici onaylar: her tür için istisna eklenir ve tarama yenilenir", async () => {
    const calls = setup({ suggestions: [SUG] });
    const box = await screen.findByTestId("anomaly-suggestions");
    expect(box).toHaveTextContent("Son 7 günün 7 gününde ağdaki cihazları yokladı, bir günde en çok 169 cihaz.");
    expect(box).toHaveTextContent(/\(47\).*\(2\).*ele geçirilirse/);
    expect(calls.some((c) => c.method === "POST")).toBe(false);
    fireEvent.click(within(box).getByRole("button", { name: "İstisna ekle: 192.168.2.61" }));
    await waitFor(() => expect(calls.some((c) => c.url === "/api/anomalies/scan")).toBe(true));
    const posts = calls.filter((c) => c.url === "/api/security/list").map((c) => c.body);
    expect(posts).toMatchObject(["lateral_movement", "port_scan"].map((kind) => ({ type: "exception", kind, devid: "", values: ["192.168.2.61"] })));
  });

  it("öneri kapatılabilir", async () => {
    const calls = setup({ suggestions: [SUG] });
    fireEvent.click(await screen.findByRole("button", { name: "Bir daha önerme: 192.168.2.61" }));
    await waitFor(() => expect(calls.find((c) => c.method === "POST")?.body).toEqual({ type: "no_suggest", values: ["192.168.2.61"] }));
  });

  it("izleyici için öneri istenmez", async () => {
    const calls = setup({ role: "izleyici", suggestions: [SUG] });
    await screen.findByText("Engellenen trafikte ani artış");
    expect(calls.some((c) => c.url.includes("suggestions"))).toBe(false);
    expect(screen.queryByTestId("anomaly-suggestions")).toBeNull();
  });

  it("yönetici ayrıntıdan notla durum değiştirir", async () => {
    const calls = setup();
    fireEvent.click(await screen.findByRole("button", { name: "Engellenen trafikte ani artış" }));
    const sheet = await screen.findByRole("dialog");
    expect(within(sheet).getByText("Merkez")).toBeInTheDocument();
    expect(within(sheet).getByRole("link", { name: "İlgili logları aç" }).getAttribute("href")).toContain("f=action%3Adeny");
    fireEvent.change(within(sheet).getByLabelText("Not"), { target: { value: "bakıldı" } });
    fireEvent.click(within(sheet).getByRole("button", { name: "Yanlış alarm" }));
    expect(calls.some((c) => c.method === "PATCH")).toBe(false); // önce bir daha bildirilip bildirilmeyeceği sorulur
    fireEvent.click(within(sheet).getByRole("button", { name: "7 gün bildirme" }));
    await waitFor(() => expect(calls.find((c) => c.method === "PATCH")).toMatchObject({ url: "/api/anomalies/a1", body: { status: "dismissed", note: "bakıldı" } }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("kayıt başarısızsa ayrıntı açık kalır", async () => {
    setup({ patch: new Response(JSON.stringify({ error: "anomaly not found" }), { status: 404 }) });
    fireEvent.click(await screen.findByRole("button", { name: "Engellenen trafikte ani artış" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Çözüldü" }));
    await waitFor(() => expect(screen.getByRole("dialog")).toBeInTheDocument());
  });

  it("izleyici tarama ve durum işlemlerini görmez", async () => {
    setup({ role: "izleyici" });
    fireEvent.click(await screen.findByRole("button", { name: "Engellenen trafikte ani artış" }));
    expect(within(await screen.findByRole("dialog")).queryByRole("button", { name: "Çözüldü" })).toBeNull();
    expect(screen.queryByText("Şimdi tara")).toBeNull();
  });

  it("boş ve kapalı durumu söyler", async () => {
    setup({ items: [], enabled: false });
    expect(await screen.findByText("Etkin anomali yok")).toBeInTheDocument();
    expect(screen.getByText("Anomali tespiti Ayarlar'da kapalı.")).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "Şimdi tara" })).toBeDisabled();
  });

  it("İngilizce çizilir", async () => {
    localStorage.setItem("kyr.lang", "en");
    setup();
    expect(await screen.findByText("Increase in blocked connections")).toBeInTheDocument();
    expect(screen.getByText("Active: Critical")).toBeInTheDocument();
  });
});

describe("anomaly yardımcıları", () => {
  const t = (d: Record<TKey, string>) => (k: TKey) => d[k];
  it("akış başlığını çevirir, diğer uyarılara dokunmaz", () => {
    const f = { key: "anomaly:port_scan:ab", title: "Anomaly port_scan: 10.0.0.9" };
    expect(feedTitle(f, t(tr))).toBe("Port taraması · 10.0.0.9");
    expect(feedTitle({ key: "anomaly:new_country:x", title: "Anomaly new_country: src:Brazil" }, t(en))).toBe("Country seen for the first time · Brazil");
    expect(feedTitle({ key: "incident:x", title: "Incident", incident: { id: "x", number: 12, type: "exfil", severity: "high", subject: "user:ali" } }, (k, v) => t(tr)(k).replace("{n}", String(v?.n)))).toBe("Olay #12 · Veri sızdırma şüphesi · ali");
    expect(feedTitle({ key: "device_silent:B", title: "Device FG-B silent for 12 min" }, (k, v) => t(tr)(k).replace("{a}", String(v?.a)).replace("{b}", String(v?.b)))).toBe("FG-B 12 dakikadır log göndermiyor");
    expect(feedTitle({ key: "disk_low", title: "Disk low" }, t(tr))).toBe("Disk low");
  });
  it("log bağlantısı türe göre filtrelenir ve geleceğe taşmaz", () => {
    const u = new URL(logsUrl(ITEMS[1], NOW), "http://x");
    expect(u.searchParams.getAll("f")).toEqual(["srcip:10.0.0.9", "dstip:10.0.0.1"]);
    expect(Number(u.searchParams.get("to"))).toBe(NOW);
    expect(logsUrl(item({ kind: "new_country", entity: "src:Brazil" }), NOW)).toContain("srccountry%3ABrazil");
  });
  it("değerleri türün birimiyle yazar", () => {
    expect(formatObserved("resource_high", 91)).toBe("%91");
    expect(formatObserved("deny_spike", 2752)).toBe("2.752");
  });
});
