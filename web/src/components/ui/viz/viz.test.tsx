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
