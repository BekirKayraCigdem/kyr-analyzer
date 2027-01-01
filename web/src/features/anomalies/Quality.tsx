import { useQuery } from "@tanstack/react-query";
import { Gauge } from "lucide-react";
import { Link } from "react-router";
import { apiGet } from "../../api/client";
import type { Envelope } from "../../api/types";
import { Panel } from "../../components/Panel";
import { Badge } from "../../components/ui/badge";
import { SparkArea } from "../../components/ui/viz/SparkArea";
import { EmptyState } from "../../components/ui/states";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { useT } from "../../i18n";
import { formatAgo, formatDateTime, formatInt, formatPercent } from "../../lib/format";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { useDevices } from "../devices/useDevices";
import { useCoverage } from "../health/coverage";
import { kindFull, kindTitle, subject } from "./anomaly";
import { missingFamily, topShare, type QualityData, type RuleQuality, type Verdict } from "./quality";

const week = (r: RuleQuality) => r.daily.reduce((a, b) => a + b, 0);
const VARIANT: Record<Verdict, "warning" | "success" | "neutral" | "accent"> = { noisy: "warning", busy: "warning", calmed: "success", review: "accent", useful: "success", off: "neutral", quiet: "neutral" };

// Her tespit kuralının karnesi: hangisi işe yarıyor, hangisi gürültü çıkarıyor, hangisi kör. Zaman aralığından bağımsızdır.
export function Quality({ now, onOpen }: { now: number; onOpen: (kind: string) => void }) {
  const { t } = useT();
  const { filter } = useGlobalFilter();
  const p = new URLSearchParams();
  for (const d of filter.devids) p.append("devid", d);
  const q = useQuery({ queryKey: ["anomaly-quality", p.toString()], queryFn: () => apiGet<Envelope<QualityData>>("/api/anomalies/quality", p), retry: false });
  const cov = useCoverage().data?.data;
  const d = q.data?.data;
  const devs = (useDevices().data?.data ?? []).filter((x) => filter.devids.length === 0 || filter.devids.includes(x.devid));
  const noPerf = devs.length > 0 && devs.every((x) => x.vendor === "paloalto"); // işlemci ve bellek bilgisini syslog ile göndermez
  const rules = d?.rules ?? [];
  const days = d?.days ?? 30;
  const fired = rules.filter((r) => r.total > 0);
  const silent = rules.filter((r) => r.total === 0).map((r) => ({ ...r, missing: missingFamily(r.kind, cov, filter.devids), noPerf: noPerf && r.kind === "resource_high" })).sort((a, b) => Number(!!b.missing || b.noPerf) - Number(!!a.missing || a.noPerf));
  const reason = (r: RuleQuality) => {
    const share = topShare(r);
    const on = subject(r.kind, r.top_entity);
    const fixable = (r.verdict === "noisy" || r.verdict === "busy") && r.kind !== "password_spray"; // parola saldırısının istisnası bütün saldırıları gizler
    return [
      r.verdict === "noisy" ? t("qual.why.noisy", { n: formatInt(r.false_alarm), all: formatInt(r.false_alarm + r.handled) }) : t(`qual.why.${r.verdict}`),
      share > 0 && t(fixable ? "qual.topFix" : "qual.top", { pct: formatPercent(share), on }),
      r.exceptions > 0 && t("qual.exceptions", { n: formatInt(r.exceptions) }),
    ].filter(Boolean).join(" ");
  };
  return (
    <div className="grid gap-4">
      <Panel title={t("qual.title")} description={t("qual.desc", { n: days })} testId="quality-list" isLoading={q.isLoading} error={d ? null : q.error} onRetry={() => void q.refetch()} bodyClassName="overflow-x-auto p-0 pt-3">
        {fired.length === 0 ? (
          <EmptyState icon={<Gauge size={24} />} title={t("anom.empty")} body={t("qual.none", { n: days })} />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("qual.rule")}</TableHead>
                <TableHead>{t("qual.verdict")}</TableHead>
                <TableHead className="text-right">{t("qual.total")}</TableHead>
                <TableHead>{t("qual.week")}</TableHead>
                <TableHead className="text-right">{t("anom.st.dismissed")}</TableHead>
                <TableHead className="text-right">{t("qual.handled")}</TableHead>
                <TableHead className="text-right">{t("qual.closed")}</TableHead>
                <TableHead>{t("anom.last")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {fired.map((r) => (
                <TableRow key={r.kind} data-testid={`q-${r.kind}`}>
                  <TableCell className="min-w-44 align-top">
                    <button type="button" className="border-0 bg-transparent p-0 text-left text-sm font-medium text-fg shadow-none hover:underline focus-visible:outline-2 focus-visible:outline-accent" onClick={() => onOpen(r.kind)}>
                      {kindFull(r.kind, t)}
                    </button>
                  </TableCell>
                  <TableCell className="min-w-72 align-top">
                    <Badge variant={VARIANT[r.verdict]}>{t(`qual.v.${r.verdict}`)}</Badge>
                    <p className="m-0 mt-1 max-w-prose text-xs text-muted">{reason(r)}</p>
                  </TableCell>
                  <TableCell className="num text-right align-top">
                    {formatInt(r.total)}
                    {r.active > 0 && <span className="block text-xs text-muted">{t("qual.active", { n: formatInt(r.active) })}</span>}
                  </TableCell>
                  <TableCell className="w-36 align-top">
                    <div className="num text-sm">{t("qual.today", { n: formatInt(week(r)), day: formatInt(r.daily[0] ?? 0) })}</div>
                    {week(r) > 0 && <SparkArea data={[...r.daily].reverse()} height={24} aria-label={t("qual.trend", { days: [...r.daily].reverse().join(", ") })} />}
                  </TableCell>
                  <TableCell className="num text-right align-top">{formatInt(r.false_alarm)}</TableCell>
                  <TableCell className="num text-right align-top">{formatInt(r.handled)}</TableCell>
                  <TableCell className="num text-right align-top">{formatInt(r.closed)}</TableCell>
                  <TableCell className="whitespace-nowrap align-top"><time className="num text-sm" title={formatDateTime(r.last)}>{formatAgo(r.last, now)}</time></TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </Panel>
      {silent.length > 0 && (
        <Panel title={t("qual.silent")} description={t("qual.silentDesc", { n: days })} testId="quality-silent">
          <ul className="m-0 grid list-none gap-x-6 gap-y-2 p-0 text-sm sm:grid-cols-2 xl:grid-cols-3">
            {silent.map((r) => (
              <li key={r.kind} data-testid={`q-${r.kind}`} className="flex items-baseline justify-between gap-3 border-b border-border pb-2">
                <span>{kindTitle(r.kind, t)}</span>
                {r.verdict === "off" ? <span className="shrink-0 text-xs text-muted">{t("qual.v.off")}</span> : r.noPerf ? <span className="shrink-0 text-xs text-muted">{t("qual.noPerf")}</span> : r.missing ? <Link to="/health" className="shrink-0 text-xs">{t("qual.blind", { log: t(`cov.f.${r.missing}`) })}</Link> : <span className="shrink-0 text-xs text-muted">{t("qual.v.quiet")}</span>}
              </li>
            ))}
          </ul>
        </Panel>
      )}
    </div>
  );
}
