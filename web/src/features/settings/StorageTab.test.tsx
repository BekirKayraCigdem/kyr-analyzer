import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { I18nProvider } from "../../i18n";
import { setFormatLang } from "../../lib/format";
import { StorageTab } from "./StorageTab";

const toastFn = vi.hoisted(() => {
  const f = Object.assign(vi.fn(), { error: vi.fn(), success: vi.fn() });
  return f;
});
vi.mock("../../components/ui/toaster", () => ({ toast: toastFn, Toaster: () => null }));

const ok = (data: unknown, status = 200) => new Response(JSON.stringify({ data }), { status });
const err = (status: number, msg: string) => new Response(JSON.stringify({ error: msg }), { status });

const storage = (over: Record<string, unknown> = {}) => ({
  groups: [
    { key: "logs", bytes: 6e9 }, { key: "rollups", bytes: 1e9 }, { key: "geo", bytes: 5e8 },
    { key: "archive", bytes: 2e9 }, { key: "system", bytes: 3e8 }, { key: "other", bytes: 1e8 },
  ],
  logs: { rows: 1_000_000, compressed: 1e9, uncompressed: 21e9, ratio: 21, bytes_per_log: 120, oldest: "2026-12-01T00:00:00Z", newest: "2026-12-16T00:00:00Z" },
  rate: { days: 7, logs_per_day: 250_000, bytes_per_day: 3e7 },
  disk: { free: 1e11, total: 2e11, cap: 0 },
  estimate: { raw_days_fit: 120, logs_fit: 3e7, archive_bytes_per_day: 5e5 },
  archive_failures_24h: 0,
  ...over,
});
const archives = [
  { id: "20261208", day: "2026-12-08", bytes: 49461, created_at: "2026-12-16T12:58:47.123Z", restored: false, keep_until: null },
  { id: "20261207", day: "2026-12-07", bytes: 1000, created_at: "2026-12-16T12:00:00Z", restored: true, keep_until: "2026-12-23T12:58:50Z" },
];

type Calls = { url: string; method: string; body?: string }[];
function setup(opts: { role?: string; storage?: unknown; archives?: unknown; storageStatus?: number; archivesStatus?: number; onPost?: (url: string) => Response | Promise<Response> | undefined; onDelete?: () => Response } = {}) {
  const calls: Calls = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      calls.push({ url, method, body: init?.body as string | undefined });
      if (url === "/api/auth/me") return ok({ username: "a", role: opts.role ?? "yonetici" });
      if (url === "/api/storage") return opts.storageStatus ? err(opts.storageStatus, "iç hata") : ok(opts.storage ?? storage());
      if (url === "/api/archives" && method === "GET") return opts.archivesStatus ? err(opts.archivesStatus, "iç hata") : ok(opts.archives ?? archives);
      if (method === "POST") return opts.onPost?.(url) ?? new Response(JSON.stringify({ data: { id: "x", keep_until: "2026-12-23T12:58:50Z" } }), { status: 202 });
      if (method === "DELETE") return opts.onDelete?.() ?? new Response(JSON.stringify({ data: { pending: false, job: "j1" } }), { status: 202 });
      return err(404, "yok");
    }),
  );
  const onOpen = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <I18nProvider>
        <MemoryRouter>
          <StorageTab onOpenRetention={onOpen} />
        </MemoryRouter>
      </I18nProvider>
    </QueryClientProvider>,
  );
  return { calls, onOpen };
}

beforeEach(() => {
  localStorage.setItem("kyr.lang", "tr");
  toastFn.mockClear();
  toastFn.error.mockClear();
  toastFn.success.mockClear();
});
afterEach(() => {
  cleanup();
  localStorage.clear();
  setFormatLang("tr");
  vi.unstubAllGlobals();
});

const row = (day: string) => document.querySelector(`[data-archive="${day}"]`) as HTMLElement;

describe("StorageTab arşivleme uyarısı", () => {
  it("archive_failures_24h > 0 ise uyarı bandı sayıyla görünür", async () => {
    setup({ storage: storage({ archive_failures_24h: 3 }) });
    const b = await screen.findByTestId("archive-failures");
    expect(b).toHaveAttribute("role", "alert");
    expect(b.textContent).toContain("Son 24 saatte arşivleme 3 kez başarısız oldu.");
  });

  it("0 ise ve alan yoksa (eski sunucu) bant yok", async () => {
    setup();
    await screen.findByTestId("storage-summary");
    expect(screen.queryByTestId("archive-failures")).toBeNull();
    cleanup();
    const s = storage() as Record<string, unknown>;
    delete s.archive_failures_24h;
    setup({ storage: s });
    await screen.findByTestId("storage-summary");
    expect(screen.queryByTestId("archive-failures")).toBeNull();
  });
});

