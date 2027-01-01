import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import * as csv from "../../lib/csv";
import { ChangesPage } from "./ChangesPage";
import type { Change } from "./changes";

const now = Date.now();
const row = (o: Partial<Change>): Change => ({ id: "5-1", at: now, devid: "FG1", vd: "root", user: "admin", via: "GUI", src: "10.0.0.5", action: "edit", category: "policy", path: "firewall.policy", obj: "7", fields: [{ key: "action", old: "accept", new: "deny" }], ...o });
const ROWS = [
  row({}),
  row({ id: "5-2", action: "add", category: "admin", path: "system.admin", obj: "ali", fields: ["a", "b", "c", "d", "son"].map((k) => ({ key: k, old: "", new: k === "a" ? "***" : "1" })) }),
  row({ id: "5-3", devid: "PA1", action: "delete", category: "object", path: "shared address Sunucu", obj: "Sunucu", fields: [] }),
  row({ id: "5-4", action: "commit", category: "commit", path: "commit", obj: "", fields: [] }),
];
function setup(url = "/changes", rows = ROWS) {
  const calls: URL[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    const x = new URL(u, "http://x");
    if (x.pathname === "/api/devices") return new Response(JSON.stringify({ data: [{ devid: "FG1", devname: "Merkez-FG" }] }));
    calls.push(x);
    const data = x.searchParams.has("before") ? { rows: [row({ id: "4-9", user: "eski" })], next: "" } : { rows, next: rows.length ? "5-4" : "", totals: { count: 40, users: 2, policy: 9, deleted: 1 }, users: ["admin", "ayse"] };
    return new Response(JSON.stringify({ data }));
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}><ChangesPage /></MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

describe("Değişiklik geçmişi", () => {
  it("kim, nereden, neyi, hangi değerden hangisine değiştirdi", async () => {
    setup();
    const r = await screen.findAllByTestId("change-row");
    for (const s of ["admin", "GUI", "10.0.0.5", "Değiştirildi", "firewall.policy 7", "action: accept → deny"]) expect(r[0]).toHaveTextContent(s);
    expect(r[1]).toHaveTextContent("a: gizli");
    expect(r[1]).not.toHaveTextContent("son");
    fireEvent.click(screen.getByRole("button", { name: "Tamamını göster" }));
    expect(r[1]).toHaveTextContent("son: 1");
    expect(r[2]).toHaveTextContent("shared address Sunucu");
    expect(r[2]).not.toHaveTextContent("Sunucu Sunucu");
    await waitFor(() => expect(r[0]).toHaveTextContent("Merkez-FG"));
    expect(screen.getByText("40")).toBeInTheDocument();
  });

  it("filtreler ve imleç sorguya gider, CSV hepsini içerir", async () => {
    const calls = setup("/changes?devid=FG1");
    await screen.findAllByTestId("change-row");
    fireEvent.click(screen.getByRole("button", { name: "Daha eskileri göster" }));
    await waitFor(() => expect(screen.getAllByTestId("change-row")).toHaveLength(5));
    expect(calls[1].searchParams.get("before")).toBe("5-4");
    expect(calls[1].searchParams.get("devid")).toBe("FG1");
    fireEvent.change(screen.getByLabelText("Değiştiren"), { target: { value: "ayse" } });
    fireEvent.change(screen.getByLabelText("Tür"), { target: { value: "vpn" } });
    fireEvent.change(screen.getByLabelText("İşlem"), { target: { value: "delete" } });
    await waitFor(() => {
      const p = calls[calls.length - 1].searchParams;
      expect([p.get("user"), p.get("category"), p.get("action")]).toEqual(["ayse", "vpn", "delete"]);
    });
    const dl = vi.spyOn(csv, "downloadText").mockImplementation(() => {});
    fireEvent.click(screen.getByRole("button", { name: "CSV indir" }));
    await waitFor(() => expect(dl).toHaveBeenCalled());
    expect(dl.mock.calls[0][1].trim().split("\r\n")).toHaveLength(6);
  });

  it("tek nesneye filtrelenir ve filtre kaldırılır", async () => {
    const calls = setup("/changes?path=firewall.policy&obj=7");
    await screen.findAllByTestId("change-row");
    expect(calls[0].searchParams.get("obj")).toBe("7");
    fireEvent.click(screen.getByRole("button", { name: "Nesne filtresini kaldır" }));
    await waitFor(() => expect(calls[calls.length - 1].searchParams.has("obj")).toBe(false));
  });

  it("boşsa neden boş olabileceğini söyler", async () => {
    setup("/changes", []);
    expect(await screen.findByText("Bu aralıkta değişiklik kaydı yok")).toBeInTheDocument();
  });
});
