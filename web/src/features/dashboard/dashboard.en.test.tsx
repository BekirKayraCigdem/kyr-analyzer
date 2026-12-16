import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderDashboard, stubApi } from "./testkit";

vi.mock("../../components/ui/toaster", () => ({ toast: Object.assign(vi.fn(), { error: vi.fn() }), Toaster: () => null }));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.removeItem("kyr.lang");
});

describe("Dashboard (EN)", () => {
  it("renders English labels", async () => {
    localStorage.setItem("kyr.lang", "en");
    stubApi();
    renderDashboard();
    const k = screen.getByTestId("kpis");
    expect(await within(k).findByText("Total logs")).toBeInTheDocument();
    expect(within(k).getByText("Active devices")).toBeInTheDocument();
    expect(within(k).getByText("Blocked")).toBeInTheDocument();
    expect(within(screen.getByRole("group", { name: "Chart range" })).getByRole("button", { name: "7d" })).toBeInTheDocument();
    expect(await screen.findByText("No active alerts")).toBeInTheDocument();
    await screen.findByText("fw-A", { selector: "td" });
    expect(screen.getByRole("searchbox", { name: "Search devices" })).toBeInTheDocument();
    expect(screen.getByText("Online", { selector: "span" })).toBeInTheDocument();
    fireEvent.change(screen.getByRole("searchbox", { name: "Search devices" }), { target: { value: "nope" } });
    expect(screen.getByText("No matching devices")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Clear filter" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Clear filter" }));
    fireEvent.pointerDown(screen.getByRole("button", { name: "Actions for fw-A" }), { button: 0, ctrlKey: false });
    fireEvent.click(await screen.findByRole("menuitem", { name: "Block" }));
    const dlg = await screen.findByRole("dialog", { name: "Block device" });
    expect(dlg).toHaveTextContent("fw-A will be blocked. Logs from this device will no longer be accepted.");
    await waitFor(() => expect(within(dlg).getByRole("button", { name: "Block device" })).toBeInTheDocument());
  });
});
