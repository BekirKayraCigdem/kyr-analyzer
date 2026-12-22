import { useCallback, useMemo, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useNavigate } from "react-router";
import { apiGet } from "../../api/client";
import type { LogPage } from "../../api/types";
import { SeverityBadge } from "../../components/SeverityBadge";
import { Badge } from "../../components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { useT } from "../../i18n";
import { filterToSearch } from "../../lib/filter";
import { formatDateTime } from "../../lib/format";
import { logQueryToSearch, type FieldFilter } from "../../lib/logQuery";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { IpLink } from "../ip/IpLink";
import { LogDetail } from "../logs/LogDetail";
import { BLOCKED_ACTIONS } from "../../lib/series";
import type { ThreatKind } from "./kind";
import { Panel } from "./Panel";

const COLUMNS = "ts,devname,subtype,attack,virus,app,hostname,severity,action,srcip,dstip";
const str = (v: unknown) => (typeof v === "string" ? v : "");

// Son güvenlik kayıtları; satır tıklanınca Log akış paneli açılır, alan süzgeçleri Log Gezgini'ne gider.
export function RecentThreats({ kind }: { kind: ThreatKind }) {
  const { t } = useT();
  const navigate = useNavigate();
  const { filter, apiParams } = useGlobalFilter();
  const [selected, setSelected] = useState<string | null>(null);
  const params = useMemo(() => {
    const p = new URLSearchParams(apiParams);
    p.set("threats", kind);
    p.set("limit", "15");
    p.set("columns", COLUMNS);
    return p;
  }, [apiParams, kind]);
  const q = useQuery({
    queryKey: ["threats-recent", params.toString()],
    queryFn: () => apiGet<{ data: LogPage }>("/api/logs", params),
    placeholderData: keepPreviousData,
    retry: false,
  });
  const rows = q.data?.data.rows ?? [];
  const addFilter = useCallback(
    (f: FieldFilter) => {
      const p = logQueryToSearch({ filters: [{ field: "type", op: "eq", value: "utm" }, f], q: "", cols: [] }, filterToSearch(filter));
      p.set("tab", "security");
      navigate(`/logs?${p.toString()}`);
    },
    [filter, navigate],
  );
  return (
    <>
      <Panel title={t(`threats.recent.${kind}`)} testId="threat-recent" q={q} empty={rows.length === 0} emptyText={t(`threats.empty.${kind}`)}>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t("threats.col.time")}</TableHead>
              <TableHead>{t("threats.col.threat")}</TableHead>
              <TableHead>{t("threats.col.severity")}</TableHead>
              <TableHead>{t("threats.col.action")}</TableHead>
              <TableHead>{t("threats.col.src")}</TableHead>
              <TableHead>{t("threats.col.dst")}</TableHead>
              <TableHead>{t("threats.col.device")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((r) => {
              const id = String(r.id);
              const action = str(r.action);
              return (
                <TableRow
                  key={id}
                  data-row-key={id}
                  tabIndex={0}
                  className="cursor-pointer focus-visible:outline-2 focus-visible:outline-accent"
                  onClick={() => setSelected(id)}
                  onKeyDown={(e) => {
                    if (e.target === e.currentTarget && (e.key === "Enter" || e.key === " ")) {
                      e.preventDefault();
                      setSelected(id);
                    }
                  }}
                >
                  <TableCell className="num whitespace-nowrap text-muted">{typeof r.ts === "number" ? formatDateTime(r.ts) : "—"}</TableCell>
                  <TableCell className="max-w-[28ch] truncate" title={str(r.attack) || str(r.virus) || str(r.app) || str(r.hostname)}>
                    {str(r.attack) || str(r.virus) || str(r.app) || str(r.hostname) || str(r.subtype) || "—"}
                  </TableCell>
                  <TableCell>{str(r.severity) ? <SeverityBadge level={str(r.severity)} /> : "—"}</TableCell>
                  <TableCell>{action ? <Badge variant={BLOCKED_ACTIONS.has(action.toLowerCase()) ? "danger" : "neutral"}>{action}</Badge> : "—"}</TableCell>
                  <TableCell className="mono text-xs">{str(r.srcip) ? <IpLink ip={str(r.srcip)} /> : "—"}</TableCell>
                  <TableCell className="mono text-xs">{str(r.dstip) ? <IpLink ip={str(r.dstip)} /> : "—"}</TableCell>
                  <TableCell className="text-muted">{str(r.devname) || "—"}</TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      </Panel>
      {selected && <LogDetail id={selected} onClose={() => setSelected(null)} onAddFilter={addFilter} />}
    </>
  );
}
