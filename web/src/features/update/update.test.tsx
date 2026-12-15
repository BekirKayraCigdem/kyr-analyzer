import { afterEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { UpdatePage, jobLabel } from "./UpdatePage";
import { tr } from "../../i18n/tr";
import { BackupsTab } from "../settings/BackupsTab";

const ok = (data: unknown, status = 200) => new Response(JSON.stringify({ data }), { status });
const err = (status: number, msg: string) => new Response(JSON.stringify({ error: msg }), { status });

const iso = (agoMs: number) => new Date(Date.now() - agoMs).toISOString();
const commit = (hash: string, subject: string) => ({ hash, date: iso(86400000), subject });

function status(over: Record<string, unknown> = {}) {
  return {
    current: commit("f98472a", "test(ingest): zehir spool"),
    remote: commit("a1b2c3d", "feat(web): yeni"),
    behind: 2,
    commits: [commit("a1b2c3d", "feat(web): yeni"), commit("b2c3d4e", "fix(api): düzeltme")],
    last_check: { at: iso(7260000), ok: true, error: "" },
    running: null,
    last_jobs: [
      { id: "20261210-140200-abc123", job: "update", ok: true, started: iso(3600000), finished: iso(3500000), requested_by: "admin", prev: "329de25", new: "f98472a", error: "" },
    ],
    ...over,
  };
}

function wrap(ui: React.ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter>{ui}</MemoryRouter>
    </QueryClientProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

const me = (role: string) => ok({ username: "u", role });

describe("UpdatePage", () => {
  it("shows behind commits and Güncelle for admin", async () => {
    vi.stubGlobal("fetch", vi.fn(async (url: string) => {
      if (url === "/api/auth/me") return me("yonetici");
      if (url === "/api/update/status") return ok(status());
      return ok([]);
    }));
    wrap(<UpdatePage />);
    expect(await screen.findByText("2 yeni değişiklik:")).toBeInTheDocument();
    expect(screen.getByText(/fix\(api\): düzeltme/)).toBeInTheDocument();
    expect(screen.getByText(/test\(ingest\): zehir spool/)).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "Güncelle" })).toBeEnabled();
    expect(screen.getByRole("button", { name: "Denetle" })).toBeEnabled();
    expect(screen.getByText(/son denetim: 2 sa önce/)).toBeInTheDocument();
    expect(screen.getByText(/~1–3 dk erişilemez/)).toBeInTheDocument();
    const row = screen.getByText("güncelleme").closest("tr")!;
    expect(within(row).getByText("başarılı")).toBeInTheDocument();
    expect(within(row).getByText("329de25 → f98472a")).toBeInTheDocument();
    expect(within(row).getByRole("button", { name: "günlük" })).toBeInTheDocument();
  });

  it("shows Güncel when not behind", async () => {
    vi.stubGlobal("fetch", vi.fn(async (url: string) => {
      if (url === "/api/auth/me") return me("yonetici");
      return ok(status({ behind: 0, commits: null }));
    }));
    wrap(<UpdatePage />);
    expect(await screen.findByText("Güncel")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Güncelle" })).toBeNull();
  });

  it("viewer sees status but no buttons", async () => {
    vi.stubGlobal("fetch", vi.fn(async (url: string) => {
      if (url === "/api/auth/me") return me("izleyici");
      if (url === "/api/update/status") return ok(status());
      return ok([]);
    }));
    wrap(<UpdatePage />);
    expect(await screen.findByText("2 yeni değişiklik:")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Güncelle" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Denetle" })).toBeNull();
    expect(screen.getByRole("button", { name: "günlük" })).toBeInTheDocument();
  });

  it("no agent shows install hint", async () => {
    vi.stubGlobal("fetch", vi.fn(async (url: string) => {
      if (url === "/api/auth/me") return me("yonetici");
      return err(503, "Güncelleme ajanı kurulu değil veya çalışmıyor");
    }));
    wrap(<UpdatePage />);
    expect(await screen.findByText(/Güncelleme ajanı kurulu değil veya çalışmıyor\. Kurulum: deploy\/host\/INSTALL\.md/)).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "Güncelle" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Denetle" })).toBeDisabled();
  });

  it("apply polls and shows reconnecting on network error then success", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: false });
    const id = "20261211-100000-xyz789";
    let phase: "idle" | "running" | "down" | "done" = "idle";
    const calls: string[] = [];
    vi.stubGlobal("fetch", vi.fn(async (url: string, init?: RequestInit) => {
      calls.push(`${init?.method ?? "GET"} ${url}`);
      if (url === "/api/auth/me") return me("yonetici");
      if (url === "/api/update/apply") {
        phase = "running";
        return ok({ job: id }, 202);
      }
      if (url === `/api/update/jobs/${id}/log`) {
        if (phase === "down") throw new TypeError("network");
        return new Response("derleniyor…\n", { status: 200 });
      }
      if (url === "/api/update/status") {
        if (phase === "down") throw new TypeError("network");
        if (phase === "running") return ok(status({ running: { job: "update", id, started: iso(1000), requested_by: "u" } }));
        if (phase === "done") {
          return ok(status({ behind: 0, commits: null, last_jobs: [
            { id, job: "update", ok: true, started: iso(60000), finished: iso(1000), requested_by: "u", prev: "f98472a", new: "a1b2c3d", error: "" },
          ] }));
        }
        return ok(status());
      }
      return ok([]);
    }));
    wrap(<UpdatePage />);
    await act(async () => { await vi.advanceTimersByTimeAsync(10); });
    fireEvent.click(screen.getByRole("button", { name: "Güncelle" }));
    fireEvent.click(screen.getByRole("button", { name: "Evet, güncelle" }));
    await act(async () => { await vi.advanceTimersByTimeAsync(10); });
    expect(calls).toContain("POST /api/update/apply");
    await act(async () => { await vi.advanceTimersByTimeAsync(2100); });
    expect(screen.getByText(/derleniyor…/)).toBeInTheDocument();

    phase = "down";
    await act(async () => { await vi.advanceTimersByTimeAsync(2100); });
    expect(screen.getByText("Yeniden bağlanıyor…")).toBeInTheDocument();

    phase = "done";
    await act(async () => { await vi.advanceTimersByTimeAsync(2100); });
    expect(screen.getByText("Güncelleme tamamlandı. Yeni sürümü yüklemek için sayfayı yenileyin.")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Sayfayı yenile" })).toBeInTheDocument();
    expect(screen.queryByText("Yeniden bağlanıyor…")).toBeNull();
  });
});

