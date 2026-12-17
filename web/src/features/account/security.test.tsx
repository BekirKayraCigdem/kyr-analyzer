import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, Route, Routes } from "react-router";
import { I18nProvider } from "../../i18n";
import { SettingsPage } from "../settings/SettingsPage";
import { UsersPage } from "../users/UsersPage";
import { SecurityPage } from "./SecurityPage";
import { makeFake, session, validSession, type FakeOpts } from "./fakeServer";

function setup(ui: React.ReactNode, opts: FakeOpts = {}, at = "/account/security") {
  const fake = makeFake(opts);
  vi.stubGlobal("fetch", vi.fn(fake.handler));
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <I18nProvider>
        <MemoryRouter initialEntries={[at]}>
          <Routes>
            <Route path="/login" element={<div>login-page</div>} />
            <Route path="*" element={ui} />
          </Routes>
        </MemoryRouter>
      </I18nProvider>
    </QueryClientProvider>,
  );
  return fake;
}

const lastBody = (f: ReturnType<typeof makeFake>, url: string) => [...f.calls].reverse().find((c) => c.url === url)?.body;

afterEach(() => {
  vi.unstubAllGlobals();
  localStorage.removeItem("kyr.lang");
});

describe("fake sunucu sözleşmesi", () => {
  it("oturum zaman damgaları unix ms sayısıdır (backend biçimi); dizgi reddedilir", () => {
    expect(validSession(session())).toBe(true);
    expect(validSession({ ...session(), created_at: "2026-12-17T08:00:00Z" })).toBe(false);
    expect(validSession({ ...session(), last_seen: "1765960000000" })).toBe(false);
    expect(validSession({ ...session(), current: "true" })).toBe(false);
  });
});

