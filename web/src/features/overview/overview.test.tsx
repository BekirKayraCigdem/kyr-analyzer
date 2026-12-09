import { render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { fireEvent } from "@testing-library/react";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { afterEach, describe, expect, it, vi } from "vitest";
import { OverviewPage } from "./OverviewPage";
import { buildSeries } from "./EventsChart";

vi.mock("../../components/Chart", () => ({ Chart: () => <div data-testid="chart" /> }));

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
    expect(times).toEqual([0, 60_000, 120_000, 180_000, 240_000, 300_000]);
    expect(series[0].data).toEqual([0, 2, 0, 0, 5, 0]);
  });
  it("kova sayısı 2000'i aşarsa doldurmadan döner", () => {
    const { times } = buildSeries([P(0), P(1e9)], { from: 0, to: 1e9, step: 1000 });
    expect(times).toEqual([0, 1e9]);
  });
});
