import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { WebPage } from "./WebPage";
import type { WebOverview } from "./web";

const row = { key: "", count: 3, blocked: 0, users: 1, sites: 1, bytes: 0, last: 1_765_289_109_000, cat: "" };
const FULL: WebOverview = {
  kind: "web", kinds: { web: 3, dns: 2, traffic: 4 }, totals: { ...row, count: 1234 },
  sites: [{ ...row, key: "ornek.com", cat: "News", blocked: 2 }],
  users: [{ ...row, key: "ayse", name: "Ayşe Yılmaz", department: "BT", host: "", ips: ["10.0.0.5"], bytes: 4096 }, { ...row, key: "10.0.0.7", name: "", department: "", host: "pc7", ips: [] }],
  cats: [{ ...row, key: "News" }], apps: [], series: [[1, 1, 0], [2, 2, 0]], sized: true,
};
function Loc() {
  return <output data-testid="loc">{useLocation().search}</output>;
}
function setup(data: unknown, url = "/web", bytes: () => Promise<Response> = async () => new Response(JSON.stringify({ data: { "ornek.com": 2048 } }))) {
  const calls: string[] = [];
  vi.stubGlobal("fetch", vi.fn(async (u: string) => {
    calls.push(u);
    if (u.startsWith("/api/web/bytes")) return bytes();
    return new Response(JSON.stringify({ data: u.startsWith("/api/web/urls") ? [{ url: "ornek.com/spor", count: 5, blocked: 0, users: 2 }] : data }), { status: 200 });
  }));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[url]}><WebPage /><Loc /></MemoryRouter>
    </QueryClientProvider>,
  );
  return calls;
}
afterEach(() => vi.unstubAllGlobals());

describe("Web kullanımı", () => {
  it("siteden kullanıcılara, kullanıcıdan sitelerine iner", async () => {
    const calls = setup(FULL);
    fireEvent.click(await screen.findByRole("button", { name: "ornek.com" }));
    const users = await screen.findByTestId("web-users");
    await waitFor(() => expect(calls.some((u) => u.includes("/api/web/overview") && u.includes("site=ornek.com"))).toBe(true));
    expect(within(users).getByText("BT")).toBeInTheDocument();
    expect(within(users).getByRole("button", { name: "pc7" })).toBeInTheDocument(); // adı bilinen cihaz, IP altında
    fireEvent.click(within(users).getByRole("button", { name: "Ayşe Yılmaz" }));
    await waitFor(() => expect(screen.getByTestId("loc")).toHaveTextContent("who=ayse"));
    fireEvent.click(screen.getByRole("button", { name: "ornek.com filtresini kaldır" }));
    await waitFor(() => expect(screen.getByTestId("loc")).not.toHaveTextContent("site="));
  });

  it("site sekmesinde en çok gezenleri gösterir; seçilen kişinin raporuna bağlar", async () => {
    setup({ ...FULL, identity: { name: "Ayşe Yılmaz", department: "BT", host: "", title: "", mail: "" } });
    const top = await screen.findByTestId("web-top-users");
    expect(screen.queryByRole("link", { name: /rapor/i })).toBeNull();
    fireEvent.click(await within(top).findByRole("button", { name: "Ayşe Yılmaz" }));
    const link = await screen.findByRole("link", { name: "Bu kullanıcının raporu" });
    expect(link.getAttribute("href")).toMatch(/^\/reports\?.*tpl=user.*who=ayse/);
    expect(screen.queryByTestId("web-top-users")).toBeNull();
  });

  it("site trafiğini beklemeden açılır, sütun sonradan dolar", async () => {
    let done!: (r: Response) => void;
    setup(FULL, "/web", () => new Promise((r) => (done = r)));
    const sites = await screen.findByTestId("web-sites");
    expect(await within(sites).findByText("…")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /CSV/ })).toBeDisabled();
    done(new Response(JSON.stringify({ data: { "ornek.com": 2048 } })));
    expect(await within(sites).findByText(/^2,0\sKB$/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /CSV/ })).toBeEnabled();
  });

  it("site trafiği hesaplanamazsa sütun gizlenir, uzun aralıkta istenmez", async () => {
    setup(FULL, "/web", async () => new Response("{}", { status: 500 }));
    await screen.findByRole("button", { name: "ornek.com" });
    await waitFor(() => expect(screen.queryByText("Trafik ≈")).toBeNull());
    cleanup();
    const calls = setup({ ...FULL, sized: false });
    await screen.findByRole("button", { name: "ornek.com" });
    expect(calls.some((u) => u.startsWith("/api/web/bytes"))).toBe(false);
  });

  it("tam adresleri filtrele birlikte ister", async () => {
    const calls = setup(FULL, "/web?tab=urls&who=ayse");
    expect(await screen.findByText("ornek.com/spor")).toBeInTheDocument();
    expect(calls.find((u) => u.startsWith("/api/web/urls"))).toContain("who=ayse");
  });

  it("kayıt gelmiyorsa FortiGate ayarını anlatır", async () => {
    setup({ ...FULL, kinds: {}, sites: [], users: [], cats: [], series: [] });
    expect(await screen.findByTestId("web-setup")).toHaveTextContent("set log-all-url enable");
  });
});
