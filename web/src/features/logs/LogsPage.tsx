import { useCallback, useMemo, useState } from "react";
import { Download, PanelLeftClose, PanelLeftOpen, RefreshCw, ScrollText, SearchX } from "lucide-react";
import { useT, type Lang } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { useInfiniteQuery } from "@tanstack/react-query";
import { useSearchParams } from "react-router";
import { apiGet, ApiError } from "../../api/client";
import type { LogPage } from "../../api/types";
import { VirtualTable } from "../../components/VirtualTable";
import { filterToApiParams, parseFilter } from "../../lib/filter";
import { columnLabel, logQueryToApiParams, logQueryToSearch, parseLogQuery, type FieldFilter, type LogQueryState } from "../../lib/logQuery";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Card } from "../../components/ui/card";
import { PageHeader } from "../../components/ui/page-header";
import { DataTableCard, TableFooter } from "../../components/ui/data-table";
import { toast } from "../../components/ui/toaster";
import { downloadText } from "../../lib/csv";
import { buildCsv, collectRows, EXPORT_MAX, exportFileName } from "./exportCsv";
import { EmptyState, LoadingState } from "../../components/ui/states";
import { SeverityBadge } from "../../components/SeverityBadge";
import { formatDateTime, formatInt, formatValue } from "../../lib/format";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { renderLogCell, DBIP_COLUMNS } from "../ip/cells";
import { Facets } from "./Facets";
import { Histogram } from "./Histogram";
import { ColumnPicker } from "./ColumnPicker";
import { FilterBar } from "./FilterBar";
import { LogDetail } from "./LogDetail";
import { LogTabs } from "./LogTabs";
import { parseSub, tabById, tabFields } from "./tabs";

const PAGE_SIZES = [50, 100, 200, 500];
const DEFAULT_PAGE_SIZE = 200;
const MONO_COLS = new Set([
  "ts", "received_at", "srcport", "dstport", "trans_port", "proto", "sessionid", "policyid", "logid", "devid",
  "duration", "sentbyte", "rcvdbyte", "sentpkt", "rcvdpkt", "crscore", "src_asn", "dst_asn",
]);
const OK_ACTIONS = new Set(["accept", "allow", "pass", "close", "permit", "start", "tunnel-up", "login"]);
const BAD_ACTIONS = new Set(["deny", "blocked", "block", "dropped", "drop", "reset", "reject", "timeout"]);

// Eylem rozeti; ciddiyet/seviye SeverityBadge; sayısal/zaman sütunları mono. null = varsayılan metin.
function styledCell(col: string, v: unknown, lang: Lang, row: Record<string, unknown>) {
  const base = renderLogCell(col, v, lang);
  if (base !== null) return base;
  if (typeof v === "string" && v !== "") {
    if (col === "action") {
      const l = v.toLowerCase();
      const bad = BAD_ACTIONS.has(l);
      return (
        <Badge variant={OK_ACTIONS.has(l) ? "success" : bad ? "danger" : "neutral"}>
          <span aria-hidden="true" className={`size-1.5 rounded-full ${OK_ACTIONS.has(l) ? "bg-success" : bad ? "bg-danger" : "bg-muted"}`} />
          {v}
        </Badge>
      );
    }
    if (col === "severity" || col === "level") return <span title={v}><SeverityBadge level={v} /></span>;
    // Mesaj metni sonuca göre renklenir (engellenen kırmızı, izin verilen yeşil).
    if (col === "msg" || col === "raw_head") {
      const a = typeof row.action === "string" ? row.action.toLowerCase() : "";
      const tone = BAD_ACTIONS.has(a) ? "text-danger-text" : OK_ACTIONS.has(a) ? "text-success-text" : "";
      if (tone) return <span className={tone}>{v}</span>;
    }
  }
  if (MONO_COLS.has(col) && v !== null && v !== undefined && v !== "") {
    return <span className="mono">{(col === "ts" || col === "received_at") && typeof v === "number" ? formatDateTime(v) : formatValue(v)}</span>;
  }
  return null;
}

const rowKey = (r: Record<string, unknown>) => String(r.id);

