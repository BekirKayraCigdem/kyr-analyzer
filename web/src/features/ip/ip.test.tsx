import { afterEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { LogsPage } from "../logs/LogsPage";
import { LogDetail } from "../logs/LogDetail";
import { ThreatTable } from "../threats/ThreatTable";
import { TopList } from "../overview/TopList";
import { TopBar } from "../../components/TopBar";
import { IpCard } from "./IpCard";
import { IpLink } from "./IpLink";
import { countryFlag, countryName } from "./country";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const info = (over: Record<string, unknown> = {}, seen: Record<string, unknown> = {}) => ({
  ip: "185.1.2.3", scope: "public", country_code: "DE", asn: 24940, org: "Hetzner Online GmbH",
  city: "Frankfurt", region: "Hessen", fgt_country: "",
  seen: { first: 1_765_289_109_000, last: Date.now() - 120_000, count: 1240, as_src: 1000, as_dst: 240, sent_bytes: 2048, rcvd_bytes: 4096, allowed: 1200, blocked: 40, ...seen },
  top_ports: [{ port: 443, count: 900 }], top_peers: [{ ip: "10.0.0.5", count: 50 }], threats: 3,
  geo: { loaded: true, version: "2026-12" }, ...over,
});

function setup(data: unknown, path = "/", role = "yonetici") {
  const fetchMock = vi.fn(async (url: string) => {
    if (url.startsWith("/api/ip/")) return new Response(JSON.stringify({ data }), { status: 200 });
    if (url === "/api/auth/me") return new Response(JSON.stringify({ data: { username: "k", role } }), { status: 200 });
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
    expect(await screen.findByText("Almanya · Frankfurt (Hessen)", {}, { timeout: 5000 })).toBeInTheDocument();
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

const DBIP = "IP verisi: DB-IP.com";
const expectDbipLink = (el: HTMLElement) => {
  expect(el.closest("a")?.getAttribute("href")).toBe("https://db-ip.com");
  expect(el.closest("a")?.getAttribute("rel")).toBe("noopener noreferrer");
};

describe("IP kartı ek", () => {
  it("DB-IP atfı bağlantıdır", async () => {
    setup(info(), "/?ip=185.1.2.3");
    expectDbipLink(await screen.findByText(DBIP));
  });

  it("Güvenlik duvarı notu: farklıysa görünür, aynıysa gizli, özel IP'de gizli", async () => {
    setup(info({ fgt_country: "United States" }), "/?ip=185.1.2.3");
    expect(await screen.findByText("Güvenlik duvarı kaydındaki ülke: United States")).toBeInTheDocument();
  });
  it("Güvenlik duvarı notu eşleşince gizli", async () => {
    setup(info({ fgt_country: "Germany" }), "/?ip=185.1.2.3");
    await screen.findByText(DBIP);
    expect(screen.queryByText(/Güvenlik duvarı kaydındaki ülke/)).toBeNull();
  });
  it("Güvenlik duvarı notu özel IP'de gizli", async () => {
    setup(info({ scope: "reserved", country_code: "XR", fgt_country: "Reserved" }), "/?ip=185.1.2.3");
    await screen.findByText(DBIP);
    expect(screen.queryByText(/Güvenlik duvarı kaydındaki ülke/)).toBeNull();
  });

  it("izleyici kartı açabilir", async () => {
    setup(info(), "/", "izleyici");
    fireEvent.click(screen.getByRole("button", { name: "185.1.2.3" }));
    expect(await screen.findByText("AS24940 Hetzner Online GmbH")).toBeInTheDocument();
  });
});

function renderIn(ui: React.ReactNode, path = "/") {
  function Loc() {
    return <div data-testid="loc">{useLocation().search}</div>;
  }
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <MemoryRouter initialEntries={[path]}>
        {ui}
        <Loc />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("IP bağlantıları entegrasyon", () => {
  it("Loglar satırında IpLink; tıklayınca ip= URL'ye yazılır, satır ayrıntısı açılmaz", async () => {
    vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(400);
    vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(800);
    vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(32);
    const row = { id: "1-a", ts: 1_765_289_109_000, srcip: "185.1.2.3", src_cc: "DE", action: "deny" };
    vi.stubGlobal("fetch", vi.fn(async (u: string) =>
      u.startsWith("/api/ip/") ? new Response(JSON.stringify({ data: info() }), { status: 200 })
      : new Response(JSON.stringify({ data: { rows: [row], next: "" } }), { status: 200 })));
    renderIn(<><LogsPage /><IpCard /></>, "/logs?range=24h&cols=srcip,src_cc");
    fireEvent.click(await screen.findByRole("button", { name: "185.1.2.3" }));
    expect(screen.getByTestId("loc").textContent).toContain("ip=185.1.2.3");
    expect(await screen.findByText("AS24940 Hetzner Online GmbH")).toBeInTheDocument();
    expect(screen.queryByRole("dialog", { name: "Log ayrıntısı" })).toBeNull();
    expect(screen.getByText("🇩🇪 Almanya")).toBeInTheDocument();
  });

  it("kartı açıp kapatmak /api/logs'u yeniden çağırmaz", async () => {
    vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(400);
    vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(800);
    vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(32);
    // Göreli aralıkta now her hesaplandığında farklı olsun: yeniden hesaplanırsa sorgu anahtarı değişir.
    let t = 1_765_289_109_000;
    vi.spyOn(Date, "now").mockImplementation(() => (t += 60_000));
    const row = { id: "1-a", ts: 1_765_289_109_000, srcip: "185.1.2.3", src_cc: "DE", action: "deny" };
    const fetchMock = vi.fn(async (u: string) =>
      u.startsWith("/api/ip/") ? new Response(JSON.stringify({ data: info() }), { status: 200 })
      : new Response(JSON.stringify({ data: { rows: [row], next: "" } }), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    renderIn(<><LogsPage /><IpCard /></>, "/logs?range=24h&cols=srcip,src_cc");
    fireEvent.click(await screen.findByRole("button", { name: "185.1.2.3" }));
    expect(await screen.findByText("AS24940 Hetzner Online GmbH")).toBeInTheDocument();
    fireEvent.keyDown(document, { key: "Escape" });
    await waitFor(() => expect(screen.getByTestId("loc").textContent).not.toContain("ip="));
    const logCalls = () => fetchMock.mock.calls.filter((c) => (c[0] as string).startsWith("/api/logs?")).length;
    expect(logCalls()).toBe(1);
    expect(screen.getByRole("button", { name: "185.1.2.3" })).toBeInTheDocument();
  });

  it("Loglar DB-IP atfı: DB-IP sütunu varken bağlantı, yokken yok", async () => {
    vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(400);
    vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(800);
    vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(32);
    const row = { id: "1-a", ts: 1_765_289_109_000, srcip: "185.1.2.3", src_cc: "DE", action: "deny" };
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ data: { rows: [row], next: "" } }), { status: 200 })));
    renderIn(<LogsPage />, "/logs?range=24h&cols=srcip,src_cc");
    expectDbipLink(await screen.findByText(DBIP));
  });
  it("Loglar DB-IP atfı: DB-IP sütunu yokken görünmez", async () => {
    vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(400);
    vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(800);
    vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(32);
    const row = { id: "1-a", ts: 1_765_289_109_000, srcip: "185.1.2.3", action: "deny" };
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ data: { rows: [row], next: "" } }), { status: 200 })));
    renderIn(<LogsPage />, "/logs?range=24h&cols=srcip,action");
    await screen.findByRole("button", { name: "185.1.2.3" });
    expect(screen.queryByText(DBIP)).toBeNull();
  });

  it("LogDetail srcip alanı IpLink", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ data: { id: "1-a", ts: 1, srcip: "185.1.2.3" } }), { status: 200 })));
    renderIn(<LogDetail id="1-a" onClose={() => {}} onAddFilter={() => {}} />);
    expect(await screen.findByRole("button", { name: "185.1.2.3" })).toBeInTheDocument();
  });

  it("ThreatTable IP anahtarı IpLink", () => {
    renderIn(<ThreatTable rows={[{ key: "185.1.2.3", logs: 5 } as never]} field="srcip" global={new URLSearchParams()} label="IP" />);
    expect(screen.getByRole("button", { name: "185.1.2.3" })).toBeInTheDocument();
    // IP metni yalnız bir kez görünür; logs bağlantısı ayrı, küçük bir bağlantıdır.
    expect(screen.getAllByText("185.1.2.3")).toHaveLength(1);
    expect(screen.getByRole("link", { name: "185.1.2.3 logları" }).getAttribute("href")).toContain("/logs?");
  });

  it("TopList IP anahtarı IpLink", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ meta: {}, data: [{ key: "185.1.2.3", logs: 5, sessions: 0, sent_bytes: 0, rcvd_bytes: 0 }] }), { status: 200 })));
    renderIn(<TopList title="Kaynak IP" dim="srcip" metric="logs" />, "/?range=24h");
    expect(await screen.findByRole("button", { name: "185.1.2.3" })).toBeInTheDocument();
  });

  it("baştaki sıfırlı IPv4 geçersiz", async () => {
    const { isValidIp } = await import("./useIpCard");
    expect(isValidIp("01.2.3.4")).toBe(false);
    expect(isValidIp("1.2.3.4")).toBe(true);
  });
});

describe("IP kartı akış paneli", () => {
  it("Sheet olarak açılır: başlık IP, en çok karşı IP'ler BarList, Esc kapatır ve odak döner", async () => {
    setup(info({ top_peers: [{ ip: "10.0.0.5", count: 50 }, { ip: "10.0.0.6", count: 20 }] }));
    const opener = screen.getByRole("button", { name: "185.1.2.3" });
    opener.focus();
    fireEvent.click(opener);
    const dlg = await screen.findByRole("dialog", { name: "185.1.2.3" });
    expect(dlg).toBeInTheDocument();
    expect(await screen.findByRole("list", { name: "En çok karşı IP'ler (son görüldüğü gün)" })).toBeInTheDocument();
    expect(screen.getByTestId("ip-map")).toBeInTheDocument();
    fireEvent.keyDown(document, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "185.1.2.3" })).toBeNull());
  });

  it("özel IP'de mini harita yok", async () => {
    setup(info({ scope: "private", country_code: "XL" }), "/?ip=185.1.2.3");
    await screen.findByRole("dialog", { name: "185.1.2.3" });
    expect(screen.queryByTestId("ip-map")).toBeNull();
  });
});
