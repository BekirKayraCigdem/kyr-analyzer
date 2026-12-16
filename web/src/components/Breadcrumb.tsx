import { ChevronRight } from "lucide-react";
import { useLocation } from "react-router";
import { useT } from "../i18n";
import { findRoute } from "./navModel";

// Rotadan grup › sayfa.
export function Breadcrumb() {
  const { t } = useT();
  const { pathname } = useLocation();
  const hit = findRoute(pathname);
  if (!hit) return null;
  return (
    <nav aria-label={t("nav.breadcrumb")} className="breadcrumb flex min-w-0 items-center gap-1 text-sm">
      <span className="text-muted">{t(hit.group.label)}</span>
      <ChevronRight size={14} aria-hidden="true" className="text-muted" />
      <span aria-current="page" className="truncate font-medium text-fg">
        {t(hit.item.label)}
      </span>
    </nav>
  );
}
