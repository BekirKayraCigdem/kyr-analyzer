import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { I18nProvider } from "../../i18n";
import { LoginPage } from "./LoginPage";

function Where() {
  const l = useLocation();
  return <div data-testid="where">{l.pathname + l.search}</div>;
}

function setup(initial = "/login") {
  const qc = new QueryClient();
  render(
    <QueryClientProvider client={qc}>
      <I18nProvider>
        <MemoryRouter initialEntries={[initial]}>
          <Routes>
            <Route path="/login" element={<LoginPage />} />
            <Route path="*" element={<Where />} />
          </Routes>
        </MemoryRouter>
      </I18nProvider>
    </QueryClientProvider>,
  );
}

function fill() {
  fireEvent.change(screen.getByLabelText("Kullanıcı adı"), { target: { value: "admin" } });
  fireEvent.change(screen.getByLabelText("Parola"), { target: { value: "yanlis" } });
  fireEvent.click(screen.getByRole("button", { name: "Giriş yap" }));
}

afterEach(() => {
  vi.unstubAllGlobals();
  localStorage.removeItem("kyr.lang");
});

describe("LoginPage", () => {
  it("bölünmüş ekran: marka paneli, form kartı ve dil anahtarı görünür; dil değişince metinler değişir", () => {
    localStorage.removeItem("kyr.lang");
    setup();
    expect(screen.getByRole("heading", { name: "kyr-analyzer" })).toBeInTheDocument();
    expect(screen.getByText("Güvenlik loglarınız tek ekranda.")).toBeInTheDocument();
    const group = screen.getByRole("group", { name: "Dil" });
    expect(within(group).getByRole("button", { name: "TR" })).toHaveAttribute("aria-pressed", "true");
    fireEvent.click(within(group).getByRole("button", { name: "EN" }));
    expect(screen.getByLabelText("Username")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Sign in" })).toBeInTheDocument();
  });

  it("hatalı parolada API'nin mesajını gösterir", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify({ error: "kullanıcı adı veya parola hatalı" }), { status: 401 })),
    );
    setup();
    fill();
    expect(await screen.findByRole("alert")).toHaveTextContent("kullanıcı adı veya parola hatalı");
  });

  it("429 mesajını gösterir", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify({ error: "çok fazla başarısız deneme, daha sonra tekrar deneyin" }), { status: 429 })),
    );
    setup();
    fill();
    expect(await screen.findByRole("alert")).toHaveTextContent("çok fazla başarısız deneme");
  });

  it("204 gelince next adresine gider", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(null, { status: 204 })));
    setup("/login?next=%2Flogs%3Frange%3D7d");
    fill();
    await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("/logs?range=7d"));
  });

  it.each([
    ["//evil.example"],
    ["/\\evil.example"],
    ["/\t/evil.example"],
    ["https://evil.example"],
    ["/.//evil.example"],
    ["/LOGIN"],
  ])("dış adrese yönlendirmez: %j", async (payload) => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(null, { status: 204 })));
    setup(`/login?next=${encodeURIComponent(payload)}`);
    fill();
    await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent(/^\/$/));
  });
});
