import { render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { I18nProvider } from "../../i18n";
import { setFormatLang } from "../../lib/format";
import { countryName } from "./country";
import { IpCard } from "./IpCard";

beforeEach(() => localStorage.setItem("kyr.lang", "en"));
afterEach(() => {
  localStorage.clear();
  setFormatLang("tr");
  vi.unstubAllGlobals();
});

const info = {
  ip: "185.1.2.3", scope: "public", country_code: "DE", asn: 24940, org: "Hetzner", city: "Frankfurt", region: "", fgt_country: "",
  seen: { first: 1_765_289_109_000, last: Date.now() - 120_000, count: 1240, as_src: 1000, as_dst: 240, sent_bytes: 2048, rcvd_bytes: 4096, allowed: 1200, blocked: 40 },
  top_ports: [{ port: 443, count: 900 }], top_peers: [], threats: 3, geo: { loaded: true, version: "x" },
};

describe("IP (EN)", () => {
  it("country names follow the language", () => {
    expect(countryName("DE", "en")).toBe("Germany");
    expect(countryName("DE", "tr")).toBe("Almanya");
    expect(countryName("XL", "en")).toBe("Local network");
    expect(countryName("XR", "en")).toBe("Reserved");
    expect(countryName("", "en")).toBe("Unknown");
  });

  it("IP card is English", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (u: string) =>
        u.startsWith("/api/ip/") ? new Response(JSON.stringify({ data: info }), { status: 200 }) : new Response(JSON.stringify({ data: { username: "k", role: "yonetici" } }), { status: 200 }),
      ),
    );
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <I18nProvider>
          <MemoryRouter initialEntries={["/?ip=185.1.2.3"]}>
            <IpCard />
          </MemoryRouter>
        </I18nProvider>
      </QueryClientProvider>,
    );
    // Kart gövdesi tembel yüklenir: ilk dinamik içe aktarma soğuk dönüşümü birkaç saniye sürebilir.
    expect(await screen.findByText("Germany · Frankfurt", {}, { timeout: 5000 })).toBeInTheDocument();
    expect(screen.getByText("Public IP")).toBeInTheDocument();
    expect(screen.getByText(/1,240 records/)).toBeInTheDocument();
    expect(screen.getByText("Logs as source")).toBeInTheDocument();
    expect(screen.getByText(/^Top ports/)).toBeInTheDocument();
  });
});
