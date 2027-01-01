import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { BansPage } from "./BansPage";
import { reasonTitle } from "./reason";
import { connectorCli, type BanState } from "./bans";
import { tr } from "../../i18n/tr";
import { DirectoryTab } from "../settings/DirectoryTab";

const NOW = Date.now();
const ban = { id: "b1", ip: "5.5.5.5", host: "", scope: "public" as const, source: "auto" as const, kind: "port_scan", severity: "high", devid: "FG1", note: "", level: 2, active: true, created_by: "", created_at: NOW - 3_600_000, expires_at: 0, released_by: "", released_at: 0, incident: "", incident_number: 0 };
const STATE: BanState = {
  active: [ban, { ...ban, id: "b2", ip: "10.0.0.9", scope: "local", host: "pc9", source: "manual", expires_at: NOW + 3_600_000 }],
  history: [{ ...ban, id: "b3", ip: "4.4.4.4", active: false, released_by: "ali", released_at: NOW }],
  candidates: [{ ip: "8.8.8.8", host: "", scope: "public", kind: "port_scan", severity: "medium", devid: "FG1", why: "contacted", last: NOW, incident: "i7", incident_number: 7 }, { ip: "10.0.0.2", host: "dc1", scope: "public", kind: "port_scan", severity: "high", devid: "FG1", why: "protected", last: NOW, incident: "", incident_number: 0 }],
  kinds: { public: ["port_scan", "brute_force"], local: ["lateral_movement"] },
  config: { public: { enabled: true, min_severity: "medium", kinds: ["port_scan"] }, local: { enabled: false, min_severity: "high", kinds: [] }, steps: [1, 24, 0], allow: [], include_watch: false, incidents: true, attacks: true, networks: true, intel: true },
  feed: { user: "fortigate", ready: false, pulls: {} },
};
const DIR = { config: { enabled: true, domain: "corp.local", servers: [], tls: "ldaps", skip_verify: false, ca: "", base_dn: "", user: "kyr", password: "", dns_enabled: false, dns_servers: [], hours: 6, password_set: true }, status: { running: false, last_try: 0, last_sync: 0, error: "", users: 0, hosts: 0 } };

function setup(el: React.ReactNode, url = "/", role = "yonetici") {
  const calls: { url: string; method: string; body?: unknown }[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string, init?: RequestInit) => {
    const method = init?.method ?? "GET";
    calls.push({ url: u, method, body: init?.body ? JSON.parse(String(init.body)) : undefined });
    const env = (data: unknown, status = 200) => new Response(JSON.stringify({ data }), { status });
    if (u === "/api/auth/me") return env({ username: "u", role });
    if (u === "/api/ban-settings/token") return env({ user: "fortigate", password: "abc123" }, 201);
    if (u === "/api/directory/test") return env([{ name: "find", ok: true, detail: "dc1" }, { name: "login", ok: false, detail: "sign-in refused" }]);
    if (u.startsWith("/api/directory")) return env(DIR);
    if (method === "POST") return env({ added: 1 }, 201);
    if (method === "DELETE") return new Response(null, { status: 204 });
    if (u === "/api/ban-effects") return env({ b1: { blocked: 12, passed: 3, recent: 0, devids: [] }, b2: { blocked: 1, passed: 9, recent: 4, devids: ["FG1"] } });
    if (u === "/api/devices") return env([{ devid: "FG1", devname: "Merkez-FG" }]);
    return env(STATE);
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}>{el}</MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => vi.unstubAllGlobals());

