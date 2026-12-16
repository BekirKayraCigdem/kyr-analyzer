import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { I18nProvider } from "../../i18n";
import { setFormatLang } from "../../lib/format";
import { ChangePasswordDialog } from "../account/ChangePasswordDialog";
import { UsersPage } from "./UsersPage";

const ok = (data: unknown, status = 200) => new Response(JSON.stringify({ data }), { status });
beforeEach(() => localStorage.setItem("kyr.lang", "en"));
afterEach(() => {
  cleanup();
  localStorage.clear();
  setFormatLang("tr");
  vi.unstubAllGlobals();
});
const wrap = (ui: React.ReactNode) =>
  render(
    <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
      <I18nProvider>
        <MemoryRouter>{ui}</MemoryRouter>
      </I18nProvider>
    </QueryClientProvider>,
  );

describe("Users and account (EN)", () => {
  it("renders the users table in English with role and status labels", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string) => {
        if (url === "/api/auth/me") return ok({ username: "admin", role: "yonetici" });
        if (url === "/api/users")
          return ok([
            { username: "admin", role: "yonetici", disabled: false, created_at: 1, last_login: 0 },
            { username: "ayse", role: "izleyici", disabled: true, created_at: 1, last_login: 0 },
          ]);
        return ok([]);
      }),
    );
    wrap(<UsersPage />);
    expect(await screen.findByText("ayse")).toBeInTheDocument();
    for (const h of ["User", "Role", "Status", "Last sign-in"]) expect(screen.getByRole("columnheader", { name: h })).toBeInTheDocument();
    expect(screen.getByText("Administrator")).toBeInTheDocument();
    expect(screen.getByText("Viewer")).toBeInTheDocument();
    expect(screen.getByText("Disabled")).toBeInTheDocument();
    fireEvent.pointerDown(screen.getByRole("button", { name: "Actions for ayse" }), { button: 0, ctrlKey: false });
    expect(await screen.findByRole("menuitem", { name: "Enable" })).toBeInTheDocument();
    expect(screen.getByRole("menuitem", { name: "Reset password" })).toBeInTheDocument();
    fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });
    fireEvent.click(screen.getByRole("button", { name: "Add user" }));
    expect(screen.getByLabelText("Username")).toBeInTheDocument();
    expect(screen.getByLabelText("Password (generated if empty)")).toBeInTheDocument();
  });

  it("translates the server error in the change-password dialog", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ error: "mevcut parola hatalı" }), { status: 400 })));
    wrap(<ChangePasswordDialog onClose={() => {}} />);
    expect(screen.getByRole("dialog", { name: "Change my password" })).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Change" }));
    expect(await screen.findByText("current password is incorrect")).toBeInTheDocument();
  });
});
