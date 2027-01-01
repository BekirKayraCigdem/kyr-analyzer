import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { I18nProvider } from "../../i18n";
import { setFormatLang } from "../../lib/format";
import { reportParams, type Schedule } from "./report";
import { ReportsPage } from "./ReportsPage";

const env = (data: unknown, status = 200) => new Response(JSON.stringify({ data }), { status });
const plan: Schedule = { id: "s1", name: "Haftalık", every: "weekly", hour: 8, weekday: 1, day: 0, query: "sections=summary&lang=tr", to: ["a@b.co"], enabled: true, last_run: 0, last_try: 0, last_error: "" };

function setup(o: { url?: string; role?: string; schedules?: Schedule[]; email?: boolean; pdf?: () => Response } = {}) {
  const calls: { url: string; method: string; body?: Record<string, unknown> }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? "GET";
      calls.push({ url, method, body: init?.body ? JSON.parse(String(init.body)) : undefined });
      if (url.startsWith("/api/web/people")) return env([
        { key: "ayse", name: "Ayşe Yılmaz", department: "BT", host: "", ips: ["10.0.0.5"], last: 1 },
        { key: "10.0.0.7", name: "", department: "", host: "pc7", ips: ["10.0.0.7"], last: 1 },
      ]);
      if (url === "/api/auth/me") return env({ username: "u", role: o.role ?? "yonetici" });
      if (url.startsWith("/api/logs/count")) return env({ total: 57293 });
      if (url.startsWith("/api/reports/pdf")) return o.pdf?.() ?? new Response("%PDF-", { headers: { "Content-Disposition": 'attachment; filename="kyr-rapor-1.pdf"' } });
      if (url === "/api/reports/schedules" && method === "GET") return env({ schedules: o.schedules ?? [], email_ready: o.email ?? true, timezone: "Europe/Istanbul" });
      if (method !== "GET") return method === "POST" && !url.endsWith("/send") ? env({}, 201) : new Response(null, { status: 204 });
      return env([]);
    }),
  );
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <I18nProvider>
        <MemoryRouter initialEntries={[o.url ?? "/reports?range=7d"]}>
          <ReportsPage />
        </MemoryRouter>
      </I18nProvider>
    </QueryClientProvider>,
  );
  return calls;
}
const q = (url: string) => new URL(url, "http://x").searchParams;

