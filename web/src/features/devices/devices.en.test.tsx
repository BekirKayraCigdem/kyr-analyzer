import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { I18nProvider } from "../../i18n";
import { setFormatLang } from "../../lib/format";
import { DevicesPage } from "./DevicesPage";

const meta = { from: 0, to: 1, source: "hour", step: 3600000 };
const env = (data: unknown) => new Response(JSON.stringify({ meta, data }), { status: 200 });
const dev = {
  devid: "A", devname: "fw-A", source_ip: "10.0.0.1", transport: "udp", first_seen: Date.now() - 86400000,
  last_seen: Date.now() - 600000, logs_24h: 1500, bytes_24h: 2048, eps_1h: 0.5, note: "", status: "active", origin: "auto", key_type: "devid",
};

beforeEach(() => localStorage.setItem("kyr.lang", "en"));
afterEach(() => {
  cleanup();
  localStorage.clear();
  setFormatLang("tr");
  vi.unstubAllGlobals();
});

describe("Devices (EN)", () => {
  it("renders English headers, badges, relative times and dialogs", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (u: string) => {
        if (u === "/api/auth/me") return env({ username: "a", role: "yonetici" });
        if (u === "/api/devices/unknown") return env([]);
        if (u.startsWith("/api/devices")) return env([dev]);
        if (u === "/api/settings") return env({ values: { "devices.accept_mode": "auto" }, applied: {} });
        return env([]);
      }),
    );
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <I18nProvider>
          <MemoryRouter initialEntries={["/devices?range=24h"]}>
            <DevicesPage />
          </MemoryRouter>
        </I18nProvider>
      </QueryClientProvider>,
    );
    expect(screen.getAllByRole("heading", { name: "Devices" }).length).toBe(2);
    const row = (await screen.findByText("fw-A", { selector: "td strong" })).closest("tr")!;
    expect(row).toHaveTextContent("10 min ago");
    expect(row).toHaveTextContent("silent");
    expect(row).toHaveTextContent("1.5 K");
    expect(screen.getByRole("columnheader", { name: "Source IP" })).toBeInTheDocument();
    expect(screen.getByRole("columnheader", { name: "Last seen" })).toBeInTheDocument();
    expect(screen.getByText("A device is sending over UDP")).toBeInTheDocument();
    expect(await screen.findByText("No unregistered senders")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Status summary" })).toBeInTheDocument();
    expect(screen.getByRole("columnheader", { name: "Last 24 hours" })).toBeInTheDocument();
    expect(await screen.findByRole("button", { name: "Add device" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Add device" }));
    expect(screen.getByRole("dialog", { name: "Add device" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("enter a device ID or source IP")).toBeInTheDocument();
  });
});
