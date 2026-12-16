import { render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { fireEvent } from "@testing-library/react";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { afterEach, describe, expect, it, vi } from "vitest";
import { OverviewPage } from "./OverviewPage";
import { buildSeries } from "../../lib/series";


const summary = { logs: 16633, sessions: 5, sent_bytes: 3069202, rcvd_bytes: 6781859, blocked: 14710, threats: 0, eps: 0.19 };
const meta = { from: 0, to: 1, source: "raw", step: 60000 };
const env = (data: unknown) => new Response(JSON.stringify({ meta, data }), { status: 200 });
const row = (key: string, logs: number) => ({ key, logs, sessions: 0, sent_bytes: logs * 10, rcvd_bytes: 0 });

function stub(handler: (url: string) => Response) {
  vi.stubGlobal("fetch", vi.fn(async (url: string) => handler(url)));
}

function setup() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={["/?range=24h"]}>
        <OverviewPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

afterEach(() => vi.unstubAllGlobals());

describe("Genel Bakış", () => {
  it("KPI kartlarını biçimli gösterir", async () => {
    stub((u) => {
      if (u.startsWith("/api/stats/summary")) return env(summary);
      if (u.startsWith("/api/stats/timeseries")) return env([]);
      return env([row("a", 5)]);
    });
    setup();
    expect(await screen.findByText("16,6 bin")).toBeInTheDocument();
    expect(screen.getByText("9,4 MB")).toBeInTheDocument();
    expect(screen.getByText("0")).toBeInTheDocument();
    expect(screen.getByText("0,19")).toBeInTheDocument();
  });

  it("boş top listede Veri yok yazar", async () => {
    stub((u) => (u.startsWith("/api/stats/summary") ? env(summary) : env([])));
    setup();
    await waitFor(() => expect(screen.getAllByText("Veri yok").length).toBeGreaterThanOrEqual(4));
  });

  it("bir uç nokta 500 verirse yalnız o kutu hata gösterir", async () => {
    stub((u) => {
      if (u.includes("dim=app")) return new Response(JSON.stringify({ error: "sorgu zaman aşımı" }), { status: 500 });
      if (u.startsWith("/api/stats/summary")) return env(summary);
      if (u.startsWith("/api/stats/timeseries")) return env([]);
      return env([row("x", 3)]);
    });
    setup();
    const box = await screen.findByTestId("top-app");
    expect(await within(box).findByText("sorgu zaman aşımı")).toBeInTheDocument();
    expect(screen.getAllByText("sorgu zaman aşımı")).toHaveLength(1);
    expect(await screen.findByText("16,6 bin")).toBeInTheDocument();
  });
});

describe("anahtar değişimi", () => {
  it("yeni anahtar yüklenirken önceki veri görünür kalır, Yükleniyor çıkmaz", async () => {
    stub((u) => {
      if (u.includes("devid=")) return new Response(null) as never;
      if (u.startsWith("/api/stats/summary")) return env(summary);
      return env([row("x", 3)]);
    });
    vi.stubGlobal("fetch", vi.fn((u: string) =>
      u.includes("devid=") ? new Promise<Response>(() => {}) : Promise.resolve(u.startsWith("/api/stats/summary") ? env(summary) : env([row("x", 3)])),
    ));
    function Btn() {
      const { setDevids } = useGlobalFilter();
      return <button onClick={() => setDevids(["d1"])}>cihaz</button>;
    }
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={["/?range=24h"]}>
          <Btn />
          <OverviewPage />
        </MemoryRouter>
      </QueryClientProvider>,
    );
    expect(await screen.findByText("16,6 bin")).toBeInTheDocument();
    fireEvent.click(screen.getByText("cihaz"));
    await waitFor(() => expect(vi.mocked(fetch).mock.calls.some((c) => String(c[0]).includes("devid="))).toBe(true));
    expect(screen.getByText("16,6 bin")).toBeInTheDocument();
    expect(screen.queryByText("Yükleniyor…")).toBeNull();
  });
});

