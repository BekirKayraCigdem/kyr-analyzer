import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { App } from "./App";

afterEach(() => vi.unstubAllGlobals());

describe("App", () => {
  it("oturum yoksa giriş ekranında uygulama adını gösterir", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ error: "oturum gerekli" }), { status: 401 })));
    render(<App />);
    expect(await screen.findByRole("heading", { name: "kyr-analyzer" })).toBeInTheDocument();
  });
});
