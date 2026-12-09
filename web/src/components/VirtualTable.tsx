import { useEffect, useRef } from "react";
import { useVirtualizer } from "@tanstack/react-virtual";
import type { LogRow } from "../api/types";
import { formatDateTime } from "../lib/format";

export const ROW_HEIGHT = 32;
const END_THRESHOLD = 20;

type Props = {
  columns: string[];
  rows: LogRow[];
  rowKey: (row: LogRow) => string;
  onRowClick: (row: LogRow) => void;
  onEndReached: () => void;
  loading?: boolean;
};

function cell(col: string, v: unknown): string {
  if (v === null || v === undefined) return "";
  if (col === "ts" && typeof v === "number") return formatDateTime(v);
  return String(v);
}

export function VirtualTable({ columns, rows, rowKey, onRowClick, onEndReached, loading }: Props) {
  const scroller = useRef<HTMLDivElement>(null);
  const v = useVirtualizer({
    count: rows.length,
    getScrollElement: () => scroller.current,
    estimateSize: () => ROW_HEIGHT,
    overscan: 10,
    initialRect: { width: 1000, height: 600 },
  });
  const items = v.getVirtualItems();
  const last = items.length > 0 ? items[items.length - 1].index : -1;

  // Her satır sayısı için en fazla bir kez tetiklenir.
  const firedFor = useRef(-1);
  useEffect(() => {
    if (loading || rows.length === 0 || last < rows.length - END_THRESHOLD) return;
    if (firedFor.current === rows.length) return;
    firedFor.current = rows.length;
    onEndReached();
  }, [last, rows.length, loading, onEndReached]);

  const top = items.length > 0 ? items[0].start : 0;
  const bottom = items.length > 0 ? v.getTotalSize() - items[items.length - 1].end : 0;

  return (
    <div ref={scroller} className="vtable-scroll">
      <table className="vtable">
        <thead>
          <tr>
            {columns.map((c) => (
              <th key={c}>{c}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {top > 0 && <tr aria-hidden style={{ height: top }} />}
          {items.map((it) => {
            const row = rows[it.index];
            return (
              <tr key={rowKey(row)} data-row style={{ height: ROW_HEIGHT }} onClick={() => onRowClick(row)}>
                {columns.map((c) => (
                  <td key={c}>{cell(c, row[c])}</td>
                ))}
              </tr>
            );
          })}
          {bottom > 0 && <tr aria-hidden style={{ height: bottom }} />}
        </tbody>
      </table>
    </div>
  );
}
