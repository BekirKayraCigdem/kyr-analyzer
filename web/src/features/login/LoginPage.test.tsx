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

  describe("iki adımlı giriş", () => {
    const CH = "a".repeat(64);
    // Sözleşme: parola doğruysa 200 {"data":{"totp_required":true,"challenge"}}; çerez yalnız /login/totp ile gelir.
    function fake(opts: { code?: string; expired?: boolean } = {}) {
      const calls: { url: string; body: Record<string, unknown> }[] = [];
      vi.stubGlobal(
        "fetch",
        vi.fn(async (url: string, init?: RequestInit) => {
          const body = JSON.parse(String(init?.body ?? "{}")) as Record<string, unknown>;
          calls.push({ url, body });
          if (url === "/api/auth/login") {
            if (typeof body.username !== "string" || typeof body.password !== "string") return new Response(JSON.stringify({ error: "bad body" }), { status: 400 });
            return new Response(JSON.stringify({ data: { totp_required: true, challenge: CH } }), { status: 200 });
          }
          if (url === "/api/auth/login/totp") {
            if (body.challenge !== CH || typeof body.code !== "string") return new Response(JSON.stringify({ error: "bad body" }), { status: 400 });
            if (opts.expired) return new Response(JSON.stringify({ error: "login expired, sign in again" }), { status: 401 });
            if (body.code === (opts.code ?? "123456")) return new Response(null, { status: 204 });
            return new Response(JSON.stringify({ error: "invalid or expired code" }), { status: 401 });
          }
          return new Response(null, { status: 404 });
        }),
      );
      return calls;
    }

    it("parola -> kod adımı -> kod gönderilir -> yönlendirir", async () => {
      const calls = fake();
      setup("/login?next=%2Flogs");
      fill();
      const code = await screen.findByLabelText("Kod");
      expect(screen.getByText("Doğrulama uygulamanızdaki 6 haneli kodu girin")).toBeInTheDocument();
      expect(code).toHaveAttribute("autocomplete", "one-time-code");
      expect(screen.queryByTestId("where")).toBeNull(); // henüz yönlenmedi
      fireEvent.change(code, { target: { value: "123456" } });
      fireEvent.click(screen.getByRole("button", { name: "Doğrula" }));
      await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent("/logs"));
      expect(calls.map((c) => c.url)).toEqual(["/api/auth/login", "/api/auth/login/totp"]);
      expect(calls[1].body).toEqual({ challenge: CH, code: "123456" });
    });

    it("kurtarma kodu yolu", async () => {
      const calls = fake({ code: "abcde-fghjk" });
      setup();
      fill();
      await screen.findByLabelText("Kod");
      fireEvent.click(screen.getByRole("button", { name: "Kurtarma kodu kullan" }));
      fireEvent.change(await screen.findByLabelText("Kurtarma kodu"), { target: { value: "abcde-fghjk" } });
      fireEvent.click(screen.getByRole("button", { name: "Doğrula" }));
      await waitFor(() => expect(screen.getByTestId("where")).toHaveTextContent(/^\/$/));
      expect(calls[1].body).toEqual({ challenge: CH, code: "abcde-fghjk" });
    });

    it("meydan okuma süresi dolunca parola adımına döner ve mesaj gösterir", async () => {
      fake({ expired: true });
      setup();
      fill();
      fireEvent.change(await screen.findByLabelText("Kod"), { target: { value: "123456" } });
      fireEvent.click(screen.getByRole("button", { name: "Doğrula" }));
      expect(await screen.findByLabelText("Parola")).toBeInTheDocument();
      expect(screen.getByRole("alert")).toHaveTextContent("Giriş süresi doldu");
      expect(screen.queryByTestId("where")).toBeNull();
    });

    it("yanlış kodda hata gösterir, yönlenmez; geri bağlantısı ilk adıma döner", async () => {
      fake();
      setup();
      fill();
      fireEvent.change(await screen.findByLabelText("Kod"), { target: { value: "999999" } });
      fireEvent.click(screen.getByRole("button", { name: "Doğrula" }));
      expect(await screen.findByRole("alert")).toHaveTextContent("Kod geçersiz ya da süresi dolmuş");
      expect(screen.queryByTestId("where")).toBeNull();
      fireEvent.click(screen.getByRole("button", { name: "Girişe dön" }));
      expect(await screen.findByLabelText("Parola")).toBeInTheDocument();
      expect(screen.queryByRole("alert")).toBeNull();
    });
  });
});
