import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { BellPlus, Download, FileText, PanelLeftClose, PanelLeftOpen, RefreshCw, ScrollText, SearchX } from "lucide-react";
import { useT, type Lang } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useNavigate, useSearchParams } from "react-router";
import { apiGet, ApiError } from "../../api/client";
import type { LogCount, LogPage } from "../../api/types";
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
import { EmptyState, ErrorState, LoadingState } from "../../components/ui/states";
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
import { SavedSearches } from "./SavedSearches";
import { SearchAlertDialog } from "./SearchAlertDialog";
import { useMe } from "../../app/useMe";
import { parseSub, tabById, tabFields } from "./tabs";
import { freshCount, LIVE_STEPS, useLive } from "./useLive";
import { NativeSelect } from "../../components/ui/native-select";

const SLOW_EVERY = 60_000; // canlı izlemede sayım, grafik ve alan değerleri en çok bu sıklıkta yenilenir
const PAGE_SIZES = [25, 50, 100];
const DEFAULT_PAGE_SIZE = 50;

// URL'deki ps yalnız izin verilen boyutlardan biriyse geçerlidir; aksi halde varsayılan.
function parsePageSize(raw: string | null): number {
  const n = Number(raw);
  if (String(n) !== raw) return DEFAULT_PAGE_SIZE;
  return PAGE_SIZES.includes(n) ? n : DEFAULT_PAGE_SIZE;
}
const MONO_COLS = new Set([
  "ts", "received_at", "srcport", "dstport", "trans_port", "proto", "sessionid", "policyid", "logid", "devid",
  "duration", "sentbyte", "rcvdbyte", "sentpkt", "rcvdpkt", "crscore", "src_asn", "dst_asn",
]);
const OK_ACTIONS = new Set(["accept", "allow", "pass", "close", "permit", "start", "tunnel-up", "login"]);
const BAD_ACTIONS = new Set(["deny", "blocked", "block", "dropped", "drop", "reset", "reject", "timeout"]);

