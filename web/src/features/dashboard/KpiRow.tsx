import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { apiGet } from "../../api/client";
import type { Envelope, Summary } from "../../api/types";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { Card } from "../../components/ui/card";
import { ErrorState } from "../../components/ui/states";
import { Skeleton } from "../../components/ui/skeleton";
import { Tooltip, TooltipContent, TooltipTrigger } from "../../components/ui/tooltip";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { cn } from "../../lib/cn";
import { filterToApiParams } from "../../lib/filter";
import { formatCount, formatInt, formatMax1 } from "../../lib/format";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { useNow } from "../../lib/useNow";
import { useDevices } from "../devices/useDevices";
import { statusOf } from "./deviceStatus";

type Tone = "accent" | "danger" | "warning" | "success" | "neutral";
const DOT: Record<Tone, string> = { accent: "bg-accent", danger: "bg-danger", warning: "bg-warning", success: "bg-success", neutral: "bg-muted" };

// Önceki dönem: aynı uzunlukta, hemen öncesindeki aralık. Hata verirse delta yalnız gizlenir.
function usePreviousSummary() {
  const { filter } = useGlobalFilter();
  const span = filter.to - filter.from;
  const params = filterToApiParams({ ...filter, from: filter.from - span, to: filter.from });
  return useQuery({
    queryKey: ["overview", "/api/stats/summary", "prev", params.toString()],
    queryFn: () => apiGet<Envelope<Summary>>("/api/stats/summary", params),
    placeholderData: keepPreviousData,
    retry: false,
  });
}

function Delta({ cur, prev }: { cur: number; prev: number }) {
  const { t } = useT();
  if (!(prev > 0)) return null;
  const pct = ((cur - prev) / prev) * 100;
  // Önceki dönem neredeyse boşsa (yeni kurulum) oran anlamsız büyür.
  const text = pct > 999 ? ">999%" : `${pct > 0 ? "+" : pct < 0 ? "−" : ""}${formatMax1(Math.abs(pct))}%`;
  return (
    <span
      data-testid="kpi-delta"
      aria-label={t("dash.kpi.delta", { pct: text })}
      className={cn("num text-xs font-medium", pct === 0 ? "text-muted" : "text-fg")}
    >
      {text}
    </span>
  );
}

function KpiCard({ label, tip, tone, children, foot }: { label: string; tip: string; tone: Tone; children: React.ReactNode; foot?: React.ReactNode }) {
  return (
    <Card className="flex min-w-0 flex-col gap-2 p-4 transition-colors duration-150 ease-out hover:bg-surface-2">
      <Tooltip>
        <TooltipTrigger asChild>
          <div className="flex w-fit cursor-default items-center gap-2 text-sm text-muted" tabIndex={0}>
            <span aria-hidden="true" className={cn("h-2 w-2 shrink-0 rounded-full", DOT[tone])} />
            <span>{label}</span>
          </div>
        </TooltipTrigger>
        <TooltipContent>{tip}</TooltipContent>
      </Tooltip>
      <div className="flex items-baseline gap-2">
        <strong className="num text-[length:var(--fs-kpi)] font-semibold leading-none tracking-tight">{children}</strong>
        {foot}
      </div>
    </Card>
  );
}

export function KpiRow() {
  const { t, lang } = useT();
  const sum = useOverviewQuery<Summary>("/api/stats/summary");
  const prev = usePreviousSummary();
  const devs = useDevices();
  const now = useNow(30_000);
  const s = sum.data?.data;
  const rows = devs.data?.data;
  const active = rows ? rows.filter((d) => statusOf(d, now) === "online").length : undefined;

  if (sum.error && !s) {
    return (
      <Card data-testid="kpis">
        <ErrorState message={`${t("dash.kpi.error")}: ${translateServerMessage(sum.error.message, lang)}`} onRetry={() => void sum.refetch()} />
      </Card>
    );
  }
  if (!s) {
    return (
      <div data-testid="kpis" role="status" className="grid grid-cols-2 gap-3 min-[900px]:grid-cols-4">
        <span className="sr-only">{t("common.loading")}</span>
        {[0, 1, 2, 3].map((i) => (
          <Card key={i} className="grid gap-3 p-4">
            <Skeleton className="h-4 w-24" />
            <Skeleton className="h-8 w-20" />
          </Card>
        ))}
      </div>
    );
  }

  const p = prev.data?.data;
  return (
    <div data-testid="kpis" className="grid grid-cols-2 gap-3 min-[900px]:grid-cols-4">
      <KpiCard
        label={t("kpi.logs")}
        tip={t("dash.kpi.tipLogs")}
        tone={s.logs === 0 ? "neutral" : "accent"}
        foot={s.logs === 0 ? (
          <span className="flex flex-wrap items-baseline gap-x-2 text-xs text-muted">
            {t("dash.kpi.empty")}
            <Link to="/devices" className="text-accent">
              {t("dash.kpi.emptyAction")}
            </Link>
          </span>
        ) : p ? <Delta cur={s.logs} prev={p.logs} /> : null}
      >
        {formatCount(s.logs)}
      </KpiCard>
      <KpiCard label={t("kpi.blocked")} tip={t("dash.kpi.tipBlocked")} tone={s.blocked > 0 ? "warning" : "neutral"}>
        {formatCount(s.blocked)}
      </KpiCard>
      <KpiCard label={t("kpi.attacks")} tip={t("dash.kpi.tipThreats")} tone={s.attacks > 0 ? "danger" : "success"}>
        {formatCount(s.attacks)}
      </KpiCard>
      <KpiCard
        label={t("dash.kpi.devices")}
        tip={t("dash.kpi.tipDevices")}
        tone={rows && rows.length > 0 ? (active === 0 ? "danger" : active! < rows.length ? "warning" : "success") : "neutral"}
      >
        {rows ? (
          <>
            {formatInt(active ?? 0)}
            <span className="text-base font-normal text-muted"> / {formatInt(rows.length)}</span>
          </>
        ) : devs.isError ? (
          <span className="flex flex-wrap items-baseline gap-x-2 text-xs font-normal text-muted">
            {t("dash.kpi.devicesError")}
            <button type="button" className="border-0 bg-transparent p-0 text-xs text-accent underline shadow-none hover:bg-transparent" onClick={() => void devs.refetch()}>
              {t("common.retryShort")}
            </button>
          </span>
        ) : (
          "–"
        )}
      </KpiCard>
    </div>
  );
}
