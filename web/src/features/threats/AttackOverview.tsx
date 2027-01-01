import { Crosshair, ShieldOff, Swords, Users } from "lucide-react";
import { Fragment } from "react";
import { useNavigate } from "react-router";
import { SeverityBadge } from "../../components/SeverityBadge";
import { StatCard, type StatDelta } from "../../components/ui/stat-card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { useT } from "../../i18n";
import { filterToSearch } from "../../lib/filter";
import { formatCount, formatDateTime, formatInt } from "../../lib/format";
import { logQueryToSearch } from "../../lib/logQuery";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { IpLink } from "../ip/IpLink";
import { Panel } from "./Panel";

type Totals = { events: number; passed: number; sources: number; targets: number };
type Flow = { src: string; dst: string; signature: string; signatures: number; severity: string; events: number; passed: number; last: number };
type Overview = { current: Totals; previous: Totals; flows: Flow[]; passed: Flow[] };

// Önceki eşit uzunluktaki döneme göre değişim; saldırıda artış kötüdür (kırmızı).
export function trend(cur: number, prev: number, lang: string): StatDelta | undefined {
  if (!prev) return undefined;
  const pct = Math.round(((cur - prev) / prev) * 100);
  if (pct === 0) return { text: "=", tone: "flat" };
  const n = formatInt(Math.min(Math.abs(pct), 999));
  return { text: `${pct > 0 ? "+" : "−"}${lang === "en" ? `${n}%` : `%${n}`}`, tone: pct > 0 ? "down" : "up" };
}

function Flows({ rows, onOpen }: { rows: Flow[]; onOpen: (f: Flow) => void }) {
  const { t } = useT();
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t("threats.col.severity")}</TableHead>
          <TableHead>{t("atk.flow")}</TableHead>
          <TableHead>{t("threats.signature")}</TableHead>
          <TableHead className="text-right">{t("threats.events")}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((f) => (
          <TableRow key={`${f.src}|${f.dst}|${f.severity}`}>
            <TableCell><SeverityBadge level={f.severity} /></TableCell>
            <TableCell className="whitespace-nowrap"><IpLink ip={f.src} /> <span aria-hidden="true">→</span> <IpLink ip={f.dst} /></TableCell>
            <TableCell className="min-w-40">
              <button
                type="button"
                title={formatDateTime(f.last)}
                className="whitespace-normal border-0 bg-transparent p-0 text-left text-sm text-fg shadow-none [overflow-wrap:anywhere] hover:underline focus-visible:outline-2 focus-visible:outline-accent"
                onClick={() => onOpen(f)}
              >
                {f.signature ? f.signature.split(".").map((p, i) => <Fragment key={i}>{i > 0 && <>.<wbr /></>}{p}</Fragment>) : "—"}
              </button>
              {f.signatures > 1 && <div className="text-xs text-muted">{t("atk.more", { n: formatInt(f.signatures - 1) })}</div>}
            </TableCell>
            <TableCell className="num text-right">
              {formatCount(f.events)}
              {f.passed > 0 && <div className="text-xs text-danger-text">{t("atk.passedN", { n: formatCount(f.passed) })}</div>}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

// Saldırı özeti: yalnız IPS, virüs, anomali ve WAF kayıtları (web süzgeci ve uygulama denetimi hariç).
export function AttackOverview() {
  const { t, lang } = useT();
  const navigate = useNavigate();
  const { filter } = useGlobalFilter();
  const q = useOverviewQuery<Overview>("/api/threats/overview");
  const d = q.data?.data;
  const cur = d?.current;
  const prev = d?.previous;
  const open = (f: Flow) => {
    const p = logQueryToSearch(
      { filters: [{ field: "type", op: "eq", value: "utm" }, { field: "srcip", op: "eq", value: f.src }, { field: "dstip", op: "eq", value: f.dst }], q: "", cols: [] },
      filterToSearch(filter),
    );
    p.set("tab", "security");
    navigate(`/logs?${p.toString()}`);
  };
  const cards = [
    { k: "events", icon: Swords },
    { k: "passed", icon: ShieldOff },
    { k: "sources", icon: Users },
    { k: "targets", icon: Crosshair },
  ] as const;
  return (
    <section aria-label={t("atk.title")} className="grid gap-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {cards.map(({ k, icon }) => (
          <StatCard
            key={k}
            data-testid={`atk-${k}`}
            icon={icon}
            tone={k === "passed" ? (cur?.passed ? "danger" : "success") : k === "events" ? "warning" : "neutral"}
            label={t(`atk.${k}`)}
            value={<span className={k === "passed" && cur?.passed ? "text-danger" : undefined}>{cur ? formatCount(cur[k]) : "–"}</span>}
            delta={cur && prev ? trend(cur[k], prev[k], lang) : undefined}
            deltaLabel={t("atk.vsPrev")}
          />
        ))}
      </div>
      <div className="grid gap-4 xl:grid-cols-2">
        <Panel title={t("atk.unblocked")} testId="threat-unblocked" q={q} empty={!d?.passed?.length} emptyText={t("atk.unblockedEmpty")}>
          <p className="m-0 mb-2 text-xs text-muted">{t("atk.unblockedHelp")}</p>
          <Flows rows={d?.passed ?? []} onOpen={open} />
        </Panel>
        <Panel title={t("atk.flows")} testId="threat-flows" q={q} empty={!d?.flows?.length}>
          <Flows rows={d?.flows ?? []} onOpen={open} />
        </Panel>
      </div>
    </section>
  );
}
