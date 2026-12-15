import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { I18nProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { setFormatLang } from "../../lib/format";
import { UpdatePage, jobLabel } from "./UpdatePage";

const ok = (data: unknown) => new Response(JSON.stringify({ data }), { status: 200 });
const iso = (ago: number) => new Date(Date.now() - ago).toISOString();
const commit = (hash: string) => ({ hash, date: iso(86400000), subject: "s" });

beforeEach(() => localStorage.setItem("kyr.lang", "en"));
afterEach(() => {
  cleanup();
  localStorage.clear();
  setFormatLang("tr");
  vi.unstubAllGlobals();
});

describe("Update (EN)", () => {
  it("renders English texts and the confirmation dialog", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        if (url === "/api/auth/me") return ok({ username: "a", role: "yonetici" });
        if (url === "/api/update/status")
          return ok({
            current: commit("aaa"), remote: commit("bbb"), behind: 2, commits: [commit("bbb")],
            last_check: { at: iso(7260000), ok: true, error: "" }, running: null,
            last_jobs: [{ id: "j1", job: "update", ok: true, started: iso(3600000), finished: iso(3500000), requested_by: "admin", prev: "a", new: "b", error: "" }],
          });
        return ok([]);
      }),
    );
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <I18nProvider>
          <MemoryRouter>
            <UpdatePage />
          </MemoryRouter>
        </I18nProvider>
      </QueryClientProvider>,
    );
    expect(screen.getByRole("heading", { name: "Update" })).toBeInTheDocument();
    expect(await screen.findByText("Installed version")).toBeInTheDocument();
    expect(screen.getByText("last check: 2 h ago")).toBeInTheDocument();
    expect(screen.getByText("2 new changes:")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Recent jobs" })).toBeInTheDocument();
    expect(screen.getByText("succeeded")).toBeInTheDocument();
    fireEvent.click(await screen.findByRole("button", { name: "Update" }));
    expect(screen.getByRole("dialog", { name: "Confirm update" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Yes, update" })).toBeInTheDocument();
  });

  it("jobLabel translates through the dictionary and falls back to the raw name", () => {
    const t = (k: keyof typeof en) => en[k];
    expect(jobLabel("update", t)).toBe("update");
    expect(jobLabel("unknown", t)).toBe("unknown job");
    expect(jobLabel("other", t)).toBe("other");
  });
});