describe("buildSeries", () => {
  it("action başına bir seri kurar ve eksik zamanları 0 ile doldurur", () => {
    const pts = [
      { t: 2000, key: "accept", logs: 4, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 },
      { t: 1000, key: "accept", logs: 1, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 },
      { t: 2000, key: "deny", logs: 7, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 },
    ];
    const { times, series } = buildSeries(pts);
    expect(times).toEqual([1000, 2000]);
    expect(series.find((s) => s.name === "accept")!.data).toEqual([1, 4]);
    expect(series.find((s) => s.name === "deny")!.data).toEqual([0, 7]);
  });
  it("boş veride boş döner", () => {
    expect(buildSeries([]).series).toEqual([]);
  });
  const P = (t: number, key = "accept", logs = 1) => ({ t, key, logs, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 });
  it("meta verilince boş kovaları 0 ile doldurur (boşluk dahil)", () => {
    const { times, series } = buildSeries([P(60_000, "accept", 2), P(240_000, "accept", 5)], { from: 30_000, to: 300_000, step: 60_000 });
    expect(times).toEqual([0, 60_000, 120_000, 180_000, 240_000]);
    expect(series[0].data).toEqual([0, 2, 0, 0, 5]);
  });
  it("kova sayısı 2000'i aşarsa doldurmadan döner", () => {
    const { times } = buildSeries([P(0), P(1e9)], { from: 0, to: 1e9, step: 1000 });
    expect(times).toEqual([0, 1e9]);
  });
});

