import { useCallback, useMemo, useState } from "react";
import { ScrollText } from "lucide-react";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { PageTitle } from "../../components/PageTitle";
import { useInfiniteQuery } from "@tanstack/react-query";
import { useSearchParams } from "react-router";
import { apiGet, ApiError } from "../../api/client";
import type { LogPage } from "../../api/types";
import { VirtualTable } from "../../components/VirtualTable";
import { filterToApiParams, parseFilter } from "../../lib/filter";
import { columnLabel, logQueryToApiParams, logQueryToSearch, parseLogQuery, type FieldFilter, type LogQueryState } from "../../lib/logQuery";
import { renderLogCell, DBIP_COLUMNS } from "../ip/cells";
import { ColumnPicker } from "./ColumnPicker";
import { FilterBar } from "./FilterBar";
import { LogDetail } from "./LogDetail";
import { LogTabs } from "./LogTabs";
import { parseSub, tabById, tabFields } from "./tabs";

const LIMIT = "200";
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
    <section className="page logs">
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
      <div className="logs-tools">
        <ColumnPicker cols={state.cols} defaultCols={tab.columns} onChange={(cols) => update((s) => ({ ...s, cols }))} />
        <button type="button" onClick={() => setRefreshTick((n) => n + 1)}>
          {t("common.refresh")}
        </button>
      </div>
      {query.isLoading ? (
        <p className="muted">{t("common.loading")}</p>
      ) : !hasRows ? (
        !error && <p className="muted">{t(tab.emptyKey ?? "log.empty")}</p>
      ) : (
        <VirtualTable
          columns={columns}
          labelOf={(c) => columnLabel(c, t)}
          renderCell={(c, v) => renderLogCell(c, v, lang)}
          rows={rows}
          rowKey={rowKey}
          onRowClick={(r) => setSelected(rowKey(r))}
          onEndReached={onEnd}
          loading={isFetching}
          resetKey={key}
        />
      )}
      {hasRows && columns.some((c) => DBIP_COLUMNS.has(c)) && <p className="muted db-attrib"><a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">{t("log.dbipCredit")}</a></p>}
      {hasRows && error && (
        <p className="box-error" role="alert">
          {error}{" "}
          <button type="button" onClick={() => void fetchNextPage()}>
            {t("common.retry")}
          </button>
        </p>
      )}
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
