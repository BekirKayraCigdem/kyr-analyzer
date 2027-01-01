import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Breadcrumb } from "./Breadcrumb";
import { CommandPalette } from "./CommandPalette";
import { NotificationsBell } from "./NotificationsBell";
import { AppRoutes } from "../app/router";

function Where() {
  const l = useLocation();
  return <div data-testid="where">{l.pathname + l.search}</div>;
}

type Feed = { active: unknown[]; events: unknown[] } | "error";

function mockApi(feed: Feed = { active: [], events: [] }) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      if (url === "/api/auth/me") return new Response(JSON.stringify({ data: { username: "kayra", role: "yonetici" } }), { status: 200 });
      if (url.startsWith("/api/alerts/feed")) {
        if (feed === "error") return new Response(JSON.stringify({ error: "x" }), { status: 500 });
        return new Response(JSON.stringify({ data: feed }), { status: 200 });
      }
      if (url.startsWith("/api/devices"))
        return new Response(JSON.stringify({ data: [{ devid: "FG1", devname: "merkez" }] }), { status: 200 });
      return new Response(JSON.stringify({ data: [] }), { status: 200 });
    }),
  );
}

function wrap(ui: React.ReactNode, initial = "/") {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[initial]}>
        {ui}
        <Where />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

beforeEach(() => localStorage.clear());
afterEach(() => vi.unstubAllGlobals());

describe("Breadcrumb", () => {
  it("/devices için grup › sayfa", () => {
    wrap(<Breadcrumb />, "/devices");
    expect(screen.getByRole("navigation", { name: "Konum" })).toHaveTextContent("Güvenlik duvarıCihazlar");
  });
});

describe("CommandPalette", () => {
  function open() {
    mockApi();
    wrap(<CommandPalette />, "/");
    fireEvent.keyDown(document, { key: "k", ctrlKey: true });
  }

  it("Ctrl+K açar, yazınca süzer, Enter gezdirir", async () => {
    open();
    const input = await screen.findByRole("combobox");
    expect(screen.getByText("Loglar")).toBeInTheDocument();
    fireEvent.change(input, { target: { value: "cihaz" } });
    await waitFor(() => expect(screen.queryByText("Loglar")).toBeNull());
    fireEvent.keyDown(input, { key: "Enter" });
    await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("/devices"));
    await waitFor(() => expect(screen.queryByRole("combobox")).toBeNull());
  });

  it("Esc kapatır ve odak tetikleyiciye döner", async () => {
    open();
    const input = await screen.findByRole("combobox");
    fireEvent.keyDown(input, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("combobox")).toBeNull());
    await waitFor(() => expect(screen.getByRole("button", { name: /Ara/ })).toHaveFocus());
  });

  it("geçerli IP sorgusu 'IP sorgula' öğesi gösterir ve ip= açar", async () => {
    open();
    const input = await screen.findByRole("combobox");
    fireEvent.change(input, { target: { value: "10.1.2.3" } });
    const item = await screen.findByText("IP sorgula: 10.1.2.3");
    fireEvent.click(item);
    await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("ip=10.1.2.3"));
  });

  it("cihaz seçilince /logs?devid= açılır", async () => {
    open();
    const input = await screen.findByRole("combobox");
    fireEvent.change(input, { target: { value: "merkez" } });
    fireEvent.click(await screen.findByText("merkez"));
    await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("/logs?devid=FG1"));
  });
});

describe("NotificationsBell", () => {
  it("etkin uyarı sayısını ve listeyi gösterir", async () => {
    mockApi({
      active: [{ key: "a", rule: "disk_low", title: "Disk dolu", state: "firing", at: "2026-12-16T12:00:00Z" }],
      events: [{ key: "b", rule: "collector_down", title: "Collector durdu", state: "resolved", at: "2026-12-16T11:00:00Z" }],
    });
    wrap(<NotificationsBell />);
    const btn = await screen.findByRole("button", { name: /Bildirimler/ });
    await waitFor(() => expect(btn).toHaveTextContent("1"));
    fireEvent.click(btn);
    const pop = await screen.findByRole("dialog");
    expect(within(pop).getByText("Disk dolu")).toBeInTheDocument();
    expect(within(pop).getByText("Collector durdu")).toBeInTheDocument();
    expect(within(pop).getByRole("link", { name: "Tümünü gör" })).toHaveAttribute("href", "/#alerts");
  });

  it("boş durum", async () => {
    mockApi();
    wrap(<NotificationsBell />);
    fireEvent.click(await screen.findByRole("button", { name: /Bildirimler/ }));
    expect(await screen.findByText("Etkin uyarı yok")).toBeInTheDocument();
  });

  it("hata durumu", async () => {
    mockApi("error");
    wrap(<NotificationsBell />);
    fireEvent.click(await screen.findByRole("button", { name: /Bildirimler/ }));
    expect(await screen.findByRole("alert")).toBeInTheDocument();
  });
});

describe("router", () => {
  it("/panel eski Genel Bakış'ı çizer", async () => {
    mockApi();
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={["/panel"]}>
          <AppRoutes />
        </MemoryRouter>
      </QueryClientProvider>,
    );
    // Sayfa React.lazy ile yüklenir: ilk içe aktarma (dönüştürme) varsayılan 1 sn'yi aşabilir.
    expect(await screen.findByRole("heading", { name: "Özel panel", level: 1 }, { timeout: 10_000 })).toBeInTheDocument();
  }, 15_000);
});
