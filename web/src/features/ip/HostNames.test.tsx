import { render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router";
import { afterEach, expect, it, vi } from "vitest";
import { HostNamesProvider } from "./HostNames";
import { IpLink } from "./IpLink";

afterEach(() => vi.unstubAllGlobals());

it("bilinen cihaz adı adresin yanında yazar, bare iken ve bilinmeyende yazmaz", async () => {
  vi.stubGlobal("fetch", vi.fn(async () => new Response(JSON.stringify({ data: { "10.0.0.5": "Creative-iMac" } }))));
  render(
    <QueryClientProvider client={new QueryClient()}>
      <MemoryRouter>
        <HostNamesProvider><IpLink ip="10.0.0.5" /><IpLink ip="10.0.0.5" bare /><IpLink ip="10.0.0.6" /></HostNamesProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
  expect(await screen.findAllByText("Creative-iMac")).toHaveLength(1);
  expect(screen.getAllByRole("button")).toHaveLength(3);
});
