import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { SettingsPage } from "./SettingsPage";

const defs = [
  { key: "retention.raw_days", module: "retention", label: "Ham log saklama süresi", help: "0 sınırsız.", kind: "int", default: 0, advanced: false, enum: [], min: 0, max: 3650, unit: "gün" },
  { key: "retention.disk_cap_gb", module: "retention", label: "Disk üst sınırı", help: "", kind: "int", default: 0, advanced: false, enum: [], min: 0, max: null, unit: "GB" },
  { key: "profile", module: "profile", label: "Profil", help: "", kind: "enum", default: "balanced", advanced: false, enum: [{ value: "long", label: "Uzun saklama" }, { value: "balanced", label: "Dengeli" }, { value: "detailed", label: "Ayrıntılı" }], min: null, max: null, unit: "" },
  { key: "compression.level", module: "compression", label: "Sıkıştırma seviyesi", help: "Yeni gelen verilere uygulanır; eski veriler birleştirmelerle zamanla geçer.", kind: "enum", default: "3", advanced: true, enum: [{ value: "1", label: "Hızlı" }, { value: "3", label: "Dengeli" }, { value: "9", label: "Maksimum" }], min: null, max: null, unit: "" },
  { key: "ingest.store_raw", module: "ingest", label: "Ham mesajı sakla", help: "Kapatılırsa yeni loglarda ham mesaj saklanmaz.", kind: "bool", default: true, advanced: true, enum: [], min: null, max: null, unit: "" },
  { key: "filters.rules", module: "filters", label: "Filtre kuralları", help: "", kind: "rules", default: [], advanced: true, enum: [], min: null, max: null, unit: "" },
];
const presets = {
  long: { "compression.level": "9", "ingest.store_raw": false },
  balanced: { "compression.level": "3", "ingest.store_raw": true },
};
const values = { "retention.raw_days": 0, "retention.disk_cap_gb": 0, profile: "balanced", "compression.level": "3", "ingest.store_raw": true, "filters.rules": [] };
const applied: Record<string, string> = { "retention.raw_days": "0", "compression.level": '"3"', "ingest.store_raw": "true", "filters.rules": "[]" };
const ctr = { received: 10, parsed: 9, parse_errors: 1, truncated: 0, written: 9, spooled: 2, spool_replayed: 0, dropped: 0, udp_kernel_drops: 0 };
const system = (o: object = {}) => ({
  disk_total: 1e12, disk_free: 5e11, disk_cap: 3e11, tables: [{ name: "logs", rows: 1, compressed: 1000, uncompressed: 5000, on_disk: 1000 }],
  ratio: 5, oldest_log: 1_765_289_109_000, daily_growth: 1e9, days_left: 40, collector_last: 0, collector_alive: true,
  last_1h: ctr, last_24h: { ...ctr, dropped: 0 }, filtered_1h: 7, filtered_24h: 70, ...o,
});
const ok = (data: unknown) => new Response(JSON.stringify({ data }), { status: 200 });

function setup(o: { sys?: object; applied?: Record<string, string>; put?: () => Response; vals?: object } = {}) {
  const ctl = { failSettings: false };
  const calls: { url: string; init?: RequestInit }[] = [];
  vi.stubGlobal("fetch", vi.fn(async (url: string, init?: RequestInit) => {
    calls.push({ url, init });
    if (init?.method === "PUT") return o.put ? o.put() : new Response(null, { status: 204 });
    if (url === "/api/settings/schema") return ok({ defs, presets });
    if (url === "/api/settings") {
      if (ctl.failSettings) return new Response(JSON.stringify({ error: "iç hata" }), { status: 500 });
      return ok({ values: { ...values, ...o.vals }, applied: o.applied ?? applied });
    }
    if (url.startsWith("/api/system")) return ok(system(o.sys));
    return ok([]);
  }));
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <SettingsPage />
    </QueryClientProvider>,
  );
  return { ctl, qc, puts: () => calls.filter((c) => c.init?.method === "PUT") };
}
afterEach(() => vi.unstubAllGlobals());

