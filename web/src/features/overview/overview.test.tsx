import { render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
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
});
