import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { I18nProvider } from "../../i18n";
import { setFormatLang } from "../../lib/format";
import { SettingsPage } from "./SettingsPage";
import { AlertsTab } from "./AlertsTab";

const view = {
  rules: {
    device_silent: { enabled: true, threshold: 10 },
    collector_down: { enabled: true, threshold: 0 },
    disk_low: { enabled: true, threshold: 7 },
    threat_spike: { enabled: false, threshold: 100 },
    unknown_sender: { enabled: false, threshold: 0 },
    incident: { enabled: true, threshold: 3 },
  },
  telegram: { enabled: false, chat_id: "", bot_token_set: true },
  email: { enabled: false, host: "", port: 587, username: "", from: "", to: [], tls: "starttls", password_set: false },
};
const ok = (data: unknown) => new Response(JSON.stringify({ data }), { status: 200 });

function stub(role: string, calls: { url: string; init?: RequestInit }[] = []) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ url, init });
      if (url === "/api/auth/me") return ok({ username: "a", role });
      if (url === "/api/alerts" && init?.method !== "PUT") return ok(view);
      if (init?.method === "PUT") return new Response(null, { status: 204 });
      if (url === "/api/alerts/test") return new Response(null, { status: 204 });
      return ok([]);
    }),
  );
}
const wrap = (ui: React.ReactNode, path = "/") =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <I18nProvider>
        <MemoryRouter initialEntries={[path]}>{ui}</MemoryRouter>
      </I18nProvider>
    </QueryClientProvider>,
  );

beforeEach(() => localStorage.setItem("kyr.lang", "tr"));
afterEach(() => {
  cleanup();
  localStorage.clear();
  setFormatLang("tr");
  vi.unstubAllGlobals();
});

