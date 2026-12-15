import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { SettingsPage } from "./SettingsPage";
// @ts-ignore node tipleri yüklü değil; testler node üzerinde çalışır
import { readFileSync } from "node:fs";

const appCss = readFileSync("src/styles/app.css", "utf8");
const themeCss = readFileSync("src/styles/theme.css", "utf8");

afterEach(() => vi.unstubAllGlobals());

describe("SettingsPage /settings/users sekmeleri", () => {
  it("Genel sekmesi /settings/users üzerinde seçilebilir", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        if (url === "/api/auth/me") return new Response(JSON.stringify({ data: { username: "k", role: "yonetici" } }), { status: 200 });
        return new Response(JSON.stringify({ error: "iç hata" }), { status: 500 });
      }),
    );
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={["/settings/users"]}>
          <SettingsPage initialTab="users" />
        </MemoryRouter>
      </QueryClientProvider>,
    );
    const users = await screen.findByRole("tab", { name: "Kullanıcılar" });
    expect(users).toHaveAttribute("aria-selected", "true");
    fireEvent.click(screen.getByRole("tab", { name: "Genel" }));
    expect(screen.getByRole("tab", { name: "Genel" })).toHaveAttribute("aria-selected", "true");
    expect(screen.getByRole("tab", { name: "Kullanıcılar" })).toHaveAttribute("aria-selected", "false");
  });
});

describe("tema kontrastı", () => {
  it("birincil ve tehlike düğmeleri --on-accent/--on-danger kullanır, iki temada tanımlıdır", () => {
    expect(appCss).toMatch(/button\.primary\s*{[^}]*color:\s*var\(--on-accent\)/);
    expect(appCss).toMatch(/button\.danger:hover[^{]*{[^}]*color:\s*var\(--on-danger\)/);
    expect(themeCss.match(/--on-accent:/g)?.length).toBe(2);
    expect(themeCss.match(/--on-danger:/g)?.length).toBe(2);
  });
});
