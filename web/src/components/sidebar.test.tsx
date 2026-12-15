import { fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Sidebar } from "./Sidebar";

function mockMe(role: "yonetici" | "izleyici") {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string) => {
      if (url === "/api/auth/me") return new Response(JSON.stringify({ data: { username: "u", role } }), { status: 200 });
      return new Response(JSON.stringify({ data: [] }), { status: 200 });
    }),
  );
}

function setup(initial = "/", role: "yonetici" | "izleyici" = "yonetici") {
  mockMe(role);
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[initial]}>
        <Sidebar />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

beforeEach(() => localStorage.clear());
afterEach(() => vi.unstubAllGlobals());

describe("Sidebar", () => {
  it("üç grup başlığı render edilir", () => {
    setup();
    for (const name of ["İzleme", "Ağ", "Yönetim"]) {
      expect(screen.getByRole("button", { name })).toHaveAttribute("aria-expanded");
    }
  });

  it("grup başlığı aria-expanded değiştirir ve öğeleri gizler/gösterir", () => {
    setup("/");
    const head = screen.getByRole("button", { name: "Ağ" });
    expect(head).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByRole("link", { name: "Cihazlar" })).toBeInTheDocument();
    fireEvent.click(head);
    expect(head).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("link", { name: "Cihazlar" })).toBeNull();
    expect(JSON.parse(localStorage.getItem("kyr.nav.open")!).network).toBe(false);
    fireEvent.click(head);
    expect(screen.getByRole("link", { name: "Cihazlar" })).toBeInTheDocument();
  });

  it("etkin rotanın grubu, kayıtlı kapalı olsa da açıktır", () => {
    localStorage.setItem("kyr.nav.open", JSON.stringify({ network: false, monitor: false }));
    setup("/devices");
    expect(screen.getByRole("button", { name: "Ağ" })).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByRole("link", { name: "Cihazlar" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "İzleme" })).toHaveAttribute("aria-expanded", "false");
  });

  it("daraltılmış kipte etiketler gizlenir, aria-label kalır", () => {
    setup("/");
    fireEvent.click(screen.getByRole("button", { name: "Menüyü daralt" }));
    expect(localStorage.getItem("kyr.nav.collapsed")).toBe("1");
    expect(screen.queryByText("Cihazlar")).toBeNull();
    expect(screen.getByRole("link", { name: "Cihazlar" })).toHaveAttribute("title", "Cihazlar");
    expect(screen.getByRole("link", { name: "Cihazlar" })).toHaveAttribute("aria-label", "Cihazlar");
  });

  it("izleyici Ayarlar alt öğelerini görmez, yönetici görür", async () => {
    const v = setup("/settings", "izleyici");
    await screen.findByRole("link", { name: "Ayarlar" });
    expect(screen.queryByRole("link", { name: "Kullanıcılar" })).toBeNull();
    expect(screen.queryByRole("link", { name: "Yedekler" })).toBeNull();
    v.unmount();
    setup("/settings", "yonetici");
    expect(await screen.findByRole("link", { name: "Kullanıcılar" })).toHaveAttribute("href", expect.stringContaining("tab=users"));
    expect(screen.getByRole("link", { name: "Yedekler" })).toBeInTheDocument();
  });

  it("log sekme bağlantıları tab=traffic içerir ve süzgeci korur", () => {
    setup("/logs?range=7d&devid=FG1");
    const href = screen.getByRole("link", { name: "Trafik" }).getAttribute("href")!;
    expect(href).toContain("tab=traffic");
    expect(href).toContain("range=7d");
    expect(href).toContain("devid=FG1");
  });
});

describe("Layout çekmecesi", () => {
  it("hamburger açar, Escape ve rota değişimi kapatır", async () => {
    const { Layout } = await import("./Layout");
    const { Route, Routes } = await import("react-router");
    mockMe("yonetici");
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={["/"]}>
          <Routes>
            <Route element={<Layout />}>
              <Route index element={<p>ana</p>} />
              <Route path="devices" element={<p>cihaz</p>} />
            </Route>
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    );
    const nav = screen.getByRole("navigation", { name: "Ana menü" });
    expect(nav).not.toHaveClass("drawer-open");
    fireEvent.click(screen.getByRole("button", { name: "Menüyü aç" }));
    expect(nav).toHaveClass("drawer-open");
    fireEvent.keyDown(document, { key: "Escape" });
    expect(nav).not.toHaveClass("drawer-open");
    fireEvent.click(screen.getByRole("button", { name: "Menüyü aç" }));
    fireEvent.click(screen.getByRole("link", { name: "Cihazlar" }));
    expect(await screen.findByText("cihaz")).toBeInTheDocument();
    expect(nav).not.toHaveClass("drawer-open");
  });
});
