import { useCallback, useMemo, useSyncExternalStore } from "react";
import { useSearchParams } from "react-router";
import { getAnchor, refreshAnchor, subscribeAnchor } from "./timeAnchor";
import { filterToApiParams, parseFilter, type GlobalFilter, type Range } from "./filter";

export function useGlobalFilter(): {
  filter: GlobalFilter;
  apiParams: URLSearchParams;
  setRange: (r: Range) => void;
  setCustomRange: (from: number, to: number) => void;
  setDevids: (ids: string[]) => void;
} {
  const [search, setSearch] = useSearchParams();
  const anchor = useSyncExternalStore(subscribeAnchor, getAnchor);
  const relative = parseFilter(search, 0).range !== undefined;

  // Göreli aralıklar ortak çıpayla 60 sn'de bir yenilenir; mutlak aralıklar yenilenmez.
  const filter = useMemo(() => parseFilter(search, anchor), [search, relative ? anchor : 0]); // eslint-disable-line react-hooks/exhaustive-deps
  const apiParams = useMemo(() => filterToApiParams(filter), [filter]);

  const setRange = useCallback(
    (r: Range) => {
      refreshAnchor();
      setSearch((prev) => {
        const p = new URLSearchParams(prev);
        p.delete("from");
        p.delete("to");
        p.set("range", r);
        return p;
      });
    },
    [setSearch],
  );

  // Özel aralık: `range` silinir, from/to (ms) yazılır; diğer parametreler korunur.
  const setCustomRange = useCallback(
    (from: number, to: number) => {
      setSearch((prev) => {
        const p = new URLSearchParams(prev);
        p.delete("range");
        p.set("from", String(Math.trunc(from)));
        p.set("to", String(Math.trunc(to)));
        return p;
      });
    },
    [setSearch],
  );

  const setDevids = useCallback(
    (ids: string[]) => {
      setSearch((prev) => {
        const p = new URLSearchParams(prev);
        p.delete("devid");
        for (const d of ids) p.append("devid", d);
        return p;
      });
    },
    [setSearch],
  );

  return { filter, apiParams, setRange, setCustomRange, setDevids };
}