describe("StorageTab istatistikleri", () => {
  it("yükleniyor, sonra özet cümlesi, kartlar ve disk dökümü gösterilir", async () => {
    setup();
    expect(screen.getAllByRole("status").length).toBeGreaterThan(0);
    const sum = await screen.findByTestId("storage-summary");
    expect(sum.textContent).toMatch(/Ortalama günde .* log geliyor ve .* yer kaplıyor; mevcut sınırla yaklaşık 120 gün ham log saklanabilir\./);
    expect(screen.getByText("21×")).toBeInTheDocument();
    expect(screen.getByText("≈ 120 gün")).toBeInTheDocument();
    const usage = await screen.findByTestId("storage-usage");
    for (const l of ["Ham loglar", "Özetler", "Coğrafi veri", "Arşiv", "Sistem", "Diğer"]) expect(within(usage).getByText(l)).toBeInTheDocument();
  });

  it("tahmin null ise 'en az bir günlük veri' cümlesi çıkar; NaN/Infinity yok", async () => {
    setup({ storage: storage({ rate: { days: 0, logs_per_day: 0, bytes_per_day: 0 }, estimate: { raw_days_fit: null, logs_fit: null, archive_bytes_per_day: null } }) });
    expect((await screen.findByTestId("storage-summary")).textContent).toBe("Tahmin için en az bir günlük veri gerekiyor.");
    expect(screen.getByTestId("storage-stats").textContent).not.toMatch(/NaN|Infinity/);
  });

  it("hata durumunda Tekrar dene ile yeniden sorgular", async () => {
    const { calls } = setup({ storageStatus: 500 });
    const retry = await screen.findAllByRole("button", { name: "Tekrar dene" });
    const before = calls.filter((c) => c.url === "/api/storage").length;
    fireEvent.click(retry[0]);
    await waitFor(() => expect(calls.filter((c) => c.url === "/api/storage").length).toBeGreaterThan(before));
  });

  it("izleyici arşiv kartını görmez ve /api/archives çağrılmaz", async () => {
    const { calls } = setup({ role: "izleyici" });
    await screen.findByTestId("storage-summary");
    expect(screen.queryByTestId("storage-archive")).toBeNull();
    expect(calls.some((c) => c.url === "/api/archives")).toBe(false);
  });

  it("EN: özet ve etiketler İngilizce", async () => {
    localStorage.setItem("kyr.lang", "en");
    setup();
    expect((await screen.findByTestId("storage-summary")).textContent).toMatch(/On average .* logs arrive per day .* about 120 days of raw logs can be kept\./);
    expect(screen.getByText("Compression ratio")).toBeInTheDocument();
    expect(screen.getByText("Raw logs")).toBeInTheDocument();
    expect(await screen.findByText("Archived")).toBeInTheDocument();
    expect(screen.getByText(/Restored · until/)).toBeInTheDocument();
  });
});