beforeEach(() => {
  URL.createObjectURL = vi.fn(() => "blob:x");
  URL.revokeObjectURL = vi.fn();
  vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
});
afterEach(() => {
  localStorage.clear();
  setFormatLang("tr");
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

describe("Raporlar", () => {
  it("Loglar'dan gelen filtresi, şablonu ve başlığı PDF isteğine taşır", async () => {
    const calls = setup({ url: "/reports?range=7d&tab=security&f=action:deny&q=ssh&devid=FG1" });
    expect(await screen.findByText("Filtreye uyan 57.293 log")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: /Yönetici özeti/ }));
    fireEvent.change(screen.getByLabelText("Rapor başlığı"), { target: { value: "Haftalık" } });
    fireEvent.click(screen.getByRole("button", { name: "PDF indir" }));
    await waitFor(() => expect(HTMLAnchorElement.prototype.click).toHaveBeenCalled());
    const p = q(calls.find((c) => c.url.startsWith("/api/reports/pdf"))!.url);
    expect(p.get("sections")).toBe("summary,posture,advice,trend,breakdown,devices,talkers");
    expect(p.getAll("type")).toEqual(["utm", "anomaly"]);
    expect(p.getAll("f")).toEqual(["action:deny"]);
    expect([p.get("q"), p.get("title"), p.get("devid"), p.get("download"), p.get("rows")]).toEqual(["ssh", "Haftalık", "FG1", "1", null]);
    expect(Number(p.get("to")) - Number(p.get("from"))).toBe(7 * 86_400_000);
  });

  it("kullanıcı raporu: kişi aranıp seçilir, istek ve sayım ona göre filtrelenir", async () => {
    const calls = setup();
    fireEvent.click(screen.getByRole("button", { name: /Kullanıcı raporu/ }));
    expect(screen.getByText("Önce bir kullanıcı seçin.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "PDF indir" })).toBeDisabled();
    expect(await screen.findByRole("button", { name: /pc7/ })).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText("Kullanıcı ara"), { target: { value: "yılmaz" } });
    expect(screen.queryByRole("button", { name: /pc7/ })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /Ayşe Yılmaz/ }));
    expect(screen.getByTestId("report-user")).toHaveTextContent("Ayşe Yılmaz");
    expect(screen.getByText("Kullanıcı Raporu: Ayşe Yılmaz")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "PDF indir" }));
    await waitFor(() => expect(calls.some((c) => c.url.startsWith("/api/reports/pdf"))).toBe(true));
    const p = q(calls.find((c) => c.url.startsWith("/api/reports/pdf"))!.url);
    expect([p.get("who"), p.get("sections")]).toEqual(["ayse", "profile,summary,trend,heatmap,apps,web,urls,threats"]);
    await waitFor(() => expect(calls.some((c) => c.url.startsWith("/api/logs/count") && c.url.includes("who=ayse"))).toBe(true));
    // Başka rapora geçince kişi filtresi sessizce taşınmaz.
    fireEvent.click(screen.getByRole("button", { name: /Tam rapor/ }));
    fireEvent.click(screen.getByRole("button", { name: "PDF indir" }));
    await waitFor(() => expect(calls.filter((c) => c.url.startsWith("/api/reports/pdf"))).toHaveLength(2));
    const full = q(calls.filter((c) => c.url.startsWith("/api/reports/pdf"))[1].url);
    expect([full.get("who"), full.get("sections")!.includes("profile")]).toEqual([null, false]);
  });

  it("listede olmayan hesap yazılarak seçilebilir; bağlantıdaki kişi hazır gelir", async () => {
    setup({ url: "/reports?range=7d&tpl=user&who=ayse" });
    await waitFor(() => expect(screen.getByTestId("report-user")).toHaveTextContent("BT"));
    expect(screen.getByText("Kullanıcı Raporu: Ayşe Yılmaz")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Değiştir" }));
    fireEvent.change(await screen.findByLabelText("Kullanıcı ara"), { target: { value: "Mehmet.K" } });
    fireEvent.click(screen.getByRole("button", { name: "“Mehmet.K” için hazırla" }));
    expect(screen.getByTestId("report-user")).toHaveTextContent("mehmet.k");
  });

  it("sunucu hatasını gösterir ve düğmeyi yeniden açar", async () => {
    setup({ pdf: () => new Response(JSON.stringify({ error: "too many reports are being generated, try again shortly" }), { status: 429 }) });
    fireEvent.click(screen.getByRole("button", { name: "PDF indir" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Şu anda başka raporlar hazırlanıyor");
    expect(screen.getByRole("button", { name: "PDF indir" })).toBeEnabled();
  });

  it("bölüm seçilmezse üretilemez; önizleme yeni sekmede açılır", async () => {
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    setup();
    fireEvent.click(screen.getByRole("button", { name: "Yeni sekmede önizle" }));
    expect(String(open.mock.calls[0][0])).toContain("/api/reports/pdf?");
    fireEvent.click(screen.getByText("Gelişmiş"));
    for (const b of within(screen.getByRole("group", { name: "Bölümler" })).getAllByRole("checkbox", { checked: true })) fireEvent.click(b);
    expect(screen.getByText("En az bir bölüm seçin.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "PDF indir" })).toBeDisabled();
  });

  it("geçerli seçimleri zamanlar; dönem sorguya girmez", async () => {
    const calls = setup({ url: "/reports?range=24h&f=action:deny&devid=FG1" });
    await waitFor(() => expect(screen.getByRole("button", { name: "Bu seçimleri zamanla" })).toBeEnabled());
    fireEvent.click(screen.getByRole("button", { name: "Bu seçimleri zamanla" }));
    const d = await screen.findByRole("dialog");
    fireEvent.change(within(d).getByLabelText("Ad"), { target: { value: "Aylık" } });
    fireEvent.change(within(d).getByLabelText("Sıklık"), { target: { value: "monthly" } });
    fireEvent.change(within(d).getByLabelText("Alıcılar"), { target: { value: "a@b.co, c@d.co" } });
    fireEvent.click(within(d).getByRole("button", { name: "Kaydet" }));
    await waitFor(() => expect(calls.some((c) => c.method === "POST")).toBe(true));
    const b = calls.find((c) => c.method === "POST")!.body!;
    expect(b).toMatchObject({ name: "Aylık", every: "monthly", day: 1, to: ["a@b.co", "c@d.co"], enabled: true });
    const p = new URLSearchParams(String(b.query));
    expect([p.get("from"), p.get("devid"), p.get("f")]).toEqual([null, "FG1", "action:deny"]);
  });

  it("planı kapatır, siler; e-posta ayarsızsa uyarır ve göndermez", async () => {
    const calls = setup({ schedules: [plan], email: false });
    expect(await screen.findByText("Her hafta Pazartesi 08:00")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "E-postayı ayarla" })).toHaveAttribute("href", "/settings?tab=alerts");
    expect(screen.getByRole("button", { name: "Şimdi gönder" })).toBeDisabled();
    fireEvent.click(screen.getByRole("switch", { name: "Haftalık etkin" }));
    await waitFor(() => expect(calls.find((c) => c.method === "PUT")?.body).toMatchObject({ enabled: false, query: plan.query }));
    fireEvent.click(screen.getByRole("button", { name: "Haftalık raporunu sil" }));
    expect(calls.some((c) => c.method === "DELETE")).toBe(false);
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Sil" }));
    await waitFor(() => expect(calls.some((c) => c.method === "DELETE" && c.url.endsWith("/s1"))).toBe(true));
  });

  it("izleyici zamanlanmış raporları görmez", async () => {
    const calls = setup({ role: "izleyici" });
    await screen.findByText(/57.293/);
    expect(screen.queryByTestId("report-schedules")).toBeNull();
    expect(calls.some((c) => c.url === "/api/reports/schedules")).toBe(false);
  });

  it("İngilizce arayüzde rapor dili İngilizce başlar", async () => {
    localStorage.setItem("kyr.lang", "en");
    setup();
    expect(screen.getByRole("heading", { name: "Reports" })).toBeInTheDocument();
    expect(screen.getByLabelText("Report language")).toHaveValue("en");
    expect(await screen.findByText("57,293 matching logs")).toBeInTheDocument();
  });

  it("satır sayısı yalnız log tablosu seçiliyken gönderilir", () => {
    const o = { title: "", lang: "tr" as const, rows: 250 };
    expect(reportParams(new URLSearchParams(), new URLSearchParams(), { ...o, sections: ["logs", "summary"] }).toString()).toBe("sections=summary%2Clogs&lang=tr&rows=250");
    expect(reportParams(new URLSearchParams(), new URLSearchParams(), { ...o, sections: ["summary"] }).has("rows")).toBe(false);
  });
});
