import { render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { apiGet } from "../api/client";
import { AuthGate } from "./AuthGate";
import { SessionGuard } from "./router";

function Where() {
  const l = useLocation();
  return <div data-testid="where">{l.pathname + l.search}</div>;
}

function Data() {
  useQuery({ queryKey: ["x"], queryFn: () => apiGet("/api/x"), retry: false });
  return <div>içerik</div>;
}

function setup(initial: string, page = <div>içerik</div>) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[initial]}>
        <SessionGuard />
        <Routes>
          <Route path="/login" element={<Where />} />
          <Route element={<AuthGate />}>
            <Route path="/logs" element={page} />
          </Route>
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

afterEach(() => vi.unstubAllGlobals());

describe("AuthGate", () => {
  it("me 401 verirse /login'e next ile yönlendirir", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ error: "oturum gerekli" }), { status: 401 })));
    setup("/logs?range=7d");
    await waitFor(() =>
      expect(screen.getByTestId("where")).toHaveTextContent("/login?next=%2Flogs%3Frange%3D7d"),
    );
  });

  it("oturum varsa içeriği gösterir", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ data: { username: "a" } }), { status: 200 })));
    setup("/logs");
    expect(await screen.findByText("içerik")).toBeInTheDocument();
  });

  it("sonradan herhangi bir sorgu 401 alırsa /login'e döner", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) =>
        url.startsWith("/api/auth/me")
          ? new Response(JSON.stringify({ data: { username: "a" } }), { status: 200 })
          : new Response(JSON.stringify({ error: "oturum süresi doldu" }), { status: 401 }),
      ),
    );
    setup("/logs", <Data />);
    await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("/login?next=%2Flogs"));
  });
});
