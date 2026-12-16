import { useEffect, useRef, type ReactNode } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import type { LogRow } from "../api/types";
import { formatDateTime, formatValue } from "../lib/format";

export const ROW_HEIGHT = 44;
const END_THRESHOLD = 20;
// Dar kartta (@lg altı, 512 px) kalan öncelikli sütunlar; diğerleri gizlenir, ilk sütun yapışkandır.
const KEEP_NARROW = new Set(["ts", "received_at", "devname", "devid", "action", "srcip", "dstip", "msg", "source_ip", "raw_head"]);
const cellVis = (c: string) => (KEEP_NARROW.has(c) ? "" : "hidden @lg:table-cell");

type Props = {
  columns: string[];
  labelOf?: (c: string) => string;
  renderCell?: (col: string, value: unknown, row: LogRow) => ReactNode;
  rows: LogRow[];
  rowKey: (row: LogRow) => string;
  onRowClick: (row: LogRow) => void;
  onEndReached?: () => void;
  loading?: boolean;
  // Değişince sona-ulaşma koruması ve kaydırma konumu sıfırlanır (ör. sorgu dizgesi).
  resetKey?: string;
};

function cell(col: string, v: unknown): string {
  if ((col === "ts" || col === "received_at") && typeof v === "number") return formatDateTime(v);
  return formatValue(v);
}

export function VirtualTable({ columns, labelOf, renderCell, rows, rowKey, onRowClick, onEndReached, loading, resetKey }: Props) {
  const scroller = useRef<HTMLDivElement>(null);
  const v = useVirtualizer({
    count: rows.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => ROW_HEIGHT,
    overscan: 10,
    initialRect: { width: 1000, height: 600 },
  });
  const items = v.getVirtualItems();
  // Görünen son satır (overscan hariç).
  const last = v.range?.endIndex ?? -1;

  // Liste (sorgu) değişince başa dön.
  const listId = `${resetKey ?? ""}|${rows.length > 0 ? rowKey(rows[0]) : ""}`;
  const prevList = useRef(listId);
  useEffect(() => {
    if (prevList.current === listId) return;
    prevList.current = listId;
    scroller.current?.scrollTo?.({ top: 0 });
  }, [listId]);

  // Aynı liste ve uzunluk için en fazla bir kez tetiklenir.
  const firedFor = useRef("");
  useEffect(() => {
    if (!onEndReached || loading || rows.length === 0 || last < rows.length - END_THRESHOLD) return;
    const id = `${listId}|${rows.length}`;
    if (firedFor.current === id) return;
    firedFor.current = id;
    onEndReached();
  }, [last, rows.length, listId, loading, onEndReached]);

  const top = items.length > 0 ? items[0].start : 0;
  const bottom = items.length > 0 ? v.getTotalSize() - items[items.length - 1].end : 0;

  return (
    <div ref={scroller} className="vtable-scroll @container h-full min-h-0 overflow-x-auto overflow-y-auto bg-surface">
      <table className="vtable w-full border-collapse text-sm">
        <thead>
          <tr>
            {columns.map((c, i) => (
              <th
                key={c}
                className={`sticky top-0 ${i === 0 ? "left-0 z-[2]" : "z-[1]"} h-10 whitespace-nowrap border-b border-border bg-surface-2 px-3 text-left text-[0.6875rem] font-semibold uppercase tracking-wider text-muted ${i === 0 ? "" : cellVis(c)}`}
              >
                {labelOf ? labelOf(c) : c}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {top > 0 && (
            <tr aria-hidden>
              <td colSpan={columns.length} style={{ height: top, padding: 0 }} />
            </tr>
          )}
          {items.map((it) => {
            const row = rows[it.index];
            return (
              <tr
                key={rowKey(row)}
                data-row
                data-row-key={rowKey(row)}
                tabIndex={0}
                className="cursor-pointer border-b border-border/60 transition-colors hover:bg-accent-soft focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent"
                style={{ height: ROW_HEIGHT }}
                onClick={() => onRowClick(row)}
                onKeyDown={(e) => {
                  if (e.target === e.currentTarget && (e.key === "Enter" || e.key === " ")) {
                    e.preventDefault();
                    onRowClick(row);
                  }
                }}
              >
                {columns.map((c, i) => (
                  <td key={c} className={`max-w-[360px] overflow-hidden text-ellipsis whitespace-nowrap px-3 ${i === 0 ? "sticky left-0 z-[1] bg-surface" : cellVis(c)}`}>{renderCell?.(c, row[c], row) ?? cell(c, row[c])}</td>
                ))}
              </tr>
            );
          })}
          {bottom > 0 && (
            <tr aria-hidden>
              <td colSpan={columns.length} style={{ height: bottom, padding: 0 }} />
            </tr>
          )}
        </tbody>
      </table>
    </div>
  );
}
