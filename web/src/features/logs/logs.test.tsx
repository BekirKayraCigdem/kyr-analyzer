import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation, useNavigate } from "react-router";
import { LogsPage } from "./LogsPage";
import { LOG_TABS, tabCount } from "./tabs";
import * as csv from "../../lib/csv";

// Recharts ölçümü bu testlerin konusu değil; 7 sekme kartının sparkline'ı render maliyetini katlıyordu.
vi.mock("../../components/ui/viz/SparkArea", () => ({ SparkArea: () => null }));

beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(400);
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(800);
  vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(32);
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const ts = 1_765_289_109_000;
const mk = (ids: string[]) => ids.map((id) => ({ id, ts, srcip: `ip-${id}`, action: "deny" }));
const ok = (data: unknown) => new Response(JSON.stringify({ data }), { status: 200 });
const empty = () => new Response(JSON.stringify({ meta: { from: 0, to: 1, step: 60_000, source: "raw" }, data: [] }), { status: 200 });
const bad = (status: number, error: string) => new Response(JSON.stringify({ error }), { status });

function Loc() {
  const nav = useNavigate();
  return (
    <>
      <div data-testid="loc">{useLocation().search}</div>
      <button type="button" onClick={() => nav(-1)}>
        geri-test
      </button>
    </>
  );
}

// Liste/ayrıntı dışındaki uç noktalar (sayımlar, seriler, top) için gövde şekli bozuk ({rows,next}) yanıtlar
// sorguları gereksiz yere yeniden çizdirip testi yavaşlatıyordu: onlar iyi biçimli boş zarfa çevrilir.
async function shaped(handler: (url: string) => Response, url: string): Promise<Response> {
  const res = await handler(url);
  if (url.startsWith("/api/logs?")) return res;
  const body = (await res.clone().json().catch(() => null)) as { data?: { rows?: unknown } } | null;
  return body?.data && !Array.isArray(body.data) && Array.isArray(body.data.rows) ? empty() : res;
}

function setup(handler: (url: string) => Response, path = "/logs?range=24h") {
  const fetchMock = vi.fn((url: string) => shaped(handler, url));
  vi.stubGlobal("fetch", fetchMock);
  const qc = new QueryClient();
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <LogsPage />
        <Loc />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  const logCalls = () => fetchMock.mock.calls.map((c) => c[0]).filter((u) => u.startsWith("/api/logs?"));
  return { fetchMock, logCalls };
}

