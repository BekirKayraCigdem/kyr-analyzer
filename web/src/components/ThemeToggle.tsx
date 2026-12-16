import { useEffect, useState } from "react";
import { Moon, Sun } from "lucide-react";
import { Button } from "./ui/button";
import { useT } from "../i18n";
import { getTheme, setTheme, type Theme } from "../lib/theme";

export function ThemeToggle() {
  const { t } = useT();
  const [theme, set] = useState<Theme>(getTheme);
  useEffect(() => {
    const on = () => set(getTheme());
    window.addEventListener("kyr-theme", on);
    return () => window.removeEventListener("kyr-theme", on);
  }, []);
  const next: Theme = theme === "dark" ? "light" : "dark";
  return (
    <Button
      variant="outline"
      size="sm"
      onClick={() => {
        setTheme(next);
        set(next);
      }}
    >
      {next === "light" ? <Sun size={14} aria-hidden="true" /> : <Moon size={14} aria-hidden="true" />}
      {next === "light" ? t("theme.light") : t("theme.dark")}
    </Button>
  );
}
