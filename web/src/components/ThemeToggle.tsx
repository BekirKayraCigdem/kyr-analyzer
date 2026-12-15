import { useState } from "react";
import { useT } from "../i18n";
import { getTheme, setTheme, type Theme } from "../lib/theme";

export function ThemeToggle() {
  const { t } = useT();
  const [theme, set] = useState<Theme>(getTheme);
  const next: Theme = theme === "dark" ? "light" : "dark";
  return (
    <button
      type="button"
      onClick={() => {
        setTheme(next);
        set(next);
      }}
    >
      {next === "light" ? t("theme.light") : t("theme.dark")}
    </button>
  );
}
