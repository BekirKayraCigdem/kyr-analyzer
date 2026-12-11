import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { TopBar } from "../../components/TopBar";
import { IpCard } from "./IpCard";
import { IpLink } from "./IpLink";
import { countryFlag, countryName } from "./country";

afterEach(() => vi.unstubAllGlobals());

const info = (over: Record<string, unknown> = {}, seen: Record<string, unknown> = {}) => ({
  ip: "185.1.2.3", scope: "public", country_code: "DE", asn: 24940, org: "Hetzner Online GmbH",
  city: "Frankfurt", region: "Hessen", fgt_country: "",
  seen: { first: 1_765_289_109_000, last: Date.now() - 120_000, count: 1240, as_src: 1000, as_dst: 240, sent_bytes: 2048, rcvd_bytes: 4096, allowed: 1200, blocked: 40, ...seen },
  top_ports: [{ port: 443, count: 900 }], top_peers: [{ ip: "10.0.0.5", count: 50 }], threats: 3,
  geo: { loaded: true, version: "2026-12" }, ...over,
});

function setup(data: unknown, path = "/") {
  const fetchMock = vi.fn(async (url: string) => {
    if (url.startsWith("/api/ip/")) return new Response(JSON.stringify({ data }), { status: 200 });
    if (url === "/api/auth/me") return new Response(JSON.stringify({ data: { username: "k", role: "yonetici" } }), { status: 200 });
    if (url.startsWith("/api/system")) return new Response(JSON.stringify({ data: { collector_alive: true } }), { status: 200 });
    if (url.startsWith("/api/devices")) return new Response(JSON.stringify({ data: [] }), { status: 200 });
    return new Response(null, { status: 204 });
  });
  vi.stubGlobal("fetch", fetchMock);
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[path]}>
        <TopBar />
        <IpLink ip="185.1.2.3" />
        <IpCard />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return fetchMock;
}

describe("country", () => {
  it("countryName/countryFlag", () => {
    expect(countryName("DE")).toBe("Almanya");
    expect(countryFlag("DE")).toBe("🇩🇪");
    expect(countryName("XL")).toBe("Yerel ağ");
    expect(countryFlag("XL")).toBe("");
    expect(countryName("")).toBe("Bilinmiyor");
  });
});

describe("IP kartı", () => {
  it("opens card from log row and shows identity", async () => {
    setup(info());
    fireEvent.click(screen.getByRole("button", { name: "185.1.2.3" }));
    expect(await screen.findByText("Almanya · Frankfurt (Hessen)")).toBeInTheDocument();
    expect(screen.getByText("AS24940 Hetzner Online GmbH")).toBeInTheDocument();
    expect(screen.getByText(/1\.240 kayıt/)).toBeInTheDocument();
    expect(screen.getByText("IP verisi: DB-IP.com")).toBeInTheDocument();
    expect(screen.getByText("AbuseIPDB'de aç ↗")).toBeInTheDocument();
  });

  it("private ip shows Yerel ağ and no AbuseIPDB link", async () => {
    setup(info({ ip: "185.1.2.3", scope: "private", country_code: "XL", asn: 0, org: "", city: "", region: "" }), "/?ip=185.1.2.3");
    expect((await screen.findAllByText("Yerel ağ")).length).toBeGreaterThan(0);
    expect(screen.queryByText("AbuseIPDB'de aç ↗")).toBeNull();
  });

  it("geo not loaded hint", async () => {
    setup(info({ geo: { loaded: false, version: "" } }), "/?ip=185.1.2.3");
    expect(await screen.findByText(/IP veritabanı henüz yüklenmedi/)).toBeInTheDocument();
  });

  it("no records", async () => {
    setup(info({}, { count: 0, first: null, last: null }), "/?ip=185.1.2.3");
    expect(await screen.findByText("Bu IP için kayıt yok")).toBeInTheDocument();
  });

  it("top bar search validates", async () => {
    const f = setup(info());
    const box = screen.getByLabelText("IP sorgula");
    fireEvent.change(box, { target: { value: "1.2.3" } });
    fireEvent.submit(box.closest("form")!);
    expect(screen.getByText("Geçerli bir IP adresi girin")).toBeInTheDocument();
    expect(f.mock.calls.some((c) => String(c[0]).startsWith("/api/ip/"))).toBe(false);
    fireEvent.change(box, { target: { value: "2001:db8::1" } });
    fireEvent.submit(box.closest("form")!);
    await waitFor(() => expect(f.mock.calls.some((c) => String(c[0]).startsWith("/api/ip/2001"))).toBe(true));
  });

  it("log links", async () => {
    setup(info(), "/?ip=185.1.2.3");
    const a = await screen.findByText("Kaynak olarak logları");
    expect(a.getAttribute("href")).toBe("/logs?f=srcip%3A185.1.2.3");
    expect(screen.getByText("Hedef olarak logları").getAttribute("href")).toBe("/logs?f=dstip%3A185.1.2.3");
  });
});

describe("log hücreleri", () => {
  it("ülke hücresi bayrak+ad, IP hücresi IpLink", async () => {
    const { renderLogCell } = await import("./cells");
    const { container } = render(
      <MemoryRouter>
        <span>{renderLogCell("src_cc", "DE")}</span>
        <span>{renderLogCell("srcip", "185.1.2.3")}</span>
      </MemoryRouter>,
    );
    expect(container.textContent).toContain("🇩🇪 Almanya");
    expect(screen.getByRole("button", { name: "185.1.2.3" })).toBeInTheDocument();
  });
});
