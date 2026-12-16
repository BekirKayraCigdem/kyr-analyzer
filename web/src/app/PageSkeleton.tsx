import { useT } from "../i18n";
import { Skeleton } from "../components/ui/skeleton";

// Sayfa parçası yüklenirken gösterilen iskelet (dönen gösterge yok); ekran okuyucu için durum metni.
export function PageSkeleton() {
  const { t } = useT();
  return (
    <section className="page min-w-0" role="status" aria-busy="true">
      <span className="sr-only">{t("common.loading")}</span>
      <Skeleton className="h-7 w-48" />
      <div className="grid grid-cols-2 gap-3 min-[900px]:grid-cols-4">
        {[0, 1, 2, 3].map((i) => (
          <Skeleton key={i} className="h-20 w-full" />
        ))}
      </div>
      <Skeleton className="h-64 w-full" />
    </section>
  );
}
