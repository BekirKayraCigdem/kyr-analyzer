import { useMemo } from "react";
import { CircleAlert, CircleDot, Info, OctagonAlert, ShieldAlert, TriangleAlert, type LucideIcon } from "lucide-react";
import { Card } from "../../components/ui/card";
import { Skeleton } from "../../components/ui/skeleton";
import { StatCard } from "../../components/ui/stat-card";
import { ErrorState } from "../../components/ui/states";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import type { Summary, ThreatRow } from "../../api/types";
import { useSeverityTimeline } from "./useSeverityTimeline";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatCount } from "../../lib/format";
import { normalizeSeverity, SEVERITIES, SEVERITY_KEY, SEVERITY_VAR, type Severity } from "../../lib/severity";

const SEV_ICON: Record<Severity, LucideIcon> = { critical: OctagonAlert, high: TriangleAlert, medium: CircleAlert, low: CircleDot, info: Info };

// Önem şeridi: toplam saldırı + beş kademe. FortiGate `severity` değerleri normalizeSeverity ile kademeye indirgenir.
export function SeverityStrip() {
  const { t, lang } = useT();
  const sum = useOverviewQuery<Summary>("/api/stats/summary");
  const sev = useOverviewQuery<ThreatRow[]>("/api/threats/top", { dim: "severity", limit: "20", threats: "attack" });
  const total = sum.data?.data.attacks;
  const counts = useMemo(() => {
    const c: Record<Severity, number> = { critical: 0, high: 0, medium: 0, low: 0, info: 0 };
    for (const r of sev.data?.data ?? []) c[normalizeSeverity(r.key)] += r.logs;
    // Önem yazmayan kayıtları (ör. virüs) sunucu listelemez; zaman çizelgesi gibi "Bilgi" sayılır.
    if (sev.data && total !== undefined) c.info += Math.max(0, total - SEVERITIES.reduce((n, s) => n + c[s], 0));
    return c;
  }, [sev.data, total]);
  const { perSeverity, buckets } = useSeverityTimeline("attack");
  const totalSpark = useMemo(() => buckets.map((b) => b.total), [buckets]);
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
        <StatCard
          data-testid="threat-kpi"
          icon={ShieldAlert}
          label={t("kpi.attacks")}
          value={<span className={total ? "text-danger" : undefined}>{sum.isLoading ? <Skeleton className="inline-block h-7 w-16 align-middle" /> : total === undefined ? "–" : formatCount(total)}</span>}
          spark={totalSpark}
          sparkColor="var(--sev-critical)"
          className="col-span-2 sm:col-span-3 lg:col-span-1"
        />
        <div data-testid="threat-severity" className="contents">
          {SEVERITIES.map((s) => (
            <StatCard
              key={s}
              data-sev={s}
              icon={SEV_ICON[s]}
              label={t(SEVERITY_KEY[s])}
              value={sev.isLoading ? <Skeleton className="h-7 w-16" /> : formatCount(counts[s])}
              spark={perSeverity[s]}
              sparkColor={SEVERITY_VAR[s]}
            />
          ))}
        </div>
      </div>
    </section>
  );
}
