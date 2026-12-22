import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Crosshair, ScrollText } from "lucide-react";
import { Link } from "react-router";
import { apiGet } from "../../api/client";
import type { LogPage } from "../../api/types";
import { Panel } from "../../components/Panel";
import { SeverityBadge } from "../../components/SeverityBadge";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { Badge } from "../../components/ui/badge";
import { buttonVariants } from "../../components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "../../components/ui/sheet";
import { EmptyState, LoadingState } from "../../components/ui/states";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { filterToSearch } from "../../lib/filter";
import { formatAgo, formatDateTime, formatInt } from "../../lib/format";
import { logQueryToSearch } from "../../lib/logQuery";
import { normalizeSeverity, SEVERITY_VAR } from "../../lib/severity";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { useNow } from "../../lib/useNow";
import { IpLink } from "../ip/IpLink";
import { kindTitle, type Anomaly } from "./anomaly";
import { BlockScript } from "./BlockScript";

export type EntityRisk = { ip: string; host?: string; internal: boolean; score: number; anomalies: Anomaly[]; threats: number; severe: number; passed: number; last: number };

const riskColor = (n: number) => (n >= 60 ? SEVERITY_VAR.critical : n >= 25 ? SEVERITY_VAR.medium : "var(--success)");

function Score({ value }: { value: number }) {
  return (
    <span className="flex items-center gap-2">
      <span aria-hidden="true" className="h-1.5 w-16 overflow-hidden rounded-full bg-surface-2">
        <span className="block h-full rounded-full" style={{ width: `${value}%`, background: riskColor(value) }} />
      </span>
      <strong className="num">{value}</strong>
    </span>
  );
}

type Event = { key: string; at: number; severity: string; text: string; peer: string };
const str = (v: unknown) => (typeof v === "string" ? v : "");
const COLUMNS = "ts,attack,virus,app,hostname,severity,action,srcip,dstip";

// Tek adresin olay akışı: anomaliler ve güvenlik kayıtları zaman sırasıyla.
function EntitySheet({ item, onClose }: { item: EntityRisk; onClose: () => void }) {
  const { t, lang } = useT();
  const { filter, apiParams } = useGlobalFilter();
  const base = apiParams.toString();
  const logs = useQuery({
    queryKey: ["entity-events", item.ip, base],
    queryFn: async () => {
      const side = (field: string) => {
        const p = new URLSearchParams(base);
        p.set("type", "utm");
        p.set("limit", "30");
        p.set("columns", COLUMNS);
        p.append("f", `${field}:${item.ip}`);
        return apiGet<{ data: LogPage }>("/api/logs", p);
      };
      const [a, b] = await Promise.all([side("srcip"), side("dstip")]);
      return [...(a.data.rows ?? []), ...(b.data.rows ?? [])];
    },
    retry: false,
  });
  const events = useMemo<Event[]>(() => {
    const out = new Map<string, Event>();
    for (const a of item.anomalies) out.set(a.id, { key: a.id, at: a.last_seen, severity: a.severity, text: kindTitle(a.kind, t), peer: a.details.target ?? a.details.peer ?? "" });
    for (const r of logs.data ?? []) {
      const id = String(r.id);
      const text = str(r.attack) || str(r.virus) || str(r.app) || str(r.hostname) || "—";
      out.set(id, { key: id, at: Number(r.ts), severity: normalizeSeverity(str(r.severity)), text: str(r.action) ? `${text} (${str(r.action)})` : text, peer: str(r.srcip) === item.ip ? str(r.dstip) : str(r.srcip) });
    }
    return [...out.values()].sort((x, y) => y.at - x.at).slice(0, 50);
  }, [item, logs.data, t]);
  const link = `/logs?${logQueryToSearch({ filters: [{ field: "srcip", op: "eq", value: item.ip }], q: "", cols: [] }, filterToSearch(filter)).toString()}`;
  return (
    <Sheet open onOpenChange={(o) => !o && onClose()}>
      <SheetContent>
        <div className="flex items-center gap-2 pr-8">
          <Badge>{t(item.internal ? "ent.internal" : "ent.external")}</Badge>
          <Score value={item.score} />
        </div>
        <SheetTitle><span className="mono">{item.ip}</span>{item.host && <span className="font-normal text-muted"> {item.host}</span>}</SheetTitle>
        <SheetDescription>{t("ent.sheetDesc", { a: formatInt(item.anomalies.length), n: formatInt(item.threats), p: formatInt(item.passed) })}</SheetDescription>
        <div className="flex flex-wrap items-center gap-3 text-sm">
          <Link to={link} className={buttonVariants({ variant: "outline", size: "sm" })}>
            <ScrollText size={14} aria-hidden="true" />
            {t("anom.openLogs")}
          </Link>
          <span>{t("ent.card")}: <IpLink ip={item.ip} bare /></span>
        </div>
        <BlockScript ip={item.ip} />
        <h3 className="m-0 text-sm font-semibold">{t("ent.timeline")}</h3>
        {logs.error && <p role="alert" className="form-error">{translateServerMessage(logs.error.message, lang)}</p>}
        {logs.isLoading && <LoadingState rows={3} />}
        <ol className="m-0 grid list-none gap-3 border-l border-border p-0 pl-4" data-testid="entity-timeline">
          {events.map((e) => (
            <li key={e.key} className="text-sm">
              <div className="flex items-center gap-2">
                <SeverityBadge level={e.severity} />
                <time className="num text-xs text-muted">{formatDateTime(e.at)}</time>
              </div>
              <div className="mt-0.5 break-words">{e.text}</div>
              {e.peer && <div className="text-xs text-muted">{t("ent.peer")}: <IpLink ip={e.peer} /></div>}
            </li>
          ))}
        </ol>
      </SheetContent>
    </Sheet>
  );
}