describe("UpdatePage iş etiketi", () => {
  it("bilinmeyen iş adı undefined yerine okunur bir etiketle gösterilir", async () => {
    const id = "20261211-100000-unk001";
    vi.stubGlobal("fetch", vi.fn(async (url: string) => {
      if (url === "/api/auth/me") return me("yonetici");
      if (url === "/api/update/status") {
        return ok(status({ last_jobs: [
          { id, job: "unknown", ok: false, started: iso(60000), finished: iso(1000), requested_by: "u", prev: "", new: "", error: "bilinmeyen iş" },
        ] }));
      }
      return ok([]);
    }));
    wrap(<UpdatePage />);
    const row = (await screen.findByText("bilinmeyen iş", { selector: "td" })).closest("tr")!;
    expect(row).toBeTruthy();
    expect(screen.queryByText(/undefined/)).toBeNull();
  });

  it("jobLabel bilinmeyen adı kendisiyle döndürür", () => {
    const t = (k: keyof typeof tr) => tr[k];
    expect(jobLabel("update", t)).toBe("güncelleme");
    expect(jobLabel("unknown", t)).toBe("bilinmeyen iş");
    expect(jobLabel("baska", t)).toBe("baska");
  });
});

describe("BackupsTab", () => {
  it("backups tab lists and links download", async () => {
    const calls: string[] = [];
    vi.stubGlobal("fetch", vi.fn(async (url: string, init?: RequestInit) => {
      calls.push(`${init?.method ?? "GET"} ${url}`);
      if (url === "/api/auth/me") return me("yonetici");
      if (url === "/api/backups" && init?.method === "POST") return ok({ job: "20261211-100000-xyz789" }, 202);
      if (url === "/api/backups") return ok([{ name: "kyr-20261210-140200.zip", size: 1048576, created: iso(3600000) }]);
      return ok([]);
    }));
    wrap(<BackupsTab />);
    expect(await screen.findByText("kyr-20261210-140200.zip")).toBeInTheDocument();
    for (const h of ["Ad", "Boyut", "Tarih", "İndir"]) expect(screen.getByRole("columnheader", { name: h })).toBeInTheDocument();
    const a = screen.getByRole("link", { name: "İndir" });
    expect(a).toHaveAttribute("href", "/api/backups/kyr-20261210-140200.zip");
    expect(a).toHaveAttribute("download");
    expect(screen.getByText("Geri yükleme komut satırından yapılır: docs/backup.md")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Şimdi yedek al" }));
    await screen.findByText(/Yedek işi başlatıldı/);
    expect(calls).toContain("POST /api/backups");
  });
});

describe("UpdatePage recovery", () => {
  it("502 on first load then running status resumes the watch", async () => {
    vi.useFakeTimers();
    const id = "20261211-100000-xyz789";
    let n = 0;
    let logCalls = 0;
    vi.stubGlobal("fetch", vi.fn(async (url: string) => {
      if (url === "/api/auth/me") return me("yonetici");
      if (url === "/api/update/status") {
        if (n++ === 0) return err(502, "kötü ağ geçidi");
        return ok(status({ running: { job: "update", id, started: iso(1000), requested_by: "u" } }));
      }
      if (url === `/api/update/jobs/${id}/log`) {
        logCalls++;
        return new Response("derleniyor…\n", { status: 200 });
      }
      return ok([]);
    }));
    wrap(<UpdatePage />);
    await act(async () => { await vi.advanceTimersByTimeAsync(10); });
    expect(screen.getByText("Yeniden bağlanıyor…")).toBeInTheDocument();
    await act(async () => { await vi.advanceTimersByTimeAsync(2100); });
    expect(screen.queryByText("Yeniden bağlanıyor…")).toBeNull();
    expect(screen.getByText(/güncelleme sürüyor/)).toBeInTheDocument();
    await act(async () => { await vi.advanceTimersByTimeAsync(2100); });
    expect(logCalls).toBeGreaterThanOrEqual(2);
    expect(screen.getByText(/derleniyor…/)).toBeInTheDocument();
  });

  it("503 no agent on first load then 200 removes the hint and shows buttons", async () => {
    vi.useFakeTimers();
    let n = 0;
    vi.stubGlobal("fetch", vi.fn(async (url: string) => {
      if (url === "/api/auth/me") return me("yonetici");
      if (url === "/api/update/status") {
        if (n++ === 0) return err(503, "Güncelleme ajanı kurulu değil veya çalışmıyor");
        return ok(status());
      }
      return ok([]);
    }));
    wrap(<UpdatePage />);
    await act(async () => { await vi.advanceTimersByTimeAsync(10); });
    expect(screen.getByText(/Kurulum: deploy\/host\/INSTALL\.md/)).toBeInTheDocument();
    await act(async () => { await vi.advanceTimersByTimeAsync(10_100); });
    expect(screen.queryByText(/Kurulum: deploy\/host\/INSTALL\.md/)).toBeNull();
    expect(screen.getByRole("button", { name: "Güncelle" })).toBeEnabled();
  });
});
