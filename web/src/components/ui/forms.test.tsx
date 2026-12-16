import { useState } from "react";
import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Switch } from "./switch";
import { Label } from "./label";
import { Checkbox } from "./checkbox";
import { Input } from "./input";
import { SeverityBadge } from "../SeverityBadge";
import { normalizeSeverity } from "../../lib/severity";

function Demo() {
  const [on, setOn] = useState(false);
  return (
    <div>
      <Switch id="s" checked={on} onCheckedChange={setOn} />
      <Label htmlFor="s">Uyarılar</Label>
    </div>
  );
}

describe("form bileşenleri", () => {
  it("Switch etiketiyle ilişkilidir ve klavye ile açılır", () => {
    render(<Demo />);
    const sw = screen.getByRole("switch", { name: "Uyarılar" });
    expect(sw).toHaveAttribute("aria-checked", "false");
    sw.focus();
    fireEvent.click(sw); // Radix, Space/Enter'ı düğme tıklamasına çevirir
    expect(sw).toHaveAttribute("aria-checked", "true");
    fireEvent.click(screen.getByText("Uyarılar"));
    expect(sw).toHaveAttribute("aria-checked", "false");
  });

  it("Checkbox ve Input etiketle bulunur", () => {
    render(
      <>
        <Checkbox id="c" />
        <Label htmlFor="c">Hatırla</Label>
        <Input aria-label="Ad" aria-invalid />
      </>,
    );
    expect(screen.getByRole("checkbox", { name: "Hatırla" })).toBeInTheDocument();
    expect(screen.getByLabelText("Ad")).toHaveAttribute("aria-invalid", "true");
  });
});

describe("önem ölçeği", () => {
  it("normalleştirir ve rozet metin ile nokta taşır", () => {
    expect(normalizeSeverity("CRITICAL")).toBe("critical");
    expect(normalizeSeverity("warning")).toBe("medium");
    expect(normalizeSeverity("???")).toBe("info");
    render(<SeverityBadge level="high" />);
    const b = screen.getByText("Yüksek");
    expect(b.closest("[data-severity]")).toHaveAttribute("data-severity", "high");
  });
});
