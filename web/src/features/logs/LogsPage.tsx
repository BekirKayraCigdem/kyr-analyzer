import { useCallback, useMemo, useState } from "react";
import { PanelLeftClose, PanelLeftOpen, RefreshCw, ScrollText, SearchX } from "lucide-react";
import { useT, type Lang } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { PageTitle } from "../../components/PageTitle";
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

const LIMIT = "200";
const MONO_COLS = new Set([
  "ts", "received_at", "srcport", "dstport", "trans_port", "proto", "sessionid", "policyid", "logid", "devid",
  "duration", "sentbyte", "rcvdbyte", "sentpkt", "rcvdpkt", "crscore", "src_asn", "dst_asn",
]);
const OK_ACTIONS = new Set(["accept", "allow", "pass", "close", "permit", "start", "tunnel-up", "login"]);
const BAD_ACTIONS = new Set(["deny", "blocked", "block", "dropped", "drop", "reset", "reject", "timeout"]);

// Eylem rozeti; ciddiyet/seviye SeverityBadge; sayısal/zaman sütunları mono. null = varsayılan metin.
function styledCell(col: string, v: unknown, lang: Lang) {
  const base = renderLogCell(col, v, lang);
  if (base !== null) return base;
  if (typeof v === "string" && v !== "") {
    if (col === "action") {
      const l = v.toLowerCase();
      return <Badge variant={OK_ACTIONS.has(l) ? "success" : BAD_ACTIONS.has(l) ? "danger" : "neutral"}>{v}</Badge>;
    }
    if (col === "severity" || col === "level") return <span title={v}><SeverityBadge level={v} /></span>;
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
  const key = params.toString();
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
      p.set("limit", LIMIT);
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

  const error = query.error ? translateServerMessage(query.error.message, lang) : null;
  const hasRows = rows.length > 0;
  const columns = state.cols.length > 0 ? state.cols : tab.columns;

  return (
    <section className="page logs flex min-w-0 flex-col gap-3">
      <PageTitle icon={ScrollText}>{t("log.title")}</PageTitle>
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
      />
      <Histogram params={params} onBrush={setCustomRange} />
      <div className="flex min-w-0 flex-col gap-3 lg:flex-row lg:items-start">
        {facetsOpen && (
          <Card className="max-h-72 w-full shrink-0 overflow-y-auto lg:max-h-[calc(100vh-14rem)] lg:w-[260px]">
            <Facets params={params} rows={rows} onInclude={facetInclude} onExclude={facetExclude} />
          </Card>
        )}
        <div className="flex min-w-0 flex-1 flex-col gap-2">
          <div className="flex flex-wrap items-center gap-2">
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
            <span aria-live="polite" className="num text-xs text-muted">
              {hasRows ? t("log.results", { n: formatInt(rows.length) }) : ""}
            </span>
            <div className="ml-auto flex items-center gap-2">
              <ColumnPicker cols={state.cols} defaultCols={tab.columns} onChange={(cols) => update((s) => ({ ...s, cols }))} />
              <Button variant="outline" size="sm" onClick={() => setRefreshTick((n) => n + 1)}>
                <RefreshCw size={14} aria-hidden="true" />
                {t("common.refresh")}
              </Button>
            </div>
          </div>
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
            <div className="h-[calc(100vh-22rem)] min-h-[360px]">
              <VirtualTable
                columns={columns}
                labelOf={(c) => columnLabel(c, t)}
                renderCell={(c, v) => styledCell(c, v, lang)}
                rows={rows}
                rowKey={rowKey}
                onRowClick={(r) => setSelected(rowKey(r))}
                onEndReached={onEnd}
                loading={isFetching}
                resetKey={key}
              />
            </div>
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
