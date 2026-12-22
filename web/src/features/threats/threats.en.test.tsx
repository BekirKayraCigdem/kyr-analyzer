import { render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { I18nProvider } from "../../i18n";
import { setFormatLang } from "../../lib/format";
import { ThreatsPage } from "./ThreatsPage";

const meta = { from: 0, to: 1, source: "hour", step: 3600000 };
const env = (data: unknown) => new Response(JSON.stringify({ meta, data }), { status: 200 });

beforeEach(() => localStorage.setItem("kyr.lang", "en"));
afterEach(() => {
  localStorage.clear();
  setFormatLang("tr");
  vi.unstubAllGlobals();
});

describe("Threats (EN)", () => {
  it("renders English titles, headers and links", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (u: string) => {
        if (u.startsWith("/api/stats/summary")) return env({ threats: 1500, attacks: 1500 });
        if (u.includes("dim=srcip")) return env([{ key: "10.0.0.9", logs: 3 }]);
        return env([]);
      }),
    );
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <I18nProvider>
          <MemoryRouter initialEntries={["/threats?range=24h"]}>
            <ThreatsPage />
          </MemoryRouter>
        </I18nProvider>
      </QueryClientProvider>,
    );
    expect(screen.getByRole("heading", { name: "Security events" })).toBeInTheDocument();
    expect((await screen.findAllByText("1.5 K"))[0]).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Most triggered signatures" })).toBeInTheDocument();
    expect((await screen.findAllByText("No attack records in this range")).length).toBeGreaterThan(0);
    expect(await screen.findByRole("link", { name: "10.0.0.9 logs" })).toHaveTextContent("logs");
    expect(screen.getAllByRole("columnheader", { name: "Events" }).length).toBeGreaterThan(0);
  });
});