describe("AlertsTab", () => {
  it("kayıttan sonra form sunucudaki yeni değerleri gösterir (eski değere dönmez)", async () => {
    let server = JSON.parse(JSON.stringify(view));
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init?: RequestInit) => {
        if (url === "/api/alerts" && init?.method === "PUT") {
          const b = JSON.parse(init.body as string);
          server = { ...server, rules: b.rules, telegram: { ...server.telegram, enabled: b.telegram.enabled, chat_id: b.telegram.chat_id } };
          return new Response(null, { status: 204 });
        }
        if (url === "/api/alerts") {
          await new Promise((r) => setTimeout(r, 30));
          return ok(server);
        }
        return ok([]);
      }),
    );
    wrap(<AlertsTab />);
    const disk = await screen.findByLabelText("Disk dolu — eşik");
    fireEvent.change(disk, { target: { value: "14" } });
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    expect(await screen.findByText("Kaydedildi")).toBeInTheDocument();
    await new Promise((r) => setTimeout(r, 100));
    expect(screen.getByLabelText("Disk dolu — eşik")).toHaveValue(14);
    expect(screen.getByRole("button", { name: "Kaydet" })).toBeDisabled();
  });

  it("izleyici için sekme gizlidir", async () => {
    stub("izleyici");
    wrap(<SettingsPage />, "/?tab=alerts");
    await screen.findByRole("tab", { name: "Genel" });
    expect(screen.queryByRole("tab", { name: "Uyarılar" })).not.toBeInTheDocument();
  });

  it("yönetici için sekme görünür ve varsayılanları çizer", async () => {
    stub("yonetici");
    wrap(<SettingsPage />, "/?tab=alerts");
    expect(await screen.findByRole("tab", { name: "Uyarılar" })).toHaveAttribute("aria-selected", "true");
    expect(await screen.findByLabelText("Cihaz sessiz — eşik")).toHaveValue(10);
    expect(screen.getByLabelText("Disk dolu — eşik")).toHaveValue(7);
    expect(screen.queryByLabelText("Collector durdu — eşik")).not.toBeInTheDocument();
    expect(screen.getByLabelText("Bot token")).toHaveAttribute("placeholder", "•••• (kayıtlı)");
  });

  it("eşik değişip kaydedilince doğru PUT gövdesi gider, bot_token yok", async () => {
    const calls: { url: string; init?: RequestInit }[] = [];
    stub("yonetici", calls);
    wrap(<AlertsTab />);
    fireEvent.change(await screen.findByLabelText("Disk dolu — eşik"), { target: { value: "14" } });
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    expect(await screen.findByText("Kaydedildi")).toBeInTheDocument();
    const put = calls.find((c) => c.init?.method === "PUT")!;
    const body = JSON.parse(put.init!.body as string);
    expect(body.rules.disk_low).toEqual({ enabled: true, threshold: 14 });
    expect(body.telegram).not.toHaveProperty("bot_token");
    expect(body.email).not.toHaveProperty("password");
    expect(body.telegram.bot_token_clear).toBeFalsy();
  });

  it("olay kuralının önemi, mesaj dili ve panel adresi kaydedilir", async () => {
    const calls: { url: string; init?: RequestInit }[] = [];
    stub("yonetici", calls);
    wrap(<AlertsTab />);
    fireEvent.change(await screen.findByLabelText("Güvenlik olayı — eşik"), { target: { value: "4" } });
    expect(screen.getByRole("note")).toHaveTextContent("mesaj gönderilmez"); // iki kanal da kapalı
    fireEvent.click(screen.getAllByRole("switch", { name: "Etkin" })[0]);
    expect(screen.queryByRole("note")).toBeNull();
    fireEvent.change(screen.getByLabelText("Mesaj dili"), { target: { value: "tr" } });
    fireEvent.click(screen.getByRole("button", { name: "Bu adresi kullan" }));
    expect(screen.queryByRole("button", { name: "Bu adresi kullan" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    expect(await screen.findByText("Kaydedildi")).toBeInTheDocument();
    const body = JSON.parse(calls.find((c) => c.init?.method === "PUT")!.init!.body as string);
    expect(body.rules.incident).toEqual({ enabled: true, threshold: 4 });
    expect(body.lang).toBe("tr");
    expect(body.panel_url).toBe(window.location.origin);
  });

  it("form kirliyken test düğmesi kapalıdır; temizken test POST'lanır", async () => {
    const calls: { url: string; init?: RequestInit }[] = [];
    stub("yonetici", calls);
    wrap(<AlertsTab />);
    const btns = await screen.findAllByRole("button", { name: "Test mesajı gönder" });
    expect(btns[0]).toBeEnabled();
    fireEvent.click(btns[0]);
    await waitFor(() => expect(calls.some((c) => c.url === "/api/alerts/test")).toBe(true));
    expect(JSON.parse(calls.find((c) => c.url === "/api/alerts/test")!.init!.body as string)).toEqual({ channel: "telegram" });
    fireEvent.change(screen.getByLabelText("Disk dolu — eşik"), { target: { value: "14" } });
    expect(screen.getAllByRole("button", { name: "Test mesajı gönder" })[0]).toBeDisabled();
    expect(screen.getAllByText("Önce kaydedin").length).toBeGreaterThan(0);
  });

  it("EN görünümde Alerts ve Send test message", async () => {
    localStorage.setItem("kyr.lang", "en");
    stub("yonetici");
    wrap(<SettingsPage />, "/?tab=alerts");
    expect(await screen.findByRole("tab", { name: "Alerts" })).toBeInTheDocument();
    expect((await screen.findAllByRole("button", { name: "Send test message" })).length).toBe(2);
  });

  describe("arama uyarıları", () => {
    const rule = { id: "r1", name: "Çok engel", query: "type=utm&type=anomaly&f=action%3Adeny&from=1&to=2", window_min: 60, threshold: 50, enabled: true };
    function stubRules(rules: unknown, calls: { url: string; init?: RequestInit }[]) {
      vi.stubGlobal(
        "fetch",
        vi.fn(async (url: string, init?: RequestInit) => {
          calls.push({ url, init });
          if (url === "/api/alerts") return ok(rules === undefined ? view : { ...view, search_rules: rules });
          if (url.startsWith("/api/alerts/search-rules/")) {
            return init?.method === "DELETE" ? new Response(null, { status: 204 }) : ok({ ...rule });
          }
          return ok([]);
        }),
      );
    }

    it("boş durumda yönlendirici metin gösterir (eski yapılandırmada search_rules yok)", async () => {
      stubRules(undefined, []);
      wrap(<AlertsTab />);
      expect(await screen.findByText("Henüz arama uyarısı yok. Log sayfasından oluşturabilirsiniz.")).toBeInTheDocument();
    });

    it("kuralı listeler, açıp kapatır ve siler", async () => {
      const calls: { url: string; init?: RequestInit }[] = [];
      stubRules([rule], calls);
      wrap(<AlertsTab />);
      expect(await screen.findByText("Çok engel")).toBeInTheDocument();
      expect(screen.getByText("1 sa içinde en az 50 log eşleşirse uyar")).toBeInTheDocument();
      const link = screen.getByRole("link", { name: /Loglarda aç/ });
      expect(link.getAttribute("href")).toBe("/logs?f=action%3Adeny&tab=security");

      fireEvent.click(screen.getByRole("switch", { name: "Çok engel — etkin" }));
      await waitFor(() => expect(calls.some((c) => c.init?.method === "PATCH")).toBe(true));
      const patch = calls.find((c) => c.init?.method === "PATCH")!;
      expect(patch.url).toBe("/api/alerts/search-rules/r1");
      expect(JSON.parse(patch.init!.body as string)).toEqual({ enabled: false });

      fireEvent.click(screen.getByRole("button", { name: "Çok engel uyarısını sil" }));
      await waitFor(() => expect(calls.some((c) => c.init?.method === "DELETE")).toBe(true));
      await waitFor(() => expect(screen.queryByText("Çok engel")).not.toBeInTheDocument());
    });
  });
});
