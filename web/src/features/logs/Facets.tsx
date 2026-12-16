import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ChevronRight, ZoomOut } from "lucide-react";
import { apiGet } from "../../api/client";
import type { Envelope, LogRow, TopRow } from "../../api/types";
import { Skeleton } from "../../components/ui/skeleton";
import { useT } from "../../i18n";
import { cn } from "../../lib/cn";
import { formatInt } from "../../lib/format";
import { columnLabel } from "../../lib/logQuery";

// Alan paneli alanları. `top` = /api/stats/top dim'i; yoksa değerler yüklü satırlardan sayılır
// (backend `level` boyutunu desteklemez). devid küresel cihaz süzgecidir: yalnız "dahil".
export const FACET_FIELDS: { field: string; top: boolean; exclude: boolean }[] = [
  { field: "srcip", top: true, exclude: true },
  { field: "dstip", top: true, exclude: true },
  { field: "action", top: true, exclude: true },
  { field: "app", top: true, exclude: true },
  { field: "srccountry", top: true, exclude: true },
  { field: "devid", top: true, exclude: false },
  { field: "subtype", top: true, exclude: true },
  { field: "level", top: false, exclude: true },
];

type Props = {
  params: URLSearchParams;
  rows: LogRow[];
  onInclude: (field: string, value: string) => void;
  onExclude: (field: string, value: string) => void;
};

export function Facets({ params, rows, onInclude, onExclude }: Props) {
  const { t } = useT();
  const [open, setOpen] = useState<Set<string>>(new Set());
  const toggle = (f: string) =>
    setOpen((s) => {
      const n = new Set(s);
      if (!n.delete(f)) n.add(f);
      return n;
    });
  return (
    <ul aria-label={t("facet.title")} className="m-0 flex list-none flex-col p-0">
      {FACET_FIELDS.map((f) => (
        <FacetField
          key={f.field}
          spec={f}
          expanded={open.has(f.field)}
          onToggle={() => toggle(f.field)}
          params={params}
          rows={rows}
          onInclude={onInclude}
          onExclude={onExclude}
        />
      ))}
    </ul>
  );
}

type Item = { key: string; n: number };

function FacetField({
  spec,
  expanded,
  onToggle,
  params,
  rows,
  onInclude,
  onExclude,
}: { spec: (typeof FACET_FIELDS)[number]; expanded: boolean; onToggle: () => void } & Props) {
  const { t } = useT();
  const label = columnLabel(spec.field, t);
  const p = useMemo(() => {
    const q = new URLSearchParams(params);
    for (const k of ["columns", "limit", "cursor"]) q.delete(k);
    q.set("dim", spec.field);
    q.set("metric", "logs");
    q.set("limit", "8");
    return q;
  }, [params, spec.field]);
  const q = useQuery({
    queryKey: ["log-facet", p.toString()],
    queryFn: () => apiGet<Envelope<TopRow[]>>("/api/stats/top", p),
    enabled: expanded && spec.top,
    staleTime: 30_000,
    retry: false,
  });

  const sample = useMemo<Item[]>(() => {
    if (spec.top || !expanded) return [];
    const m = new Map<string, number>();
    for (const r of rows) {
      const v = r[spec.field];
      if (v === undefined || v === null || v === "") continue;
      m.set(String(v), (m.get(String(v)) ?? 0) + 1);
    }
    return [...m].map(([key, n]) => ({ key, n })).sort((a, b) => b.n - a.n).slice(0, 8);
  }, [rows, spec, expanded]);

  const items: Item[] = spec.top
    ? Array.isArray(q.data?.data)
      ? q.data.data.map((r) => ({ key: r.key, n: r.logs }))
      : []
    : sample;
  const max = Math.max(1, ...items.map((i) => i.n));
  const loading = spec.top && q.isLoading;
  const bodyId = `facet-${spec.field}`;

  return (
    <li className="border-b border-border last:border-b-0">
      <button
        type="button"
        aria-expanded={expanded}
        aria-controls={bodyId}
        onClick={onToggle}
        className="flex h-9 w-full items-center gap-1.5 rounded-none border-0 bg-transparent px-3 text-left text-sm font-medium text-fg shadow-none hover:bg-surface-2 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent"
      >
        <ChevronRight size={14} aria-hidden="true" className={cn("shrink-0 text-muted transition-transform", expanded && "rotate-90")} />
        <span className="truncate">{label}</span>
      </button>
      {expanded && (
        <div id={bodyId} className="px-3 pb-2">
          {loading ? (
            <div className="grid gap-1.5" role="status">
              <span className="sr-only">{t("common.loading")}</span>
              {[0, 1, 2].map((i) => (
                <Skeleton key={i} className="h-5 w-full" />
              ))}
            </div>
          ) : spec.top && q.error ? (
            <p role="status" className="m-0 text-xs text-muted">
              {t("facet.error")}{" "}
              <button type="button" onClick={() => void q.refetch()} className="border-0 bg-transparent p-0 text-xs text-accent-text underline shadow-none">
                {t("common.retry")}
              </button>
            </p>
          ) : items.length === 0 ? (
            <p className="m-0 text-xs text-muted">{t("facet.empty")}</p>
          ) : (
            <>
              <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
                {items.map((it) => (
                  <li key={it.key} className="group relative flex items-center gap-1">
                    <button
                      type="button"
                      title={t("facet.hint")}
                      onClick={(e) => (e.altKey && spec.exclude ? onExclude(spec.field, it.key) : onInclude(spec.field, it.key))}
                      className="relative flex h-6 min-w-0 flex-1 items-center justify-between gap-2 overflow-hidden rounded-[4px] border-0 bg-transparent px-1.5 text-left text-xs text-fg shadow-none hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent"
                    >
                      <span aria-hidden="true" className="absolute inset-y-0 left-0 bg-accent/15" style={{ width: `${Math.max(3, (it.n / max) * 100)}%` }} />
                      <span className="mono relative truncate">{it.key}</span>
                      <span className="num relative shrink-0 text-muted">{formatInt(it.n)}</span>
                    </button>
                    {spec.exclude && (
                      <button
                        type="button"
                        aria-label={t("facet.exclude", { field: label, value: it.key })}
                        onClick={() => onExclude(spec.field, it.key)}
                        className="grid size-6 shrink-0 place-items-center rounded-[4px] border-0 bg-transparent p-0 text-muted opacity-0 shadow-none hover:bg-surface-2 hover:text-fg focus-visible:opacity-100 focus-visible:outline-2 focus-visible:outline-accent group-focus-within:opacity-100 group-hover:opacity-100"
                      >
                        <ZoomOut size={13} aria-hidden="true" />
                      </button>
                    )}
                  </li>
                ))}
              </ul>
              {!spec.top && <p className="m-0 mt-1 text-xs text-muted">{t("facet.sample")}</p>}
            </>
          )}
        </div>
      )}
    </li>
  );
}
