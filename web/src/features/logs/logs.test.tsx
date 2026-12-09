import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { LogsPage } from "./LogsPage";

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
const bad = (status: number, error: string) => new Response(JSON.stringify({ error }), { status });

function Loc() {
  return <div data-testid="loc">{useLocation().search}</div>;
}

function setup(handler: (url: string) => Response, path = "/logs?range=24h") {
  const fetchMock = vi.fn(async (url: string) => handler(url));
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

  it("sona ulaşılınca cursor ile ikinci istek atılır, next boşken atılmaz", async () => {
    const { logCalls } = setup((u) =>
      u.includes("cursor=2-b") ? ok({ rows: mk(["3-c"]), next: "" }) : ok({ rows: mk(["1-a", "2-b"]), next: "2-b" }),
    );
    expect(await screen.findByText("ip-3-c")).toBeInTheDocument();
    expect(screen.getByText("ip-1-a")).toBeInTheDocument();
    await new Promise((r) => setTimeout(r, 50));
    const calls = logCalls();
    expect(calls).toHaveLength(2);
    expect(calls[0]).toContain("limit=200");
    expect(calls[0]).not.toContain("cursor=");
    expect(calls[1]).toContain("cursor=2-b");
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
    setup(() => bad(400, "geçersiz alan: x"));
    expect(await screen.findByRole("alert")).toHaveTextContent("geçersiz alan: x");
    expect(screen.getByText("Log Gezgini")).toBeInTheDocument();
  });

  it("sonuç yoksa boş durum metni görünür", async () => {
    setup(() => ok({ rows: [], next: "" }));
    expect(await screen.findByText("Bu aralıkta eşleşen log yok")).toBeInTheDocument();
  });

  it("sütun seçimi URL'ye yazılır, varsayılana dönüş siler", async () => {
    setup(() => ok({ rows: mk(["1-a"]), next: "" }));
    await screen.findByText("ip-1-a");
    fireEvent.click(screen.getByLabelText("duration"));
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
});
