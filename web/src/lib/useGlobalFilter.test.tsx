import { act, fireEvent, render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useGlobalFilter } from "./useGlobalFilter";

function Probe({ id }: { id: string }) {
  const { apiParams, setRange } = useGlobalFilter();
  return (
    <div>
      <span data-testid={id}>{apiParams.toString()}</span>
      <button onClick={() => setRange("7d")}>{`set-${id}`}</button>
    </div>
  );
}

afterEach(() => vi.useRealTimers());

describe("useGlobalFilter ortak çıpa", () => {
  it("iki tüketici aynı apiParams değerini görür, setRange sonrası da", () => {
    vi.useFakeTimers({ toFake: ["Date", "setInterval", "clearInterval"] });
    vi.setSystemTime(new Date("2026-12-09T10:00:10Z"));
    render(
      <MemoryRouter initialEntries={["/?from=1&to=2"]}>
        <Probe id="a" />
        <Probe id="b" />
      </MemoryRouter>,
    );
    vi.setSystemTime(new Date("2026-12-09T10:07:40Z"));
    fireEvent.click(screen.getByText("set-a"));
    const a = screen.getByTestId("a").textContent!;
    expect(a).toBe(screen.getByTestId("b").textContent);
    const to = Number(new URLSearchParams(a).get("to"));
    expect(to % 60_000).toBe(0);
    expect(to).toBe(Date.parse("2026-12-09T10:07:00Z"));

    act(() => {
      vi.advanceTimersByTime(60_000);
    });
    const a2 = screen.getByTestId("a").textContent!;
    expect(a2).not.toBe(a);
    expect(a2).toBe(screen.getByTestId("b").textContent);
  });
});
