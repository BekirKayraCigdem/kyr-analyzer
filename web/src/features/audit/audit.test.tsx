import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { tr } from "../../i18n/tr";
import * as csv from "../../lib/csv";
import { SettingsPage } from "../settings/SettingsPage";
import { changeText, fieldText, type AuditRow } from "./audit";

const now = Date.now();
const row = (o: Partial<AuditRow>): AuditRow => ({ id: "r1", at: now, user: "admin", ip: "10.0.0.9", action: "auth.login", target: "", result: "ok", changes: [], ...o });
const ROWS = [
  row({ action: "settings.update", changes: [{ key: "retention.raw_days", old: "30", new: "45" }, { key: "a", old: "", new: "1" }, { key: "b", old: "", new: "2" }, { key: "c", old: "", new: "son" }] }),
  row({ id: "r2", user: "", result: "denied", changes: [{ key: "reason", old: "", new: "unknown_user" }] }),
  row({ id: "r3", user: "", ip: "", action: "user.reset_password", target: "ali" }),
];
const t = ((k: keyof typeof tr) => tr[k]) as Parameters<typeof changeText>[1];

function setup(role = "yonetici", rows = ROWS) {
  const calls: URL[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    const url = new URL(u, "http://x");
    if (url.pathname === "/api/auth/me") return new Response(JSON.stringify({ data: { username: "admin", role } }));
    if (url.pathname !== "/api/audit") return new Response(JSON.stringify({ error: "iç hata" }), { status: 500 });
    calls.push(url);
    const old = url.searchParams.has("before");
    const data = old ? { rows: [row({ id: "r9", action: "auth.logout" })], next: "", users: [] } : { rows, next: rows.length ? "5-r3" : "", users: ["admin", "silinen"] };
    return new Response(JSON.stringify({ data }));
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={["/settings?tab=audit"]}><SettingsPage /></MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

describe("İşlem kaydı", () => {
  it("kişi, işlem ve değişen değerleri yazar; uzun ayrıntı açılır", async () => {
    setup();
    const rows = await screen.findAllByTestId("audit-row");
    expect(rows[0]).toHaveTextContent("Ayar değişikliği");
    expect(rows[0]).toHaveTextContent("Ham log saklama süresi: 30 → 45");
    expect(rows[0]).not.toHaveTextContent("son");
    fireEvent.click(within(rows[0]).getByRole("button", { name: "1 ayrıntı daha" }));
    expect(rows[0]).toHaveTextContent("c: son");
    expect(rows[1]).toHaveTextContent("Bilinmeyen kullanıcı");
    expect(rows[1]).toHaveTextContent("böyle bir kullanıcı yok");
    expect(rows[1]).toHaveTextContent("Reddedildi");
    expect(rows[2]).toHaveTextContent("Sunucu konsolu");
  });

  it("filtreler sorguya gider, daha eskiler imleçle eklenir", async () => {
    const calls = setup();
    await screen.findAllByTestId("audit-row");
    fireEvent.click(screen.getByRole("button", { name: "Daha eskileri göster" }));
    await waitFor(() => expect(screen.getAllByTestId("audit-row")).toHaveLength(4));
    expect(calls[1].searchParams.get("before")).toBe("5-r3");
    fireEvent.change(screen.getByLabelText("Kullanıcı"), { target: { value: "silinen" } });
    fireEvent.change(screen.getByLabelText("İşlem"), { target: { value: "auth" } });
    fireEvent.change(screen.getByLabelText("Sonuç"), { target: { value: "denied" } });
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: " 10.0 " } });
    await waitFor(() => {
      const p = calls[calls.length - 1].searchParams;
      expect([p.get("user"), p.get("category"), p.get("result"), p.get("q"), p.get("before")]).toEqual(["silinen", "auth", "denied", "10.0", null]);
    });
  });

  it("CSV bütün sayfaları içerir", async () => {
    const dl = vi.spyOn(csv, "downloadText").mockImplementation(() => {});
    setup();
    await screen.findAllByTestId("audit-row");
    fireEvent.click(screen.getByRole("button", { name: "CSV indir" }));
    await waitFor(() => expect(dl).toHaveBeenCalled());
    const text = dl.mock.calls[0][1];
    expect(text.split("\r\n")).toHaveLength(5);
    expect(text).toContain("Ham log saklama süresi: 30 → 45");
    expect(text).toContain("Çıkış");
  });

  it("kayıt yoksa söyler", async () => {
    setup("yonetici", []);
    expect(await screen.findByText("Bu dönemde kayıt yok")).toBeInTheDocument();
  });
  it("izleyici sekmeyi göremez", async () => {
    const calls = setup("izleyici");
    await screen.findByRole("tab", { name: "Genel" });
    expect(screen.queryByRole("tab", { name: "İşlem kaydı" })).toBeNull();
    expect(calls).toHaveLength(0);
  });

  it("alan adları ve gizli değerler", () => {
    expect(fieldText("rules.disk_low.threshold", t)).toBe("Kurallar › Disk dolu › Eşik");
    expect(changeText({ key: "email.password", old: "***", new: "***" }, t)).toBe("E-posta › Parola: değiştirildi");
    expect(changeText({ key: "email.password", old: "", new: "***" }, t)).toBe("E-posta › Parola: değiştirildi");
    expect(changeText({ key: "disabled", old: "false", new: "true" }, t)).toBe("Devre dışı: Hayır → Evet");
    expect(changeText({ key: "anomaly.sensitivity", old: "medium", new: "high" }, t)).toBe("Anomali duyarlılığı: Orta → Yüksek");
    expect(changeText({ key: "assignee", old: "", new: "" }, t)).toBe("Sorumlu: boş");
    expect(Object.keys(en).filter((k) => k.startsWith("audit.")).length).toBe(Object.keys(tr).filter((k) => k.startsWith("audit.")).length);
  });
});
