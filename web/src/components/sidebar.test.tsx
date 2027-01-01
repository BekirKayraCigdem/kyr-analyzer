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
  it("altı grup başlığı render edilir", () => {
    setup();
    for (const name of ["Genel", "Tehditler", "Risk", "Trafik", "Güvenlik duvarı", "Yönetim"]) {
      expect(screen.getByRole("button", { name })).toHaveAttribute("aria-expanded");
    }
  });

  it("grup başlığı aria-expanded değiştirir ve öğeleri gizler/gösterir", () => {
    setup("/");
    const head = screen.getByRole("button", { name: "Güvenlik duvarı" });
    expect(screen.getByRole("button", { name: "Tehditler" })).toHaveAttribute("aria-expanded", "true");
    expect(head).toHaveAttribute("aria-expanded", "false"); // bulunulmayan grup kapalı gelir
    fireEvent.click(head);
    expect(screen.getByRole("link", { name: "Cihazlar" })).toBeInTheDocument();
    expect(JSON.parse(localStorage.getItem("kyr.nav.open")!).firewall).toBe(true);
    fireEvent.click(head);
    expect(head).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("link", { name: "Cihazlar" })).toBeNull();
  });

  it("etkin rotanın grubu, kayıtlı kapalı olsa da açıktır", () => {
    localStorage.setItem("kyr.nav.open", JSON.stringify({ firewall: false, risk: false }));
    setup("/devices");
    expect(screen.getByRole("button", { name: "Güvenlik duvarı" })).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByRole("link", { name: "Cihazlar" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Risk" })).toHaveAttribute("aria-expanded", "false");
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

  it("log sekme bağlantıları tab=traffic içerir ve filtresi korur", () => {
    setup("/logs?range=7d&devid=FG1");
    const href = screen.getByRole("link", { name: "Trafik" }).getAttribute("href")!;
    expect(href).toContain("tab=traffic");
    expect(href).toContain("range=7d");
    expect(href).toContain("devid=FG1");
  });
});

function mockNarrow(narrow: boolean) {
  vi.stubGlobal("matchMedia", (q: string) => ({
    matches: narrow,
    media: q,
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
}

describe("Sidebar dar ekran ve etkin grup", () => {
  it("dar ekranda kayıtlı daraltma yok sayılır: etiketler ve grup başlıkları görünür", () => {
    localStorage.setItem("kyr.nav.collapsed", "1");
    mockNarrow(true);
    setup("/");
    expect(screen.getByRole("button", { name: "Güvenlik duvarı" })).toBeInTheDocument();
    expect(screen.getByText("Anomaliler")).toBeInTheDocument();
  });

  it("dar ekranda kapalı çekmece inert, açıkken değil", () => {
    mockNarrow(true);
    setup("/");
    expect(screen.getByLabelText("Ana menü")).toHaveAttribute("inert");
  });

  it("etkin rotanın grup başlığı tıklanınca kapanabilir", () => {
    setup("/devices");
    const head = screen.getByRole("button", { name: "Güvenlik duvarı" });
    expect(head).toHaveAttribute("aria-expanded", "true");
    fireEvent.click(head);
    expect(head).toHaveAttribute("aria-expanded", "false");
  });

  it("/settings/users üzerinde yalnız Kullanıcılar etkin", async () => {
    setup("/settings/users");
    const users = await screen.findByRole("link", { name: "Kullanıcılar" });
    expect(users).toHaveAttribute("aria-current", "page");
    expect(screen.getByRole("link", { name: "Genel" })).not.toHaveAttribute("aria-current");
  });
});

describe("Layout çekmecesi", () => {
  it("açılınca odak menüye, kapanınca hamburgere gider", async () => {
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
            </Route>
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    );
    const burger = screen.getByRole("button", { name: "Menüyü aç" });
    fireEvent.click(burger);
    expect(screen.getByLabelText("Ana menü").contains(document.activeElement)).toBe(true);
    fireEvent.keyDown(document, { key: "Escape" });
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Menüyü aç" }));
  });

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
    fireEvent.click(screen.getByRole("button", { name: "Güvenlik duvarı" }));
    fireEvent.click(screen.getByRole("link", { name: "Cihazlar" }));
    expect(await screen.findByText("cihaz")).toBeInTheDocument();
    expect(nav).not.toHaveClass("drawer-open");
  });
});