describe("Engelleme", () => {
  it("türden bağımsız kuralların nedenini yazar", () => {
    const t = (k: string) => k;
    expect(["network", "intel", "attacks"].map((k) => reasonTitle(k, t))).toEqual(["bans.by.network", "bans.by.intel", "bans.by.attacks"]);
  });

  it("dış ve iç adresleri ayırır, bekleyeni süreyle engeller", async () => {
    const calls = setup(<BansPage />);
    const pub = await screen.findByTestId("bans-public");
    expect(await within(pub).findByText("5.5.5.5")).toBeInTheDocument();
    expect(within(pub).queryByText("10.0.0.9")).toBeNull();
    expect(pub).toHaveTextContent("2. ihlal");
    expect(screen.getByTitle("2 karar bekliyor")).toHaveTextContent("2"); // öteki sekmede bekleyen de görünür
    const cand = screen.getByTestId("cand-public");
    expect(within(cand).queryByRole("button", { name: "10.0.0.2 adresini engelle" })).toBeNull(); // korunan
    fireEvent.click(await within(cand).findByRole("button", { name: "8.8.8.8 adresini engelle" }));
    const dlg = await screen.findByRole("dialog");
    fireEvent.change(within(dlg).getByLabelText("Süre"), { target: { value: "168" } });
    fireEvent.click(within(dlg).getByRole("button", { name: "Engelle" }));
    await waitFor(() => expect(calls.find((c) => c.method === "POST")).toMatchObject({ url: "/api/bans", body: { ips: ["8.8.8.8"], hours: 168 } }));
  });

  it("engel onayla kaldırılır; izleyici değiştiremez", async () => {
    const calls = setup(<BansPage />);
    fireEvent.click(await screen.findByRole("button", { name: "5.5.5.5 engelini kaldır" }));
    expect(calls.some((c) => c.method === "DELETE")).toBe(false);
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Kaldır" }));
    await waitFor(() => expect(calls.find((c) => c.method === "DELETE")?.url).toBe("/api/bans/b1"));
  });

  it("izleyici düğme ve ayar görmez", async () => {
    setup(<BansPage />, "/?tab=settings", "izleyici");
    expect(await screen.findByText("5.5.5.5")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /engelini kaldır/ })).toBeNull();
    expect(screen.queryByRole("tab", { name: "Kurallar" })).toBeNull();
  });

  it("kurallar kaydedilir", async () => {
    const calls = setup(<BansPage />, "/?tab=settings");
    const local = await screen.findByTestId("ban-rule-local");
    fireEvent.click(within(local).getByRole("switch"));
    fireEvent.click(within(local).getByRole("checkbox"));
    fireEvent.change(screen.getByLabelText("IP adresi ya da ağ"), { target: { value: "192.0.2.1\n10.0.0.0/24" } });
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    await waitFor(() => expect(calls.find((c) => c.method === "PUT")?.body).toMatchObject({ local: { enabled: true, kinds: ["lateral_movement"] }, steps: [1, 24, 0], allow: ["192.0.2.1", "10.0.0.0/24"] }));
  });

  it("engelin etkisini, olayını ve geçiren güvenlik duvarını gösterir", async () => {
    setup(<BansPage />);
    const pub = await screen.findByTestId("bans-public");
    expect(await within(pub).findByText("12 deneme durduruldu")).toBeInTheDocument();
    expect(pub).toHaveTextContent("Daha önce 3 kayıt geçmişti"); // eski geçiş uyarı sayılmaz
    const eff = screen.getByTestId("bans-effect");
    expect(eff).toHaveTextContent("Durduruyor1");
    expect(eff).toHaveTextContent("Son 24 saatte trafiği geçti1");
    expect(within(screen.getByTestId("cand-public")).getByRole("link", { name: "Olay #7" })).toHaveAttribute("href", "/incidents/i7");
    cleanup();
    setup(<BansPage />, "/?tab=local");
    const loc = await screen.findByTestId("bans-local");
    expect(await within(loc).findByText("Son 24 saatte 4 kayıt geçti")).toBeInTheDocument();
    await waitFor(() => expect(loc).toHaveTextContent("Geçiren: Merkez-FG"));
  });

  it("olay ve saldırı kuralları kapatılabilir", async () => {
    const calls = setup(<BansPage />, "/?tab=settings");
    fireEvent.click(within(await screen.findByTestId("ban-rule-more")).getAllByRole("switch")[0]);
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    await waitFor(() => expect(calls.find((c) => c.method === "PUT")?.body).toMatchObject({ incidents: false, attacks: true }));
  });

  it("bağlantı adımları üretilen parolayı komuta yazar", async () => {
    setup(<BansPage />, "/?tab=connect");
    const feed = await screen.findByTestId("con-feed");
    expect(feed).toHaveTextContent("set password <PAROLA>");
    fireEvent.click(screen.getByRole("button", { name: "Parola oluştur" }));
    await waitFor(() => expect(feed).toHaveTextContent("set password abc123"));
    expect(connectorCli("https://p", "fortigate", "x")).toContain('set resource "https://p/api/feed/local.txt"');
  });

  it("her nedenin metni var", () => {
    for (const w of ["off", "kind", "severity", "protected", "contacted", "known", "released", "limit", "ask"]) expect(tr).toHaveProperty([`bans.why.${w}`]);
  });
});

describe("AD ve DNS", () => {
  it("bağlantı denemesi adımları gösterir, parola yazılmadıysa boş gider", async () => {
    const calls = setup(<DirectoryTab />);
    fireEvent.click(await screen.findByRole("button", { name: "Bağlantıyı dene" }));
    const steps = await screen.findByTestId("dir-steps");
    expect(steps).toHaveTextContent("Başarısız: Bağlanma ve giriş");
    const body = calls.find((c) => c.url === "/api/directory/test")?.body as Record<string, unknown>;
    expect(body).toMatchObject({ domain: "corp.local", password: "" });
    expect(body).not.toHaveProperty("password_set");
  });
});
