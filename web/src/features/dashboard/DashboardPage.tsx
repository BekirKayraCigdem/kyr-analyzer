import { LayoutDashboard } from "lucide-react";
import { PageTitle } from "../../components/PageTitle";
import { useT } from "../../i18n";

// Task 4 doldurur: şimdilik yalnız başlık.
export function DashboardPage() {
  const { t } = useT();
  return (
    <section className="page">
      <PageTitle icon={LayoutDashboard}>{t("nav.overview")}</PageTitle>
    </section>
  );
}
