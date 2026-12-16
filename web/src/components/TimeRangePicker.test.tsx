import { fireEvent, render, screen, within } from "@testing-library/react";
import { MemoryRouter, useLocation } from "react-router";
import { describe, expect, it } from "vitest";
import { TimeRangePicker } from "./TimeRangePicker";

function Where() {
  const l = useLocation();
  return <div data-testid="where">{l.search}</div>;
}
const setup = (initial: string) =>
  render(
    <MemoryRouter initialEntries={[initial]}>
      <TimeRangePicker />
      <Where />
    </MemoryRouter>,
  );

describe("TimeRangePicker", () => {
  it("hazır aralık range parametresini yazar", () => {
    setup("/?range=24h");
    fireEvent.click(screen.getByRole("button", { name: /Zaman aralığı/ }));
    fireEvent.click(screen.getByRole("button", { name: "Son 7 gün" }));
    expect(screen.getByTestId("where").textContent).toBe("?range=7d");
  });

  it("özel aralık from/to yazar ve range'i siler", () => {
    setup("/?range=24h&devid=FG1");
    fireEvent.click(screen.getByRole("button", { name: /Zaman aralığı/ }));
    const dlg = screen.getByRole("dialog", { name: /Zaman aralığı/ });
    fireEvent.change(within(dlg).getByLabelText("Başlangıç"), { target: { value: "2026-12-01" } });
    fireEvent.change(within(dlg).getByLabelText("Bitiş"), { target: { value: "2026-12-03" } });
    fireEvent.click(within(dlg).getByRole("button", { name: "Uygula" }));
    const p = new URLSearchParams(screen.getByTestId("where").textContent!);
    expect(p.get("range")).toBeNull();
    expect(p.get("devid")).toBe("FG1");
    const from = Number(p.get("from"));
    const to = Number(p.get("to"));
    expect(new Date(from).getFullYear()).toBe(2026);
    expect(new Date(from).getDate()).toBe(1);
    expect(new Date(to).getDate()).toBe(3);
    expect(to).toBeGreaterThan(from + 2 * 86_400_000);
  });
});
