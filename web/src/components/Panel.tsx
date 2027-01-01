import type { ReactNode, Ref } from "react";
import { Inbox } from "lucide-react";
import { useT } from "../i18n";
import { translateServerMessage } from "../i18n/serverMessages";
import { cn } from "../lib/cn";
import { CardHeader, CardTitle } from "./ui/card";
import { InfoText } from "./ui/info-text";
import { EmptyState, ErrorState, LoadingState } from "./ui/states";

// Yönetim sayfaları ve Özel panel widget'ları için ortak kart: başlık + yükleniyor (iskelet) /
// hata (tekrar dene) / boş / içerik. Eski Box'ın yerini alır.
export function Panel({
  title,
  description,
  testId,
  id,
  tabIndex,
  ref,
  isLoading = false,
  error = null,
  empty = false,
  emptyText,
  onRetry,
  aside,
  className,
  bodyClassName,
  children,
}: {
  title: string;
  description?: string;
  testId?: string;
  id?: string;
  tabIndex?: number;
  ref?: Ref<HTMLElement>;
  isLoading?: boolean;
  error?: Error | null;
  empty?: boolean;
  emptyText?: string;
  onRetry?: () => void;
  aside?: ReactNode;
  className?: string;
  bodyClassName?: string;
  children: ReactNode;
}) {
  const { t, lang } = useT();
  let body: ReactNode;
  if (error) body = <ErrorState message={translateServerMessage(error.message, lang)} onRetry={onRetry} />;
  else if (isLoading) body = <LoadingState rows={3} />;
  else if (empty) body = <EmptyState icon={<Inbox size={22} />} title={emptyText ?? t("common.noData")} />;
  else body = children;
  const inner = error || isLoading || empty;
  return (
    <section
      ref={ref}
      id={id}
      tabIndex={tabIndex}
      data-testid={testId}
      className={cn("@container flex min-w-0 flex-col rounded-card border border-border bg-surface text-fg shadow-[var(--shadow-card)] focus-visible:outline-2 focus-visible:outline-accent", className)}
    >
      <CardHeader className="items-start pb-0">
        <div className="grid min-w-0 gap-0.5">
          <CardTitle>{title}</CardTitle>
          {description && <InfoText text={description} className="text-xs" />}
        </div>
        {aside}
      </CardHeader>
      <div className={cn("min-h-0 flex-1", inner ? "" : "p-4", bodyClassName)}>{body}</div>
    </section>
  );
}
