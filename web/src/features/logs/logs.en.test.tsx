import { render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { I18nProvider, type TKey } from "../../i18n";
import { en } from "../../i18n/en";
import { setFormatLang } from "../../lib/format";
import { columnLabelKey, FILTER_FIELDS, LOG_COLUMNS } from "../../lib/logQuery";
import { LogsPage } from "./LogsPage";

beforeEach(() => {
  localStorage.setItem("kyr.lang", "en");
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(400);
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(800);
  vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(32);
});
afterEach(() => {
  localStorage.clear();
  setFormatLang("tr");
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

function setup(handler: (u: string) => Response) {
  vi.stubGlobal("fetch", vi.fn(async (u: string) => handler(u)));
  render(
    <QueryClientProvider client={new QueryClient()}>
      <I18nProvider>
        <MemoryRouter initialEntries={["/logs?range=24h&tab=traffic"]}>
          <LogsPage />
        </MemoryRouter>
      </I18nProvider>
    </QueryClientProvider>,
  );
}

describe("Logs (EN)", () => {
  it("tabs, filter bar, columns and empty text are English", async () => {
    setup((u) => {
      if (u.startsWith("/api/logs/counts")) return new Response(JSON.stringify({ data: [{ type: "traffic", subtype: "forward", count: 1234 }] }), { status: 200 });
      return new Response(JSON.stringify({ data: { rows: [], next: "" } }), { status: 200 });
    });
    expect(screen.getByRole("heading", { name: "Log Explorer" })).toBeInTheDocument();
    expect(await screen.findByRole("tab", { name: "Traffic 1,234" })).toBeInTheDocument();
    expect(screen.getByRole("group", { name: "Traffic subtype" })).toBeInTheDocument();
    expect(screen.getByLabelText("Field")).toBeInTheDocument();
    expect(screen.getByRole("option", { name: "Source IP" })).toBeInTheDocument();
    expect(screen.getByText("Columns")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Refresh" })).toBeInTheDocument();
    expect(await screen.findByText("No matching logs in this range")).toBeInTheDocument();
  });

  it("API error is translated", async () => {
    setup((u) => (u.startsWith("/api/logs/counts") ? new Response(JSON.stringify({ data: [] }), { status: 200 }) : new Response(JSON.stringify({ error: "geçersiz IP adresi" }), { status: 400 })));
    expect(await screen.findByText("invalid IP address")).toBeInTheDocument();
  });

  it("every filter field and labelled column has an English label", () => {
    for (const f of FILTER_FIELDS) expect(en[columnLabelKey(f.name) as TKey]).toBeTruthy();
    for (const c of LOG_COLUMNS) {
      const k = columnLabelKey(c);
      if (k) expect(en[k]).toBeTruthy();
    }
  });
});
