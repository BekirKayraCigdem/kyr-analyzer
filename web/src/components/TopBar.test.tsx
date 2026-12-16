import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TopBar } from "./TopBar";

function Where() {
  const l = useLocation();
  return <div data-testid="where">{l.pathname + l.search}</div>;
}

function mockApi(alive: boolean) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      if (url === "/api/auth/me") return new Response(JSON.stringify({ data: { username: "kayra", role: "yonetici" } }), { status: 200 });
      if (url.startsWith("/api/system")) return new Response(JSON.stringify({ data: { collector_alive: alive } }), { status: 200 });
      if (url.startsWith("/api/devices"))
        return new Response(
          JSON.stringify({ data: [{ devid: "FG1", devname: "merkez" }, { devid: "FG2", devname: "" }] }),
          { status: 200 },
        );
      return new Response(null, { status: 204 });
    }),
  );
}

function setup(initial = "/") {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[initial]}>
        <TopBar />
        <Where />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

afterEach(() => vi.unstubAllGlobals());

describe("TopBar", () => {
  it("collector ölüyse uyarı gösterir", async () => {
    mockApi(false);
    setup();
    expect(await screen.findByRole("alert")).toHaveTextContent("collector yanıt vermiyor");
  });

  it("collector canlıysa uyarı yok", async () => {
    mockApi(true);
    setup();
    expect(await screen.findByText("collector çalışıyor")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("zaman seçiciden 7d seçilince URL range=7d olur", async () => {
    mockApi(true);
    setup("/logs?devid=FG1");
    fireEvent.click(screen.getByRole("button", { name: /Zaman aralığı/ }));
    fireEvent.click(screen.getByRole("button", { name: "Son 7 gün" }));
    await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("range=7d"));
    expect(screen.getByTestId("where")).toHaveTextContent("devid=FG1");
  });

  it("cihaz seçimi URL'ye devid yazar; Tüm cihazlar temizler", async () => {
    mockApi(true);
    setup("/");
    fireEvent.click(screen.getByRole("button", { name: /Cihaz/ }));
    fireEvent.click(await screen.findByLabelText("merkez"));
    fireEvent.click(screen.getByLabelText("FG2"));
    await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("devid=FG1&devid=FG2"));
    fireEvent.click(screen.getByLabelText("Tüm cihazlar"));
    await waitFor(() => expect(screen.getByTestId("where").textContent).not.toContain("devid"));
  });

  it("dışarı tıklayınca cihaz popover'ı kapanır", async () => {
    mockApi(true);
    setup("/");
    fireEvent.click(screen.getByRole("button", { name: /Cihaz/ }));
    expect(await screen.findByRole("group", { name: "Cihaz seçimi" })).toBeInTheDocument();
    fireEvent.pointerDown(screen.getByTestId("where"));
    expect(screen.queryByRole("group", { name: "Cihaz seçimi" })).toBeNull();
  });

  it("kullanıcı adını ve rolünü gösterir", async () => {
    mockApi(true);
    setup();
    fireEvent.click(await screen.findByRole("button", { name: /kayra/ }));
    expect(screen.getByText("Yönetici")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Parolamı değiştir" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Çıkış" })).toBeInTheDocument();
  });
});
