import { useMemo } from "react";
import { Card } from "../../components/ui/card";
import { Skeleton } from "../../components/ui/skeleton";
import { ErrorState } from "../../components/ui/states";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import type { Summary, ThreatRow } from "../../api/types";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { cn } from "../../lib/cn";
import { formatCount } from "../../lib/format";
import { normalizeSeverity, SEVERITIES, SEVERITY_BG, SEVERITY_KEY, type Severity } from "../../lib/severity";

// Önem şeridi: toplam tehdit + beş kademe. FortiGate `severity` değerleri normalizeSeverity ile kademeye indirgenir.
export function SeverityStrip() {
  const { t, lang } = useT();
  const sum = useOverviewQuery<Summary>("/api/stats/summary");
  const sev = useOverviewQuery<ThreatRow[]>("/api/threats/top", { dim: "severity", limit: "20" });
  const counts = useMemo(() => {
    const c: Record<Severity, number> = { critical: 0, high: 0, medium: 0, low: 0, info: 0 };
    for (const r of sev.data?.data ?? []) c[normalizeSeverity(r.key)] += r.logs;
    return c;
  }, [sev.data]);
  const total = sum.data?.data.threats;
  return (
    <section aria-label={t("threats.sevStrip")} className="grid gap-3">
      {(sum.error || sev.error) && (
        <Card>
          <ErrorState
            message={translateServerMessage((sum.error ?? sev.error)!.message, lang)}
            onRetry={() => {
              void sum.refetch();
              void sev.refetch();
            }}
          />
        </Card>
      )}
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
        <Card data-testid="threat-kpi" className="col-span-2 flex flex-col gap-2 p-4 sm:col-span-3 lg:col-span-1">
          <span className="text-sm text-muted">{t("threats.kpi")}</span>
          {sum.isLoading ? (
            <Skeleton className="h-7 w-16" />
          ) : (
            <strong className={cn("num text-[1.75rem] font-semibold leading-none tracking-tight", total ? "text-danger" : undefined)}>
              {total === undefined ? "–" : formatCount(total)}
            </strong>
          )}
        </Card>
        <div data-testid="threat-severity" className="contents">
          {SEVERITIES.map((s) => (
            <Card key={s} data-sev={s} className="flex flex-col gap-2 p-4">
              <span className="flex items-center gap-2 text-sm text-muted">
                <span aria-hidden className={cn("size-2 rounded-full", SEVERITY_BG[s])} />
                {t(SEVERITY_KEY[s])}
              </span>
              {sev.isLoading ? (
                <Skeleton className="h-7 w-12" />
              ) : (
                <strong className="num text-[1.75rem] font-semibold leading-none tracking-tight">{formatCount(counts[s])}</strong>
              )}
            </Card>
          ))}
        </div>
      </div>
    </section>
  );
}
