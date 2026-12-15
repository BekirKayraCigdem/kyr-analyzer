import { fireEvent, render, screen, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { I18nProvider } from "../../i18n";
import { setFormatLang } from "../../lib/format";
import { OverviewPage } from "./OverviewPage";

vi.mock("../../components/Chart", () => ({ Chart: () => <div data-testid="chart" /> }));

const meta = { from: 0, to: 1, source: "raw", step: 60000 };
const env = (data: unknown) => new Response(JSON.stringify({ meta, data }), { status: 200 });

beforeEach(() => localStorage.setItem("kyr.lang", "en"));
afterEach(() => {
  localStorage.clear();
  setFormatLang("tr");
  vi.unstubAllGlobals();
});

function setup(handler: (u: string) => Response) {
  vi.stubGlobal("fetch", vi.fn(async (u: string) => handler(u)));
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <I18nProvider>
        <MemoryRouter initialEntries={["/?range=24h"]}>
          <OverviewPage />
        </MemoryRouter>
      </I18nProvider>
    </QueryClientProvider>,
  );
}

describe("Overview (EN)", () => {
  it("edit bar, catalog and default titles are English", async () => {
    setup((u) => (u.startsWith("/api/stats/summary") ? env({ logs: 2500, eps: 1.5 }) : env([])));
    expect(screen.getByRole("heading", { name: "Overview" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Source IP (traffic)" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Action breakdown" })).toBeInTheDocument();
    expect(await screen.findByText("2.5 K")).toBeInTheDocument();
    expect(screen.getByText("Events/s")).toBeInTheDocument();

    fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
    expect(screen.getByRole("button", { name: "Reset to default" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Discard" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Add widget" }));
    const dlg = screen.getByRole("dialog", { name: "Add widget" });
    expect(within(dlg).getByRole("button", { name: "Summary cards" })).toBeInTheDocument();
    expect(within(dlg).getByRole("button", { name: "Top list" })).toBeInTheDocument();
  });

  it("API errors in boxes are translated", async () => {
    setup((u) => (u.startsWith("/api/stats/top") ? new Response(JSON.stringify({ error: "iç hata" }), { status: 500 }) : env([])));
    expect((await screen.findAllByText("internal error")).length).toBeGreaterThan(0);
  });
});
