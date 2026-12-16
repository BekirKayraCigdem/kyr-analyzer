import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { SettingsPage } from "./SettingsPage";

const defs = [
  { key: "retention.raw_days", module: "retention", label: "Ham log saklama süresi", help: "0 sınırsız.", kind: "int", default: 0, advanced: false, enum: [], min: 0, max: 3650, unit: "gün" },
  { key: "retention.disk_cap_gb", module: "retention", label: "Disk üst sınırı", help: "", kind: "int", default: 0, advanced: false, enum: [], min: 0, max: null, unit: "GB" },
  { key: "profile", module: "profile", label: "Profil", help: "", kind: "enum", default: "balanced", advanced: false, enum: [{ value: "long", label: "Uzun saklama" }, { value: "balanced", label: "Dengeli" }, { value: "detailed", label: "Ayrıntılı" }], min: null, max: null, unit: "" },
  { key: "compression.level", module: "compression", label: "Sıkıştırma seviyesi", help: "Yeni gelen verilere uygulanır; eski veriler birleştirmelerle zamanla geçer.", kind: "enum", default: "3", advanced: true, enum: [{ value: "1", label: "Hızlı" }, { value: "3", label: "Dengeli" }, { value: "9", label: "Maksimum" }], min: null, max: null, unit: "" },
  { key: "ingest.store_raw", module: "ingest", label: "Ham mesajı sakla", help: "Kapatılırsa yeni loglarda ham mesaj saklanmaz.", kind: "bool", default: true, advanced: true, enum: [], min: null, max: null, unit: "" },
  { key: "retention.minute_days", module: "retention", label: "Dakika özeti saklama süresi", help: "", kind: "int", default: 90, advanced: true, enum: [], min: 1, max: 365, unit: "gün" },
  { key: "retention.hour_days", module: "retention", label: "Saat özeti saklama süresi", help: "", kind: "int", default: 730, advanced: true, enum: [], min: 30, max: 3650, unit: "gün" },
  { key: "filters.rules", module: "filters", label: "Filtre kuralları", help: "", kind: "rules", default: [], advanced: true, enum: [], min: null, max: null, unit: "" },
  { key: "geoip.auto_update", module: "geoip", label: "IP veritabanını otomatik güncelle", help: "Kapalıyken yalnızca elle yükleme yapılır.", kind: "bool", default: true, advanced: false, enum: [], min: null, max: null, unit: "" },
  { key: "devices.accept_mode", module: "devices", label: "Cihaz kabul modu", help: "", kind: "enum", default: "auto", advanced: false, enum: [{ value: "auto", label: "Herkesi kabul et" }, { value: "registered", label: "Yalnız kayıtlı cihazlar" }], min: null, max: null, unit: "" },
];
const presets = {
  long: { "compression.level": "9", "ingest.store_raw": false },
  balanced: { "compression.level": "3", "ingest.store_raw": true },
};
const values = { "devices.accept_mode": "auto", "retention.raw_days": 0, "retention.disk_cap_gb": 0, profile: "balanced", "compression.level": "3", "ingest.store_raw": true, "retention.minute_days": 90, "retention.hour_days": 730, "filters.rules": [] };
const applied: Record<string, string> = { "retention.raw_days": "0", "compression.level": '"3"', "ingest.store_raw": "true", "retention.minute_days": "90", "retention.hour_days": "730", "filters.rules": "[]" };
const ctr = { received: 10, parsed: 9, parse_errors: 1, truncated: 0, written: 9, spooled: 2, spool_replayed: 0, dropped: 0, udp_kernel_drops: 0 };
const system = (o: object = {}) => ({
  disk_total: 1e12, disk_free: 5e11, disk_cap: 3e11, tables: [{ name: "logs", rows: 1, compressed: 1000, uncompressed: 5000, on_disk: 1000 }],
  ratio: 5, oldest_log: 1_765_289_109_000, daily_growth: 1e9, days_left: 40, collector_last: 0, collector_alive: true,
  last_1h: ctr, last_24h: { ...ctr, dropped: 0 }, filtered_1h: 7, filtered_24h: 70, rejected_1h: 5, rejected_24h: 50, ...o,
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
      <MemoryRouter>
        <SettingsPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return { ctl, qc, puts: () => calls.filter((c) => c.init?.method === "PUT") };
}
afterEach(() => vi.unstubAllGlobals());

const big = { tables: [{ name: "logs", rows: 1, compressed: 1, uncompressed: 5, on_disk: 50e9 }] };

async function change(label: RegExp, v: string | boolean) {
  const el = await screen.findByLabelText(label);
  if (typeof v === "boolean") fireEvent.click(el);
  else fireEvent.change(el, { target: { value: v } });
}

describe("Veri silen ayarlar onay ister", () => {
  const cases: { name: string; label: RegExp; v: string | boolean; msg: string; body: object; vals?: object }[] = [
    { name: "disk sınırı kullanımın altında", label: /Disk üst sınırı/, v: "5", body: { "retention.disk_cap_gb": 5 },
      msg: "Disk sınırı mevcut kullanımın altında: en eski günler ~5 dk içinde silinir." },
    { name: "raw_days 0'dan N'e", label: /Ham log saklama süresi/, v: "30", body: { "retention.raw_days": 30 }, msg: "30 günden eski ham loglar silinir." },
    { name: "raw_days küçültülür", label: /Ham log saklama süresi/, v: "30", body: { "retention.raw_days": 30 }, vals: { "retention.raw_days": 60 },
      msg: "30 günden eski ham loglar silinir." },
    { name: "minute_days küçültülür", label: /Dakika özeti/, v: "30", body: { "retention.minute_days": 30 }, msg: "30 günden eski dakika özetleri silinir." },
    { name: "hour_days küçültülür", label: /Saat özeti/, v: "365", body: { "retention.hour_days": 365 }, msg: "365 günden eski saat özetleri silinir." },
    { name: "ham mesaj kapatılır", label: /Ham mesajı sakla/, v: false, body: { "ingest.store_raw": false }, msg: "Yeni loglarda ham mesaj saklanmaz." },
  ];
  for (const c of cases) {
    it(c.name, async () => {
      const { puts } = setup({ sys: big, vals: c.vals });
      await screen.findByText(/Disk sınırı:/);
      await change(c.label, c.v);
      fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
      const box = await screen.findByTestId("confirm-box");
      expect(within(box).getByText(c.msg)).toBeInTheDocument();
      expect(puts()).toHaveLength(0);
      fireEvent.click(within(box).getByRole("button", { name: "Onayla ve kaydet" }));
      await waitFor(() => expect(puts()).toHaveLength(1));
      expect(JSON.parse(puts()[0].init!.body as string)).toEqual(c.body);
      expect(screen.queryByTestId("confirm-box")).toBeNull();
    });
  }

  it("Vazgeç hiçbir şey göndermez", async () => {
    const { puts } = setup({ sys: big });
    await screen.findByText(/Disk sınırı:/);
    await change(/Ham log saklama süresi/, "30");
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    fireEvent.click(await screen.findByRole("button", { name: "Vazgeç" }));
    expect(screen.queryByTestId("confirm-box")).toBeNull();
    expect(puts()).toHaveLength(0);
  });

  it("birden çok sonuç birlikte listelenir", async () => {
    setup({ sys: big });
    await screen.findByText(/Disk sınırı:/);
    await change(/Ham log saklama süresi/, "7");
    await change(/Ham mesajı sakla/, false);
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    const box = await screen.findByTestId("confirm-box");
    expect(within(box).getAllByRole("listitem")).toHaveLength(2);
  });

  it("zararsız değişiklikler doğrudan kaydedilir", async () => {
    const { puts } = setup({ sys: big, vals: { "retention.raw_days": 30 } });
    await screen.findByText(/Disk sınırı:/);
    await change(/Disk üst sınırı/, "100"); // kullanımın üstünde
    await change(/Ham log saklama süresi/, "60"); // büyütme
    await change(/Dakika özeti/, "120");
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    await waitFor(() => expect(puts()).toHaveLength(1));
    expect(screen.queryByTestId("confirm-box")).toBeNull();
  });

  it("raw_days 0 (sınırsız) yapmak onay istemez", async () => {
    const { puts } = setup({ sys: big, vals: { "retention.raw_days": 30 } });
    await change(/Ham log saklama süresi/, "0");
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    await waitFor(() => expect(puts()).toHaveLength(1));
  });
});

describe("Satır içi doğrulama", () => {
  it("min/max dışı değer: blur'da alan altında hata, aria-invalid + aria-describedby; düzeltince kalkar", async () => {
    const { puts } = setup({ sys: big });
    await change(/Ham log saklama süresi/, "9999");
    const input = screen.getByLabelText(/Ham log saklama süresi/);
    fireEvent.blur(input);
    const err = await screen.findByText("Ham log saklama süresi: en çok 3650 olmalı");
    expect(err).toHaveAttribute("role", "alert");
    expect(input).toHaveAttribute("aria-invalid", "true");
    expect(input.getAttribute("aria-describedby")).toBe(err.id);
    await change(/Ham log saklama süresi/, "30");
    expect(screen.queryByText(/en çok 3650/)).toBeNull();
    expect(input).not.toHaveAttribute("aria-invalid");
    expect(puts()).toHaveLength(0);
  });

  it("kayıtta geçersiz alanlar PUT göndermez, ilk geçersiz alana odaklanılır", async () => {
    const { puts } = setup({ sys: big });
    await screen.findByText(/Disk sınırı:/);
    await change(/Ham log saklama süresi/, "-1");
    await change(/Disk üst sınırı/, "-3");
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    expect(await screen.findByText("Disk üst sınırı: en az 1 olmalı")).toBeInTheDocument();
    expect(screen.getByText("Ham log saklama süresi: en az 0 olmalı")).toBeInTheDocument();
    expect(screen.getByLabelText(/Ham log saklama süresi/)).toHaveFocus();
    expect(puts()).toHaveLength(0);
  });
});

describe("Ayarlar", () => {
  it("şemadan int, bool ve enum alanlarını çizer; gelişmiş bölüm katlıdır", async () => {
    setup();
    expect(await screen.findByLabelText(/Ham log saklama süresi/)).toHaveAttribute("type", "number");
    expect(screen.getAllByText("gün").length).toBeGreaterThan(0);
    expect(screen.getByRole("switch", { name: /Ham mesajı sakla/ })).toBeInTheDocument();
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

  it("ham mesajı kapatan profil, uyarıyı profil düğmelerinin yanında gösterir", async () => {
    setup();
    fireEvent.click(await screen.findByRole("button", { name: "Uzun saklama" }));
    const prof = screen.getByRole("button", { name: "Uzun saklama" }).closest(".field") as HTMLElement;
    expect(within(prof).getByText("Bu profil ham mesaj saklamayı kapatır: yeni loglarda ham mesaj saklanmaz.")).toHaveClass("field-warn");
    fireEvent.click(screen.getByRole("button", { name: "Dengeli" }));
    expect(within(prof).queryByText(/ham mesaj saklamayı kapatır/)).toBeNull();
  });

  it("Kaydet yalnız değişen anahtarı gönderir", async () => {
    const { puts } = setup();
    fireEvent.change(await screen.findByLabelText(/Ham log saklama süresi/), { target: { value: "30" } });
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    fireEvent.click(screen.getByRole("button", { name: "Onayla ve kaydet" }));
    expect(await screen.findByText("Kaydedildi, uygulanıyor…")).toBeInTheDocument();
    expect(puts()).toHaveLength(1);
    expect(JSON.parse(puts()[0].init!.body as string)).toEqual({ "retention.raw_days": 30 });
    expect((puts()[0].init!.headers as Record<string, string>)["Content-Type"]).toBe("application/json");
  });

  it("sıkıştırma seviyesi metin olarak gönderilir (zararsız değişiklik onaysız kaydedilir)", async () => {
    const { puts } = setup();
    fireEvent.change(await screen.findByLabelText(/Sıkıştırma seviyesi/), { target: { value: "9" } });
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    expect(screen.queryByRole("button", { name: "Onayla ve kaydet" })).toBeNull();
    await waitFor(() => expect(puts()).toHaveLength(1));
    expect(JSON.parse(puts()[0].init!.body as string)).toEqual({ "compression.level": "9" });
  });

  it("400 mesajı formun üstünde görünür", async () => {
    setup({ put: () => new Response(JSON.stringify({ error: "retention.raw_days: 0 ile 3650 arasında olmalı" }), { status: 400 }) });
    fireEvent.change(await screen.findByLabelText(/Ham log saklama süresi/), { target: { value: "30" } });
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    fireEvent.click(await screen.findByRole("button", { name: "Onayla ve kaydet" }));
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

  it("reddedilen sayacını gösterir", async () => {
    setup();
    const h = await screen.findByTestId("collector-health");
    expect(within(h).getByText("Reddedilen")).toBeInTheDocument();
    expect(within(h).getByTestId("rejected-1h")).toHaveTextContent("5");
    expect(within(h).getByTestId("rejected-24h")).toHaveTextContent("50");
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

describe("Kabul modu genel formda değiştirilmez", () => {
  it("devices.accept_mode alanı çizilmez, Cihazlar sayfasına yönlendirir", async () => {
    setup();
    await screen.findByLabelText(/Ham log saklama süresi/);
    expect(screen.queryByLabelText(/Cihaz kabul modu/)).toBeNull();
    const link = screen.getByRole("link", { name: "Cihazlar" });
    expect(link).toHaveAttribute("href", "/devices");
    expect(link.closest("p")).toHaveTextContent("Cihaz kabul modu Cihazlar sayfasından değiştirilir");
  });
});

describe("IP veritabanı bölümü", () => {
  const set = (version: string, rows = 0, size = 0) => ({ version, loaded_at: version ? "2026-12-01T10:00:00Z" : null, rows, size });
  const status = (o: object = {}) => ({
    sets: { country: set("2026-12", 250000, 5e6), asn: set(""), city: set("2026-11", 100, 1024) },
    last_check: "2026-12-10T08:00:00Z", last_error: "", running: false, auto_update: true, ...o,
  });
  function geoSetup(o: { role?: string; statuses?: object[]; update?: () => Response; upload?: (f: File) => Response } = {}) {
    const seq = [...(o.statuses ?? [status()])];
    const calls: { url: string; init?: RequestInit }[] = [];
    vi.stubGlobal("fetch", vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ url, init });
      if (url === "/api/auth/me") return ok({ username: "k", role: o.role ?? "yonetici" });
      if (url === "/api/geoip/update") return o.update ? o.update() : new Response(JSON.stringify({ data: { started: true } }), { status: 202 });
      if (url === "/api/geoip/upload") return o.upload ? o.upload((init!.body as FormData).get("file") as File) : ok(status());
      if (url === "/api/geoip") return ok(seq.length > 1 ? seq.shift() : seq[0]);
      if (url === "/api/settings/schema") return ok({ defs, presets });
      if (url === "/api/settings") return ok({ values, applied });
      if (url.startsWith("/api/system")) return ok(system());
      return ok([]);
    }));
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(<QueryClientProvider client={qc}><MemoryRouter><SettingsPage /></MemoryRouter></QueryClientProvider>);
    return { calls };
  }

  it("geoip section shows versions and error", async () => {
    geoSetup({ statuses: [status({ last_error: "indirme başarısız" })] });
    expect(await screen.findByRole("heading", { name: "IP veritabanı (DB-IP Lite)" })).toBeTruthy();
    const country = (await screen.findByText("Ülke")).closest("tr")!;
    expect(within(country).getByText("2026-12")).toBeTruthy();
    const asn = screen.getByText("Kurum (ASN)").closest("tr")!;
    expect(within(asn).getByText("Yüklenmedi")).toBeTruthy();
    expect(screen.getByText("Şehir")).toBeTruthy();
    expect(screen.getByText(/Son denetim/)).toBeTruthy();
    expect(screen.getByText(/indirme başarısız/).className).toMatch(/form-error/);
    const link = screen.getByText("IP verisi: DB-IP.com").closest("a")!;
    expect(link.getAttribute("href")).toBe("https://db-ip.com");
    expect(link.getAttribute("rel")).toBe("noopener noreferrer");
    expect(link.getAttribute("target")).toBe("_blank");
    expect(await screen.findByLabelText(/IP veritabanını otomatik güncelle/)).toBeTruthy();
  });

  it("upload shows 413 error with file name", async () => {
    geoSetup({ upload: () => new Response(JSON.stringify({ error: "Dosya çok büyük (en fazla 300 MiB)" }), { status: 413 }) });
    const input = (await screen.findByLabelText("Dosya yükle")) as HTMLInputElement;
    fireEvent.change(input, { target: { files: [new File(["x"], "dbip-city-lite-2026-12.mmdb")] } });
    expect(await screen.findByText(/dbip-city-lite-2026-12\.mmdb.*Dosya çok büyük/)).toBeTruthy();
  });

  it("update now polls until not running", async () => {
    const { calls } = geoSetup({ statuses: [status(), status({ running: true }), status({ running: true }), status({ running: false })] });
    const btn = await screen.findByRole("button", { name: "Şimdi güncelle" });
    fireEvent.click(btn);
    const busy = await screen.findByRole("button", { name: "Güncelleniyor…" });
    expect((busy as HTMLButtonElement).disabled).toBe(true);
    expect(calls.some((c) => c.url === "/api/geoip/update" && c.init?.method === "POST")).toBe(true);
    await waitFor(() => expect((screen.getByRole("button", { name: "Şimdi güncelle" }) as HTMLButtonElement).disabled).toBe(false), { timeout: 12000 });
  }, 15000);

  it("update now shows 409 message", async () => {
    geoSetup({ update: () => new Response(JSON.stringify({ error: "Güncelleme zaten sürüyor" }), { status: 409 }) });
    fireEvent.click(await screen.findByRole("button", { name: "Şimdi güncelle" }));
    expect(await screen.findByText("Güncelleme zaten sürüyor")).toBeTruthy();
  });

  it("upload sends multipart and shows result", async () => {
    const { calls } = geoSetup({
      upload: (f) => f.name.startsWith("bad")
        ? new Response(JSON.stringify({ error: "Dosya adı tanınmadı" }), { status: 400 })
        : ok(status()),
    });
    const input = (await screen.findByLabelText("Dosya yükle")) as HTMLInputElement;
    expect(input.multiple).toBe(true);
    expect(input.accept).toBe(".csv,.gz,.mmdb");
    const a = new File(["x"], "dbip-country-lite-2026-12.csv.gz");
    const b = new File(["y"], "bad.csv");
    fireEvent.change(input, { target: { files: [a, b] } });
    expect(await screen.findByText(/dbip-country-lite-2026-12\.csv\.gz/)).toBeTruthy();
    expect(await screen.findByText(/bad\.csv.*Dosya adı tanınmadı/)).toBeTruthy();
    const ups = calls.filter((c) => c.url === "/api/geoip/upload");
    expect(ups).toHaveLength(2);
    expect(ups[0].init?.body).toBeInstanceOf(FormData);
    expect((ups[0].init?.headers as Record<string, string> | undefined)?.["Content-Type"]).toBeUndefined();
  });

  it("viewer does not see section", async () => {
    const { calls } = geoSetup({ role: "izleyici" });
    await screen.findByTestId("settings-form");
    expect(screen.queryByText("IP veritabanı (DB-IP Lite)")).toBeNull();
    expect(calls.some((c) => c.url === "/api/geoip")).toBe(false);
  });
});
