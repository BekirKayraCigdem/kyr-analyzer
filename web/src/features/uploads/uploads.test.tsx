import { fireEvent, render, screen, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import * as csv from "../../lib/csv";
import { change, fillDays, type Dest, type Host } from "./uploads";
import { UploadsPage } from "./UploadsPage";

const now = Date.now();
const GB = 1024 ** 3;
const host = (o: Partial<Host>): Host => ({ ip: "10.0.0.9", name: "", users: [], devids: ["FG1"], bytes: GB, prev: GB, rcvd: 0, days: 3, dests: 2, channels: [{ name: "web", bytes: GB }], top_dest: "Örnek Bulut", last: now, anomalies: [], ...o });
const dest = (o: Partial<Dest>): Dest => ({ key: "AS1", org: "Örnek Bulut", ips: ["82.1.1.1"], countries: ["NL"], apps: [], channels: [{ name: "storage", bytes: GB }], bytes: GB, prev: 0, hosts: 1, new: false, first: now, last: now, ...o });
const slow = { id: "a", kind: "slow_upload", devid: "FG1", entity: "10.0.0.5", severity: "medium", status: "open", score: 5, observed: 3 * GB, expected: GB, details: {}, note: "", updated_by: "", first_seen: now, last_seen: now } as const;
const DATA = {
  days: 7, total: 4 * GB, prev: 2 * GB, has_prev: true, host_count: 2, daily: [], channels: [{ name: "web", bytes: 3 * GB }, { name: "storage", bytes: GB }],
  hosts: [host({ ip: "10.0.0.5", name: "PC-ALI", users: ["ali"], bytes: 3 * GB, prev: 0, anomalies: [slow] }), host({})],
  dests: [dest({ new: true }), dest({ key: "", org: "", ips: [], countries: [], bytes: 1000 })],
};
const FILE = { ts: now, devid: "FG1", ip: "10.0.0.5", name: "PC-ALI", user: "ali", dst: "82.1.1.1", org: "Örnek Bulut", cc: "NL", host: "", app: "Dropbox_File.Upload", file: "maas.xlsx", type: "xlsx", size: 2048, source: "dlp", rule: "Kredi kartı", blocked: true };
function setup(url = "/uploads") {
  const calls: URL[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    const x = new URL(u, "http://x");
    calls.push(x);
    const out = ({ "/api/devices": [{ devid: "FG1", devname: "Merkez-FG" }], "/api/uploads": DATA, "/api/uploads/detail": { daily: [], dests: [dest({})] }, "/api/uploads/files": { limit: 500, files: [FILE, { ...FILE, file: "plan.pdf", source: "app-ctrl", blocked: false }] } } as Record<string, unknown>)[x.pathname] ?? {};
    return new Response(JSON.stringify({ data: out }));
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}><UploadsPage /></MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

describe("Veri sızıntısı", () => {
  it("değişim ve gün doldurma", () => {
    expect(change(150, 100, true)).toEqual({ text: "+%50", up: true });
    expect(change(50, 100, true)).toEqual({ text: "−%50", up: false });
    expect(change(2000, 100, true)).toEqual({ text: "×20", up: true });
    expect([change(1, 0, true), change(1, 1, false)]).toEqual([null, null]);
    const day = 86_400_000;
    expect(fillDays([{ day: day * 9, bytes: 5 }], 3, day * 10 + 5)).toEqual([{ day: day * 8, bytes: 0 }, { day: day * 9, bytes: 5 }, { day: day * 10, bytes: 0 }]);
  });

  it("cihazlar ve ayrıntı", async () => {
    const calls = setup("/uploads?days=30&devid=FG1");
    const r = await screen.findAllByTestId("host-row");
    for (const x of ["PC-ALI", "10.0.0.5 · ali", "Güne yayılmış veri gönderimi", "önce yoktu"]) expect(r[0]).toHaveTextContent(x);
    expect(calls.some((c) => c.pathname === "/api/uploads/files")).toBe(false);
    fireEvent.click(within(r[0]).getByRole("button", { name: "PC-ALI" }));
    const box = await screen.findByTestId("upload-detail");
    expect(await within(box).findByTestId("dest-row")).toHaveTextContent("Bulut depolama");
    expect(box).toHaveTextContent("Merkez-FG");
    const p = calls.find((c) => c.pathname === "/api/uploads/detail")!.searchParams;
    expect([p.get("ip"), p.get("days"), p.get("devid")]).toEqual(["10.0.0.5", "30", "FG1"]);
  });

  it("hedefler: yeni kurum ve küçük aktarımlar", async () => {
    setup("/uploads?tab=dests");
    const r = await screen.findAllByTestId("dest-row");
    expect(r[0]).toHaveTextContent("Örnek BulutYeni");
    expect(r[0]).toHaveTextContent("Hollanda");
    expect(r[1]).toHaveTextContent("Küçük aktarımlar");
  });

  it("dosyalar, arama ve CSV", async () => {
    const dl = vi.spyOn(csv, "downloadText").mockImplementation(() => {});
    setup("/uploads?tab=files");
    const r = await screen.findAllByTestId("file-row");
    expect(r[0]).toHaveTextContent("Engellendi");
    expect(r[1]).toHaveTextContent("Gönderildi");
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "maas" } });
    expect(await screen.findAllByTestId("file-row")).toHaveLength(1);
    fireEvent.click(screen.getByRole("button", { name: "CSV indir" }));
    expect(dl.mock.calls[0][1].trim().split("\r\n")).toHaveLength(2);
  });
});
