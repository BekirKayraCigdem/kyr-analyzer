import { render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AppRoutes } from "./router";

afterEach(() => vi.unstubAllGlobals());

describe("AppRoutes", () => {
  it("bilinmeyen adreste menüyle birlikte açıklama gösterir", async () => {
    vi.stubGlobal("fetch", vi.fn(async (u: string) =>
      u.startsWith("/api/auth/me")
        ? new Response(JSON.stringify({ data: { username: "admin", role: "yonetici" } }))
        : new Response(JSON.stringify({ error: "yok" }), { status: 500 })));
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter initialEntries={["/boyle-bir-sayfa-yok"]}><AppRoutes /></MemoryRouter>
      </QueryClientProvider>,
    );
    expect(await screen.findByText("Sayfa bulunamadı")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Genel bakışa dön" })).toHaveAttribute("href", "/");
    expect(screen.getByRole("navigation", { name: "Ana menü" })).toBeInTheDocument();
  });
});
