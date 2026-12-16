import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { I18nProvider } from "../../i18n";
import { LogsPage } from "./LogsPage";

vi.mock("../../components/ui/viz/SparkArea", () => ({ SparkArea: () => null }));

beforeEach(() => {
  localStorage.setItem("kyr.lang", "tr");
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(400);
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(800);
  vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(32);
});
afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

type Call = { url: string; init?: RequestInit };
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });
const emptyEnv = () => json({ meta: { from: 0, to: 1, step: 60_000, source: "raw" }, data: [] });

// Sahte sunucu gerçek sözleşmeyi uygular: created_at yalnız RFC3339 metni olabilir (sayı 400), yoksa sunucu doldurur.
const isRfc3339 = (v: unknown) => typeof v === "string" && !Number.isNaN(Date.parse(v));

function setup(
  role: string,
  saved: unknown[],
  path = "/logs?range=24h&q=timeout&ip=1.2.3.4&ps=100&from=1&to=2",
  opts: { getFails?: boolean } = {},
) {
  const calls: Call[] = [];
  let store = saved;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ url, init });
      if (url === "/api/auth/me") return json({ data: { username: "u", role } });
      if (url === "/api/me/prefs/searches") {
        if (init?.method === "PUT") {
          const body = JSON.parse(init.body as string) as { created_at?: unknown }[];
          if (!Array.isArray(body) || body.some((x) => x.created_at !== undefined && !isRfc3339(x.created_at))) {
            return json({ error: "body must be a JSON array of saved searches" }, 400);
          }
          store = body.map((x) => ({ ...x, created_at: x.created_at ?? "2026-12-16T10:00:00Z" }));
          return json({ data: store });
        }
        if (opts.getFails) return json({ error: "unavailable" }, 503);
        return json({ data: store });
      }
      if (url === "/api/alerts/search-rules" && init?.method === "POST") return json({ data: { id: "abc" } }, 201);
      if (url.startsWith("/api/logs?")) return json({ data: { rows: [], next: "" } });
      return emptyEnv();
    }),
  );
  function Loc() {
    return <div data-testid="loc">{useLocation().search}</div>;
  }
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <I18nProvider>
        <MemoryRouter initialEntries={[path]}>
          <LogsPage />
          <Loc />
        </MemoryRouter>
      </I18nProvider>
    </QueryClientProvider>,
  );
  return { calls, client };
}

const open = async () => fireEvent.click(await screen.findByRole("button", { name: "Kayıtlı aramalar" }));

