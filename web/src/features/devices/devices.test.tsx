import { act, render, screen, fireEvent } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DevicesPage } from "./DevicesPage";
import { DeviceTable } from "./DeviceTable";
import type { Device } from "../../api/types";

vi.mock("../../components/Chart", () => ({ Chart: () => <div data-testid="chart" /> }));

const meta = { from: 0, to: 1, source: "hour", step: 3600000 };
const env = (data: unknown) => new Response(JSON.stringify({ meta, data }), { status: 200 });
const dev = (devid: string, agoMs: number) => ({
  devid, devname: devid === "B" ? "" : `fw-${devid}`, source_ip: "10.0.0.1", transport: "udp",
  first_seen: Date.now() - 86400000, last_seen: Date.now() - agoMs, logs_24h: 1200, bytes_24h: 2048, eps_1h: 0.5,
});

function Loc() {
  const l = useLocation();
  return <div data-testid="loc">{l.pathname + l.search}</div>;
}

function setup(rows?: () => unknown) {
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    if (u.startsWith("/api/devices")) return env(rows ? rows() : [dev("A", 10 * 60000 + 5000), dev("B", 90000)]);
    return env([]);
  }));
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={["/devices?range=24h"]}>
        <DevicesPage />
        <Loc />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe("Cihazlar", () => {
  it("5 dk'dan eski cihazda sessiz rozeti çıkar, yenide çıkmaz", async () => {
    setup();
    const a = (await screen.findByText("fw-A")).closest("tr")!;
    const b = screen.getByText("B", { selector: "td strong" }).closest("tr")!;
    expect(a).toHaveTextContent("sessiz");
    expect(a).toHaveTextContent("10 dk önce");
    expect(b).not.toHaveTextContent("sessiz");
    expect(b).toHaveTextContent("1 dk önce");
  });

  it("satır tıklaması devid'i ayarlayıp Genel Bakış'a gider", async () => {
    setup();
    fireEvent.click((await screen.findByText("fw-A")).closest("tr")!);
    const loc = screen.getByTestId("loc").textContent!;
    const u = new URL(loc, "http://x");
    expect(u.pathname).toBe("/");
    expect(u.searchParams.getAll("devid")).toEqual(["A"]);
    expect(u.searchParams.get("range")).toBe("24h");
  });

  it("Enter tuşu satırı seçer", async () => {
    setup();
    const row = (await screen.findByText("fw-A")).closest("tr")!;
    expect(row).toHaveAttribute("tabindex", "0");
    fireEvent.keyDown(row, { key: "Enter" });
    expect(new URL(screen.getByTestId("loc").textContent!, "http://x").searchParams.getAll("devid")).toEqual(["A"]);
  });

  it("zaman ilerleyince sessiz rozeti kendiliğinden çıkar", async () => {
    vi.useFakeTimers({ toFake: ["Date", "setInterval", "clearInterval"] });
    setup(() => [dev("A", 4 * 60000 + 50000)]);
    const row = (await screen.findByText("fw-A")).closest("tr")!;
    expect(row).not.toHaveTextContent("sessiz");
    act(() => {
      vi.advanceTimersByTime(30_000);
    });
    expect(row).toHaveTextContent("sessiz");
  });

  it("cihaz yoksa Cihaz yok yazar", async () => {
    setup(() => []);
    expect(await screen.findByText("Cihaz yok")).toBeInTheDocument();
  });
});

describe("DeviceTable sınırı", () => {
  const d = (last: number): Device => ({ devid: "X", devname: "", source_ip: "", transport: "", first_seen: 0, last_seen: last, logs_24h: 0, bytes_24h: 0, eps_1h: 0 });
  it("tam 5 dk rozet göstermez, 5 dk 1 ms gösterir", () => {
    const now = 10_000_000;
    const { rerender } = render(<DeviceTable rows={[d(now - 300_000)]} now={now} onSelect={() => {}} />);
    expect(screen.queryByText("sessiz")).toBeNull();
    rerender(<DeviceTable rows={[d(now - 300_001)]} now={now} onSelect={() => {}} />);
    expect(screen.getByText("sessiz")).toBeInTheDocument();
  });
});
