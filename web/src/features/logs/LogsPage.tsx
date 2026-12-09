import { useCallback, useMemo, useState } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { useSearchParams } from "react-router";
import { apiGet, ApiError } from "../../api/client";
import type { LogPage } from "../../api/types";
import { VirtualTable } from "../../components/VirtualTable";
import { filterToApiParams, parseFilter } from "../../lib/filter";
import { DEFAULT_COLUMNS, logQueryToApiParams, logQueryToSearch, parseLogQuery, type FieldFilter, type LogQueryState } from "../../lib/logQuery";
import { ColumnPicker } from "./ColumnPicker";
import { FilterBar } from "./FilterBar";
import { LogDetail } from "./LogDetail";

const LIMIT = "200";
const rowKey = (r: Record<string, unknown>) => String(r.id);

export function LogsPage() {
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
  const searchKey = search.toString();
  const now = useMemo(() => Date.now(), [searchKey, refreshTick]); // eslint-disable-line react-hooks/exhaustive-deps
  const params = useMemo(
    () => logQueryToApiParams(state, filterToApiParams(parseFilter(new URLSearchParams(searchKey), now))),
    [state, searchKey, now],
  );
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

  const error = query.error?.message ?? null;
  const hasRows = rows.length > 0;
  const columns = state.cols.length > 0 ? state.cols : DEFAULT_COLUMNS;

  return (
    <section className="page logs">
      <h2>Log Gezgini</h2>
      <FilterBar
        filters={state.filters}
        q={state.q}
        error={hasRows ? null : error}
        onAdd={addFilter}
        onRemove={(i) => update((s) => ({ ...s, filters: s.filters.filter((_, j) => j !== i) }))}
        onSearch={(q) => update((s) => ({ ...s, q }))}
      />
      <div className="logs-tools">
        <ColumnPicker cols={state.cols} onChange={(cols) => update((s) => ({ ...s, cols }))} />
        <button type="button" onClick={() => setRefreshTick((t) => t + 1)}>
          Yenile
        </button>
      </div>
      {query.isLoading ? (
        <p className="muted">Yükleniyor…</p>
      ) : !hasRows ? (
        !error && <p className="muted">Bu aralıkta eşleşen log yok</p>
      ) : (
        <VirtualTable
          columns={columns}
          rows={rows}
          rowKey={rowKey}
          onRowClick={(r) => setSelected(rowKey(r))}
          onEndReached={onEnd}
          loading={isFetching}
          resetKey={key}
        />
      )}
      {hasRows && error && (
        <p className="box-error" role="alert">
          {error}{" "}
          <button type="button" onClick={() => void fetchNextPage()}>
            Tekrar dene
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
