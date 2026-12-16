import type { ReactNode } from "react";
import { useT } from "../../i18n";
import { Button } from "./button";
import { Skeleton } from "./skeleton";

// Yükleniyor: alanın son şekline yakın iskelet (dönen göstergesiz). Ekran okuyucu için durum metni.
export function LoadingState({ rows = 3 }: { rows?: number }) {
  const { t } = useT();
  return (
    <div role="status" className="grid gap-2 p-4">
      <span className="sr-only">{t("common.loading")}</span>
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} className="h-4 w-full" style={{ width: `${100 - i * 12}%` }} />
      ))}
    </div>
  );
}

export function EmptyState({ icon, title, body, action }: { icon?: ReactNode; title: string; body?: string; action?: ReactNode }) {
  return (
    <div className="grid justify-items-center gap-2 px-4 py-8 text-center">
      {icon && (
        <div aria-hidden="true" className="text-muted">
          {icon}
        </div>
      )}
      <p className="m-0 font-medium">{title}</p>
      {body && <p className="m-0 max-w-sm text-sm text-muted">{body}</p>}
      {action}
    </div>
  );
}

export function ErrorState({ message, onRetry }: { message: string; onRetry?: () => void }) {
  const { t } = useT();
  return (
    <div role="alert" className="grid justify-items-center gap-3 px-4 py-8 text-center">
      <p className="m-0 text-sm text-danger">{message}</p>
      {onRetry && (
        <Button variant="outline" size="sm" onClick={onRetry}>
          {t("common.retry")}
        </Button>
      )}
    </div>
  );
}
