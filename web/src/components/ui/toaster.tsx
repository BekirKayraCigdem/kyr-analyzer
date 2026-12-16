import { Toaster as Sonner, toast } from "sonner";
import { useT } from "../../i18n";

export { toast };

// richColors kapalı: bildirimler token renkleriyle çizilir.
export function Toaster() {
  const { t } = useT();
  return (
    <Sonner
      position="bottom-right"
      richColors={false}
      containerAriaLabel={t("ui.notifications")}
      toastOptions={{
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
