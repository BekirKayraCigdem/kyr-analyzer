import { useQuery } from "@tanstack/react-query";
import { ZoomIn, ZoomOut } from "lucide-react";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { apiGet } from "../../api/client";
import type { LogRow } from "../../api/types";
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "../../components/ui/sheet";
import { LoadingState } from "../../components/ui/states";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../../components/ui/tabs";
import { IpLink } from "../ip/IpLink";
import { IP_COLUMNS } from "../ip/cells";
import { formatDateTime, formatValue } from "../../lib/format";
import { FILTER_FIELDS, type FieldFilter } from "../../lib/logQuery";

const filterable = new Set(FILTER_FIELDS.map((f) => f.name));

function show(k: string, v: unknown): string {
  if ((k === "ts" || k === "received_at") && typeof v === "number") return formatDateTime(v);
  return formatValue(v);
}

const iconBtn =
  "grid size-6 shrink-0 place-items-center rounded-[4px] border-0 bg-transparent p-0 text-muted shadow-none hover:bg-surface-2 hover:text-fg focus-visible:outline-2 focus-visible:outline-accent";

type Props = { id: string; onClose: () => void; onAddFilter: (f: FieldFilter) => void };

// Akış paneli (Sheet): Tablo / JSON sekmeleri; her süzülebilir alanda "Filtrele" ve "Hariç tut".
export function LogDetail({ id, onClose, onAddFilter }: Props) {
  const { t, lang } = useT();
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
    <Sheet open onOpenChange={(o) => !o && onClose()}>
      <SheetContent
        className="w-[min(640px,100vw)]"
        onCloseAutoFocus={(e) => {
          // Odak, açan satıra döner (satır tetikleyici değil, tıklanan <tr>).
          const tr = Array.from(document.querySelectorAll<HTMLElement>("[data-row-key]")).find((n) => n.dataset.rowKey === id);
          if (tr) {
            e.preventDefault();
            tr.focus();
          }
        }}
      >
        <SheetTitle>{t("log.detail")}</SheetTitle>
        <SheetDescription className="mono m-0 break-all text-xs text-muted">{id}</SheetDescription>
        {isLoading && <LoadingState rows={5} />}
        {error && (
          <p role="alert" className="m-0 rounded-control border border-danger/40 bg-danger/10 px-3 py-2 text-sm text-danger-text">
            {translateServerMessage(error.message, lang)}
          </p>
        )}
        {row && (
          <Tabs defaultValue="table">
            <TabsList>
              <TabsTrigger value="table">{t("log.tab.table")}</TabsTrigger>
              <TabsTrigger value="json">{t("log.tab.json")}</TabsTrigger>
            </TabsList>
            <TabsContent value="table">
              <div className="overflow-x-auto">
              <table className="w-full border-collapse text-sm">
                <tbody>
                  {entries.map(([k, v]) => (
                    <tr key={k} className="border-b border-border align-top">
                      <th scope="row" className="mono w-[34%] break-all py-1.5 pr-3 text-left text-xs font-medium text-muted">
                        {k}
                      </th>
                      <td className="py-1.5">
                        <div className="flex items-start justify-between gap-2">
                          <span className="mono min-w-0 break-all text-xs">
                            {IP_COLUMNS.has(k) && typeof v === "string" ? <IpLink ip={v} /> : show(k, v)}
                          </span>
                          {filterable.has(k) && v !== null && v !== undefined && String(v) !== "" && (
                            <span className="flex shrink-0 gap-0.5">
                              <button
                                type="button"
                                title={t("log.addFilterFor", { field: k })}
                                aria-label={t("log.addFilterFor", { field: k })}
                                className={iconBtn}
                                onClick={() => onAddFilter({ field: k, op: "eq", value: String(v) })}
                              >
                                <ZoomIn size={14} aria-hidden="true" />
                              </button>
                              <button
                                type="button"
                                title={t("log.excludeFor", { field: k })}
                                aria-label={t("log.excludeFor", { field: k })}
                                className={iconBtn}
                                onClick={() => onAddFilter({ field: k, op: "ne", value: String(v) })}
                              >
                                <ZoomOut size={14} aria-hidden="true" />
                              </button>
                            </span>
                          )}
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
              </div>
              {typeof row.raw === "string" && row.raw !== "" ? (
                <pre className="mono mt-3 max-h-64 overflow-auto whitespace-pre-wrap break-all rounded-control border border-border bg-surface-2 p-3 text-xs">{row.raw}</pre>
              ) : (
                <p className="mt-3 text-sm text-muted">{t("log.noRaw")}</p>
              )}
            </TabsContent>
            <TabsContent value="json">
              <pre className="mono m-0 max-h-[70vh] overflow-auto whitespace-pre-wrap break-all rounded-control border border-border bg-surface-2 p-3 text-xs">
                {JSON.stringify(row, null, 2)}
              </pre>
            </TabsContent>
          </Tabs>
        )}
      </SheetContent>
    </Sheet>
  );
}
