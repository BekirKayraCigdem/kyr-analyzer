import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";
import type { LogRow } from "../../api/types";
import { DetailDrawer } from "../../components/DetailDrawer";
import { IpLink } from "../ip/IpLink";
import { IP_COLUMNS } from "../ip/cells";
import { formatDateTime, formatValue } from "../../lib/format";
import { FILTER_FIELDS, type FieldFilter } from "../../lib/logQuery";

const filterable = new Set(FILTER_FIELDS.map((f) => f.name));

function show(k: string, v: unknown): string {
  if ((k === "ts" || k === "received_at") && typeof v === "number") return formatDateTime(v);
  return formatValue(v);
}

type Props = { id: string; onClose: () => void; onAddFilter: (f: FieldFilter) => void };

export function LogDetail({ id, onClose, onAddFilter }: Props) {
  const { data, error, isLoading } = useQuery({
    queryKey: ["log", id],
    queryFn: () => apiGet<{ data: LogRow }>(`/api/logs/${encodeURIComponent(id)}`),
    retry: false,
  });
  const row = data?.data;
  const entries: [string, unknown][] = [];
  if (row) {
    for (const [k, v] of Object.entries(row)) {
      if (k === "raw") continue;
      if (k === "extra" && v && typeof v === "object" && !Array.isArray(v)) {
        for (const [ek, ev] of Object.entries(v)) entries.push([`extra.${ek}`, ev]);
      } else entries.push([k, v]);
    }
    entries.sort(([a], [b]) => a.localeCompare(b));
  }
  return (
    <DetailDrawer title="Log ayrıntısı" onClose={onClose}>
      {isLoading && <p className="muted">Yükleniyor…</p>}
      {error && <p className="box-error">{error.message}</p>}
      {row && (
        <>
          <table className="detail-table">
            <tbody>
              {entries.map(([k, v]) => (
                <tr key={k}>
                  <th scope="row">{k}</th>
                  <td>
                    <span>{IP_COLUMNS.has(k) && typeof v === "string" ? <IpLink ip={v} /> : show(k, v)}</span>
                    {filterable.has(k) && v !== null && v !== undefined && String(v) !== "" && (
                      <button
                        type="button"
                        aria-label={`Filtre ekle (=) ${k}`}
                        onClick={() => onAddFilter({ field: k, op: "eq", value: String(v) })}
                      >
                        Filtre ekle (=)
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {typeof row.raw === "string" && row.raw !== "" ? (
            <pre className="detail-raw">{row.raw}</pre>
          ) : (
            <p className="muted">Ham mesaj saklanmıyor</p>
          )}
        </>
      )}
    </DetailDrawer>
  );
}
