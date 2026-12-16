import { fireEvent, render, screen, within } from "@testing-library/react";
import { Router } from "lucide-react";
import { I18nProvider } from "../../i18n";
import { PageHeader } from "./page-header";
import { StatCard, StatTabs } from "./stat-card";
import { TableFooter } from "./data-table";
import { Toolbar } from "./toolbar";

const wrap = (ui: React.ReactNode) => render(<I18nProvider>{ui}</I18nProvider>);

describe("sayfa kiti", () => {
  it("PageHeader: h1 başlık + özet cümlesi", () => {
    wrap(<PageHeader icon={Router} title="Cihazlar" summary="3 cihaz" />);
    expect(screen.getByRole("heading", { level: 1, name: "Cihazlar" })).toBeInTheDocument();
    expect(screen.getByText("3 cihaz")).toBeInTheDocument();
  });

  it("StatCard: sayı, delta ve seçili durum; tıklama onSelect çağırır", () => {
    const onSelect = vi.fn();
    wrap(
      <StatTabs label="Log türleri">
        <StatCard id="a" label="Tümü" value="33.474" delta={{ text: "+5%", tone: "up" }} spark={[1, 3, 2]} selected onSelect={onSelect} />
        <StatCard id="b" label="Trafik" value="32.853" selected={false} onSelect={onSelect} />
      </StatTabs>,
    );
    const list = screen.getByRole("tablist", { name: "Log türleri" });
    const a = within(list).getByRole("tab", { name: /Tümü/ });
    const b = within(list).getByRole("tab", { name: /Trafik/ });
    expect(a).toHaveAttribute("aria-selected", "true");
    expect(b).toHaveAttribute("aria-selected", "false");
    expect(a).toHaveTextContent("33.474");
    expect(a).toHaveTextContent("+5%");
    fireEvent.click(b);
    expect(onSelect).toHaveBeenCalledWith("b");
    // tek sekme durağı: yalnız seçili kart tabIndex=0
    expect(a).toHaveAttribute("tabindex", "0");
    expect(b).toHaveAttribute("tabindex", "-1");
  });

  it("StatTabs: ok tuşları kartlar arasında gezer", () => {
    const onSelect = vi.fn();
    wrap(
      <StatTabs label="x">
        <StatCard id="a" label="A" value="1" selected onSelect={onSelect} />
        <StatCard id="b" label="B" value="2" selected={false} onSelect={onSelect} />
      </StatTabs>,
    );
    screen.getByRole("tab", { name: /A/ }).focus();
    fireEvent.keyDown(screen.getByRole("tab", { name: /A/ }), { key: "ArrowRight" });
    // elle etkinleştirme: ok yalnız odağı taşır, seçmez
    expect(screen.getByRole("tab", { name: /B/ })).toHaveFocus();
    expect(onSelect).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("tab", { name: /B/ }));
    expect(onSelect).toHaveBeenCalledWith("b");
  });

  it("TableFooter: aralık metni, sayfa boyutu seçimi ve sonraki", () => {
    const onSize = vi.fn();
    const onNext = vi.fn();
    wrap(<TableFooter text="1-50 / 33.474 log gösteriliyor" pageSize={50} sizes={[25, 50, 100]} onPageSize={onSize} pager={{ page: 1, hasPrev: false, hasNext: true, onPrev: vi.fn(), onNext }} />);
    expect(screen.getByText("1-50 / 33.474 log gösteriliyor")).toBeInTheDocument();
    const sel = screen.getByRole("combobox", { name: "Sayfa boyutu" });
    expect(sel).toHaveValue("50");
    fireEvent.change(sel, { target: { value: "100" } });
    expect(onSize).toHaveBeenCalledWith(100);
    expect(screen.getByRole("button", { name: "Önceki" })).toBeDisabled();
    fireEvent.click(screen.getByRole("button", { name: "Sonraki" }));
    expect(onNext).toHaveBeenCalled();
  });

  it("Toolbar: sol ve sağ bölgeler", () => {
    wrap(<Toolbar end={<button type="button">Dışa Aktar</button>}><input aria-label="ara" /></Toolbar>);
    expect(screen.getByRole("toolbar")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Dışa Aktar" })).toBeInTheDocument();
  });
});
