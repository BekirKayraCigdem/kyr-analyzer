import type { ReactNode } from "react";

// Her kutu kendi yüklenme / hata / boş durumunu gösterir.
export function Box({
  title, testId, isLoading, error, empty, emptyText = "Veri yok", children,
}: {
  title: string; testId?: string; isLoading: boolean; error: Error | null; empty: boolean; emptyText?: string; children: ReactNode;
}) {
  let body: ReactNode;
  if (error) body = <p className="box-error">{error.message}</p>;
  else if (isLoading) body = <p className="muted">Yükleniyor…</p>;
  else if (empty) body = <p className="muted">{emptyText}</p>;
  else body = children;
  return (
    <section className="box" data-testid={testId}>
      <h3>{title}</h3>
      {body}
    </section>
  );
}
