import { useT } from "../../../i18n";
import { useState } from "react";
import { useNavigate, useSearchParams } from "react-router";
import type { LogPage } from "../../../api/types";
import { Box } from "../../../components/Box";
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
    <Box title={title ?? t("ov.cat.recent")} testId="widget-recent" isLoading={q.isLoading} error={q.error} empty={rows.length === 0}>
      <table className="simple-table recent-table">
        <thead>
          <tr>{HEADS.map((h) => <th key={h}>{t(h)}</th>)}</tr>
        </thead>
        <tbody>
          {rows.map((r) => {
            const id = String(r.id);
            const open = () => setSelected(id);
            return (
              <tr
                key={id}
                className="clickable"
                tabIndex={0}
                onClick={open}
                onKeyDown={(e) => {
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault();
                    open();
                  }
                }}
              >
                <td>{typeof r.ts === "number" ? formatDateTime(r.ts) : "—"}</td>
                <td>{text(r.devid)}</td>
                <td>{text(r.type)}</td>
                <td>{ipCell(r.srcip)}</td>
                <td>{ipCell(r.dstip)}</td>
                <td>{text(r.action)}</td>
                <td className="recent-msg">{text(r.msg)}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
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
    </Box>
  );
}
