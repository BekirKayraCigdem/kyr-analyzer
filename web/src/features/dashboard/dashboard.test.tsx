import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { dev, fail, renderDashboard, stubApi, SUMMARY } from "./testkit";

const toastFn = vi.hoisted(() => {
  const f = vi.fn() as ReturnType<typeof vi.fn> & { error: ReturnType<typeof vi.fn> };
  f.error = vi.fn();
  return f;
});
vi.mock("../../components/ui/toaster", () => ({ toast: toastFn, Toaster: () => null }));

beforeEach(() => {
  toastFn.mockClear();
  toastFn.error.mockClear();
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const tableRows = () => within(screen.getByTestId("devices-table")).getAllByRole("row").slice(1);

describe("KPI", () => {
  it("yüklenirken iskelet, sonra biçimli değerler ve önceki döneme göre delta", async () => {
    stubApi();
    renderDashboard();
    expect(screen.getByTestId("kpis")).toHaveAttribute("role", "status"); // iskelet
    expect(screen.getByTestId("kpis")).toHaveTextContent("Yükleniyor");
    const k = await screen.findByText("16,6 bin").then(() => screen.getByTestId("kpis"));
    expect(within(k).getByText("14,7 bin")).toBeInTheDocument();
    expect(within(k).getByText("Toplam log")).toBeInTheDocument();
    expect(within(k).getByText("Aktif cihaz")).toBeInTheDocument();
    await waitFor(() => expect(k).toHaveTextContent(/1\s*\/\s*3/)); // yalnız A çevrimiçi
    expect(await within(k).findByTestId("kpi-delta")).toHaveTextContent("0%");
  });

  it("log yoksa nedenini söyler", async () => {
    stubApi({ summary: { ...SUMMARY, logs: 0, blocked: 0, threats: 0 } });
    renderDashboard();
    expect(await screen.findByText("Bu aralıkta log yok")).toBeInTheDocument();
  });

  it("hata verirse Tekrar dene ile yeniden ister", async () => {
    let bad = true;
    const { calls } = stubApi({ fail: { summary: () => bad } });
    renderDashboard();
    expect(await screen.findByRole("alert")).toHaveTextContent("Özet alınamadı");
    const k = screen.getByTestId("kpis");
    const before = calls.filter((c) => c.url.startsWith("/api/stats/summary")).length;
    bad = false;
    fireEvent.click(within(k).getByRole("button", { name: "Tekrar dene" }));
    expect(await screen.findByText("16,6 bin")).toBeInTheDocument();
    expect(calls.filter((c) => c.url.startsWith("/api/stats/summary")).length).toBeGreaterThan(before);
  });
});

describe("Ana grafik", () => {
  it("yükleniyor, boş ve hata durumları", async () => {
    let bad = true;
    stubApi({ fail: { series: () => bad } });
    renderDashboard();
    const c = screen.getByTestId("events-chart");
    expect(within(c).getByRole("status")).toBeInTheDocument();
    expect(await within(c).findByRole("alert")).toHaveTextContent("Grafik verisi alınamadı");
    bad = false;
    fireEvent.click(within(c).getByRole("button", { name: "Tekrar dene" }));
    expect(await within(c).findByText("Bu aralıkta olay yok")).toBeInTheDocument();
  });

  it("veri varsa grafik çizilir", async () => {
    stubApi({ series: [{ t: Date.now() - 3600000, key: "accept", logs: 10, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 }, { t: Date.now() - 3600000, key: "deny", logs: 4, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 }] });
    renderDashboard();
    expect(await screen.findByTestId("main-chart")).toBeInTheDocument();
  });

  it("aralık düğmesi URL'yi ve sorguyu günceller", async () => {
    const { calls } = stubApi();
    renderDashboard();
    const grp = screen.getByRole("group", { name: "Grafik aralığı" });
    expect(within(grp).getByRole("button", { name: "24s" })).toHaveAttribute("aria-pressed", "true");
    const span = (u: string) => {
      const p = new URL(u, "http://x").searchParams;
      return Number(p.get("to")) - Number(p.get("from"));
    };
    await waitFor(() => expect(calls.some((c) => c.url.startsWith("/api/stats/timeseries"))).toBe(true));
    expect(span(calls.find((c) => c.url.startsWith("/api/stats/timeseries"))!.url)).toBe(86_400_000);
    fireEvent.click(within(grp).getByRole("button", { name: "7g" }));
    expect(screen.getByTestId("loc").textContent).toContain("chart=7d");
    expect(screen.getByTestId("loc").textContent).toContain("range=24h"); // küresel aralık korunur
    await waitFor(() => expect(calls.some((c) => c.url.startsWith("/api/stats/timeseries") && span(c.url) === 7 * 86_400_000)).toBe(true));
    fireEvent.click(within(grp).getByRole("button", { name: "30g" }));
    await waitFor(() => expect(calls.some((c) => c.url.startsWith("/api/stats/timeseries") && span(c.url) === 30 * 86_400_000)).toBe(true));
    fireEvent.click(within(grp).getByRole("button", { name: "24s" }));
    expect(screen.getByTestId("loc").textContent).not.toContain("chart=");
  });

  it("URL'deki ?chart= başlangıç seçimi olur", async () => {
    stubApi();
    renderDashboard("/?chart=30d");
    expect(within(screen.getByRole("group", { name: "Grafik aralığı" })).getByRole("button", { name: "30g" })).toHaveAttribute("aria-pressed", "true");
  });
});

describe("Uyarı akışı", () => {
  const feed = {
    active: [{ key: "k1", rule: "udp_drop", title: "UDP paket kaybı", state: "firing", at: new Date(Date.now() - 120000).toISOString() }],
    events: [
      { key: "k1", rule: "udp_drop", title: "UDP paket kaybı", state: "firing", at: new Date(Date.now() - 120000).toISOString() },
      { key: "k2", rule: "silent", title: "Cihaz sessiz", state: "resolved", at: new Date(Date.now() - 3600000 * 3).toISOString() },
    ],
  };

  it("id=alerts; etkin uyarılar önce, olaylar göreli zamanla", async () => {
    stubApi({ feed });
    renderDashboard();
    const f = screen.getByTestId("alert-feed");
    expect(f).toHaveAttribute("id", "alerts");
    expect(await within(f).findByText("Etkin uyarılar")).toBeInTheDocument();
    expect(within(f).getAllByText("UDP paket kaybı")).toHaveLength(2);
    expect(within(f).getByText("Etkin")).toBeInTheDocument();
    expect(within(f).getByText("Çözüldü")).toBeInTheDocument();
    expect(within(f).getByText("3 sa önce")).toBeInTheDocument();
  });

  it("boşken Etkin uyarı yok ve yönetici için Ayarlar bağlantısı", async () => {
    stubApi();
    renderDashboard();
    const f = screen.getByTestId("alert-feed");
    expect(within(f).getByRole("status")).toBeInTheDocument();
    expect(await within(f).findByText("Şu an sorun yok")).toBeInTheDocument();
    expect(await within(f).findByRole("link", { name: "Uyarıları yapılandır" })).toHaveAttribute("href", "/settings?range=24h&tab=alerts");
  });

  it("izleyici Ayarlar bağlantısını görmez", async () => {
    stubApi({ role: "izleyici" });
    renderDashboard();
    const f = screen.getByTestId("alert-feed");
    await within(f).findByText("Şu an sorun yok");
    await waitFor(() => expect(fetch).toHaveBeenCalledWith("/api/auth/me", expect.anything()));
    await new Promise((r) => setTimeout(r, 50));
    expect(within(f).queryByRole("link", { name: "Uyarıları yapılandır" })).toBeNull();
  });

  it("hata verirse Tekrar dene", async () => {
    let bad = true;
    stubApi({ fail: { feed: () => bad }, feed });
    renderDashboard();
    const f = screen.getByTestId("alert-feed");
    expect(await within(f).findByRole("alert")).toHaveTextContent("Uyarılar alınamadı");
    bad = false;
    fireEvent.click(within(f).getByRole("button", { name: "Tekrar dene" }));
    expect(await within(f).findByText("Etkin uyarılar")).toBeInTheDocument();
  });
});

describe("Cihaz tablosu", () => {
  it("yüklenirken iskelet; hata ve boş durum", async () => {
    let bad = true;
    stubApi({ fail: { devices: () => bad }, devices: [] });
    renderDashboard();
    const box = screen.getByTestId("devices");
    expect(within(box).getByRole("status")).toBeInTheDocument();
    expect(await within(box).findByRole("alert")).toHaveTextContent("Cihazlar alınamadı");
    bad = false;
    fireEvent.click(within(box).getByRole("button", { name: "Tekrar dene" }));
    expect(await within(box).findByText("Henüz cihaz yok")).toBeInTheDocument();
    expect(await within(box).findByRole("link", { name: "Cihaz ekle" })).toHaveAttribute("href", "/devices");
  });

  it("durum rozetleri, aralıktaki log ve arama", async () => {
    stubApi();
    renderDashboard();
    await screen.findByText("fw-A", { selector: "td" });
    const a = screen.getByText("fw-A", { selector: "td" }).closest("tr")!;
    expect(a).toHaveTextContent("Çevrimiçi");
    expect(screen.getByText("fw-B", { selector: "td" }).closest("tr")).toHaveTextContent("Sessiz");
    expect(screen.getByText("fw-C", { selector: "td" }).closest("tr")).toHaveTextContent("Engelli");
    await waitFor(() => expect(a).toHaveTextContent("900"));
    fireEvent.change(screen.getByRole("searchbox", { name: "Cihaz ara" }), { target: { value: "10.0.0.2" } });
    expect(tableRows()).toHaveLength(1);
    expect(tableRows()[0]).toHaveTextContent("fw-B");
    fireEvent.change(screen.getByRole("searchbox", { name: "Cihaz ara" }), { target: { value: "FW-C" } });
    expect(tableRows()).toHaveLength(1);
  });

  it("durum filtresi ve sonuç yoksa Filtreyi temizle", async () => {
    stubApi();
    renderDashboard();
    await screen.findByText("fw-A", { selector: "td" });
    const grp = screen.getByRole("group", { name: "Durum filtresi" });
    fireEvent.click(within(grp).getByRole("button", { name: "Sessiz" }));
    expect(tableRows()).toHaveLength(1);
    expect(tableRows()[0]).toHaveTextContent("fw-B");
    fireEvent.change(screen.getByRole("searchbox", { name: "Cihaz ara" }), { target: { value: "yok-böyle" } });
    expect(screen.getByText("Eşleşen cihaz yok")).toBeInTheDocument();
    expect(screen.queryByText("Henüz cihaz yok")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Filtreyi temizle" }));
    expect(tableRows()).toHaveLength(3);
    expect(within(grp).getByRole("button", { name: "Tümü" })).toHaveAttribute("aria-pressed", "true");
    expect(screen.getByRole("searchbox", { name: "Cihaz ara" })).toHaveValue("");
  });

  it("Son log sütununa göre sıralar", async () => {
    stubApi({ devices: [dev("A", 5 * 60000), dev("B", 1000), dev("C", 60 * 60000)] });
    renderDashboard();
    await screen.findByText("fw-A", { selector: "td" });
    const order = () => tableRows().map((r) => /fw-([ABC])/.exec(r.textContent!)![1]).join("");
    expect(order()).toBe("ABC");
    const btn = screen.getByRole("button", { name: "Son log sütununa göre sırala" });
    fireEvent.click(btn);
    expect(order()).toBe("BAC"); // en yeni önce
    expect(btn.closest("th")).toHaveAttribute("aria-sort", "descending");
    fireEvent.click(btn);
    expect(order()).toBe("CAB");
    expect(btn.closest("th")).toHaveAttribute("aria-sort", "ascending");
  });

  it("10/25/50 satır ve sayfalama", async () => {
    const many = Array.from({ length: 12 }, (_, i) => dev(String.fromCharCode(65 + i), (i + 1) * 1000));
    stubApi({ devices: many });
    renderDashboard();
    await screen.findByText("fw-A", { selector: "td" });
    expect(tableRows()).toHaveLength(10);
    expect(screen.getByText("Sayfa 1 / 2")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Sonraki sayfa" }));
    expect(tableRows()).toHaveLength(2);
    fireEvent.change(screen.getByLabelText("Sayfa başına satır"), { target: { value: "25" } });
    expect(tableRows()).toHaveLength(12);
  });

  it("satırda ↑/↓ gezinir, Enter çekmeceyi açar, Esc kapatır ve odak satıra döner", async () => {
    stubApi();
    renderDashboard();
    await screen.findByText("fw-A", { selector: "td" });
    const [r1, r2] = tableRows();
    expect(r1).toHaveAttribute("tabindex", "0");
    expect(r2).toHaveAttribute("tabindex", "-1");
    r1.focus();
    fireEvent.keyDown(r1, { key: "ArrowDown" });
    expect(document.activeElement).toBe(r2);
    expect(r2).toHaveAttribute("tabindex", "0");
    fireEvent.keyDown(r2, { key: "ArrowUp" });
    expect(document.activeElement).toBe(r1);
    fireEvent.keyDown(r1, { key: "Enter" });
    const dlg = await screen.findByRole("dialog", { name: "fw-A" });
    expect(within(dlg).getByText("Cihaz ayrıntıları")).toBeInTheDocument();
    expect(within(dlg).getByRole("link", { name: "Logları göster" }).getAttribute("href")).toMatch(/^\/logs\?.*devid=A/);
    expect(await within(dlg).findByText("Son 24 saatte log yok")).toBeInTheDocument();
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() => expect(document.activeElement).toBe(tableRows()[0]));
  });

  it("satır tıklaması da çekmeceyi açar", async () => {
    stubApi();
    renderDashboard();
    fireEvent.click((await screen.findByText("fw-B", { selector: "td" })).closest("tr")!);
    expect(await screen.findByRole("dialog", { name: "fw-B" })).toBeInTheDocument();
  });

  it("satır menüsü tuşu eylem menüsünü açar", async () => {
    stubApi();
    renderDashboard();
    const row = (await screen.findByText("fw-A", { selector: "td" })).closest("tr")!;
    row.focus();
    fireEvent.keyDown(row, { key: "ContextMenu" });
    const menu = await screen.findByRole("menu");
    expect(within(menu).getByRole("menuitem", { name: "Detayları aç" })).toBeInTheDocument();
    expect(within(menu).getByRole("menuitem", { name: "Logları göster" })).toBeInTheDocument();
    expect(within(menu).getByRole("menuitem", { name: "Engelle" })).toBeInTheDocument();
  });
});

describe("Engelleme", () => {
  const openBlock = async (name: string, item: string) => {
    const row = (await screen.findByText(name, { selector: "td" })).closest("tr")!;
    fireEvent.pointerDown(within(row).getByRole("button", { name: `${name} için işlemler` }), { button: 0, ctrlKey: false });
    fireEvent.click(await screen.findByRole("menuitem", { name: item }));
    return row;
  };

  it("başarı: onay penceresi adı ve sonucu söyler, satır anında güncellenir, Geri al ile döner", async () => {
    const { calls, devices } = stubApi();
    renderDashboard();
    const row = await openBlock("fw-A", "Engelle");
    const dlg = await screen.findByRole("dialog", { name: "fw-A engellensin mi?" });
    expect(dlg).toHaveTextContent("fw-A engellenecek. Bu cihazdan gelen loglar artık kabul edilmeyecek.");
    fireEvent.click(within(dlg).getByRole("button", { name: "Cihazı engelle" }));
    await waitFor(() => expect(row).toHaveTextContent("Engelli")); // iyimser güncelleme
    await waitFor(() => expect(calls.filter((c) => c.method === "PATCH")).toHaveLength(1));
    expect(calls.find((c) => c.method === "PATCH")).toMatchObject({ url: "/api/devices/A", body: { status: "blocked" } });
    await waitFor(() => expect(toastFn).toHaveBeenCalledWith("fw-A engellendi", expect.objectContaining({ duration: 5000, action: expect.objectContaining({ label: "Geri al" }) })));
    expect(devices[0].status).toBe("blocked");
    // Geri al: ters PATCH
    toastFn.mock.calls[0][1].action.onClick();
    await waitFor(() => expect(calls.filter((c) => c.method === "PATCH")).toHaveLength(2));
    expect(calls.filter((c) => c.method === "PATCH")[1]).toMatchObject({ url: "/api/devices/A", body: { status: "active" } });
    await waitFor(() => expect(row).not.toHaveTextContent("Engelli"));
    expect(toastFn).toHaveBeenCalledWith("İşlem geri alındı", expect.anything());
  });

  it("hata: satır eski haline döner ve hata bildirimi çıkar", async () => {
    const { devices } = stubApi({ patch: () => fail("izin yok") });
    renderDashboard();
    const row = await openBlock("fw-A", "Engelle");
    fireEvent.click(within(await screen.findByRole("dialog", { name: "fw-A engellensin mi?" })).getByRole("button", { name: "Cihazı engelle" }));
    await waitFor(() => expect(toastFn.error).toHaveBeenCalled());
    expect(toastFn.error.mock.calls[0][0]).toMatch(/^İşlem başarısız:/);
    await waitFor(() => expect(row).not.toHaveTextContent("Engelli"));
    expect(row).toHaveTextContent("Çevrimiçi");
    expect(devices[0].status).toBe("active");
    expect(toastFn).not.toHaveBeenCalled();
  });

  it("engelli cihaz için Engeli kaldır", async () => {
    const { calls } = stubApi();
    renderDashboard();
    const row = await openBlock("fw-C", "Engeli kaldır");
    const dlg = await screen.findByRole("dialog", { name: "fw-C için engel kaldırılsın mı?" });
    fireEvent.click(within(dlg).getByRole("button", { name: "Engeli kaldır" }));
    await waitFor(() => expect(calls.find((c) => c.method === "PATCH")?.body).toEqual({ status: "active" }));
    await waitFor(() => expect(row).not.toHaveTextContent("Engelli"));
  });

  it("toplu engelleme seçili satırlara uygulanır", async () => {
    const { calls } = stubApi({ devices: [dev("A", 1000), dev("B", 2000), dev("C", 3000, { status: "blocked" })] });
    renderDashboard();
    await screen.findByText("fw-A", { selector: "td" });
    fireEvent.click(screen.getByLabelText("fw-A satırını seç"));
    fireEvent.click(screen.getByLabelText("fw-B satırını seç"));
    expect(screen.getByText("2 seçili")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Engelle" }));
    const dlg = await screen.findByRole("dialog", { name: "2 cihaz engellensin mi?" });
    fireEvent.click(within(dlg).getByRole("button", { name: "Cihazları engelle" }));
    await waitFor(() => expect(calls.filter((c) => c.method === "PATCH")).toHaveLength(2));
    expect(calls.filter((c) => c.method === "PATCH").map((c) => c.url).sort()).toEqual(["/api/devices/A", "/api/devices/B"]);
    await waitFor(() => expect(toastFn).toHaveBeenCalledWith("2 cihaz engellendi", expect.anything()));
  });

  it("izleyici engelleme eylemi görmez (menü, onay kutusu, çekmece)", async () => {
    stubApi({ role: "izleyici" });
    renderDashboard();
    const row = (await screen.findByText("fw-A", { selector: "td" })).closest("tr")!;
    await waitFor(() => expect(fetch).toHaveBeenCalledWith("/api/auth/me", expect.anything()));
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByLabelText("fw-A satırını seç")).toBeNull();
    fireEvent.pointerDown(within(row).getByRole("button", { name: "fw-A için işlemler" }), { button: 0, ctrlKey: false });
    const menu = await screen.findByRole("menu");
    expect(within(menu).getByRole("menuitem", { name: "Detayları aç" })).toBeInTheDocument();
    expect(within(menu).queryByRole("menuitem", { name: "Engelle" })).toBeNull();
    fireEvent.click(within(menu).getByRole("menuitem", { name: "Detayları aç" }));
    const dlg = await screen.findByRole("dialog", { name: "fw-A" });
    expect(within(dlg).queryByRole("button", { name: "Engelle" })).toBeNull();
  });

  it("yönetici çekmeceden de engelleyebilir (pozitif kontrol)", async () => {
    stubApi();
    renderDashboard();
    fireEvent.click((await screen.findByText("fw-A", { selector: "td" })).closest("tr")!);
    const dlg = await screen.findByRole("dialog", { name: "fw-A" });
    await waitFor(() => expect(within(dlg).getByRole("button", { name: "Engelle" })).toBeInTheDocument());
  });
});

describe("Sayfa", () => {
  it("sayfa düzeyinde yatay kaydırma yok: sütun ve KPI sınıfları duyarlı", async () => {
    stubApi();
    renderDashboard();
    await screen.findByText("fw-A", { selector: "td" });
    expect(screen.getByTestId("kpis").className).toMatch(/grid-cols-2/);
    expect(screen.getByTestId("kpis").className).toMatch(/min-\[900px\]:grid-cols-4/);
    const th = screen.getByRole("columnheader", { name: /Devid/ });
    expect(th.className).toMatch(/hidden/);
    expect(th.className).toMatch(/min-\[900px\]:table-cell/);
    expect(screen.getByTestId("devices-table").parentElement!.className).toMatch(/overflow-x-auto/);
  });
});

describe("Son inceleme düzeltmeleri", () => {
  const seriesPt = (key: string, logs: number) => ({ t: Date.now() - 3600000, key, logs, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 });

  it("engellenen eylem kümesi KPI ile aynı: block, reset ve reject engellenmiş sayılır", async () => {
    const { toRows } = await import("./MainChart");
    const t0 = 3600000;
    const rows = toRows([
      { t: t0, key: "accept", logs: 10, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 },
      { t: t0, key: "reset", logs: 3, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 },
      { t: t0, key: "reject", logs: 2, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 },
      { t: t0, key: "block", logs: 7, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 },
    ]);
    expect(rows).toEqual([{ t: t0, allowed: 10, blocked: 12, threat: 0 }]);
  });

  it("tehdit serisi group=type ile istenir, göstergede ve satırlarda yer alır", async () => {
    const { toRows } = await import("./MainChart");
    const t0 = 3600000;
    const pts = [{ t: t0, key: "accept", logs: 4, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 }];
    const thr = [{ t: t0, key: "utm", logs: 6, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 }, { t: t0, key: "traffic", logs: 99, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 }];
    expect(toRows(pts, undefined, thr)).toEqual([{ t: t0, allowed: 4, blocked: 0, threat: 6 }]);
    const { calls } = stubApi({ series: [seriesPt("accept", 4)], seriesType: [seriesPt("utm", 6)] });
    renderDashboard();
    const c = screen.getByTestId("events-chart");
    expect(await within(c).findByTestId("main-chart")).toBeInTheDocument();
    const typeCall = calls.find((x) => x.url.startsWith("/api/stats/timeseries") && x.url.includes("group=type"));
    expect(typeCall).toBeTruthy();
    expect(within(c).getByText("Saldırı")).toBeInTheDocument();
  });

  it("tehdit sorgusu hata verirse grafik hata durumunu gösterir", async () => {
    stubApi({ series: [seriesPt("accept", 4)], fail: { seriesType: () => true } });
    renderDashboard();
    expect(await within(screen.getByTestId("events-chart")).findByRole("alert")).toHaveTextContent("Grafik verisi alınamadı");
  });

  const openRowBlock = async (name: string) => {
    const row = (await screen.findByText(name, { selector: "td" })).closest("tr")!;
    fireEvent.pointerDown(within(row).getByRole("button", { name: `${name} için işlemler` }), { button: 0, ctrlKey: false });
    fireEvent.click(await screen.findByRole("menuitem", { name: "Engelle" }));
    return row;
  };

  it("satır menüsü → onay penceresi → Esc: odak satıra döner, PATCH gitmez", async () => {
    const { calls } = stubApi();
    renderDashboard();
    const row = await openRowBlock("fw-A");
    await screen.findByRole("dialog", { name: /fw-A/ });
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() => expect(document.activeElement).toBe(row));
    expect(calls.filter((c) => c.method === "PATCH")).toHaveLength(0);
  });

  it("onay sonrası da odak satıra döner", async () => {
    stubApi();
    renderDashboard();
    const row = await openRowBlock("fw-A");
    const dlg = await screen.findByRole("dialog", { name: /fw-A/ });
    fireEvent.click(within(dlg).getByRole("button", { name: "Cihazı engelle" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() => expect(document.activeElement).toBe(row));
  });

  it("toplu engellemede İptal seçimi korur ve odak arama kutusuna döner; onayda seçim temizlenir", async () => {
    stubApi({ devices: [dev("A", 1000), dev("B", 2000), dev("C", 3000)] });
    renderDashboard();
    await screen.findByText("fw-A", { selector: "td" });
    fireEvent.click(screen.getByLabelText("fw-A satırını seç"));
    fireEvent.click(screen.getByLabelText("fw-B satırını seç"));
    fireEvent.click(screen.getByRole("button", { name: "Engelle" }));
    let dlg = await screen.findByRole("dialog");
    fireEvent.click(within(dlg).getByRole("button", { name: "İptal" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(screen.getByText("2 seçili")).toBeInTheDocument();
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole("searchbox", { name: "Cihaz ara" })));
    fireEvent.click(screen.getByRole("button", { name: "Engelle" }));
    dlg = await screen.findByRole("dialog");
    fireEvent.click(within(dlg).getByRole("button", { name: "Cihazları engelle" }));
    await waitFor(() => expect(screen.queryByText("2 seçili")).toBeNull());
  });

  it("sıralama/sayfalama odaktaki satırı sayfadan çıkarsa ilk satır Tab durağı olur", async () => {
    const many = Array.from({ length: 12 }, (_, i) => dev(String.fromCharCode(65 + i), (i + 1) * 1000));
    stubApi({ devices: many });
    renderDashboard();
    await screen.findByText("fw-A", { selector: "td" });
    const [r1, r2] = tableRows();
    r1.focus();
    fireEvent.keyDown(r1, { key: "ArrowDown" });
    expect(r2).toHaveAttribute("tabindex", "0");
    fireEvent.click(screen.getByRole("button", { name: "Sonraki sayfa" }));
    const page2 = tableRows();
    expect(page2).toHaveLength(2);
    expect(page2[0]).toHaveAttribute("tabindex", "0");
    expect(page2[1]).toHaveAttribute("tabindex", "-1");
  });
});