describe("Log Gezgini", () => {
  it("ilk sayfa satırları görünür", async () => {
    setup(() => ok({ rows: mk(["1-a", "2-b"]), next: "" }));
    expect(await screen.findByText("ip-1-a")).toBeInTheDocument();
    expect(screen.getByText("ip-2-b")).toBeInTheDocument();
  });

  it("sayfalama: Sonraki imleçle ikinci sayfayı getirir, Önceki geri döner, son sayfada Sonraki kapanır", async () => {
    const { logCalls } = setup((u) =>
      u.includes("cursor=2-b") ? ok({ rows: mk(["3-c"]), next: "" }) : ok({ rows: mk(["1-a", "2-b"]), next: "2-b" }),
    );
    expect(await screen.findByText("ip-1-a")).toBeInTheDocument();
    const pager = screen.getByRole("navigation", { name: "Sayfalama" });
    expect(within(pager).getByRole("button", { name: "Önceki" })).toBeDisabled();
    expect(pager).toHaveTextContent("1");
    expect(screen.getByText("1–2 log gösteriliyor")).toBeInTheDocument();
    // Sonraki sayfa istenmeden atılmaz (sonsuz kaydırma yok).
    await new Promise((r) => setTimeout(r, 50));
    expect(logCalls()).toHaveLength(1);
    expect(logCalls()[0]).toContain("limit=50");
    expect(logCalls()[0]).not.toContain("cursor=");

    fireEvent.click(within(pager).getByRole("button", { name: "Sonraki" }));
    expect(await screen.findByText("ip-3-c")).toBeInTheDocument();
    expect(screen.queryByText("ip-1-a")).toBeNull();
    expect(screen.getByRole("navigation", { name: "Sayfalama" }).querySelector("[aria-current=page]")).toHaveTextContent("2");
    expect(screen.getByText("51–51 log gösteriliyor")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Sonraki" })).toBeDisabled();
    expect(logCalls()[1]).toContain("cursor=2-b");

    fireEvent.click(screen.getByRole("button", { name: "Önceki" }));
    expect(await screen.findByText("ip-1-a")).toBeInTheDocument();
    expect(screen.queryByText("ip-3-c")).toBeNull();
    expect(screen.getByRole("button", { name: "Önceki" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Sonraki" })).toBeEnabled();
  });

  it("filtre değişince 1. sayfaya dönülür ve imleç gönderilmez", async () => {
    const { logCalls } = setup((u) =>
      u.includes("cursor=2-b") ? ok({ rows: mk(["3-c"]), next: "" }) : ok({ rows: mk(["1-a", "2-b"]), next: "2-b" }),
    );
    await screen.findByText("ip-1-a");
    fireEvent.click(screen.getByRole("button", { name: "Sonraki" }));
    await screen.findByText("ip-3-c");
    fireEvent.change(screen.getByLabelText("Alan"), { target: { value: "srcip" } });
    fireEvent.change(screen.getByLabelText("Değer"), { target: { value: "10.0.0.1" } });
    fireEvent.click(screen.getByRole("button", { name: "Ekle" }));
    expect(await screen.findByText("ip-1-a")).toBeInTheDocument();
    expect(screen.getByRole("navigation", { name: "Sayfalama" }).querySelector("[aria-current=page]")).toHaveTextContent("1");
    const last = logCalls().at(-1)!;
    expect(last).toContain("f=srcip%3A10.0.0.1");
    expect(last).not.toContain("cursor=");
  });

  it("sayfa boyutu değişince 1. sayfaya dönülür", async () => {
    const { logCalls } = setup((u) =>
      u.includes("cursor=2-b") ? ok({ rows: mk(["3-c"]), next: "" }) : ok({ rows: mk(["1-a", "2-b"]), next: "2-b" }),
    );
    await screen.findByText("ip-1-a");
    fireEvent.click(screen.getByRole("button", { name: "Sonraki" }));
    await screen.findByText("ip-3-c");
    fireEvent.change(screen.getByRole("combobox", { name: "Sayfa boyutu" }), { target: { value: "100" } });
    expect(await screen.findByText("ip-1-a")).toBeInTheDocument();
    const last = logCalls().at(-1)!;
    expect(last).toContain("limit=100");
    expect(last).not.toContain("cursor=");
  });

  it("filtre çipi eklemek URL'yi ve isteği değiştirir", async () => {
    const { logCalls } = setup(() => ok({ rows: mk(["1-a"]), next: "" }));
    await screen.findByText("ip-1-a");
    fireEvent.change(screen.getByLabelText("Alan"), { target: { value: "srcip" } });
    fireEvent.change(screen.getByLabelText("Değer"), { target: { value: "10.0.0.1" } });
    fireEvent.click(screen.getByRole("button", { name: "Ekle" }));
    expect(screen.getByText("Kaynak IP = 10.0.0.1")).toBeInTheDocument();
    expect(screen.getByTestId("loc").textContent).toContain("f=srcip%3A10.0.0.1");
    await waitFor(() => expect(logCalls().some((u) => u.includes("f=srcip%3A10.0.0.1"))).toBe(true));
  });

  it("serbest arama 400 ms sonra URL'ye yazılır", async () => {
    setup(() => ok({ rows: mk(["1-a"]), next: "" }));
    await screen.findByText("ip-1-a");
    fireEvent.change(screen.getByLabelText("Ara"), { target: { value: "deneme" } });
    expect(screen.getByTestId("loc").textContent).not.toContain("q=deneme");
    await waitFor(() => expect(screen.getByTestId("loc").textContent).toContain("q=deneme"), { timeout: 2000 });
  });

  it("400 hata mesajı filtre çubuğunda görünür", async () => {
    setup((u) => (u.startsWith("/api/logs?") ? bad(400, "geçersiz alan: x") : empty()));
    expect(await screen.findByRole("alert")).toHaveTextContent("geçersiz alan: x");
    expect(screen.getByRole("heading", { name: "Loglar" })).toBeInTheDocument();
  });

  it("sonuç yoksa boş durum metni görünür", async () => {
    setup(() => ok({ rows: [], next: "" }));
    expect(await screen.findByText("Bu aralıkta eşleşen log yok")).toBeInTheDocument();
  });

  it("sütun seçimi URL'ye yazılır, varsayılana dönüş siler", async () => {
    setup(() => ok({ rows: mk(["1-a"]), next: "" }));
    await screen.findByText("ip-1-a");
    fireEvent.click(screen.getByLabelText("Süre"));
    expect(screen.getByTestId("loc").textContent).toContain("cols=");
    expect(screen.getByTestId("loc").textContent).toContain("duration");
    fireEvent.click(screen.getByRole("button", { name: "Varsayılana dön" }));
    expect(screen.getByTestId("loc").textContent).not.toContain("cols=");
  });

  it("detayda raw metin olarak görünür ve Filtre ekle çip ekler", async () => {
    const evil = '<img src=x onerror="alert(1)">';
    const { logCalls } = setup((u) =>
      u.startsWith("/api/logs/")
        ? ok({ id: "1-a", ts, srcip: "10.1.1.1", action: "deny", raw: evil })
        : ok({ rows: mk(["1-a"]), next: "" }),
    );
    fireEvent.click(await screen.findByText("ip-1-a"));
    const dlg = await screen.findByRole("dialog");
    const raw = await within(dlg).findByText(evil);
    expect(raw.tagName).toBe("PRE");
    expect(dlg.querySelector("img")).toBeNull();
    fireEvent.click(within(dlg).getByRole("button", { name: "Filtre ekle (=) srcip" }));
    expect(screen.getByText("Kaynak IP = 10.1.1.1")).toBeInTheDocument();
    expect(screen.getByTestId("loc").textContent).toContain("f=srcip%3A10.1.1.1");
    await waitFor(() => expect(logCalls().some((u) => u.includes("srcip%3A10.1.1.1"))).toBe(true));
  });

  it("göreli aralıkta 60 sn sonra yeni istek atılmaz, satırlar kalır", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "Date"] });
    try {
      const { logCalls } = setup(() => ok({ rows: mk(["1-a"]), next: "" }));
      expect(await screen.findByText("ip-1-a")).toBeInTheDocument();
      expect(logCalls()).toHaveLength(1);
      await act(async () => {
        vi.advanceTimersByTime(121_000);
      });
      await new Promise((r) => setTimeout(r, 50));
      expect(logCalls()).toHaveLength(1);
      expect(screen.getByText("ip-1-a")).toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
  });

  it("Yenile imleçsiz ve daha yeni `to` ile baştan yükler", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    try {
      vi.setSystemTime(1_800_000_000_000);
      const { logCalls } = setup(() => ok({ rows: mk(["1-a"]), next: "" }));
      await screen.findByText("ip-1-a");
      vi.setSystemTime(1_800_000_090_000);
      fireEvent.click(screen.getByRole("button", { name: "Yenile" }));
      await waitFor(() => expect(logCalls()).toHaveLength(2));
      const [a, b] = logCalls().map((u) => new URLSearchParams(u.split("?")[1]));
      expect(b.get("cursor")).toBeNull();
      expect(Number(b.get("to"))).toBeGreaterThan(Number(a.get("to")));
    } finally {
      vi.useRealTimers();
    }
  });

  it("eski filtrenin geç dönen yanıtı yeni sonucun üstüne yazmaz", async () => {
    const pending: Record<string, (r: Response) => void> = {};
    setup(
      (u) =>
        u.startsWith("/api/logs?")
          ? (new Promise<Response>((res) => {
              pending[u.includes("srcip") ? "new" : "old"] = res;
            }) as unknown as Response)
          : ok([]),
    );
    await waitFor(() => expect(pending.old).toBeDefined());
    fireEvent.change(screen.getByLabelText("Alan"), { target: { value: "srcip" } });
    fireEvent.change(screen.getByLabelText("Değer"), { target: { value: "1.1.1.1" } });
    fireEvent.click(screen.getByRole("button", { name: "Ekle" }));
    await waitFor(() => expect(pending.new).toBeDefined());
    pending.new(ok({ rows: mk(["N-new"]), next: "" }));
    expect(await screen.findByText("ip-N-new")).toBeInTheDocument();
    pending.old(ok({ rows: mk(["O-old"]), next: "" }));
    await new Promise((r) => setTimeout(r, 50));
    expect(screen.queryByText("ip-O-old")).toBeNull();
    expect(screen.getByText("ip-N-new")).toBeInTheDocument();
  });

  it("Sonraki'ye hızlı iki tıklama aynı sayfayı iki kez istemez", async () => {
    let release: (r: Response) => void = () => {};
    const { fetchMock } = setup((u) =>
      u.includes("cursor=2-b")
        ? (new Promise<Response>((res) => {
            release = res;
          }) as unknown as Response)
        : ok({ rows: mk(["1-a", "2-b"]), next: "2-b" }),
    );
    await screen.findByText("ip-1-a");
    const next = screen.getByRole("button", { name: "Sonraki" });
    fireEvent.click(next);
    fireEvent.click(next);
    await waitFor(() => expect(screen.getByRole("button", { name: "Sonraki" })).toBeDisabled());
    release(ok({ rows: mk(["3-c"]), next: "" }));
    await screen.findByText("ip-3-c");
    expect(fetchMock.mock.calls.filter((c) => String(c[0]).includes("cursor=2-b"))).toHaveLength(1);
    expect(screen.getByRole("navigation", { name: "Sayfalama" }).querySelector("[aria-current=page]")).toHaveTextContent("2");
  });

  it("detayda extra nesnesi extra.<anahtar> satırlarına açılır, [object Object] yok", async () => {
    setup((u) =>
      u.startsWith("/api/logs/")
        ? ok({ id: "1-a", ts, srcip: "10.1.1.1", extra: { foo: "bar", a: "1" }, meta: { x: 1 } })
        : ok({ rows: mk(["1-a"]), next: "" }),
    );
    fireEvent.click(await screen.findByText("ip-1-a"));
    const dlg = await screen.findByRole("dialog");
    const a = await within(dlg).findByText("extra.a");
    const foo = within(dlg).getByText("extra.foo");
    expect(a.compareDocumentPosition(foo) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(within(dlg).getByText("bar")).toBeInTheDocument();
    expect(within(dlg).queryByRole("button", { name: /extra\./ })).toBeNull();
    expect(within(dlg).getByText('{"x":1}')).toBeInTheDocument();
    expect(document.body.textContent).not.toContain("[object Object]");
  });

  it("sonraki sayfa hata verirse tabloda hata + Tekrar dene çıkar, Önceki geri döner", async () => {
    let fail = true;
    const { logCalls } = setup((u) =>
      u.includes("cursor=2-b")
        ? fail
          ? bad(429, "sunucu hatası")
          : ok({ rows: mk(["3-c"]), next: "" })
        : ok({ rows: mk(["1-a", "2-b"]), next: "2-b" }),
    );
    await screen.findByText("ip-1-a");
    fireEvent.click(screen.getByRole("button", { name: "Sonraki" }));
    expect(await screen.findByText("sunucu hatası")).toBeInTheDocument();
    fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Tekrar dene" }));
    expect(await screen.findByText("ip-3-c")).toBeInTheDocument();
    expect(screen.queryByText("sunucu hatası")).toBeNull();
    expect(logCalls().length).toBeGreaterThanOrEqual(3);
  });

  it("ilk sayfa 5xx hatasında tabloda hata ve Tekrar dene görünür; tekrar deneyince satırlar gelir", async () => {
    let fail = true;
    setup((u) => (u.startsWith("/api/logs?") && fail ? bad(503, "sunucu hazır değil") : ok({ rows: mk(["1-a"]), next: "" })));
    const alert = await screen.findByRole("alert", {}, { timeout: 4000 });
    expect(alert).toHaveTextContent("sunucu hazır değil");
    expect(within(alert).getByRole("button", { name: "Tekrar dene" })).toBeInTheDocument();
    fail = false;
    fireEvent.click(within(alert).getByRole("button", { name: "Tekrar dene" }));
    // 5xx'te sorgu bir kez daha dener (geri çekilme 1 sn): bütçe ona göre.
    expect(await screen.findByText("ip-1-a", {}, { timeout: 4000 })).toBeInTheDocument();
  });

  it("detay 404 ise log bulunamadı gösterilir", async () => {
    setup((u) => (u.startsWith("/api/logs/") ? bad(404, "log bulunamadı") : ok({ rows: mk(["1-a"]), next: "" })));
    fireEvent.click(await screen.findByText("ip-1-a"));
    const dlg = await screen.findByRole("dialog");
    expect(await within(dlg).findByText("log bulunamadı")).toBeInTheDocument();
  });
});

describe("LogDetail ham mesaj", () => {
  it("raw boşsa Ham mesaj saklanmıyor yazar", async () => {
    const { LogDetail } = await import("./LogDetail");
    vi.stubGlobal("fetch", vi.fn(async () => ok({ id: "a", ts, raw: "" })));
    render(
      <QueryClientProvider client={new QueryClient()}>
        <LogDetail id="a" onClose={() => {}} onAddFilter={() => {}} />
      </QueryClientProvider>,
    );
    expect(await screen.findByText("Ham mesaj saklanmıyor")).toBeInTheDocument();
  });
});

const COUNTS = [
  { type: "traffic", subtype: "forward", count: 3443 },
  { type: "traffic", subtype: "local", count: 10 },
  { type: "event", subtype: "system", count: 5 },
  { type: "event", subtype: "user", count: 2 },
  { type: "event", subtype: "vpn", count: 0 },
];
const withCounts = (rows: ReturnType<typeof mk> = mk(["1-a"])) => (u: string) =>
  u.startsWith("/api/logs/counts") ? ok(COUNTS) : u.startsWith("/api/logs/count?") ? ok({ total: 3460 }) : ok({ rows, next: "" });
const tabOf = (id: string) => LOG_TABS.find((t) => t.id === id)!;

describe("Log sekmeleri", () => {
  it("renders tabs with 24h counts", async () => {
    setup(withCounts());
    expect(await screen.findByRole("tab", { name: "Trafik 3.453" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Sistem 5" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Kullanıcı 2" })).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "VPN 0" })).toBeInTheDocument();
    // StatCard: seçili durum (varsayılan Tümü) ve büyük sayı
    expect(screen.getByRole("tab", { name: /^Tümü/ })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("tab", { name: "Trafik 3.453" })).toHaveAttribute("aria-selected", "false");
  });

  it("sekme sayıları seçili cihaza göre istenir", async () => {
    setup((u) => (u.startsWith("/api/logs/counts") ? ok(u.includes("devid=PA1") ? [{ type: "traffic", subtype: "forward", count: 7 }] : COUNTS) : ok({ rows: [], next: "", total: 0 })), "/logs?devid=PA1");
    expect(await screen.findByRole("tab", { name: "Trafik 7" })).toBeInTheDocument();
  });

  it("vpn tab sends event+subtype filter and shows empty hint", async () => {
    const { logCalls } = setup(withCounts([]), "/logs?range=24h&tab=vpn");
    expect(await screen.findByText(/Bu aralıkta VPN kaydı yok\. Güvenlik duvarında VPN olay loglamasının/)).toBeInTheDocument();
    const u = logCalls()[0];
    expect(u).toContain("type=event");
    expect(u).toContain("f=subtype%3Avpn");
  });

  it("user tab excludes vpn and system", async () => {
    const { logCalls } = setup(withCounts(), "/logs?range=24h&tab=user");
    await waitFor(() => expect(logCalls().length).toBeGreaterThan(0));
    const u = logCalls()[0];
    expect(u).toContain("f=subtype%21%3Avpn");
    expect(u).toContain("f=subtype%21%3Asystem");
  });

  it("tab switch keeps user filters", async () => {
    const { logCalls } = setup(withCounts(), "/logs?range=24h&tab=traffic&f=srcip:10.0.0.1&q=x");
    await screen.findByRole("tab", { name: "Trafik 3.453" });
    fireEvent.click(screen.getByRole("tab", { name: "Sistem 5" }));
    await waitFor(() => expect(screen.getByTestId("loc").textContent).toContain("tab=system"));
    expect(screen.getByTestId("loc").textContent).toContain("f=srcip%3A10.0.0.1");
    await waitFor(() => {
      const u = logCalls().at(-1)!;
      expect(u).toContain("f=srcip%3A10.0.0.1");
      expect(u).toContain("q=x");
      expect(u).toContain("f=subtype%3Asystem");
    });
    expect(screen.queryByText(/subtype/i)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "geri-test" }));
    await waitFor(() => expect(screen.getByTestId("loc").textContent).toContain("tab=traffic"));
    expect(screen.getByTestId("loc").textContent).not.toContain("tab=system");
  });

  it("tab default columns and reset", async () => {
    setup(withCounts(), "/logs?range=24h&tab=traffic");
    await screen.findByText("ip-1-a");
    expect(screen.getByText("Kaynak ülke (DB-IP)", { selector: "th" })).toBeInTheDocument();
    fireEvent.click(screen.getByLabelText("Süre"));
    expect(screen.getByTestId("loc").textContent).toContain("cols=");
    fireEvent.click(screen.getByRole("button", { name: "Varsayılana dön" }));
    expect(screen.getByTestId("loc").textContent).not.toContain("cols=");
    expect(await screen.findByText("Kaynak ülke (DB-IP)", { selector: "th" })).toBeInTheDocument();
    expect(screen.queryByText("duration", { selector: "th" })).toBeNull();
  });

  it("sütun seçimi mevcut sırayı korur: ekleme sona, çıkarma yerinde", async () => {
    setup(withCounts(), "/logs?range=24h&cols=ts,srcip,dstip");
    await screen.findByText("ip-1-a");
    fireEvent.click(screen.getByLabelText("Cihaz"));
    expect(decodeURIComponent(screen.getByTestId("loc").textContent!)).toContain("cols=ts,srcip,dstip,devname");
    fireEvent.click(screen.getByLabelText("Kaynak IP"));
    expect(decodeURIComponent(screen.getByTestId("loc").textContent!)).toContain("cols=ts,dstip,devname");
  });

  it("503 IP veritabanı hatası gösterilir", async () => {
    setup((u) => (u.startsWith("/api/logs/counts") ? ok(COUNTS) : bad(503, "IP veritabanı hazır değil")), "/logs?tab=traffic");
    expect(await screen.findByRole("alert", {}, { timeout: 4000 })).toHaveTextContent("IP veritabanı hazır değil");
  });

  it("tabCount", () => {
    expect(tabCount(tabOf("traffic"), COUNTS)).toBe(3453);
    expect(tabCount(tabOf("all"), COUNTS)).toBe(3460);
    expect(tabCount(tabOf("system"), COUNTS)).toBe(5);
    expect(tabCount(tabOf("user"), COUNTS)).toBe(2);
    expect(tabCount(tabOf("vpn"), COUNTS)).toBe(0);
    expect(tabCount(tabOf("security"), COUNTS)).toBe(0);
  });
});

