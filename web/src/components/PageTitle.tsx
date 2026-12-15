import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

// Sayfa başlığı: simge + h2. Simge süstür (aria-hidden); erişilebilir ad yalnız metindir.
export function PageTitle({ icon: Icon, children }: { icon: LucideIcon; children: ReactNode }) {
  return (
    <h2 className="page-title">
      <Icon size={22} aria-hidden="true" className="page-title-icon" />
      <span>{children}</span>
    </h2>
  );
}