describe("Ayarlar", () => {
  it("şemadan int, bool ve enum alanlarını çizer; gelişmiş bölüm katlıdır", async () => {
    setup();
    expect(await screen.findByLabelText(/Ham log saklama süresi/)).toHaveAttribute("type", "number");
    expect(screen.getAllByText("gün").length).toBeGreaterThan(0);
    expect(screen.getByLabelText(/Ham mesajı sakla/)).toHaveAttribute("type", "checkbox");
    expect(screen.getByLabelText(/Sıkıştırma seviyesi/).tagName).toBe("SELECT");
    expect(screen.getByText("Gelişmiş").closest("details")).not.toHaveAttribute("open");
    expect(screen.getByText("Yeni gelen verilere uygulanır; eski veriler birleştirmelerle zamanla geçer.")).toBeInTheDocument();
  });

  it("disk sınırı 0 ise hesaplanıyor gösterir", async () => {
    setup();
    expect(await screen.findByLabelText(/Disk üst sınırı/)).toHaveAttribute("placeholder", "hesaplanıyor…");
  });

  it("profil long seçilince alanları doldurur ama PUT atmaz", async () => {
    const { puts } = setup();
    fireEvent.click(await screen.findByRole("button", { name: "Uzun saklama" }));
    expect(screen.getByLabelText(/Sıkıştırma seviyesi/)).toHaveValue("9");
    expect(screen.getByLabelText(/Ham mesajı sakla/)).not.toBeChecked();
    expect(screen.getByText("Kapatırsanız yeni loglarda ham mesaj saklanmaz.")).toBeInTheDocument();
    expect(puts()).toHaveLength(0);
  });

  it("Kaydet yalnız değişen anahtarı gönderir", async () => {
    const { puts } = setup();
    fireEvent.change(await screen.findByLabelText(/Ham log saklama süresi/), { target: { value: "30" } });
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    expect(await screen.findByText("Kaydedildi, uygulanıyor…")).toBeInTheDocument();
    expect(puts()).toHaveLength(1);
    expect(JSON.parse(puts()[0].init!.body as string)).toEqual({ "retention.raw_days": 30 });
    expect((puts()[0].init!.headers as Record<string, string>)["Content-Type"]).toBe("application/json");
  });

  it("sıkıştırma seviyesi metin olarak gönderilir", async () => {
    const { puts } = setup();
    fireEvent.change(await screen.findByLabelText(/Sıkıştırma seviyesi/), { target: { value: "9" } });
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    await waitFor(() => expect(puts()).toHaveLength(1));
    expect(JSON.parse(puts()[0].init!.body as string)).toEqual({ "compression.level": "9" });
  });

  it("400 mesajı formun üstünde görünür", async () => {
    setup({ put: () => new Response(JSON.stringify({ error: "retention.raw_days: 0 ile 3650 arasında olmalı" }), { status: 400 }) });
    fireEvent.change(await screen.findByLabelText(/Ham log saklama süresi/), { target: { value: "99999" } });
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("retention.raw_days: 0 ile 3650 arasında olmalı");
  });

  it("applied istenen değerden farklıysa uygulanıyor rozeti çıkar", async () => {
    setup({ applied: { ...applied, "compression.level": '"1"' } });
    const field = (await screen.findByLabelText(/Sıkıştırma seviyesi/)).closest(".field") as HTMLElement;
    expect(within(field).getByText("uygulanıyor")).toBeInTheDocument();
    const raw = screen.getByLabelText(/Ham mesajı sakla/).closest(".field") as HTMLElement;
    expect(within(raw).queryByText("uygulanıyor")).toBeNull();
  });

  it("profil ve disk sınırı için rozet çıkmaz", async () => {
    setup({ applied: {} });
    await screen.findByLabelText(/Disk üst sınırı/);
    const badges = screen.getAllByText("uygulanıyor");
    const fields = badges.map((b) => b.closest(".field")?.getAttribute("data-key"));
    expect(fields).not.toContain("profile");
    expect(fields).not.toContain("retention.disk_cap_gb");
  });

  it("disk durumu sınırla aynı birimde (ondalık GB) gösterilir", async () => {
    setup({ sys: { disk_total: 100e9, tables: [{ name: "logs", rows: 1, compressed: 1, uncompressed: 5, on_disk: 50e9 }] } });
    const d = await screen.findByTestId("disk-status");
    expect(await within(d).findByText("100,0 GB")).toBeInTheDocument();
    expect(within(d).getByText("50,0 GB")).toBeInTheDocument();
  });

  it("disk sınırını ve kullanım/sınır oranını gösterir", async () => {
    setup({ sys: { disk_cap: 200e9, tables: [{ name: "logs", rows: 1, compressed: 1, uncompressed: 5, on_disk: 50e9 }] } });
    const d = await screen.findByTestId("disk-status");
    expect(await within(d).findByText("Disk sınırı: 200,0 GB")).toBeInTheDocument();
    expect(within(d).getByText("Kullanım / sınır: %25,0")).not.toHaveClass("danger");
  });

  it("disk sınırı 0 ise disk durumunda hesaplanıyor yazar", async () => {
    setup({ sys: { disk_cap: 0 } });
    const d = await screen.findByTestId("disk-status");
    expect(await within(d).findByText("Disk sınırı: hesaplanıyor…")).toBeInTheDocument();
    expect(within(d).queryByText(/Kullanım \/ sınır/)).toBeNull();
  });

  it("kullanım sınırı aşınca oran danger", async () => {
    setup({ sys: { disk_cap: 40e9, tables: [{ name: "logs", rows: 1, compressed: 1, uncompressed: 5, on_disk: 50e9 }] } });
    const d = await screen.findByTestId("disk-status");
    expect(await within(d).findByText("Kullanım / sınır: %125,0")).toHaveClass("danger");
  });

  it("days_left < 7 ise uyarı gösterir", async () => {
    setup({ sys: { days_left: 5 } });
    expect(await screen.findByText(/Bu hızla yaklaşık 5 gün yeter/)).toHaveClass("danger");
  });

  it("days_left >= 7 ise uyarı sınıfı yok", async () => {
    setup();
    expect(await screen.findByText(/Bu hızla yaklaşık 40 gün yeter/)).not.toHaveClass("danger");
  });

  it("kural ekler ve kaydeder", async () => {
    const { puts } = setup();
    fireEvent.click(await screen.findByRole("button", { name: "Kural ekle" }));
    fireEvent.change(screen.getByLabelText("Kural 1 tip"), { target: { value: "traffic" } });
    fireEvent.change(screen.getByLabelText("Kural 1 aksiyon"), { target: { value: "close" } });
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    await waitFor(() => expect(puts()).toHaveLength(1));
    expect(JSON.parse(puts()[0].init!.body as string)).toEqual({ "filters.rules": [{ type: "traffic", subtype: "", action: "close" }] });
  });

  it("toplayıcı sayaçları gösterir ve dropped > 0 ise danger", async () => {
    setup({ sys: { last_1h: { ...ctr, dropped: 3 } } });
    const h = await screen.findByTestId("collector-health");
    expect(within(h).getByText("Filtrelenen")).toBeInTheDocument();
    expect(within(h).getByTestId("dropped-1h")).toHaveClass("danger");
    expect(within(h).getByTestId("dropped-24h")).not.toHaveClass("danger");
  });

  it("sorgu hatasında formdaki düzenlemeler korunur", async () => {
    const { ctl, qc } = setup();
    fireEvent.change(await screen.findByLabelText(/Ham log saklama süresi/), { target: { value: "30" } });
    ctl.failSettings = true;
    await qc.invalidateQueries({ queryKey: ["settings"] });
    expect(await screen.findByText(/Ayarlar yenilenemedi/)).toBeInTheDocument();
    expect(screen.getByLabelText(/Ham log saklama süresi/)).toHaveValue(30);
  });

  it("başarılı yenilemede düzenlemeler korunur", async () => {
    const { qc } = setup();
    fireEvent.change(await screen.findByLabelText(/Ham log saklama süresi/), { target: { value: "30" } });
    await qc.invalidateQueries({ queryKey: ["settings"] });
    expect(screen.getByLabelText(/Ham log saklama süresi/)).toHaveValue(30);
  });

  it("Go'nun HTML kaçışlı applied değeri rozet bırakmaz", async () => {
    const rules = [{ type: "a&b", subtype: "<x>", action: "" }];
    setup({ vals: { "filters.rules": rules }, applied: { ...applied, "filters.rules": '[{"type":"a\\u0026b","subtype":"\\u003cx\\u003e","action":""}]' } });
    const f = (await screen.findByLabelText("Kural 1 tip")).closest(".field") as HTMLElement;
    expect(within(f).queryByText("uygulanıyor")).toBeNull();
  });
});
