import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { SettingsPage } from "../settings/SettingsPage";
import { ChangePasswordDialog } from "../account/ChangePasswordDialog";
import { UsersPage } from "./UsersPage";

const ok = (data: unknown, status = 200) => new Response(JSON.stringify({ data }), { status });
const err = (status: number, msg: string) => new Response(JSON.stringify({ error: msg }), { status });

type Call = { url: string; init?: RequestInit };

// Satır menüsünü açar (Radix menü tetikleyicisi pointerdown ile açılır).
const openMenu = (name: string) => fireEvent.pointerDown(screen.getByRole("button", { name: `${name} için işlemler` }), { button: 0, ctrlKey: false });

function wrap(ui: React.ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter>{ui}</MemoryRouter>
    </QueryClientProvider>,
  );
}

afterEach(() => vi.unstubAllGlobals());

describe("UsersPage", () => {
  it("lists users and adds one showing generated password", async () => {
    const calls: Call[] = [];
    let users = [
      { username: "admin", role: "yonetici", disabled: false, created_at: 1_765_289_109_000, last_login: 1_765_289_109_000 },
      { username: "ayse", role: "izleyici", disabled: true, created_at: 1_765_289_109_000, last_login: 0 },
    ];
    vi.stubGlobal("fetch", vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ url, init });
      if (url === "/api/auth/me") return ok({ username: "admin", role: "yonetici" });
      if (url === "/api/users" && init?.method === "POST") {
        users = [...users, { username: "veli", role: "izleyici", disabled: false, created_at: 1, last_login: 0 }];
        return ok({ password: "Gizli-123" }, 201);
      }
      if (url === "/api/users") return ok(users);
      return new Response(null, { status: 204 });
    }));
    wrap(<UsersPage />);
    expect(await screen.findByText("ayse")).toBeInTheDocument();
    for (const h of ["Kullanıcı", "Rol", "Durum", "Son giriş"]) expect(screen.getByRole("columnheader", { name: h })).toBeInTheDocument();
    openMenu("ayse");
    expect(await screen.findByRole("menuitem", { name: "Etkinleştir" })).toBeInTheDocument();
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

    fireEvent.click(screen.getByRole("button", { name: "Kullanıcı ekle" }));
    fireEvent.change(screen.getByLabelText("Kullanıcı adı"), { target: { value: "veli" } });
    fireEvent.change(screen.getByLabelText("Rol"), { target: { value: "izleyici" } });
    fireEvent.click(screen.getByRole("button", { name: "Ekle" }));

    const dlg = await screen.findByRole("dialog", { name: "Yeni parola (bir kez gösterilir)" });
    expect(within(dlg).getByText("Gizli-123")).toBeInTheDocument();
    expect(within(dlg).getByRole("button", { name: "Kopyala" })).toBeInTheDocument();
    const post = calls.find((c) => c.url === "/api/users" && c.init?.method === "POST")!;
    expect(JSON.parse(String(post.init!.body))).toEqual({ username: "veli", role: "izleyici" });
    fireEvent.click(within(dlg).getByRole("button", { name: "Kapat" }));
    expect(await screen.findByText("veli")).toBeInTheDocument();
  });

  it("shows API message on 409", async () => {
    vi.stubGlobal("fetch", vi.fn(async (url: string, init?: RequestInit) => {
      if (url === "/api/users" && init?.method === "GET") return ok([{ username: "admin", role: "yonetici", disabled: false, created_at: 1, last_login: 0 }]);
      if (init?.method === "PATCH") return err(409, "son etkin yönetici kaldırılamaz");
      return ok({});
    }));
    wrap(<UsersPage />);
    await screen.findByText("admin");
    openMenu("admin");
    fireEvent.click(await screen.findByRole("menuitem", { name: "Devre dışı bırak" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("son etkin yönetici kaldırılamaz");
  });
});

describe("Kullanıcı satır işlemleri", () => {
  const base = [
    { username: "admin", role: "yonetici", disabled: false, created_at: 1, last_login: 0 },
    { username: "ayse", role: "izleyici", disabled: false, created_at: 1, last_login: 0 },
  ];
  function stub(calls: Call[]) {
    vi.stubGlobal("fetch", vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ url, init });
      if (url === "/api/auth/me") return ok({ username: "admin", role: "yonetici" });
      if (url === "/api/users" && (!init?.method || init.method === "GET")) return ok(base);
      return new Response(null, { status: 204 });
    }));
  }

  it("her satırın menüsü beş işlemi sunar; kendi satırında Sil devre dışıdır", async () => {
    stub([]);
    wrap(<UsersPage />);
    await screen.findByText("ayse");
    openMenu("ayse");
    for (const n of ["Rolü değiştir", "Devre dışı bırak", "Parolayı sıfırla", "Sil"]) {
      expect(await screen.findByRole("menuitem", { name: n })).toBeInTheDocument();
    }
    expect(screen.getByRole("menuitem", { name: "Sil" })).not.toHaveAttribute("data-disabled");
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("menuitem", { name: "Sil" })).toBeNull());
    openMenu("admin");
    expect(await screen.findByRole("menuitem", { name: "Sil" })).toHaveAttribute("data-disabled");
  });

  it("rol değiştirme PATCH gönderir", async () => {
    const calls: Call[] = [];
    stub(calls);
    wrap(<UsersPage />);
    await screen.findByText("ayse");
    openMenu("ayse");
    fireEvent.click(await screen.findByRole("menuitem", { name: "Rolü değiştir" }));
    await waitFor(() => expect(calls.some((c) => c.init?.method === "PATCH")).toBe(true));
    const c = calls.find((x) => x.init?.method === "PATCH")!;
    expect(c.url).toBe("/api/users/ayse");
    expect(JSON.parse(String(c.init!.body))).toEqual({ role: "yonetici" });
  });

  it("Sil: fiil + isim başlıklı onay penceresi; onayda DELETE gider, vazgeçince gitmez ve odak tetikleyiciye döner", async () => {
    const calls: Call[] = [];
    stub(calls);
    wrap(<UsersPage />);
    await screen.findByText("ayse");
    openMenu("ayse");
    fireEvent.click(await screen.findByRole("menuitem", { name: "Sil" }));
    let dlg = await screen.findByRole("dialog", { name: "Kullanıcıyı sil" });
    expect(within(dlg).getByText("ayse silinsin mi?")).toBeInTheDocument();
    fireEvent.click(within(dlg).getByRole("button", { name: "Vazgeç" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(calls.some((c) => c.init?.method === "DELETE")).toBe(false);
    await waitFor(() => expect(screen.getByRole("button", { name: "ayse için işlemler" })).toHaveFocus());

    openMenu("ayse");
    fireEvent.click(await screen.findByRole("menuitem", { name: "Sil" }));
    dlg = await screen.findByRole("dialog", { name: "Kullanıcıyı sil" });
    fireEvent.click(within(dlg).getByRole("button", { name: "Kullanıcıyı sil" }));
    await waitFor(() => expect(calls.some((c) => c.init?.method === "DELETE" && c.url === "/api/users/ayse")).toBe(true));
  });

  it("işlem hatasında Tekrar dene son işlemi yeniden çalıştırır", async () => {
    let fail = true;
    const calls: Call[] = [];
    vi.stubGlobal("fetch", vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ url, init });
      if (url === "/api/auth/me") return ok({ username: "admin", role: "yonetici" });
      if (url === "/api/users" && (!init?.method || init.method === "GET")) return ok(base);
      if (init?.method === "PATCH" && fail) return err(500, "iç hata");
      return new Response(null, { status: 204 });
    }));
    wrap(<UsersPage />);
    await screen.findByText("ayse");
    openMenu("ayse");
    fireEvent.click(await screen.findByRole("menuitem", { name: "Devre dışı bırak" }));
    const alert = await screen.findByRole("alert");
    fail = false;
    fireEvent.click(within(alert).getByRole("button", { name: "Tekrar dene" }));
    await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
    expect(calls.filter((c) => c.init?.method === "PATCH")).toHaveLength(2);
  });
});

