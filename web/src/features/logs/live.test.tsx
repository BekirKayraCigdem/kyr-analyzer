import { act, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LogsPage } from "./LogsPage";
import { freshCount } from "./useLive";

vi.mock("../../components/ui/viz/SparkArea", () => ({ SparkArea: () => null }));

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["setInterval", "clearInterval", "Date"] });
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(400);
  vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(32);
});
afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const ok = (data: unknown) => new Response(JSON.stringify({ data }), { status: 200 });

function setup(path = "/logs?range=24h") {
  let n = 0;
  let hold: Promise<void> | null = null;
  const fetchMock = vi.fn(async (url: string) => {
    if (!url.startsWith("/api/logs?")) return new Response(JSON.stringify({ meta: { from: 0, to: 1, step: 60_000, source: "raw" }, data: [] }), { status: 200 });
    n++;
    const ids = url.includes("cursor=") ? ["z"] : Array.from({ length: n + 1 }, (_, i) => `k${n - i}`); // her yenilemede başa bir kayıt eklenir
    if (hold) await hold;
    return ok({ rows: ids.map((id) => ({ id, ts: 1, srcip: `ip-${id}` })), next: "c" });
  });
  vi.stubGlobal("fetch", fetchMock);
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter initialEntries={[path]}><LogsPage /></MemoryRouter>
    </QueryClientProvider>,
  );
  const count = (prefix: string) => fetchMock.mock.calls.filter((c) => c[0].startsWith(prefix)).length;
  return { rows: () => count("/api/logs?"), totals: () => count("/api/logs/count?"), setHold: (p: Promise<void> | null) => (hold = p) };
}
const tick = (ms: number) => act(async () => void vi.advanceTimersByTime(ms));
const choose = (v: string) => fireEvent.change(screen.getByLabelText("Canlı izleme"), { target: { value: v } });

describe("Canlı log izleme", () => {
  it("seçilen aralıkla yeniler, yenilenirken eski satırlar kalır, kapatınca durur", async () => {
    const s = setup();
    await screen.findByText("ip-k1");
    await tick(60_000);
    expect(s.rows()).toBe(1); // kapalıyken kendiliğinden yenilenmez
    choose("10");
    let free = () => {};
    s.setHold(new Promise((r) => (free = r)));
    await tick(10_000);
    expect(s.rows()).toBe(2);
    expect(screen.getByText("ip-k1")).toBeInTheDocument();
    await tick(10_000);
    expect(s.rows()).toBe(2); // yanıt gelmeden ikinci istek atılmaz
    s.setHold(null);
    await act(async () => free());
    expect(await screen.findByText("ip-k2")).toBeInTheDocument();
    expect(await screen.findByText(/Canlı · son yenileme .* · 1 yeni kayıt/)).toBeInTheDocument();
    choose("0");
    await tick(60_000);
    expect(s.rows()).toBe(2);
    expect(screen.queryByTestId("live-status")).toBeNull();
  });

  it("toplam gibi ağır sorguları dakikada bir yeniler", async () => {
    const s = setup();
    await screen.findByText("ip-k1");
    choose("30");
    const before = s.totals();
    await tick(30_000);
    await screen.findByText("ip-k2");
    expect(s.totals()).toBe(before);
    await tick(30_000);
    await screen.findByText("ip-k3");
    expect(s.totals()).toBe(before + 1);
  });

  it("ikinci sayfada duraklar, sabit aralıkta açılamaz", async () => {
    const s = setup();
    await screen.findByText("ip-k1");
    choose("10");
    fireEvent.click(screen.getByRole("button", { name: "Sonraki" }));
    await screen.findByText("ip-z");
    const n = s.rows();
    await tick(10_000);
    expect(s.rows()).toBe(n);
    expect(screen.getByTestId("live-status")).toHaveTextContent("Duraklatıldı");
  });

  it("başı sonu belli aralıkta kapalıdır", async () => {
    setup("/logs?from=1000&to=2000");
    await screen.findByText("ip-k1");
    expect(screen.getByLabelText("Canlı izleme")).toBeDisabled();
  });

  it("yeni kayıt sayısı", () => {
    expect([freshCount(["a", "b"], ["c", "a"]), freshCount(["a"], ["b", "c"]), freshCount([], ["a"])]).toEqual([{ n: 1, more: false }, { n: 2, more: true }, { n: 1, more: false }]);
  });
});
