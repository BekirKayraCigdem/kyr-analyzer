import { fireEvent, render, screen, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, expect, it, vi } from "vitest";
import { AttackOverview, trend } from "./AttackOverview";

const Loc = () => <div data-testid="loc">{useLocation().pathname + useLocation().search}</div>;
afterEach(() => vi.unstubAllGlobals());

it("saldırı özeti değişimi, engellenmeyenleri ve log bağlantısını gösterir", async () => {
  const flow = { src: "198.51.100.4", dst: "10.0.0.1", signature: "Log4j", signatures: 3, severity: "critical", events: 9, passed: 2, last: 1 };
  const data = { current: { events: 20, passed: 2, sources: 3, targets: 1 }, previous: { events: 10, passed: 0, sources: 3, targets: 1 }, flows: [flow], passed: [flow] };
  vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ meta: {}, data }))));
  render(<QueryClientProvider client={new QueryClient()}><MemoryRouter initialEntries={["/threats?range=24h"]}><AttackOverview /><Loc /></MemoryRouter></QueryClientProvider>);
  expect(await screen.findByText("+%100")).toBeInTheDocument();
  const box = screen.getByTestId("threat-unblocked");
  expect(box).toHaveTextContent("ve 2 imza daha");
  fireEvent.click(within(box).getByRole("button", { name: "Log4j" }));
  const u = new URL(screen.getByTestId("loc").textContent!, "http://x");
  expect(u.searchParams.getAll("f")).toEqual(["type:utm", "srcip:198.51.100.4", "dstip:10.0.0.1"]);
});

it("değişim: önceki dönem boşsa gösterilmez, artış kırmızıdır", () => {
  expect(trend(5, 0, "tr")).toBeUndefined();
  expect(trend(5, 10, "en")).toEqual({ text: "−50%", tone: "up" });
  expect(trend(5, 5, "tr")?.tone).toBe("flat");
});