describe("Discover düzeni", () => {
  const TOP = [
    { key: "deny", logs: 7, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 },
    { key: "accept", logs: 3, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 },
  ];
  const discover = (u: string) => {
    if (u.startsWith("/api/stats/top")) return ok(TOP);
    if (u.startsWith("/api/stats/timeseries")) {
      const step = 60_000;
      const from = 1_000_000 * step;
      const data = Array.from({ length: 10 }, (_, i) => ({ t: from + i * step, key: "accept", logs: i + 1, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 }));
      return new Response(JSON.stringify({ meta: { from, to: from + 10 * step, step }, data }), { status: 200 });
    }
    return ok({ rows: mk(["1-a"]), next: "" });
  };

  it("alan paneli yalnız açılan alan için değerleri çeker; tıklama = filtre, Alt+tıklama = hariç tut", async () => {
    const { fetchMock } = setup(discover);
    await screen.findByText("ip-1-a");
    const tops = () => fetchMock.mock.calls.map((c) => String(c[0])).filter((u) => u.startsWith("/api/stats/top"));
    expect(tops()).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: /^Aksiyon$/ }));
    const deny = await screen.findByRole("button", { name: /^deny/ });
    expect(tops()).toHaveLength(1);
    expect(tops()[0]).toContain("dim=action");
    fireEvent.click(deny);
    expect(screen.getByTestId("loc").textContent).toContain("f=action%3Adeny");
    fireEvent.click(await screen.findByRole("button", { name: /^accept/ }), { altKey: true });
    expect(screen.getByTestId("loc").textContent).toContain("f=action%21%3Aaccept");
    expect(screen.getByText("Aksiyon ≠ accept")).toBeInTheDocument();
  });

  it("histogramı sürükleyip bırakmak from/to'yu seçilen kovalara ayarlar", async () => {
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue({ left: 0, top: 0, right: 1000, bottom: 100, width: 1000, height: 100, x: 0, y: 0, toJSON: () => ({}) });
    setup(discover);
    const hist = await screen.findByTestId("histogram");
    await waitFor(() => expect(hist.getAttribute("data-buckets")).toBe("10"));
    fireEvent.mouseDown(hist, { clientX: 250, button: 0 });
    fireEvent.mouseMove(hist, { clientX: 450 });
    fireEvent.mouseUp(hist, { clientX: 450 });
    const loc = new URLSearchParams(screen.getByTestId("loc").textContent!);
    const from = 1_000_000 * 60_000;
    expect(loc.get("from")).toBe(String(from + 2 * 60_000));
    expect(loc.get("to")).toBe(String(from + 5 * 60_000));
    expect(loc.get("range")).toBeNull();
  });

  it("histogram klavyeyle kullanılır: oklar kova seçer, Enter o kovaya yakınlaştırır", async () => {
    setup(discover);
    const hist = await screen.findByTestId("histogram");
    await waitFor(() => expect(hist.getAttribute("data-buckets")).toBe("10"));
    fireEvent.focus(hist);
    fireEvent.keyDown(hist, { key: "ArrowRight" });
    fireEvent.keyDown(hist, { key: "ArrowRight" });
    fireEvent.keyDown(hist, { key: "Enter" });
    const loc = new URLSearchParams(screen.getByTestId("loc").textContent!);
    const from = 1_000_000 * 60_000;
    expect(loc.get("from")).toBe(String(from + 2 * 60_000));
    expect(loc.get("to")).toBe(String(from + 3 * 60_000));
    expect(loc.get("range")).toBeNull();
  });

  it("histogram yüklenemezse Tekrar dene düğmesi çıkar", async () => {
    let fail = true;
    setup((u) => (u.startsWith("/api/stats/timeseries") ? (fail ? bad(500, "iç hata") : discover(u)) : discover(u)));
    const alert = await screen.findByText(/Zaman çizelgesi yüklenemedi/);
    const box = alert.closest("[role=alert]") as HTMLElement;
    fail = false;
    fireEvent.click(within(box).getByRole("button", { name: "Tekrar dene" }));
    expect(await screen.findByTestId("histogram")).toBeInTheDocument();
  });

  it("detay panelinde JSON sekmesi ham alanları gösterir, Hariç tut ≠ çipi ekler", async () => {
    setup((u) => (u.startsWith("/api/logs/") ? ok({ id: "1-a", ts, srcip: "10.1.1.1", action: "deny" }) : discover(u)));
    fireEvent.click(await screen.findByText("ip-1-a"));
    const dlg = await screen.findByRole("dialog");
    fireEvent.mouseDown(await within(dlg).findByRole("tab", { name: "JSON" }), { button: 0 });
    const pre = await within(dlg).findByText(/"srcip": "10\.1\.1\.1"/);
    expect(pre.tagName).toBe("PRE");
    fireEvent.mouseDown(within(dlg).getByRole("tab", { name: "Tablo" }), { button: 0 });
    fireEvent.click(await within(dlg).findByRole("button", { name: "Hariç tut (≠) srcip" }));
    expect(screen.getByText("Kaynak IP ≠ 10.1.1.1")).toBeInTheDocument();
    expect(screen.getByTestId("loc").textContent).toContain("f=srcip%21%3A10.1.1.1");
  });
});