describe("SecurityPage: 2FA", () => {
  it("açma akışı: kurulum -> kod+parola -> kurtarma kodları bir kez gösterilir", async () => {
    const f = setup(<SecurityPage />);
    fireEvent.click(await screen.findByRole("button", { name: "2FA'yı aç" }));
    const dlg = await screen.findByRole("dialog", { name: "2FA'yı aç" });
    expect(within(dlg).getByText("JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP")).toBeInTheDocument();
    await waitFor(() => expect(within(dlg).getByRole("img", { name: /QR/ })).toHaveAttribute("src", expect.stringContaining("data:image/svg+xml")));
    fireEvent.change(within(dlg).getByLabelText("6 haneli kod"), { target: { value: "123456" } });
    fireEvent.change(within(dlg).getByLabelText("Mevcut parola"), { target: { value: "pw-correct-1" } });
    fireEvent.click(within(dlg).getByRole("button", { name: "Aç" }));
    const codes = await screen.findByRole("dialog", { name: "Kurtarma kodlarınızı kaydedin" });
    expect(lastBody(f, "/api/auth/totp/enable")).toEqual({ password: "pw-correct-1", code: "123456" });
    expect(within(codes).getAllByRole("listitem")).toHaveLength(10);
    expect(within(codes).getByRole("button", { name: "Kopyala" })).toBeInTheDocument();
    expect(within(codes).getByRole("button", { name: "İndir (.txt)" })).toBeInTheDocument();
    fireEvent.keyDown(codes, { key: "Escape" });
    expect(screen.getByRole("dialog", { name: "Kurtarma kodlarınızı kaydedin" })).toBeInTheDocument();
    fireEvent.click(within(codes).getByRole("button", { name: "Kaydettim" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(await screen.findByText("Açık")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "2FA'yı kapat" })).toBeInTheDocument();
  });

  it("yanlış parolada (400) pencere açık kalır, oturum düşmez", async () => {
    setup(<SecurityPage />);
    fireEvent.click(await screen.findByRole("button", { name: "2FA'yı aç" }));
    const dlg = await screen.findByRole("dialog", { name: "2FA'yı aç" });
    fireEvent.change(within(dlg).getByLabelText("6 haneli kod"), { target: { value: "123456" } });
    fireEvent.change(within(dlg).getByLabelText("Mevcut parola"), { target: { value: "yanlis" } });
    fireEvent.click(within(dlg).getByRole("button", { name: "Aç" }));
    expect(await within(dlg).findByRole("alert")).toHaveTextContent("Mevcut parola hatalı");
    expect(screen.getByRole("dialog", { name: "2FA'yı aç" })).toBeInTheDocument();
    expect(screen.queryByText("login-page")).toBeNull();
  });

  it("kurtarma kodları penceresinde X düğmesi yoktur (yalnız 'Kaydettim' kapatır)", async () => {
    setup(<SecurityPage />, { totp: true });
    fireEvent.click(await screen.findByRole("button", { name: "Kurtarma kodlarını yenile" }));
    const dlg = await screen.findByRole("dialog", { name: "Kurtarma kodlarını yenile" });
    fireEvent.change(within(dlg).getByLabelText("6 haneli veya kurtarma kodu"), { target: { value: "654321" } });
    fireEvent.change(within(dlg).getByLabelText("Mevcut parola"), { target: { value: "pw-correct-1" } });
    fireEvent.click(within(dlg).getByRole("button", { name: "Yeni kodlar üret" }));
    const codes = await screen.findByRole("dialog", { name: "Kurtarma kodlarınızı kaydedin" });
    expect(within(codes).queryByRole("button", { name: "Kapat" })).toBeNull();
  });

  it("yanlış kodda hata gösterir ve kodları göstermez", async () => {
    setup(<SecurityPage />);
    fireEvent.click(await screen.findByRole("button", { name: "2FA'yı aç" }));
    const dlg = await screen.findByRole("dialog", { name: "2FA'yı aç" });
    fireEvent.change(within(dlg).getByLabelText("6 haneli kod"), { target: { value: "000000" } });
    fireEvent.change(within(dlg).getByLabelText("Mevcut parola"), { target: { value: "pw-correct-1" } });
    fireEvent.click(within(dlg).getByRole("button", { name: "Aç" }));
    expect(await within(dlg).findByRole("alert")).toHaveTextContent("Kod geçersiz");
    expect(screen.queryByRole("dialog", { name: "Kurtarma kodlarınızı kaydedin" })).toBeNull();
  });

  it("kapatma: parola + kod gönderir", async () => {
    const f = setup(<SecurityPage />, { totp: true });
    fireEvent.click(await screen.findByRole("button", { name: "2FA'yı kapat" }));
    const dlg = await screen.findByRole("dialog", { name: "2FA'yı kapat" });
    fireEvent.change(within(dlg).getByLabelText("6 haneli veya kurtarma kodu"), { target: { value: "654321" } });
    fireEvent.change(within(dlg).getByLabelText("Mevcut parola"), { target: { value: "pw-correct-1" } });
    fireEvent.click(within(dlg).getByRole("button", { name: "Devre dışı bırak" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(lastBody(f, "/api/auth/totp/disable")).toEqual({ password: "pw-correct-1", code: "654321" });
    expect(await screen.findByRole("button", { name: "2FA'yı aç" })).toBeInTheDocument();
  });

  it("kurtarma kodlarını yeniler ve yeni kodları gösterir", async () => {
    setup(<SecurityPage />, { totp: true });
    fireEvent.click(await screen.findByRole("button", { name: "Kurtarma kodlarını yenile" }));
    const dlg = await screen.findByRole("dialog", { name: "Kurtarma kodlarını yenile" });
    fireEvent.change(within(dlg).getByLabelText("6 haneli veya kurtarma kodu"), { target: { value: "654321" } });
    fireEvent.change(within(dlg).getByLabelText("Mevcut parola"), { target: { value: "pw-correct-1" } });
    fireEvent.click(within(dlg).getByRole("button", { name: "Yeni kodlar üret" }));
    expect(await screen.findByRole("dialog", { name: "Kurtarma kodlarınızı kaydedin" })).toBeInTheDocument();
  });
});

describe("SecurityPage: oturumlar", () => {
  it("listeler, 'Bu cihaz' rozeti gösterir, başka oturumu kapatır", async () => {
    const f = setup(<SecurityPage />);
    expect(await screen.findByText("Bu cihaz")).toBeInTheDocument();
    expect(screen.getByText("Chrome")).toBeInTheDocument();
    expect(screen.queryAllByText("—")).toHaveLength(0); // zaman damgaları (sayı) biçimlenir
    fireEvent.click(screen.getByRole("button", { name: "oooooooooooooooo oturumunu kapat" }));
    await waitFor(() => expect(screen.queryByText("Chrome")).toBeNull());
    expect(f.calls.some((c) => c.method === "DELETE" && c.url === "/api/auth/sessions/oooooooooooooooo")).toBe(true);
  });

  it("diğer oturumları kapatır", async () => {
    const f = setup(<SecurityPage />);
    await screen.findByText("Chrome");
    fireEvent.click(screen.getByRole("button", { name: "Diğer oturumları kapat" }));
    await waitFor(() => expect(screen.queryByText("Chrome")).toBeNull());
    expect(f.calls.some((c) => c.method === "POST" && c.url === "/api/auth/sessions/revoke-others")).toBe(true);
    expect(screen.getByRole("button", { name: "Diğer oturumları kapat" })).toBeDisabled();
  });

  it("kendi oturumunu kapatınca giriş ekranına döner", async () => {
    setup(<SecurityPage />);
    await screen.findByText("Bu cihaz");
    fireEvent.click(screen.getByRole("button", { name: "cccccccccccccccc oturumunu kapat" }));
    const dlg = await screen.findByRole("dialog", { name: "Bu cihazın oturumu kapatılsın mı?" });
    expect(screen.queryByText("login-page")).toBeNull();
    fireEvent.click(within(dlg).getByRole("button", { name: "Oturumu kapat" }));
    expect(await screen.findByText("login-page")).toBeInTheDocument();
  });
});

describe("yönetici görünümleri", () => {
  it("Kullanıcılar: 2FA sütunu ve 'Reset 2FA' (kendisi için devre dışı)", async () => {
    const users = [
      { username: "admin", role: "yonetici", disabled: false, created_at: 1, last_login: 0, totp_enabled: true },
      { username: "ayse", role: "izleyici", disabled: false, created_at: 1, last_login: 0, totp_enabled: true },
    ];
    const f = setup(<UsersPage />, { users }, "/");
    await screen.findByText("ayse");
    expect(screen.getByRole("columnheader", { name: "2FA" })).toBeInTheDocument();
    fireEvent.pointerDown(screen.getByRole("button", { name: "ayse için işlemler" }), { button: 0, ctrlKey: false });
    fireEvent.click(await screen.findByRole("menuitem", { name: "2FA'yı sıfırla" }));
    const dlg = await screen.findByRole("dialog", { name: "2FA sıfırlansın mı?" });
    expect(f.calls.some((c) => c.url.endsWith("/reset-totp"))).toBe(false);
    fireEvent.click(within(dlg).getByRole("button", { name: "2FA'yı sıfırla" }));
    await waitFor(() => expect(f.calls.some((c) => c.method === "POST" && c.url === "/api/users/ayse/reset-totp")).toBe(true));
    await waitFor(() => expect(screen.getAllByText("Kapalı").length).toBeGreaterThan(0));
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
    fireEvent.pointerDown(screen.getByRole("button", { name: "admin için işlemler" }), { button: 0, ctrlKey: false });
    expect(await screen.findByRole("menuitem", { name: "2FA'yı sıfırla" })).toHaveAttribute("aria-disabled", "true");
  });

  it("Ayarlar > Oturumlar: tüm oturumlar kullanıcı adıyla listelenir ve kapatılır", async () => {
    const f = setup(<SettingsPage />, { sessions: [session({ id: "1111111111111111", username: "ayse", ip: "10.1.1.1" }), session({ id: "2222222222222222", username: "admin", current: true })] }, "/settings?tab=sessions");
    expect(await screen.findByText("ayse")).toBeInTheDocument();
    expect(screen.getByRole("columnheader", { name: "Kullanıcı" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "1111111111111111 oturumunu kapat" }));
    await waitFor(() => expect(f.calls.some((c) => c.method === "DELETE" && c.url === "/api/sessions/1111111111111111")).toBe(true));
    await waitFor(() => expect(screen.queryByText("ayse")).toBeNull());
  });

  it("Ayarlar > Oturumlar: kendi oturumunu kapatma onay ister ve girişe döner", async () => {
    setup(<SettingsPage />, { sessions: [session({ id: "2222222222222222", username: "admin", current: true })] }, "/settings?tab=sessions");
    fireEvent.click(await screen.findByRole("button", { name: "2222222222222222 oturumunu kapat" }));
    const dlg = await screen.findByRole("dialog", { name: "Bu cihazın oturumu kapatılsın mı?" });
    fireEvent.click(within(dlg).getByRole("button", { name: "Oturumu kapat" }));
    expect(await screen.findByText("login-page")).toBeInTheDocument();
  });

  it("izleyici Oturumlar sekmesini ve sekme düğmesini görmez", async () => {
    const f = setup(<SettingsPage />, { role: "izleyici" }, "/settings?tab=sessions");
    await screen.findByRole("tab", { name: "Genel" });
    expect(screen.queryByRole("tab", { name: "Oturumlar" })).toBeNull();
    expect(screen.queryByText("Etkin oturumlar (tüm kullanıcılar)")).toBeNull();
    expect(f.calls.some((c) => c.url === "/api/sessions")).toBe(false);
  });
});