describe("StorageTab arşiv kartı", () => {
  it("satırlar, durum rozetleri ve satır işlemleri", async () => {
    setup();
    await screen.findByText("2026-12-08");
    expect(within(row("20261208")).getByText("Arşivde")).toBeInTheDocument();
    expect(within(row("20261207")).getByText(/Geri yüklendi · .* tarihine|Geri yüklendi · .*'e kadar/)).toBeInTheDocument();
    expect(within(row("20261208")).getByRole("button", { name: "Geri yükle" })).toBeInTheDocument();
    expect(within(row("20261208")).getByRole("button", { name: "Sil" })).toBeInTheDocument();
    expect(within(row("20261207")).getByRole("button", { name: "Arşive geri gönder" })).toBeInTheDocument();
    expect(within(row("20261207")).queryByRole("button", { name: "Sil" })).toBeNull();
    expect(row("20261208").querySelector("td")?.className).toContain("sticky left-0 ");
  });

  it("boş durum açıklama ve 'Saklama ayarlarına git' eylemi içerir", async () => {
    const { onOpen } = setup({ archives: [] });
    expect(await screen.findByText("Henüz arşiv yok. Saklama süresi dolan günler silinmeden önce buraya arşivlenir.")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Saklama ayarlarına git" }));
    expect(onOpen).toHaveBeenCalled();
  });

  it("liste hatasında Tekrar dene vardır", async () => {
    const { calls } = setup({ archivesStatus: 500 });
    await waitFor(() => expect(screen.getAllByRole("alert").length).toBeGreaterThan(0));
    const before = calls.filter((c) => c.url === "/api/archives").length;
    const btns = screen.getAllByRole("button", { name: "Tekrar dene" });
    fireEvent.click(btns[btns.length - 1]);
    await waitFor(() => expect(calls.filter((c) => c.url === "/api/archives").length).toBeGreaterThan(before));
  });

  it("geri yükleme penceresi günü adıyla anar, keep_days 1-30 doğrular ve varsayılan 7 gönderir", async () => {
    const { calls } = setup();
    await screen.findByText("2026-12-08");
    fireEvent.click(within(row("20261208")).getByRole("button", { name: "Geri yükle" }));
    const dlg = await screen.findByRole("dialog");
    expect(within(dlg).getByText("2026-12-08 gününü geri yükle")).toBeInTheDocument();
    const input = within(dlg).getByLabelText("Kaç gün tutulsun (1–30)") as HTMLInputElement;
    expect(input.value).toBe("7");
    for (const bad of ["0", "31", ""]) {
      fireEvent.change(input, { target: { value: bad } });
      fireEvent.click(within(dlg).getByRole("button", { name: "Günü geri yükle" }));
      expect(await within(dlg).findByText("1 ile 30 arasında bir gün sayısı girin.")).toBeInTheDocument();
    }
    expect(calls.some((c) => c.method === "POST")).toBe(false);
    fireEvent.change(input, { target: { value: "10" } });
    fireEvent.click(within(dlg).getByRole("button", { name: "Günü geri yükle" }));
    await waitFor(() => expect(toastFn.success).toHaveBeenCalled());
    const post = calls.find((c) => c.method === "POST")!;
    expect(post.url).toBe("/api/archives/20261208/restore");
    expect(JSON.parse(post.body!)).toEqual({ keep_days: 10 });
    expect(toastFn.success.mock.calls[0][0]).toContain("2026-12-08 günü geri yüklendi");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() => expect(calls.filter((c) => c.url === "/api/archives" && c.method === "GET").length).toBeGreaterThan(1));
  });

  it("geri yükleme sürerken düğme bekleme durumunu gösterir", async () => {
    let release: (r: Response) => void = () => {};
    const pending = new Promise<Response>((r) => (release = r));
    setup({ onPost: () => pending });
    await screen.findByText("2026-12-08");
    fireEvent.click(within(row("20261208")).getByRole("button", { name: "Geri yükle" }));
    const dlg = await screen.findByRole("dialog");
    fireEvent.click(within(dlg).getByRole("button", { name: "Günü geri yükle" }));
    const busy = await within(dlg).findByRole("button", { name: "Geri yükleniyor…" });
    expect(busy).toBeDisabled();
    release(new Response(JSON.stringify({ data: { keep_until: "2026-12-23T00:00:00Z" } }), { status: 202 }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("409 'Bu gün zaten veritabanında' toast'ı gösterir", async () => {
    setup({ onPost: () => err(409, "partition is active") });
    await screen.findByText("2026-12-08");
    fireEvent.click(within(row("20261208")).getByRole("button", { name: "Geri yükle" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Günü geri yükle" }));
    await waitFor(() => expect(toastFn.error).toHaveBeenCalledWith("Bu gün zaten veritabanında"));
  });

  it("EN: 409 toast metni", async () => {
    localStorage.setItem("kyr.lang", "en");
    setup({ onPost: () => err(409, "partition is active") });
    await screen.findByText("2026-12-08");
    fireEvent.click(within(row("20261208")).getByRole("button", { name: "Restore" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Restore day" }));
    await waitFor(() => expect(toastFn.error).toHaveBeenCalledWith("This day is already in the database"));
  });

  it("geri gönder release çağırır", async () => {
    const { calls } = setup({ onPost: () => new Response(null, { status: 204 }) });
    await screen.findByText("2026-12-07");
    fireEvent.click(within(row("20261207")).getByRole("button", { name: "Arşive geri gönder" }));
    await waitFor(() => expect(calls.some((c) => c.url === "/api/archives/20261207/release" && c.method === "POST")).toBe(true));
    await waitFor(() => expect(toastFn.success).toHaveBeenCalled());
  });

  it("silme onayı günü adıyla anar ve geri alınamayacağını söyler; DELETE gider", async () => {
    const { calls } = setup();
    await screen.findByText("2026-12-08");
    fireEvent.click(within(row("20261208")).getByRole("button", { name: "Sil" }));
    const dlg = await screen.findByRole("dialog");
    expect(within(dlg).getByText("2026-12-08 arşivini sil")).toBeInTheDocument();
    expect(within(dlg).getByText(/geri alınamaz/)).toBeInTheDocument();
    fireEvent.click(within(dlg).getByRole("button", { name: "Arşivi sil" }));
    await waitFor(() => expect(calls.some((c) => c.method === "DELETE" && c.url === "/api/archives/20261208")).toBe(true));
    await waitFor(() => expect(toastFn.success).toHaveBeenCalledWith("2026-12-08 arşivi silindi."));
  });

  it("silme sıraya alınmışsa (pending) ilgili toast gösterilir", async () => {
    setup({ onDelete: () => new Response(JSON.stringify({ data: { pending: true } }), { status: 202 }) });
    await screen.findByText("2026-12-08");
    fireEvent.click(within(row("20261208")).getByRole("button", { name: "Sil" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Arşivi sil" }));
    await waitFor(() => expect(toastFn.success).toHaveBeenCalledWith("Arşiv silme sıraya alındı"));
  });

  it("release toast'ı günün veritabanından kaldırıldığını söyler (TR)", async () => {
    setup({ onPost: () => new Response(null, { status: 204 }) });
    await screen.findByText("2026-12-07");
    fireEvent.click(within(row("20261207")).getByRole("button", { name: "Arşive geri gönder" }));
    await waitFor(() => expect(toastFn.success).toHaveBeenCalledWith("2026-12-07 günü veritabanından kaldırıldı; arşivde duruyor. Gerekirse yeniden geri yükleyebilirsiniz."));
  });

  it("EN: release toast'ı", async () => {
    localStorage.setItem("kyr.lang", "en");
    setup({ onPost: () => new Response(null, { status: 204 }) });
    await screen.findByText("2026-12-07");
    fireEvent.click(within(row("20261207")).getByRole("button", { name: "Send back to archive" }));
    await waitFor(() => expect(toastFn.success).toHaveBeenCalledWith("2026-12-07 was removed from the database and stays in the archive. You can restore it again if needed."));
  });

  it("restore 409 'in progress' ayrı mesaj gösterir (TR/EN)", async () => {
    setup({ onPost: () => err(409, "a restore of this day is already in progress") });
    await screen.findByText("2026-12-08");
    fireEvent.click(within(row("20261208")).getByRole("button", { name: "Geri yükle" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Günü geri yükle" }));
    await waitFor(() => expect(toastFn.error).toHaveBeenCalledWith("Bu günün geri yüklemesi zaten sürüyor"));
  });

  it("EN: restore 409 'in progress'", async () => {
    localStorage.setItem("kyr.lang", "en");
    setup({ onPost: () => err(409, "a restore of this day is already in progress") });
    await screen.findByText("2026-12-08");
    fireEvent.click(within(row("20261208")).getByRole("button", { name: "Restore" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Restore day" }));
    await waitFor(() => expect(toastFn.error).toHaveBeenCalledWith("A restore of this day is already in progress"));
  });

  it("silme 409'u 'zaten veritabanında' yerine silinemez mesajını gösterir", async () => {
    setup({ onDelete: () => err(409, "partition is active in logs") });
    await screen.findByText("2026-12-08");
    fireEvent.click(within(row("20261208")).getByRole("button", { name: "Sil" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Arşivi sil" }));
    await waitFor(() => expect(toastFn.error).toHaveBeenCalledWith(expect.stringContaining("arşivi silinemez")));
    expect(toastFn.error).not.toHaveBeenCalledWith("Bu gün zaten veritabanında");
  });

  it("EN: silme 409 mesajı", async () => {
    localStorage.setItem("kyr.lang", "en");
    setup({ onDelete: () => err(409, "partition is active in logs") });
    await screen.findByText("2026-12-08");
    fireEvent.click(within(row("20261208")).getByRole("button", { name: "Delete" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Delete archive" }));
    await waitFor(() => expect(toastFn.error).toHaveBeenCalledWith(expect.stringContaining("cannot be deleted")));
  });
});