// Adresler, etkin anomali ve saldırı kayıtlarından hesaplanan riske göre sıralanır.
export function Entities() {
  const { t } = useT();
  const now = useNow(30_000);
  const [selected, setSelected] = useState<string | null>(null);
  const q = useOverviewQuery<EntityRisk[]>("/api/risk/entities");
  const rows = q.data?.data ?? [];
  const current = rows.find((r) => r.ip === selected);
  return (
    <>
      <Panel title={t("ent.title")} description={t("ent.desc")} testId="entity-list" isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} bodyClassName="p-0 pt-3">
        {rows.length === 0 ? (
          <EmptyState icon={<Crosshair size={24} />} title={t("ent.empty")} body={t("anom.emptyBody")} />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("ent.address")}</TableHead>
                <TableHead>{t("ent.score")}</TableHead>
                <TableHead>{t("ent.reasons")}</TableHead>
                <TableHead className="text-right">{t("ent.threats")}</TableHead>
                <TableHead className="text-right">{t("ent.passed")}</TableHead>
                <TableHead>{t("anom.last")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((r) => {
                const kinds = [...new Set(r.anomalies.map((a) => kindTitle(a.kind, t)))];
                return (
                  <TableRow key={r.ip} className="cursor-pointer" onClick={() => setSelected(r.ip)}>
                    <TableCell>
                      <button
                        type="button"
                        className="mono border-0 bg-transparent p-0 text-left text-sm font-medium text-fg shadow-none hover:underline focus-visible:outline-2 focus-visible:outline-accent"
                        onClick={(e) => {
                          e.stopPropagation();
                          setSelected(r.ip);
                        }}
                      >
                        {r.ip}
                      </button>
                      <div className="text-xs text-muted">{[r.host, t(r.internal ? "ent.internal" : "ent.external")].filter(Boolean).join(" · ")}</div>
                    </TableCell>
                    <TableCell><Score value={r.score} /></TableCell>
                    <TableCell className="min-w-52 text-sm">{kinds.length ? kinds.join(", ") : <span className="text-muted">{t("ent.onlyThreats")}</span>}</TableCell>
                    <TableCell className="num text-right">{formatInt(r.threats)}</TableCell>
                    <TableCell className={`num text-right ${r.passed ? "font-semibold text-danger-text" : ""}`}>{formatInt(r.passed)}</TableCell>
                    <TableCell className="whitespace-nowrap"><time title={formatDateTime(r.last)} className="num text-sm">{formatAgo(r.last, now)}</time></TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        )}
      </Panel>
      {current && <EntitySheet key={current.ip} item={current} onClose={() => setSelected(null)} />}
    </>
  );
}