describe("viewer", () => {
  it("viewer does not see Kullanıcılar tab nor settings save button", async () => {
    vi.stubGlobal("fetch", vi.fn(async (url: string) => {
      if (url === "/api/auth/me") return ok({ username: "göz", role: "izleyici" });
      if (url === "/api/settings/schema") return ok({ defs: [{ key: "retention.raw_days", module: "retention", label: "Ham log saklama süresi", help: "", kind: "int", default: 0, advanced: false, enum: [], min: 0, max: 3650, unit: "gün" }], presets: {} });
      if (url === "/api/settings") return ok({ values: { "retention.raw_days": 0 }, applied: {} });
      if (url.startsWith("/api/system")) return ok({ disk_total: 1, disk_free: 1, tables: [], ratio: 1, oldest_log: 0, daily_growth: 0, days_left: 0, collector_last: 0, collector_alive: true, last_1h: {}, last_24h: {}, disk_cap: 0, filtered_1h: 0, filtered_24h: 0, rejected_1h: 0, rejected_24h: 0 });
      return ok([]);
    }));
    wrap(<SettingsPage />);
    await screen.findByLabelText(/Ham log saklama/);
    await waitFor(() => expect(screen.queryByRole("button", { name: "Kaydet" })).toBeNull());
    expect(screen.getByRole("tab", { name: "Genel" })).toBeInTheDocument();
    expect(screen.queryByRole("tab", { name: "Kullanıcılar" })).toBeNull();
    expect(screen.getByLabelText(/Ham log saklama/)).toBeDisabled();
  });
});

describe("ChangePasswordDialog", () => {
  it("shows API error on wrong old password", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => err(400, "eski parola yanlış")));
    const onClose = vi.fn();
    wrap(<ChangePasswordDialog onClose={onClose} />);
    fireEvent.change(screen.getByLabelText("Eski parola"), { target: { value: "x" } });
    fireEvent.change(screen.getByLabelText("Yeni parola"), { target: { value: "yeni-parola-123" } });
    fireEvent.click(screen.getByRole("button", { name: "Değiştir" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("eski parola yanlış");
    expect(onClose).not.toHaveBeenCalled();
  });
});
