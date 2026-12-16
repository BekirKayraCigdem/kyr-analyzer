import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { BarList } from "./BarList";
import { Tracker } from "./Tracker";
import { CategoryBar } from "./CategoryBar";
import { WorldMap } from "./WorldMap";

describe("BarList", () => {
  it("değere göre azalan sıralar, href ile bağlantı, onClick ile düğme üretir", () => {
    const onClick = vi.fn();
    render(
      <BarList
        valueFormatter={(v) => `${v} adet`}
        data={[
          { name: "küçük", value: 5 },
          { name: "büyük", value: 50, href: "/x" },
          { name: "orta", value: 20, onClick },
        ]}
      />,
    );
    const items = screen.getAllByRole("listitem");
    expect(items.map((i) => i.textContent)).toEqual(["büyük50 adet", "orta20 adet", "küçük5 adet"]);
    expect(screen.getByRole("link", { name: "büyük" })).toHaveAttribute("href", "/x");
    fireEvent.click(screen.getByRole("button", { name: "orta" }));
    expect(onClick).toHaveBeenCalledOnce();
  });
});

describe("Tracker", () => {
  it("her blok için erişilebilir ipucu metni taşır", () => {
    render(<Tracker data={[{ tooltip: "10:00 çevrimiçi", color: "bg-success" }, { tooltip: "11:00 sessiz", color: "bg-danger" }]} />);
    expect(screen.getByLabelText("10:00 çevrimiçi")).toBeInTheDocument();
    expect(screen.getByLabelText("11:00 sessiz")).toBeInTheDocument();
  });
});

describe("Tracker odak", () => {
  const blocks = Array.from({ length: 24 }, (_, i) => ({ tooltip: `${i}:00 durum`, color: "bg-success" }));
  it("24 blok tek sekme durağıdır; ok tuşları etkin bloğu ve ipucunu değiştirir", () => {
    const { container } = render(<Tracker data={blocks} label="Son 24 saat" />);
    expect(container.querySelectorAll("[tabindex]")).toHaveLength(1);
    const g = screen.getByRole("group", { name: "Son 24 saat" });
    fireEvent.focus(g);
    expect(screen.getByRole("tooltip")).toHaveTextContent("23:00 durum");
    fireEvent.keyDown(g, { key: "ArrowLeft" });
    expect(screen.getByRole("tooltip")).toHaveTextContent("22:00 durum");
    fireEvent.keyDown(g, { key: "Home" });
    expect(screen.getByRole("tooltip")).toHaveTextContent("0:00 durum");
  });
});

describe("WorldMap", () => {
  it("yinelenen anahtar uyarısı yok; mini harita (interactive=false) düğme üretmez", () => {
    const err = vi.spyOn(console, "error").mockImplementation(() => {});
    const { container, rerender } = render(<WorldMap data={[{ cc: "DE", value: 2 }, { cc: "de", value: 3 }]} />);
    expect(screen.getAllByRole("button")).toHaveLength(1);
    rerender(<WorldMap interactive={false} data={[{ cc: "DE", value: 1 }]} />);
    expect(screen.queryAllByRole("button")).toHaveLength(0);
    expect(container.querySelector("[tabindex]")).toBeNull();
    expect(err.mock.calls.filter((c) => String(c[0]).includes("same key"))).toHaveLength(0);
    err.mockRestore();
  });
});

describe("CategoryBar", () => {
  it("değerlerle orantılı genişlikte parçalar çizer", () => {
    const { container } = render(<CategoryBar values={[75, 25]} colors={["bg-success", "bg-danger"]} />);
    const segs = container.querySelectorAll("[data-seg]");
    expect(segs).toHaveLength(2);
    expect((segs[0] as HTMLElement).style.width).toBe("75%");
    expect((segs[1] as HTMLElement).style.width).toBe("25%");
  });
});

describe("WorldMap", () => {
  it("ülke yollarını çizer, bilinmeyen kodları listeye koyar", () => {
    const { container } = render(
      <WorldMap data={[{ cc: "TR", value: 40 }, { cc: "US", value: 10 }, { cc: "XL", value: 3 }]} />,
    );
    expect(container.querySelectorAll("path[data-country]").length).toBeGreaterThan(100);
    expect(container.querySelectorAll("circle[data-cc]")).toHaveLength(2);
    const list = screen.getByRole("list", { name: /bilinmeyen/i });
    expect(list).toHaveTextContent("XL");
    expect(list).toHaveTextContent("3");
  });

  it("baloncuk klavye ile odaklanır ve seçim üretir", () => {
    const onSelect = vi.fn();
    render(<WorldMap data={[{ cc: "TR", value: 40 }]} onSelect={onSelect} />);
    const b = screen.getByRole("button", { name: /TR/ });
    expect(b).toHaveAttribute("tabindex", "0");
    fireEvent.keyDown(b, { key: "Enter" });
    expect(onSelect).toHaveBeenCalledWith("TR");
  });
});
