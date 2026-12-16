import { useEffect, useState } from "react";
import { Toaster as Sonner, toast } from "sonner";
import { useT } from "../../i18n";
import { getTheme, type Theme } from "../../lib/theme";

export { toast };

// richColors kapalı: bildirimler token renkleriyle çizilir.
export function Toaster() {
  const { t } = useT();
  // Sonner'in kendi açık/koyu değişkenleri uygulama temasıyla eşitlenir (kyr-theme olayı).
  const [theme, setThemeState] = useState<Theme>(getTheme);
  useEffect(() => {
    const on = () => setThemeState(getTheme());
    window.addEventListener("kyr-theme", on);
    return () => window.removeEventListener("kyr-theme", on);
  }, []);
  return (
    <Sonner
      theme={theme}
      position="bottom-right"
      richColors={false}
      containerAriaLabel={t("ui.notifications")}
      toastOptions={{
        classNames: { actionButton: "!bg-accent-strong !text-on-accent" },
        style: {
          background: "var(--surface)",
          color: "var(--text)",
          border: "1px solid var(--border)",
          borderRadius: "var(--radius)",
          boxShadow: "none",
          fontFamily: "var(--font)",
        },
      }}
    />
  );
}