describe("Tutarlı düzen: alt bilgi, sayfa boyutu, dışa aktarma", () => {
  it("alt bilgi aralığı ve sayfa boyutu seçimini gösterir; toplam /api/logs/count'tan gelir", async () => {
    const { logCalls } = setup(withCounts(mk(["1-a", "2-b"])));
    expect(await screen.findByText("1–2 / 3.460 log gösteriliyor")).toBeInTheDocument();
    const sel = screen.getByRole("combobox", { name: "Sayfa boyutu" });
    expect(sel).toHaveValue("50");
    expect(within(sel).getAllByRole("option").map((o) => o.textContent)).toEqual(["25 / sayfa", "50 / sayfa", "100 / sayfa"]);
    fireEvent.change(sel, { target: { value: "25" } });
    await waitFor(() => expect(logCalls().some((u) => u.includes("limit=25"))).toBe(true));
  });

  it("filtreli görünümde de toplam sayım uç noktasından gelir", async () => {
    setup(withCounts(mk(["1-a", "2-b"])), "/logs?range=24h&f=srcip:10.0.0.1");
    expect(await screen.findByText("1–2 / 3.460 log gösteriliyor")).toBeInTheDocument();
  });

  it("Dışa Aktar: geçerli filtrele sayfalar ve başlık + satırlarla CSV indirir", async () => {
    const dl = vi.spyOn(csv, "downloadText").mockImplementation(() => {});
    const { logCalls } = setup(withCounts(mk(["1-a", "2-b"])), "/logs?range=24h&f=srcip:10.0.0.1");
    await screen.findByText("1–2 / 3.460 log gösteriliyor");
    fireEvent.click(screen.getByRole("button", { name: "Dışa Aktar" }));
    await waitFor(() => expect(dl).toHaveBeenCalledTimes(1));
    const [name, text] = dl.mock.calls[0] as [string, string];
    expect(name).toMatch(/^kyr-logs-\d{8}-\d{4}\.csv$/);
    const lines = text.replace(/^\uFEFF/, "").split("\r\n");
    expect(lines[0]).toMatch(/^ts,/);
    expect(lines).toHaveLength(3);
    const exportCall = logCalls().find((u) => u.includes("limit=500"))!;
    expect(exportCall).toContain("f=srcip%3A10.0.0.1");
  });

  it("Dışa aktarma sürerken sayfadan ayrılınca istek iptal edilir, indirme ve yeni istek olmaz", async () => {
    const dl = vi.spyOn(csv, "downloadText").mockImplementation(() => {});
    let release: (r: Response) => void = () => {};
    const signals: (AbortSignal | undefined)[] = [];
    const calls: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn((u: string, init?: RequestInit) => {
        calls.push(u);
        if (u.startsWith("/api/logs?") && u.includes("limit=500")) {
          signals.push(init?.signal ?? undefined);
          return u.includes("cursor=2-b")
            ? new Promise<Response>((res) => {
                release = res;
              })
            : Promise.resolve(ok({ rows: mk(["1-a", "2-b"]), next: "2-b" }));
        }
        return shaped(() => ok({ rows: mk(["1-a"]), next: "" }), u);
      }),
    );
    const { unmount } = render(
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter initialEntries={["/logs?range=24h"]}>
          <LogsPage />
        </MemoryRouter>
      </QueryClientProvider>,
    );
    await screen.findByText("ip-1-a");
    fireEvent.click(screen.getByRole("button", { name: "Dışa Aktar" }));
    await waitFor(() => expect(calls.some((u) => u.includes("cursor=2-b"))).toBe(true));
    unmount();
    expect(signals[1]?.aborted).toBe(true);
    release(ok({ rows: mk(["3-c"]), next: "" }));
    await new Promise((r) => setTimeout(r, 50));
    expect(dl).not.toHaveBeenCalled();
    expect(calls.filter((u) => u.includes("limit=500"))).toHaveLength(2);
  });
});

