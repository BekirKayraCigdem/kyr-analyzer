import { render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ThreatsPage } from "./ThreatsPage";
import { logsLink, severityColor } from "./ThreatTable";

const meta = { from: 0, to: 1, source: "hour", step: 3600000 };
const env = (data: unknown) => new Response(JSON.stringify({ meta, data }), { status: 200 });

function setup(handler: (u: string) => Response) {
  vi.stubGlobal("fetch", vi.fn(async (u: string) => handler(u)));
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={["/threats?range=24h&devid=FGT1"]}>
        <ThreatsPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

afterEach(() => vi.unstubAllGlobals());

describe("Tehditler", () => {
  it("veri boşsa Bu aralıkta tehdit yok yazar", async () => {
    setup((u) => (u.startsWith("/api/stats/summary") ? env({ threats: 0 }) : env([])));
    await waitFor(() => expect(screen.getAllByText("Bu aralıkta tehdit yok")).toHaveLength(5));
  });

  it("şiddet renk eşlemesi", () => {
    expect(severityColor("critical")).toBe("var(--danger)");
    expect(severityColor("High")).toBe("var(--danger)");
    expect(severityColor("medium")).toBe("var(--warning)");
    expect(severityColor("low")).toBe("var(--text-muted)");
    expect(severityColor("")).toBe("var(--text-muted)");
  });

  it("imza satırı Log Gezgini'ne q ile gider, global filtre korunur", async () => {
    setup((u) => {
      if (u.startsWith("/api/stats/summary")) return env({ threats: 7 });
      if (u.includes("dim=signature")) return env([{ key: "SQL.Injection", logs: 7 }]);
      return env([]);
    });
    const box = await screen.findByTestId("threat-signatures");
    const link = await within(box).findByRole("link", { name: "SQL.Injection" });
    const url = new URL(link.getAttribute("href")!, "http://x");
    expect(url.pathname).toBe("/logs");
    expect(url.searchParams.get("range")).toBe("24h");
    expect(url.searchParams.getAll("devid")).toEqual(["FGT1"]);
    expect(url.searchParams.getAll("f")).toEqual(["type:utm"]);
    expect(url.searchParams.get("q")).toBe("SQL.Injection");
  });

  it("IP satırı alan filtresiyle gider", () => {
    const u = new URL(logsLink(new URLSearchParams("range=1h"), "srcip", "10.0.0.1"), "http://x");
    expect(u.searchParams.getAll("f")).toEqual(["type:utm", "srcip:10.0.0.1"]);
    expect(u.searchParams.get("range")).toBe("1h");
  });

  it("özel karakterli imza URL'de bozulmadan gidip gelir", () => {
    const sig = "A&B #1 şüpheli=x:y";
    const href = logsLink(new URLSearchParams("range=1h"), null, sig);
    expect(href).not.toContain("#");
    expect(new URL(href, "http://x").searchParams.get("q")).toBe(sig);
  });
});