describe("kullanıcı düzeni", () => {
  type Call = { url: string; method: string; body?: string };
  const wd = (id: string, type: string, extra: Record<string, unknown> = {}) => ({ id, type, w: 6, ...extra });

  function layoutSetup(opts: { saved?: unknown; putStatus?: number; role?: string; getFails?: boolean } = {}) {
    const calls: Call[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init?: RequestInit) => {
        const method = init?.method ?? "GET";
        calls.push({ url, method, body: init?.body as string | undefined });
        if (url === "/api/me/prefs/overview") {
          if (method === "GET") {
            if (opts.getFails) return new Response(JSON.stringify({ error: "geçici hata" }), { status: 500 });
            return env(opts.saved ?? null);
          }
          if (method === "PUT" && opts.putStatus && opts.putStatus !== 200)
            return new Response(JSON.stringify({ error: "sunucu hatası" }), { status: opts.putStatus });
          return new Response(null, { status: 204 });
        }
        if (url === "/api/auth/me") return env({ username: "k", role: opts.role ?? "yonetici" });
        if (url.startsWith("/api/stats/summary")) return env(summary);
        if (url.startsWith("/api/stats/timeseries")) return env([]);
        return env([row("x", 3)]);
      }),
    );
    setup();
    return calls;
  }
  const puts = (calls: Call[]) => calls.filter((c) => c.method === "PUT");
  const saved3 = {
    v: 1,
    widgets: [wd("a", "top", { opts: { dim: "srcip", metric: "logs", limit: 10 } }), wd("b", "top", { opts: { dim: "dstip", metric: "logs", limit: 10 } }), wd("c", "top", { opts: { dim: "app", metric: "logs", limit: 10 } })],
  };
  const ready = () => waitFor(() => expect(screen.getByText("Düzenle")).toBeEnabled());
  const order = () => screen.getAllByTestId(/^top-/).map((e) => e.getAttribute("data-testid"));

  it("kayıt yoksa varsayılan düzen", async () => {
    layoutSetup();
    for (const id of ["top-srcip", "top-dstip", "top-app", "top-dstcountry"]) expect(await screen.findByTestId(id)).toBeInTheDocument();
    expect(await screen.findByText("16,6 bin")).toBeInTheDocument();
    expect(screen.queryByLabelText("Kaldır")).toBeNull();
  });

  it("düzen yüklenirken varsayılan hemen çizilir, sonra kayıtlı düzene geçer", async () => {
    let release: (r: Response) => void = () => {};
    vi.stubGlobal(
      "fetch",
      vi.fn((url: string) => {
        if (url === "/api/me/prefs/overview") return new Promise<Response>((r) => (release = r));
        if (url.startsWith("/api/stats/summary")) return Promise.resolve(env(summary));
        if (url.startsWith("/api/stats/timeseries")) return Promise.resolve(env([]));
        return Promise.resolve(env([row("x", 3)]));
      }),
    );
    setup();
    expect(screen.getByTestId("top-srcip")).toBeInTheDocument();
    expect(await screen.findByText("16,6 bin")).toBeInTheDocument();
    expect(screen.getByText("Düzenle")).toBeDisabled();
    release(env({ v: 1, widgets: [wd("a", "top", { opts: { dim: "dstip", metric: "logs", limit: 10 } })] }));
    await waitFor(() => expect(screen.queryByTestId("top-srcip")).toBeNull());
    expect(screen.getByTestId("top-dstip")).toBeInTheDocument();
    expect(screen.getByText("Düzenle")).toBeEnabled();
  });

  it("bilinmeyen widget'lı kayıtlı düzeni çökmeden çizer", async () => {
    layoutSetup({ saved: { v: 1, widgets: [wd("a", "system"), wd("b", "x"), wd("c", "top", { opts: { dim: "dstip", metric: "logs", limit: 10 } })] } });
    await ready();
    expect(screen.getByTestId("top-dstip")).toBeInTheDocument();
    expect(screen.queryByTestId("top-srcip")).toBeNull();
  });

  it("taşı, boyutlandır, kaldır sonra kaydet yeni düzeni PUT eder", async () => {
    const calls = layoutSetup({ saved: saved3 });
    await ready();
    fireEvent.click(screen.getByText("Düzenle"));
    fireEvent.click(screen.getAllByLabelText("Aşağı taşı")[0]);
    fireEvent.change(screen.getAllByLabelText("Genişlik")[0], { target: { value: "12" } });
    fireEvent.click(screen.getAllByLabelText("Kaldır")[2]);
    fireEvent.click(screen.getByText("Kaydet"));
    await waitFor(() => expect(puts(calls)).toHaveLength(1));
    const body = JSON.parse(puts(calls)[0].body!);
    expect(body.widgets.map((w: { id: string }) => w.id)).toEqual(["b", "a"]);
    expect(body.widgets[0].w).toBe(12);
    await waitFor(() => expect(screen.queryByLabelText("Kaldır")).toBeNull());
  });

  it("sürükle bırak widget'ı yeniden sıralar", async () => {
    const calls = layoutSetup({ saved: saved3 });
    await ready();
    fireEvent.click(screen.getByText("Düzenle"));
    const handles = screen.getAllByLabelText("Sürükle");
    const dataTransfer = { setData: vi.fn(), effectAllowed: "" };
    fireEvent.dragStart(handles[0], { dataTransfer });
    expect(dataTransfer.setData).toHaveBeenCalledWith("text/plain", "a");
    expect(dataTransfer.effectAllowed).toBe("move");
    fireEvent.drop(handles[2].closest(".ov-item")!);
    expect(order()).toEqual(["top-dstip", "top-app", "top-srcip"]);
    fireEvent.click(screen.getByText("Kaydet"));
    await waitFor(() => expect(puts(calls)).toHaveLength(1));
  });

  it("kayıtlı düzen yüklenemezse Düzenle kapalı kalır, varsayılan çizilir", async () => {
    layoutSetup({ getFails: true });
    expect(await screen.findByText("Kayıtlı düzen yüklenemedi; düzenleme şimdilik kapalı.")).toBeInTheDocument();
    expect(screen.getByText("Düzenle")).toBeDisabled();
    expect(screen.getByTestId("top-srcip")).toBeInTheDocument();
  });

  it("kaydedince yeni düzen yeniden çekmeden hemen görünür", async () => {
    let gets = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init?: RequestInit) => {
        const method = init?.method ?? "GET";
        if (url === "/api/me/prefs/overview") {
          if (method === "GET") {
            gets++;
            if (gets > 1) return new Promise<Response>(() => {}); // yenileme hiç dönmez
            return env(saved3);
          }
          return new Response(null, { status: 204 });
        }
        if (url.startsWith("/api/stats/summary")) return env(summary);
        if (url.startsWith("/api/stats/timeseries")) return env([]);
        return env([row("x", 3)]);
      }),
    );
    setup();
    await ready();
    fireEvent.click(screen.getByText("Düzenle"));
    fireEvent.click(screen.getAllByLabelText("Kaldır")[2]);
    fireEvent.click(screen.getAllByLabelText("Kaldır")[1]);
    fireEvent.click(screen.getByText("Kaydet"));
    await waitFor(() => expect(screen.queryByLabelText("Kaldır")).toBeNull());
    expect(order()).toEqual(["top-srcip"]);
  });

  it("vazgeç eski düzeni geri getirir ve kaydetmez", async () => {
    const calls = layoutSetup({ saved: saved3 });
    await ready();
    const before = order();
    fireEvent.click(screen.getByText("Düzenle"));
    fireEvent.click(screen.getAllByLabelText("Aşağı taşı")[0]);
    fireEvent.click(screen.getAllByLabelText("Kaldır")[0]);
    expect(order()).not.toEqual(before);
    fireEvent.click(screen.getByText("Vazgeç"));
    expect(order()).toEqual(before);
    expect(screen.queryByLabelText("Kaldır")).toBeNull();
    expect(puts(calls)).toHaveLength(0);
  });

  it("kayıt hatasında düzenleme modu açık kalır", async () => {
    layoutSetup({ saved: saved3, putStatus: 500 });
    await ready();
    fireEvent.click(screen.getByText("Düzenle"));
    fireEvent.click(screen.getByText("Kaydet"));
    expect(await screen.findByText(/Düzen kaydedilemedi: sunucu hatası/)).toBeInTheDocument();
    expect(screen.getAllByLabelText("Kaldır").length).toBe(3);
  });

  it("onaydan sonra varsayılana dön DELETE gönderir", async () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
    const calls = layoutSetup({ saved: saved3 });
    await ready();
    fireEvent.click(screen.getByText("Düzenle"));
    fireEvent.click(screen.getByText("Varsayılana dön"));
    expect(confirm).toHaveBeenCalledWith("Düzen varsayılana dönsün mü?");
    await waitFor(() => expect(calls.some((c) => c.method === "DELETE" && c.url === "/api/me/prefs/overview")).toBe(true));
    await waitFor(() => expect(screen.queryByLabelText("Kaldır")).toBeNull());
    confirm.mockRestore();
  });

  it("onay verilmezse sıfırlanmaz", async () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    const calls = layoutSetup({ saved: saved3 });
    await ready();
    fireEvent.click(screen.getByText("Düzenle"));
    fireEvent.click(screen.getByText("Varsayılana dön"));
    expect(calls.some((c) => c.method === "DELETE")).toBe(false);
    confirm.mockRestore();
  });

  it("widget ekle katalogdan ekler", async () => {
    const calls = layoutSetup({ saved: saved3 });
    await ready();
    fireEvent.click(screen.getByText("Düzenle"));
    fireEvent.click(screen.getByText("Widget ekle"));
    fireEvent.click(screen.getByText("Sistem durumu"));
    expect(screen.getAllByLabelText("Kaldır")).toHaveLength(4);
    fireEvent.click(screen.getByText("Kaydet"));
    await waitFor(() => expect(puts(calls)).toHaveLength(1));
    const body = JSON.parse(puts(calls)[0].body!);
    expect(body.widgets).toHaveLength(4);
    expect(body.widgets[3].type).toBe("system");
  });

  it("widget ekle 30 widget'ta devre dışı", async () => {
    const many = { v: 1, widgets: Array.from({ length: 30 }, (_, i) => wd(`k${i}`, "logtabs")) };
    layoutSetup({ saved: many });
    await ready();
    fireEvent.click(screen.getByText("Düzenle"));
    expect(screen.getByText("Widget ekle")).toBeDisabled();
  });

  it("ayarlardan top boyutu değişir", async () => {
    const calls = layoutSetup({ saved: saved3 });
    await ready();
    fireEvent.click(screen.getByText("Düzenle"));
    fireEvent.click(screen.getAllByLabelText("Ayarlar")[0]);
    fireEvent.change(screen.getByLabelText("Boyut"), { target: { value: "app" } });
    fireEvent.change(screen.getByLabelText("Başlık"), { target: { value: "Benim" } });
    fireEvent.click(screen.getByText("Uygula"));
    fireEvent.click(screen.getByText("Kaydet"));
    await waitFor(() => expect(puts(calls)).toHaveLength(1));
    const w = JSON.parse(puts(calls)[0].body!).widgets[0];
    expect(w.opts.dim).toBe("app");
    expect(w.title).toBe("Benim");
  });

  it("izleyici de düzenleyip kaydedebilir", async () => {
    const calls = layoutSetup({ saved: saved3, role: "izleyici" });
    await ready();
    fireEvent.click(screen.getByText("Düzenle"));
    fireEvent.click(screen.getByText("Kaydet"));
    await waitFor(() => expect(puts(calls)).toHaveLength(1));
  });
});

// Tailwind'in w-4/w-6/w-12 genişlik sınıflarıyla çakışma olmamalı: widget sarmalayıcısı dar kalmasın.
describe("Özel panel ızgara sınıfları", () => {
  it("widget sarmalayıcısı Tailwind w-N genişlik sınıfı taşımaz", async () => {
    stub((u) => {
      if (u.startsWith("/api/stats/summary")) return env(summary);
      if (u.startsWith("/api/stats/timeseries")) return env([]);
      return env([row("a", 5)]);
    });
    setup();
    const container = document.body;
    await waitFor(() => expect(container.querySelector(".ov-item")).not.toBeNull());
    for (const el of Array.from(container.querySelectorAll(".ov-item"))) {
      expect(el.className).not.toMatch(/(^|\s)w-(4|6|12)(\s|$)/);
      expect(el.className).toMatch(/col-span-(4|6|12)/);
    }
  });
});
