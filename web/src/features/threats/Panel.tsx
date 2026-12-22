import type { ReactNode } from "react";
import { ShieldCheck } from "lucide-react";
import { Card, CardHeader, CardTitle } from "../../components/ui/card";
import { EmptyState, ErrorState, LoadingState } from "../../components/ui/states";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { cn } from "../../lib/cn";

type QueryLike = { isLoading: boolean; error: Error | null; data: unknown; refetch: () => unknown };

// Tehditler sayfasındaki her kapsayıcı: başlık + yükleniyor (iskelet) / hata (tekrar dene) / boş / içerik.
export function Panel({
  title, testId, q, empty, emptyText, className, aside, children,
}: {
  title: string;
  testId?: string;
  q: QueryLike;
  empty: boolean;
  emptyText?: string;
  className?: string;
  aside?: ReactNode;
  children: ReactNode;
}) {
  const { t, lang } = useT();
  let body: ReactNode;
  if (q.error && !q.data) body = <ErrorState message={translateServerMessage(q.error.message, lang)} onRetry={() => void q.refetch()} />;
  else if (q.isLoading) body = <LoadingState rows={4} />;
  else if (empty) body = <EmptyState icon={<ShieldCheck size={20} />} title={emptyText ?? t("threats.empty.attack")} />;
  else body = children;
  return (
    <Card data-testid={testId} className={cn("flex min-w-0 flex-col", className)}>
      <CardHeader>
        <CardTitle>{title}</CardTitle>
        {aside}
      </CardHeader>
      <div className="min-h-0 flex-1 p-4 pt-3">{body}</div>
    </Card>
  );
}