// Eylem rozeti; ciddiyet/seviye SeverityBadge; sayısal/zaman sütunları mono. null = varsayılan metin.
function styledCell(col: string, v: unknown, lang: Lang, row: Record<string, unknown>) {
  if ((col === "srcport" || col === "dstport" || col === "trans_port") && (v === 0 || v === "0")) return <span className="text-muted">–</span>; // ICMP ve olay kayıtlarında port yoktur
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
  const [search, setSearch] = useSearchParams();
  const navigate = useNavigate();
  const pageSize = parsePageSize(search.get("ps"));
  const setPageSize = useCallback(
    (n: number) =>
      setSearch((prev) => {
        const p = new URLSearchParams(prev);
        if (n === DEFAULT_PAGE_SIZE) p.delete("ps");
        else p.set("ps", String(n));
        return p;
      }),
    [setSearch],
  );
  const state = useMemo(() => parseLogQuery(search), [search]);
  const [selected, setSelected] = useState<string | null>(null);
  const { isAdmin } = useMe();
  const [alertOpen, setAlertOpen] = useState(false);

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
    p.delete("ps");
    return p.toString();
  }, [search]);
  const now = useMemo(() => Date.now(), [searchKey, refreshTick]); // eslint-disable-line react-hooks/exhaustive-deps
  // Canlı izlemede yalnız liste yenilenir; ağır sorgular (sayım, grafik, alanlar) `now`ı izler.
  const [live, setLive] = useState(0);
  const [liveNow, setLiveNow] = useState(0);
  const rowsNow = live ? Math.max(now, liveNow) : now;
  const tab = tabById(search.get("tab"));
  const sub = parseSub(search.get("sub"));
  const build = (at: number) => {
    const p = logQueryToApiParams(state, filterToApiParams(parseFilter(new URLSearchParams(searchKey), at)));
    p.delete("type");
    for (const t of tab.types) p.append("type", t);
    for (const f of tabFields(tab, sub)) p.append("f", `${f.field}${f.op === "ne" ? "!" : ""}:${f.value}`);
    if (tab.id !== "all" && state.cols.length === 0) p.set("columns", tab.columns.join(","));
    return p;
  };
  const params = useMemo(() => build(now), [state, searchKey, now, tab, sub]); // eslint-disable-line react-hooks/exhaustive-deps
  const rowParams = useMemo(() => (rowsNow === now ? params : build(rowsNow)), [params, rowsNow]); // eslint-disable-line react-hooks/exhaustive-deps
  const key = `${rowParams.toString()}|${pageSize}`;
  // Zaman dışında aynı süzgeç: canlı yenilemede önceki satırlar yenisi gelene dek kalır.
  const sameKey = `${searchKey}|${pageSize}`;
  const { filter, setCustomRange, setDevids } = useGlobalFilter();
  const [facetsOpen, setFacetsOpen] = useState(true);
  const facetInclude = useCallback(
    (field: string, value: string) => (field === "devid" ? setDevids([value]) : addFilter({ field, op: "eq", value })),
    [addFilter, setDevids],
  );
  const facetExclude = useCallback((field: string, value: string) => addFilter({ field, op: "ne", value }), [addFilter]);
  // İmleç yığını: stack[i], (i+1). sayfanın imlecidir (ilki boş). Süzgeç/sayfa boyutu değişince (key) 1. sayfaya döner.
  const [pg, setPg] = useState<{ key: string; stack: string[] }>({ key: "", stack: [""] });
  const stack = pg.key === key ? pg.stack : [""];
  const cursor = stack[stack.length - 1];
  const page = stack.length;
  const query = useQuery({
    queryKey: ["logs", key, cursor, sameKey],
    queryFn: () => {
      const p = new URLSearchParams(rowParams);
      p.set("limit", String(pageSize));
      if (cursor) p.set("cursor", cursor);
      return apiGet<{ data: LogPage }>("/api/logs", p).then((r) => r.data);
    },
    // Sayfa değişirken önceki sayfa görünür kalır; süzgeç değişince eski sonuç gösterilmez.
    placeholderData: (prev, prevQuery) => (prevQuery?.queryKey[1] === key || (live && prevQuery?.queryKey[3] === sameKey) ? keepPreviousData(prev) : undefined),
    gcTime: live ? 30_000 : undefined,
    retry: (n, e) => !(e instanceof ApiError && e.status < 500) && n < 1,
  });

  const rows = useMemo(() => query.data?.rows ?? [], [query.data]);
  const fixedRange = filter.range === undefined; // başı sonu belli aralıkta yeni kayıt olmaz
  const tableBox = useRef<HTMLDivElement>(null);
  const waiting = useLive(fixedRange ? 0 : live, {
    busy: () => query.isFetching,
    paused: () => page > 1 || selected !== null || (tableBox.current?.querySelector(".vtable-scroll")?.scrollTop ?? 0) > 0,
    onTick: () => {
      const at = Date.now();
      if (at - now >= SLOW_EVERY) setRefreshTick((n) => n + 1);
      else setLiveNow(at);
    },
  });
  const seen = useRef<{ key: string; ids: string[] }>({ key: "", ids: [] });
  const [fresh, setFresh] = useState<{ n: number; more: boolean; at: number } | null>(null);
  useEffect(() => {
    if (query.isPlaceholderData || !query.data || page > 1) return;
    const ids = query.data.rows.map(rowKey);
    const p = seen.current;
    seen.current = { key: sameKey, ids };
    setFresh(live && p.key === sameKey ? { ...freshCount(p.ids, ids), at: query.dataUpdatedAt } : null);
  }, [query.data, query.dataUpdatedAt, query.isPlaceholderData, sameKey, page]); // eslint-disable-line react-hooks/exhaustive-deps
  const next = query.data?.next ?? "";
  const { isPlaceholderData } = query;
  const rangeFrom = (page - 1) * pageSize + 1;
  const hasNext = next !== "" && !isPlaceholderData;
  const goNext = () => setPg({ key, stack: [...stack, next] });
  const goPrev = () => setPg({ key, stack: stack.slice(0, -1) });

  // Toplam, sayfa sorgusuyla aynı süzgeçle /api/logs/count'tan gelir; zaman aşımında null döner (toplam gizlenir).
  const countQuery = useQuery({
    queryKey: ["logs-count", params.toString()],
    queryFn: () => apiGet<{ data: LogCount }>("/api/logs/count", params).then((r) => r.data),
    staleTime: 30_000,
    retry: false,
  });
  const countTotal = countQuery.data?.total;
  // Sayım görünen aralığın gerisinde kalmışsa toplam göstermek yanıltır.
  const total =
    typeof countTotal === "number" && rows.length > 0 && countTotal >= rangeFrom + rows.length - 1 ? countTotal : undefined;

  const [exporting, setExporting] = useState(false);
  const exportCtl = useRef<AbortController | null>(null);
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      exportCtl.current?.abort();
    };
  }, []);

  const error = query.error ? translateServerMessage(query.error.message, lang) : null;
  const hasRows = rows.length > 0;
  // 400: süzgeç doğrulama iletisi (filtre çubuğunda); diğer hatalar tabloda "Tekrar dene" ile gösterilir.
  const validation = query.error instanceof ApiError && query.error.status === 400;
  const columns = state.cols.length > 0 ? state.cols : tab.columns;

  // Dışa aktarma: geçerli süzgeçle, en çok EXPORT_MAX satır, ilerleme bildirimiyle (arka uçta CSV uç noktası yok).
  const runExport = async () => {
    if (exporting) return;
    setExporting(true);
    const ctl = new AbortController();
    exportCtl.current = ctl;
    const cancel = { label: t("common.cancel"), onClick: () => ctl.abort() };
    const id = toast.loading(t("log.export.progress", { n: "0", max: formatInt(EXPORT_MAX) }), { action: cancel });
    try {
      const res = await collectRows(params, columns, {
        signal: ctl.signal,
        onProgress: (n) => toast.loading(t("log.export.progress", { n: formatInt(n), max: formatInt(EXPORT_MAX) }), { id, action: cancel }),
      });
      if (ctl.signal.aborted) throw new DOMException("aborted", "AbortError");
      if (res.rows.length === 0) {
        toast.info(t("log.export.none"), { id });
        return;
      }
      downloadText(exportFileName(), buildCsv(columns, res.rows));
      const msg = res.capped
        ? t("log.export.capped", { n: formatInt(res.rows.length), max: formatInt(EXPORT_MAX) })
        : t("log.export.done", { n: formatInt(res.rows.length) });
      toast.success(msg, { id });
    } catch (e) {
      if (ctl.signal.aborted || (e instanceof DOMException && e.name === "AbortError")) {
        // Sayfadan ayrılınca bildirim sessizce kapanır; kullanıcı iptal ettiyse bilgi verilir.
        if (mounted.current) toast.info(t("log.export.cancelled"), { id });
        else toast.dismiss(id);
      } else {
        toast.error(t("log.export.failed"), { id });
      }
    } finally {
      if (exportCtl.current === ctl) exportCtl.current = null;
      if (mounted.current) setExporting(false);
    }
  };

  return (
    <section className="page logs flex min-w-0 flex-col gap-4">
      <PageHeader
        icon={ScrollText}
        title={t("log.title")}
        summary={total !== undefined ? t("log.summary", { n: formatInt(total) }) : undefined}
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
        error={hasRows || !validation ? null : error}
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
            <SavedSearches search={search} defaultName={state.q} onApply={(q) => setSearch(new URLSearchParams(q))} />
            {isAdmin && (
              <Button variant="outline" size="sm" onClick={() => setAlertOpen(true)}>
                <BellPlus size={14} aria-hidden="true" />
                {t("sa.create")}
              </Button>
            )}
            <ColumnPicker cols={state.cols} defaultCols={tab.columns} onChange={(cols) => update((s) => ({ ...s, cols }))} />
            <Button variant="outline" size="sm" onClick={() => setRefreshTick((n) => n + 1)}>
              <RefreshCw size={14} aria-hidden="true" />
              {t("common.refresh")}
            </Button>
            <div className="w-36 shrink-0">
              <NativeSelect aria-label={t("live.label")} title={t(fixedRange ? "live.fixed" : "live.title")} disabled={fixedRange} value={fixedRange ? 0 : live} onChange={(e) => setLive(Number(e.target.value))} className="h-8 text-sm">
                <option value={0}>{t("live.off")}</option>
                {LIVE_STEPS.map((n) => <option key={n} value={n}>{t("live.every", { n })}</option>)}
              </NativeSelect>
            </div>
            <Button variant="outline" size="sm" disabled={exporting || !hasRows} onClick={() => void runExport()}>
              <Download size={14} aria-hidden="true" />
              {t("log.export")}
            </Button>
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                const p = new URLSearchParams(searchKey);
                p.delete("cols");
                navigate({ pathname: "/reports", search: p.toString() });
              }}
            >
              <FileText size={14} aria-hidden="true" />
              {t("log.report")}
            </Button>
          </>
        }
      />
      {live > 0 && !fixedRange && (
        <p data-testid="live-status" className="m-0 flex items-center gap-2 text-sm text-muted">
          <span aria-hidden="true" className={`size-2 rounded-full ${waiting ? "bg-muted" : "animate-pulse bg-success motion-reduce:animate-none"}`} />
          {waiting ? t("live.waiting") : fresh ? t("live.status", { time: formatDateTime(fresh.at).slice(-8), n: `${formatInt(fresh.n)}${fresh.more ? "+" : ""}` }) : t("live.started", { n: live })}
        </p>
      )}
      <Histogram params={params} onBrush={setCustomRange} />
      <div className="flex min-w-0 flex-col gap-3 lg:flex-row lg:items-start">
        {facetsOpen && (
          <Card className="max-h-72 w-full shrink-0 overflow-y-auto lg:max-h-[calc(100vh-14rem)] lg:w-[260px]">
            <Facets params={params} rows={rows} onInclude={facetInclude} onExclude={facetExclude} />
          </Card>
        )}
        <div className="flex min-w-0 flex-1 flex-col gap-2">
          <div role="tabpanel" id="logs-panel" aria-labelledby={`stat-${tab.id}`} className="flex min-w-0 flex-col gap-2">
            {query.isLoading ? (
              <Card>
                <LoadingState rows={8} />
              </Card>
            ) : !hasRows ? (
              error && !validation ? (
                <Card>
                  <ErrorState message={error} onRetry={() => void query.refetch()} />
                  {page > 1 && (
                    <div className="flex justify-center pb-4">
                      <Button variant="outline" size="sm" onClick={goPrev}>
                        {t("table.prev")}
                      </Button>
                    </div>
                  )}
                </Card>
              ) : (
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
              )
            ) : (
              <DataTableCard>
                <div ref={tableBox} className="h-[calc(100vh-26rem)] min-h-[360px]">
                  <VirtualTable
                    columns={columns}
                    labelOf={(c) => columnLabel(c, t)}
                    renderCell={(c, v, row) => styledCell(c, v, lang, row)}
                    rows={rows}
                    rowKey={rowKey}
                    onRowClick={(r) => setSelected(rowKey(r))}
                    resetKey={key}
                  />
                </div>
                <TableFooter
                  text={
                    total !== undefined
                      ? t("log.range", { from: formatInt(rangeFrom), to: formatInt(rangeFrom + rows.length - 1), total: formatInt(total) })
                      : t("log.rangeOpen", { from: formatInt(rangeFrom), to: formatInt(rangeFrom + rows.length - 1) })
                  }
                  pager={{ page, hasPrev: page > 1 && !isPlaceholderData, hasNext, onPrev: goPrev, onNext: goNext, nextBusy: isPlaceholderData }}
                  pageSize={pageSize}
                  sizes={PAGE_SIZES}
                  onPageSize={setPageSize}
                />
              </DataTableCard>
            )}
            {hasRows && error && (
              <p role="alert" className="m-0 flex items-center gap-2 rounded-control border border-danger/40 bg-danger/10 px-3 py-2 text-sm text-danger-text">
                {error}
                <Button variant="outline" size="sm" onClick={() => void query.refetch()}>
                  {t("common.retry")}
                </Button>
              </p>
            )}
          </div>
          {hasRows && columns.some((c) => DBIP_COLUMNS.has(c)) && (
            <p className="m-0 text-xs text-muted">
              <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">
                {t("log.dbipCredit")}
              </a>
            </p>
          )}
        </div>
      </div>
      {isAdmin && <SearchAlertDialog open={alertOpen} onOpenChange={setAlertOpen} params={params} defaultName={state.q} />}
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
