import { fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Sidebar } from "../components/Sidebar";
import { TopBar } from "../components/TopBar";
import { formatCount, formatInt } from "../lib/format";
import { en } from "./en";
import { I18nProvider } from "./index";
import { translateServerMessage } from "./serverMessages";
import { tr } from "./tr";

beforeEach(() => localStorage.clear());
afterEach(() => vi.unstubAllGlobals());

describe("i18n", () => {
  it("i18n keys match", () => {
    expect(Object.keys(en).sort()).toEqual(Object.keys(tr).sort());
  });

  it("switching language updates rendered text", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        if (url === "/api/auth/me") return new Response(JSON.stringify({ data: { username: "u", role: "yonetici" } }), { status: 200 });
        return new Response(JSON.stringify({ data: [] }), { status: 200 });
      }),
    );
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={qc}>
        <I18nProvider>
          <MemoryRouter>
            <Sidebar />
            <TopBar />
          </MemoryRouter>
        </I18nProvider>
      </QueryClientProvider>,
    );
    expect(screen.getByRole("button", { name: "İzleme" })).toBeInTheDocument();
    const group = screen.getByRole("group", { name: "Dil" });
    fireEvent.click(screen.getByRole("button", { name: "EN" }));
    expect(group).toHaveAccessibleName("Language");
    expect(screen.getByRole("button", { name: "Monitoring" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Overview" })).toBeInTheDocument();
    expect(localStorage.getItem("kyr.lang")).toBe("en");
  });

  it("format uses locale", () => {
    const Probe = () => <span data-testid="n">{formatCount(1234)}|{formatInt(1234567)}</span>;
    const { unmount } = render(
      <I18nProvider>
        <Probe />
      </I18nProvider>,
    );
    expect(screen.getByTestId("n")).toHaveTextContent("1,2 bin|1.234.567");
    unmount();
    localStorage.setItem("kyr.lang", "en");
    render(
      <I18nProvider>
        <Probe />
      </I18nProvider>,
    );
    expect(screen.getByTestId("n")).toHaveTextContent("1.2 K|1,234,567");
  });

  it("translateServerMessage", () => {
    expect(translateServerMessage("geçersiz rol", "en")).toBe("invalid role");
    expect(translateServerMessage("geçersiz rol", "tr")).toBe("geçersiz rol");
    expect(translateServerMessage("İçe aktarma başarısız: x", "en")).toBe("Import failed: x");
    expect(translateServerMessage("bilinmeyen mesaj", "en")).toBe("bilinmeyen mesaj");
    expect(translateServerMessage("İçe aktarma başarısız: dosya boş", "en")).toBe("Import failed: file is empty");
  });
});
