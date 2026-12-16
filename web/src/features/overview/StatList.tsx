import { cn } from "../../lib/cn";

// Ad / değer çiftleri: <dt> ve <dd> kardeş öğelerdir. danger=true değeri kırmızı gösterir.
export function StatList({ rows }: { rows: [string, string | number, boolean?][] }) {
  return (
    <dl className="stat-list m-0 grid grid-cols-[repeat(auto-fit,minmax(110px,1fr))] gap-x-4 gap-y-3">
      {rows.map(([k, v, danger]) => (
        <div key={k} className="stat-pair grid content-start gap-0.5">
          <dt className="text-xs text-muted">{k}</dt>
          <dd className={cn("num m-0 text-sm font-semibold", danger && "danger text-danger-text")}>{v}</dd>
        </div>
      ))}
    </dl>
  );
}
