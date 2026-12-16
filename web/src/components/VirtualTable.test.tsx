import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { ROW_HEIGHT, VirtualTable } from "./VirtualTable";

// jsdom'da yerleşim yok: kaydırma kutusuna sabit boyut verilir.
beforeEach(() => {
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(400);
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(800);
  vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(32);
});
afterEach(() => vi.restoreAllMocks());

const cols = ["ts", "srcip"];
const mk = (n: number) => Array.from({ length: n }, (_, i) => ({ id: String(i), ts: 1_765_289_109_000, srcip: `10.0.0.${i % 255}` }));

describe("VirtualTable", () => {
  it("1000 satırdan yalnız görünenleri basar", () => {
    const { container } = render(
      <VirtualTable columns={cols} rows={mk(1000)} rowKey={(r) => String(r.id)} onRowClick={() => {}} onEndReached={() => {}} />,
    );
    const n = container.querySelectorAll("tbody tr[data-row]").length;
    expect(n).toBeGreaterThan(0);
    expect(container.querySelectorAll("tr").length).toBeLessThan(100);
  });
  it("nesne hücresi JSON olarak görünür", () => {
    render(
      <VirtualTable columns={["extra"]} rows={[{ id: "1", extra: { a: "1" } }]} rowKey={(r) => String(r.id)} onRowClick={() => {}} onEndReached={() => {}} />,
    );
    expect(screen.getByText('{"a":"1"}')).toBeInTheDocument();
    expect(document.body.textContent).not.toContain("[object Object]");
  });
  it("HTML hücresi metin olarak görünür", () => {
    const evil = '<img src=x onerror="alert(1)">';
    const { container } = render(
      <VirtualTable columns={["srcip"]} rows={[{ id: "1", srcip: evil }]} rowKey={(r) => String(r.id)} onRowClick={() => {}} onEndReached={() => {}} />,
    );
    expect(screen.getByText(evil)).toBeInTheDocument();
    expect(container.querySelector("img")).toBeNull();
  });
  it("ts sütunu tam tarih ve saniye gösterir", () => {
    render(<VirtualTable columns={["ts"]} rows={[{ id: "1", ts: new Date(2026, 11, 9, 14, 5, 9).getTime() }]} rowKey={(r) => String(r.id)} onRowClick={() => {}} onEndReached={() => {}} />);
    expect(screen.getByText("09.12.2026 14:05:09")).toBeInTheDocument();
  });
  it("sona yaklaşınca onEndReached bir kez tetiklenir", () => {
    const end = vi.fn();
    render(<VirtualTable columns={cols} rows={mk(15)} rowKey={(r) => String(r.id)} onRowClick={() => {}} onEndReached={end} />);
    expect(end).toHaveBeenCalledTimes(1);
  });
  it("loading iken onEndReached çağrılmaz", () => {
    const end = vi.fn();
    render(<VirtualTable columns={cols} rows={mk(15)} rowKey={(r) => String(r.id)} onRowClick={() => {}} onEndReached={end} loading />);
    expect(end).not.toHaveBeenCalled();
  });
  it("satır tıklaması satırı iletir", () => {
    const click = vi.fn();
    const rows = mk(3);
    render(<VirtualTable columns={cols} rows={rows} rowKey={(r) => String(r.id)} onRowClick={click} onEndReached={() => {}} />);
    screen.getAllByText("10.0.0.1")[0].click();
    expect(click).toHaveBeenCalledWith(rows[1]);
  });
  it("liste değişince (aynı uzunlukta) sona-ulaşma yeniden tetiklenir", () => {
    const end = vi.fn();
    const A = mk(200);
    const B = mk(200).map((r) => ({ ...r, id: `b${r.id}` }));
    const el = (rows: typeof A, key?: string) => (
      <VirtualTable columns={cols} rows={rows} rowKey={(r) => String(r.id)} onRowClick={() => {}} onEndReached={end} resetKey={key} />
    );
    const scrollEnd = (c: HTMLElement) => {
      const sc = c.querySelector(".vtable-scroll") as HTMLElement;
      act(() => {
        sc.scrollTop = 200 * ROW_HEIGHT;
        fireEvent.scroll(sc);
      });
    };
    const { container, rerender } = render(el(A));
    expect(end).not.toHaveBeenCalled();
    scrollEnd(container);
    expect(end).toHaveBeenCalledTimes(1);
    rerender(el(A));
    scrollEnd(container);
    expect(end).toHaveBeenCalledTimes(1);
    rerender(el(B));
    scrollEnd(container);
    expect(end).toHaveBeenCalledTimes(2);
    rerender(el(B, "k2")); // yalnız resetKey değişti
    scrollEnd(container);
    expect(end).toHaveBeenCalledTimes(3);
  });
  it("received_at tarih olarak gösterilir", () => {
    render(<VirtualTable columns={["received_at"]} rows={[{ id: "1", received_at: new Date(2026, 11, 9, 1, 2, 3).getTime() }]} rowKey={(r) => String(r.id)} onRowClick={() => {}} onEndReached={() => {}} />);
    expect(screen.getByText("09.12.2026 01:02:03")).toBeInTheDocument();
  });
});