export function LogsPage() {
  const { t, lang } = useT();
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE);
  const [search, setSearch] = useSearchParams();
  const state = useMemo(() => parseLogQuery(search), [search]);
  const [selected, setSelected] = useState<string | null>(null);

  const update = useCallback(
    (fn: (s: LogQueryState) => LogQueryState) =>
      setSearch((prev) => logQueryToSearch(fn(parseLogQuery(prev)), prev)),
    [setSearch],
  );
  const addFilter = useCallback(
    (f: FieldFilter) =>
      update((s) =>
        s.filters.some((x) => x.field === f.field && x.op === f.op && x.value === f.value)
          ? s
          : { ...s, filters: [...s.filters, f] },
      ),
    [update],
  );

  // Zaman penceresi dondurulur: yalnız URL (aralık, cihaz, filtre, arama, sütun) değişince
  // ya da "Yenile" ile yeniden hesaplanır; küresel 60 sn çıpasını izlemez.
  const [refreshTick, setRefreshTick] = useState(0);
  // ip= yalnız IP kartının durumudur; kartı açıp kapatmak listeyi yeniden yüklememeli.
  const searchKey = useMemo(() => {
    const p = new URLSearchParams(search);
    p.delete("ip");
    return p.toString();
  }, [search]);
  const now = useMemo(() => Date.now(), [searchKey, refreshTick]); // eslint-disable-line react-hooks/exhaustive-deps
  const tab = tabById(search.get("tab"));
  const sub = parseSub(search.get("sub"));
  const params = useMemo(() => {
    const p = logQueryToApiParams(state, filterToApiParams(parseFilter(new URLSearchParams(searchKey), now)));
    p.delete("type");
    for (const t of tab.types) p.append("type", t);
    for (const f of tabFields(tab, sub)) p.append("f", `${f.field}${f.op === "ne" ? "!" : ""}:${f.value}`);
    if (tab.id !== "all" && state.cols.length === 0) p.set("columns", tab.columns.join(","));
    return p;
  }, [state, searchKey, now, tab, sub]);
  const key = `${params.toString()}|${pageSize}`;
  const { setCustomRange, setDevids } = useGlobalFilter();
  const [facetsOpen, setFacetsOpen] = useState(true);
  const facetInclude = useCallback(
    (field: string, value: string) => (field === "devid" ? setDevids([value]) : addFilter({ field, op: "eq", value })),
    [addFilter, setDevids],
  );
  const facetExclude = useCallback((field: string, value: string) => addFilter({ field, op: "ne", value }), [addFilter]);
  const query = useInfiniteQuery({
    queryKey: ["logs", key],
    initialPageParam: "",
    queryFn: ({ pageParam }) => {
      const p = new URLSearchParams(params);
      p.set("limit", String(pageSize));
      if (pageParam) p.set("cursor", pageParam);
      return apiGet<{ data: LogPage }>("/api/logs", p).then((r) => r.data);
    },
    getNextPageParam: (last) => (last.next ? last.next : undefined),
    retry: (n, e) => !(e instanceof ApiError && e.status < 500) && n < 1,
  });

  const rows = useMemo(() => query.data?.pages.flatMap((p) => p.rows) ?? [], [query.data]);
  const { hasNextPage, isFetching, fetchNextPage } = query;
  const onEnd = useCallback(() => {
    if (hasNextPage && !isFetching) void fetchNextPage();
  }, [hasNextPage, isFetching, fetchNextPage]);

  const [exporting, setExporting] = useState(false);

  const error = query.error ? translateServerMessage(query.error.message, lang) : null;
  const hasRows = rows.length > 0;
  const columns = state.cols.length > 0 ? state.cols : tab.columns;

  // Dışa aktarma: geçerli süzgeçle, en çok EXPORT_MAX satır, ilerleme bildirimiyle (arka uçta CSV uç noktası yok).
  const runExport = async () => {
    if (exporting) return;
    setExporting(true);
    const id = toast.loading(t("log.export.progress", { n: "0", max: formatInt(EXPORT_MAX) }));
    try {
      const res = await collectRows(params, columns, {
        onProgress: (n) => toast.loading(t("log.export.progress", { n: formatInt(n), max: formatInt(EXPORT_MAX) }), { id }),
      });
      if (res.rows.length === 0) {
        toast.info(t("log.export.none"), { id });
        return;
      }
      downloadText(exportFileName(), buildCsv(columns, res.rows));
      const msg = res.capped
        ? t("log.export.capped", { n: formatInt(res.rows.length), max: formatInt(EXPORT_MAX) })
        : t("log.export.done", { n: formatInt(res.rows.length) });
      toast.success(msg, { id });
    } catch {
      toast.error(t("log.export.failed"), { id });
    } finally {
      setExporting(false);
    }
  };

  return (
    <section className="page logs flex min-w-0 flex-col gap-4">
      <PageHeader
        icon={ScrollText}
        title={t("log.title")}
        summary={hasRows ? t(hasNextPage ? "log.summaryMore" : "log.summary", { n: formatInt(rows.length) }) : undefined}
      />
      <LogTabs
        active={tab.id}
        sub={sub}
        onTab={(id) =>
          setSearch((prev) => {
            const p = new URLSearchParams(prev);
            p.delete("cols");
            p.delete("sub");
            if (id === "all") p.delete("tab");
            else p.set("tab", id);
            return p;
          })
        }
        onSub={(s) =>
          setSearch((prev) => {
            const p = new URLSearchParams(prev);
            if (s === "all") p.delete("sub");
            else p.set("sub", s);
            return p;
          })
        }
      />
      <FilterBar
        filters={state.filters}
        q={state.q}
        error={hasRows ? null : error}
        onAdd={addFilter}
        onRemove={(i) => update((s) => ({ ...s, filters: s.filters.filter((_, j) => j !== i) }))}
        onSearch={(q) => update((s) => ({ ...s, q }))}
        actions={
          <>
            <Button
              variant="outline"
              size="sm"
              aria-expanded={facetsOpen}
              aria-label={t("facet.toggle")}
              title={t("facet.toggle")}
              onClick={() => setFacetsOpen((o) => !o)}
            >
              {facetsOpen ? <PanelLeftClose size={14} aria-hidden="true" /> : <PanelLeftOpen size={14} aria-hidden="true" />}
              {t("facet.title")}
            </Button>
            <ColumnPicker cols={state.cols} defaultCols={tab.columns} onChange={(cols) => update((s) => ({ ...s, cols }))} />
            <Button variant="outline" size="sm" onClick={() => setRefreshTick((n) => n + 1)}>
              <RefreshCw size={14} aria-hidden="true" />
              {t("common.refresh")}
            </Button>
            <Button variant="outline" size="sm" disabled={exporting || !hasRows} onClick={() => void runExport()}>
              <Download size={14} aria-hidden="true" />
              {t("log.export")}
            </Button>
          </>
        }
      />
      <Histogram params={params} onBrush={setCustomRange} />
      <div className="flex min-w-0 flex-col gap-3 lg:flex-row lg:items-start">
        {facetsOpen && (
          <Card className="max-h-72 w-full shrink-0 overflow-y-auto lg:max-h-[calc(100vh-14rem)] lg:w-[260px]">
            <Facets params={params} rows={rows} onInclude={facetInclude} onExclude={facetExclude} />
          </Card>
        )}
        <div className="flex min-w-0 flex-1 flex-col gap-2">
          {query.isLoading ? (
            <Card>
              <LoadingState rows={8} />
            </Card>
          ) : !hasRows ? (
            !error && (
              <Card>
                <EmptyState
                  icon={<SearchX size={24} />}
                  title={t(tab.emptyKey ?? "log.empty")}
                  body={t("log.emptyHint")}
                  action={
                    state.filters.length > 0 || state.q !== "" ? (
                      <Button variant="outline" size="sm" onClick={() => update((s) => ({ ...s, filters: [], q: "" }))}>
                        {t("log.clearFilters")}
                      </Button>
                    ) : undefined
                  }
                />
              </Card>
            )
          ) : (
            <DataTableCard>
              <div className="h-[calc(100vh-26rem)] min-h-[360px]">
                <VirtualTable
                  columns={columns}
                  labelOf={(c) => columnLabel(c, t)}
                  renderCell={(c, v, row) => styledCell(c, v, lang, row)}
                  rows={rows}
                  rowKey={rowKey}
                  onRowClick={(r) => setSelected(rowKey(r))}
                  onEndReached={onEnd}
                  loading={isFetching}
                  resetKey={key}
                />
              </div>
              <TableFooter
                text={t(hasNextPage ? "log.shownMore" : "log.shown", { n: formatInt(rows.length) })}
                pageSize={pageSize}
                sizes={PAGE_SIZES}
                onPageSize={setPageSize}
              >
                {hasNextPage && (
                  <Button variant="outline" size="sm" disabled={isFetching} onClick={() => void fetchNextPage()}>
                    {t("log.loadMore")}
                  </Button>
                )}
              </TableFooter>
            </DataTableCard>
          )}
          {hasRows && columns.some((c) => DBIP_COLUMNS.has(c)) && (
            <p className="m-0 text-xs text-muted">
              <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">
                {t("log.dbipCredit")}
              </a>
            </p>
          )}
          {hasRows && error && (
            <p role="alert" className="m-0 flex items-center gap-2 rounded-control border border-danger/40 bg-danger/10 px-3 py-2 text-sm text-danger-text">
              {error}
              <Button variant="outline" size="sm" onClick={() => void fetchNextPage()}>
                {t("common.retry")}
              </Button>
            </p>
          )}
        </div>
      </div>
      {selected && (
        <LogDetail
          id={selected}
          onClose={() => setSelected(null)}
          onAddFilter={(f) => {
            addFilter(f);
            setSelected(null);
          }}
        />
      )}
    </section>
  );
}