describe("kayıtlı aramalar", () => {
  it("listeler ve tıklayınca sorguyu URL'ye uygular", async () => {
    setup("izleyici", [{ id: "a1", name: "Engellenenler", query: "range=7d&f=action%3Adeny", created_at: "2026-12-01T00:00:00Z" }]);
    await open();
    fireEvent.click(await screen.findByText("Engellenenler"));
    await waitFor(() => expect(screen.getByTestId("loc").textContent).toBe("?range=7d&f=action%3Adeny"));
  });

  it("mevcut aramayı ip/ps/from/to olmadan kaydeder", async () => {
    const { calls } = setup("izleyici", []);
    await open();
    fireEvent.click(await screen.findByRole("button", { name: /Mevcut aramayı kaydet/ }));
    const name = await screen.findByLabelText("Ad");
    expect(name).toHaveValue("timeout");
    fireEvent.change(name, { target: { value: "Zaman aşımı" } });
    fireEvent.click(screen.getByRole("button", { name: "Kaydet" }));
    await waitFor(() => expect(calls.some((c) => c.init?.method === "PUT")).toBe(true));
    const put = calls.find((c) => c.init?.method === "PUT")!;
    const body = JSON.parse(put.init!.body as string);
    expect(body).toHaveLength(1);
    expect(body[0]).toMatchObject({ name: "Zaman aşımı", query: "range=24h&q=timeout" });
    expect(body[0].id).toMatch(/^[0-9a-f]{12}$/);
    expect(body[0].created_at === undefined || typeof body[0].created_at === "string").toBe(true);
    // Sunucu 400 verseydi iyimser öğe geri alınırdı; kayıt listede kalmalı.
    await open();
    expect(await screen.findByText("Zaman aşımı")).toBeInTheDocument();
  });

  it("liste yüklenemezse kaydet ve sil kapalı, hata gösterilir", async () => {
    const { calls } = setup("izleyici", [], undefined, { getFails: true });
    await open();
    expect(await screen.findByText("Kayıtlı aramalar yüklenemedi")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Mevcut aramayı kaydet/ })).toBeDisabled();
    expect(screen.queryByText("Henüz kayıtlı arama yok.")).not.toBeInTheDocument();
    expect(calls.some((c) => c.init?.method === "PUT")).toBe(false);
  });

  it("uzun varsayılan ad 80 karaktere kısaltılır", async () => {
    setup("izleyici", [], "/logs?range=24h&q=" + "a".repeat(120));
    await open();
    fireEvent.click(await screen.findByRole("button", { name: /Mevcut aramayı kaydet/ }));
    expect((await screen.findByLabelText("Ad")) as HTMLInputElement).toHaveValue("a".repeat(80));
    expect(screen.getByRole("button", { name: "Kaydet" })).toBeEnabled();
  });

  it("siler", async () => {
    const { calls } = setup("izleyici", [
      { id: "a1", name: "Bir", query: "q=1", created_at: "2026-12-01T00:00:00Z" },
      { id: "b2", name: "İki", query: "q=2", created_at: "2026-12-02T00:00:00Z" },
    ]);
    await open();
    fireEvent.click(await screen.findByRole("button", { name: "Bir kayıtlı aramasını sil" }));
    await waitFor(() => expect(calls.some((c) => c.init?.method === "PUT")).toBe(true));
    const body = JSON.parse(calls.find((c) => c.init?.method === "PUT")!.init!.body as string);
    expect(body.map((s: { id: string }) => s.id)).toEqual(["b2"]);
    await waitFor(() => expect(screen.queryByText("Bir")).not.toBeInTheDocument());
  });
});

describe("aramadan uyarı oluştur", () => {
  it("izleyiciye görünmez", async () => {
    const { client } = setup("izleyici", []);
    await screen.findByRole("button", { name: "Kayıtlı aramalar" });
    await waitFor(() => expect(client.getQueryState(["me"])?.status).toBe("success"));
    expect(screen.queryByRole("button", { name: "Uyarı oluştur" })).not.toBeInTheDocument();
  });

  it("yönetici için doğru gövdeyi gönderir", async () => {
    const { calls } = setup("yonetici", []);
    fireEvent.click(await screen.findByRole("button", { name: "Uyarı oluştur" }));
    const name = await screen.findByLabelText("Ad");
    expect(name).toHaveValue("timeout");
    fireEvent.change(name, { target: { value: "Çok zaman aşımı" } });
    fireEvent.change(screen.getByLabelText("Zaman penceresi"), { target: { value: "60" } });
    fireEvent.change(screen.getByLabelText("Eşik (log sayısı)"), { target: { value: "25" } });
    fireEvent.click(screen.getAllByRole("button", { name: "Uyarı oluştur" }).at(-1)!);
    await waitFor(() => expect(calls.some((c) => c.url === "/api/alerts/search-rules")).toBe(true));
    const body = JSON.parse(calls.find((c) => c.url === "/api/alerts/search-rules")!.init!.body as string);
    expect(body).toMatchObject({ name: "Çok zaman aşımı", window_min: 60, threshold: 25 });
    const q = new URLSearchParams(body.query);
    expect(q.get("q")).toBe("timeout");
    for (const k of ["limit", "cursor", "columns", "from", "to", "range"]) expect(q.has(k)).toBe(false);
  });
});
