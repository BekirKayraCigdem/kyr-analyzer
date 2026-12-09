import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { DetailDrawer } from "./DetailDrawer";

describe("DetailDrawer", () => {
  it("Escape ile kapanır", () => {
    const close = vi.fn();
    render(<DetailDrawer title="Detay" onClose={close}>içerik</DetailDrawer>);
    expect(screen.getByText("içerik")).toBeInTheDocument();
    fireEvent.keyDown(document, { key: "Escape" });
    expect(close).toHaveBeenCalledTimes(1);
  });
  it("dış tıklama kapatır, iç tıklama kapatmaz", () => {
    const close = vi.fn();
    render(<div><button>dış</button><DetailDrawer title="Detay" onClose={close}>içerik</DetailDrawer></div>);
    fireEvent.pointerDown(screen.getByText("içerik"));
    expect(close).not.toHaveBeenCalled();
    fireEvent.pointerDown(screen.getByText("dış"));
    expect(close).toHaveBeenCalledTimes(1);
  });
  it("kapat düğmesi çalışır", () => {
    const close = vi.fn();
    render(<DetailDrawer title="Detay" onClose={close}>x</DetailDrawer>);
    fireEvent.click(screen.getByRole("button", { name: "Kapat" }));
    expect(close).toHaveBeenCalled();
  });
});
