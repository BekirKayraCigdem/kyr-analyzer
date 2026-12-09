import { useCallback, useEffect, useMemo, useState } from "react";
import { useSearchParams } from "react-router";
import { filterToApiParams, parseFilter, type GlobalFilter, type Range } from "./filter";

const REFRESH_MS = 60_000;

export function useGlobalFilter(): {
  filter: GlobalFilter;
  apiParams: URLSearchParams;
  setRange: (r: Range) => void;
  setDevids: (ids: string[]) => void;
} {
  const [search, setSearch] = useSearchParams();
  const [now, setNow] = useState(() => Date.now());
  const relative = parseFilter(search, 0).range !== undefined;

  // Göreli aralıklar 60 sn'de bir yenilenir; mutlak aralıklar yenilenmez.
  useEffect(() => {
    if (!relative) return;
    const id = setInterval(() => setNow(Date.now()), REFRESH_MS);
    return () => clearInterval(id);
  }, [relative]);

  const filter = useMemo(() => parseFilter(search, now), [search, now]);
  const apiParams = useMemo(() => filterToApiParams(filter), [filter]);

  const setRange = useCallback(
    (r: Range) => {
      setNow(Date.now());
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

  return { filter, apiParams, setRange, setDevids };
}
