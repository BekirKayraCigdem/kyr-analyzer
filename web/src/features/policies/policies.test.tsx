import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import * as csv from "../../lib/csv";
import { PoliciesPage } from "./PoliciesPage";
import type { Policies, Policy } from "./policies";

const D = 86_400_000;
const now = Date.now();
const pol = (o: Partial<Policy>): Policy => ({ devid: "FG1", vd: "root", key: "1", id: 1, name: "a", finding: "", sessions: 500, blocked: 0, bytes: 2048, days: 30, srcs: 3, dsts: 4, ports: 1, services: ["HTTPS"], srcifs: ["lan"], dstifs: ["wan1"], first: now - 200 * D, last: now, idle: 0, done: 0, done_by: "", ...o });
const DATA: Policies = {
  days: 30,
  devices: [{ devid: "FG1", since: now - 200 * D, last: now, days: 200 }, { devid: "PA1", since: now - 12 * D, last: now, days: 12 }],
  policies: [
    pol({ key: "7", id: 7, name: "eski-ftp", finding: "unused", sessions: 0, idle: 45, last: now - 45 * D, services: [] }),
    pol({ key: "8", id: 8, name: "", finding: "unused", sessions: 0, idle: 90, last: now - 90 * D, services: [] }),
    pol({ key: "2", id: 2, name: "hepsi", finding: "broad", ports: 900, dsts: 300 }),
    pol({ key: "3", id: 3, name: "nadir", finding: "low", sessions: 4, days: 2 }),
    pol({ key: "9", id: 9, name: "silinmis", finding: "unused", sessions: 0, idle: 100, done: now, done_by: "ali" }),
    pol({ devid: "PA1", vd: "vsys1", key: "uuid-1", id: 0, name: "web out" }),
    pol({ key: "6", id: 6, name: "utm", sessions: 0 }),
  ],
};
function setup(url = "/policies", role = "yonetici", data: Policies = DATA) {
  const calls: { url: string; body?: string }[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string, init?: RequestInit) => {
    calls.push({ url: u, body: init?.body as string | undefined });
    if (init?.method === "POST") return new Response(null, { status: 204 });
    const p = u.split("?")[0];
    const out = ({ "/api/auth/me": { username: "ali", role }, "/api/devices": [{ devid: "FG1", devname: "Merkez-FG" }], "/api/policies": data, "/api/stats/top": [{ key: u.includes("dim=service") ? "FTP" : "10.0.0.5", logs: 3, sessions: 3, sent_bytes: 0, rcvd_bytes: 0 }] } as Record<string, unknown>)[p] ?? {};
    return new Response(JSON.stringify({ data: out }), { status: 200 });
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}><PoliciesPage /></MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => vi.unstubAllGlobals());

describe("Politika temizliği", () => {
  it("kullanılmayanları en uzun süredir durandan başlatır, incelenenleri ayırır", async () => {
    setup();
    const rows = await screen.findAllByTestId("policy-row");
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent("Politika 8");
    expect(rows[0]).toHaveTextContent("90 gündür kayıt yok");
    await waitFor(() => expect(rows[1]).toHaveTextContent("Merkez-FG"));
    expect(screen.getByRole("tab", { name: /Tüm politikalar\s*7/ })).toBeInTheDocument();
    expect(screen.getByText(/PA1 \(12 gün\)/)).toBeInTheDocument();
  });

  it("satır açılınca politikanın son haftasındaki kullanımını sorar", async () => {
    const calls = setup();
    fireEvent.click(await screen.findByRole("button", { name: "eski-ftp" }));
    const box = await screen.findByTestId("policy-detail");
    expect(await within(box).findByText("FTP")).toBeInTheDocument();
    const top = calls.filter((c) => c.url.startsWith("/api/stats/top")).map((c) => new URLSearchParams(c.url.split("?")[1]));
    expect(top).toHaveLength(3);
    expect(top[0].getAll("f")).toEqual(["policyid:7", "type:traffic", "subtype:forward"]);
    expect(Number(top[0].get("to")) - Number(top[0].get("from"))).toBe(7 * D + 1000);
    expect(within(box).getByRole("link", { name: "Loglarda göster" }).getAttribute("href")).toContain("policyid%3A7");
    expect(within(box).getByRole("link", { name: "Bu politikanın değişiklikleri" }).getAttribute("href")).toMatch(/^\/changes\?.*path=firewall\.policy&obj=7$/);
  });

  it("işaretler ve geri alır; izleyicide düğme yoktur", async () => {
    const calls = setup();
    fireEvent.click(await screen.findByRole("button", { name: "eski-ftp politikasını incelendi diye işaretle" }));
    await waitFor(() => expect(calls.some((c) => c.body)).toBe(true));
    expect(JSON.parse(calls.find((c) => c.body)!.body!)).toEqual({ devid: "FG1", vd: "root", key: "7", finding: "unused", done: true });
  });

  it("incelenenler sekmesinde kim ne zaman yazar", async () => {
    setup("/policies?tab=done", "izleyici");
    const rows = await screen.findAllByTestId("policy-row");
    expect(rows).toHaveLength(1);
    expect(rows[0]).toHaveTextContent("ali inceledi");
    expect(screen.queryByRole("button", { name: /işaretini geri al/ })).toBeNull();
  });

  it("tüm politikalarda arar ve CSV verir; Palo Alto politikası adla filtrelenir", async () => {
    const calls = setup("/policies?tab=all&days=90&devid=FG1");
    expect(await screen.findAllByTestId("policy-row")).toHaveLength(7);
    expect(calls.some((c) => c.url === "/api/policies?days=90&devid=FG1")).toBe(true);
    expect(screen.getByText("Trafik kaydı yok, yalnız güvenlik olayları geliyor")).toBeInTheDocument();
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "web" } });
    expect(screen.getAllByTestId("policy-row")).toHaveLength(1);
    const save = vi.spyOn(csv, "downloadText").mockImplementation(() => {});
    fireEvent.click(screen.getByRole("button", { name: "CSV indir" }));
    expect(save.mock.calls[0][1].trim().split(/\r?\n/)).toHaveLength(2);
    save.mockRestore();
    fireEvent.click(screen.getByRole("button", { name: "web out" }));
    await waitFor(() => expect(calls.some((c) => c.url.includes("policyname%3Aweb+out"))).toBe(true));
  });
});
