import { useT } from "../../../i18n";
import { useState } from "react";
import { useNavigate, useSearchParams } from "react-router";
import type { LogPage } from "../../../api/types";
import { Panel } from "../../../components/Panel";
import { Badge } from "../../../components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../../components/ui/table";
import { useOverviewQuery } from "../../../components/useOverviewQuery";
import { formatDateTime } from "../../../lib/format";
import { logQueryToSearch, type FieldFilter } from "../../../lib/logQuery";
import { IpLink } from "../../ip/IpLink";
import { LogDetail } from "../../logs/LogDetail";

const COLUMNS = "ts,devid,type,srcip,dstip,action,msg";
const HEADS = ["recent.time", "recent.device", "recent.type", "recent.src", "recent.dst", "recent.action", "recent.msg"] as const;

const text = (v: unknown) => (v === null || v === undefined || v === "" ? "—" : String(v));
const ipCell = (v: unknown) => (typeof v === "string" && v !== "" ? <IpLink ip={v} /> : "—");

export function RecentWidget({ title, limit }: { title?: string; limit: number }) {
  const { t } = useT();
  const q = useOverviewQuery<LogPage>("/api/logs", { limit: String(limit), columns: COLUMNS });
  const rows = q.data?.data?.rows ?? [];
  const [selected, setSelected] = useState<string | null>(null);
  const [search] = useSearchParams();
  const navigate = useNavigate();

  // Süzgeç eklemek Günlükler sayfasına geçirir; küresel aralık/cihaz korunur.
  const addFilter = (f: FieldFilter) => {
    const base = new URLSearchParams(search);
    base.delete("ip");
    navigate(`/logs?${logQueryToSearch({ filters: [f], q: "", cols: [] }, base)}`);
  };

  return (
    <Panel title={title ?? t("ov.cat.recent")} testId="widget-recent" bodyClassName="p-0 pt-3" isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty={rows.length === 0}>
      <Table className="recent-table">
        <TableHeader>
          <TableRow>
            {HEADS.map((h) => (
              <TableHead key={h}>{t(h)}</TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((r) => {
            const id = String(r.id);
            const open = () => setSelected(id);
            return (
              <TableRow
                key={id}
                className="clickable cursor-pointer focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent"
                tabIndex={0}
                onClick={open}
                onKeyDown={(e) => {
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault();
                    open();
                  }
                }}
              >
                <TableCell className="num whitespace-nowrap text-muted">{typeof r.ts === "number" ? formatDateTime(r.ts) : "—"}</TableCell>
                <TableCell className="mono text-xs">{text(r.devid)}</TableCell>
                <TableCell>{text(r.type)}</TableCell>
                <TableCell>{ipCell(r.srcip)}</TableCell>
                <TableCell>{ipCell(r.dstip)}</TableCell>
                <TableCell>{r.action ? <Badge variant={r.action === "accept" ? "success" : "neutral"}>{text(r.action)}</Badge> : "—"}</TableCell>
                <TableCell className="recent-msg max-w-[360px] truncate">{text(r.msg)}</TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
      {selected && (
        <LogDetail
          id={selected}
          onClose={() => setSelected(null)}
          onAddFilter={(f) => {
            setSelected(null);
            addFilter(f);
          }}
        />
      )}
    </Panel>
  );
}
