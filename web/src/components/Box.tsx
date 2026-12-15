import type { ReactNode } from "react";
import { useT } from "../i18n";
import { translateServerMessage } from "../i18n/serverMessages";

// Her kutu kendi yüklenme / hata / boş durumunu gösterir.
export function Box({
  title, testId, isLoading, error, empty, emptyText, children,
}: {
  title: string; testId?: string; isLoading: boolean; error: Error | null; empty: boolean; emptyText?: string; children: ReactNode;
}) {
  const { t, lang } = useT();
  let body: ReactNode;
  if (error) body = <p className="box-error">{translateServerMessage(error.message, lang)}</p>;
  else if (isLoading) body = <p className="muted">{t("common.loading")}</p>;
  else if (empty) body = <p className="muted">{emptyText ?? t("common.noData")}</p>;
  else body = children;
  return (
    <section className="box" data-testid={testId}>
      <h3>{title}</h3>
      {body}
    </section>
  );
}
