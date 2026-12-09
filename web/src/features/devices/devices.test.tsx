import { render, screen, fireEvent } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { DevicesPage } from "./DevicesPage";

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

function setup() {
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    if (u.startsWith("/api/devices")) return env([dev("A", 10 * 60000), dev("B", 60000)]);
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

afterEach(() => vi.unstubAllGlobals());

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
});