describe("Sayfa boyutu (ps) ve filtreli toplam", () => {
  const withCount = (total: number | null, rows = mk(["1-a", "2-b"])) => (u: string) =>
    u.startsWith("/api/logs/count?") ? ok({ total }) : u.startsWith("/api/logs/counts") ? ok(COUNTS) : ok({ rows, next: "" });
  const countCalls = (fetchMock: ReturnType<typeof setup>["fetchMock"]) =>
    fetchMock.mock.calls.map((c) => String(c[0])).filter((u) => u.startsWith("/api/logs/count?"));

  it("ps=100 URL'den okunur ve limit=100 gönderilir", async () => {
    const { logCalls } = setup(withCount(null), "/logs?range=24h&ps=100");
    await screen.findByText("ip-1-a");
    expect(logCalls()[0]).toContain("limit=100");
    expect(logCalls()[0]).not.toContain("ps=");
    expect(screen.getByLabelText("Sayfa boyutu")).toHaveValue("100");
  });

  it.each(["7", "abc", "1e2", "0100"])("geçersiz ps=%s varsayılana düşer ve API'ye iletilmez", async (bad) => {
    const { logCalls, fetchMock } = setup(withCount(null), `/logs?range=24h&ps=${bad}`);
    await screen.findByText("ip-1-a");
    expect(logCalls()[0]).toContain("limit=50");
    expect(fetchMock.mock.calls.map((c) => String(c[0])).filter((u) => u.includes("ps="))).toHaveLength(0);
  });

  it("boyut değişince ps yazılır, varsayılana dönünce silinir; diğer parametreler korunur; 1. sayfaya döner", async () => {
    const { logCalls } = setup(
      (u) =>
        !u.startsWith("/api/logs?")
          ? withCount(null)(u)
          : u.includes("cursor=2-b")
            ? ok({ rows: mk(["3-c"]), next: "" })
            : ok({ rows: mk(["1-a", "2-b"]), next: "2-b" }),
      "/logs?range=24h&tab=traffic",
    );
    await screen.findByText("ip-1-a");
    fireEvent.click(screen.getByRole("button", { name: "Sonraki" }));
    await screen.findByText("ip-3-c");
    fireEvent.change(screen.getByLabelText("Sayfa boyutu"), { target: { value: "25" } });
    await waitFor(() => expect(screen.getByTestId("loc").textContent).toContain("ps=25"));
    expect(screen.getByTestId("loc").textContent).toContain("tab=traffic");
    await waitFor(() => expect(logCalls().at(-1)).toContain("limit=25"));
    expect(logCalls().at(-1)).not.toContain("cursor=");
    fireEvent.change(screen.getByLabelText("Sayfa boyutu"), { target: { value: "50" } });
    await waitFor(() => expect(screen.getByTestId("loc").textContent).not.toContain("ps="));
    expect(screen.getByTestId("loc").textContent).toContain("tab=traffic");
  });

  it("toplam /api/logs/count'tan gelir ve sayfa ile aynı filtresi kullanır", async () => {
    const { fetchMock, logCalls } = setup(withCount(1234), "/logs?range=24h&tab=traffic&f=srcip:10.0.0.1&q=x&ps=25");
    expect(await screen.findByText("1–2 / 1.234 log gösteriliyor")).toBeInTheDocument();
    await waitFor(() => expect(countCalls(fetchMock)).toHaveLength(1));
    const c = new URLSearchParams(countCalls(fetchMock)[0].split("?")[1]);
    const l = new URLSearchParams(logCalls()[0].split("?")[1]);
    l.delete("limit");
    expect(c.toString()).toBe(l.toString());
    expect(c.has("limit")).toBe(false);
    expect(c.has("cursor")).toBe(false);
  });

  it("total null ise toplam gizlenir", async () => {
    const { fetchMock } = setup(withCount(null), "/logs?range=24h&q=x");
    expect(await screen.findByText("1–2 log gösteriliyor")).toBeInTheDocument();
    await waitFor(() => expect(countCalls(fetchMock)).toHaveLength(1));
    expect(screen.queryByText(/ \/ .* log gösteriliyor/)).toBeNull();
  });
});
