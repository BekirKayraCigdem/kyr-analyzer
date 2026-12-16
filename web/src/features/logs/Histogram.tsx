import { useEffect, useMemo, useRef, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { BarChart3 } from "lucide-react";
import { apiGet } from "../../api/client";
import type { Envelope, SeriesPoint } from "../../api/types";
import { Button } from "../../components/ui/button";
import { Card, CardHeader, CardTitle } from "../../components/ui/card";
import { Skeleton } from "../../components/ui/skeleton";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatDateTime, formatInt, formatTime } from "../../lib/format";
import { BLOCKED_ACTIONS, buildSeries } from "../../lib/series";

type Bucket = { t: number; allowed: number; blocked: number };

// Sürükle-bırak ile seçilen kova aralığını [from, to) ms olarak üretir.
export function bucketRange(times: number[], step: number, a: number, b: number): [number, number] {
  const lo = Math.min(a, b);
  const hi = Math.max(a, b);
  return [times[lo], times[hi] + step];
}

// Geçerli log süzgeçleriyle olay zaman çizelgesi (timeseries group=action). `params` log isteğinin
// zaman/süzgeç parametreleridir (imleç, limit ve sütun içermez).
export function Histogram({ params, onBrush }: { params: URLSearchParams; onBrush: (from: number, to: number) => void }) {
  const { t, lang } = useT();
  const p = useMemo(() => {
    const q = new URLSearchParams(params);
    for (const k of ["columns", "limit", "cursor"]) q.delete(k);
    q.set("group", "action");
    return q;
  }, [params]);
  const key = p.toString();
  const q = useQuery({
    queryKey: ["log-hist", key],
    queryFn: () => apiGet<Envelope<SeriesPoint[]>>("/api/stats/timeseries", p),
    placeholderData: keepPreviousData,
    retry: false,
  });
  const points = Array.isArray(q.data?.data) ? q.data.data : [];
  const meta = q.data?.meta;
  const { buckets, step } = useMemo(() => {
    const { times, series } = buildSeries(points, meta);
    const st = meta?.step && meta.step > 0 ? meta.step : times.length > 1 ? times[1] - times[0] : 60_000;
    const list: Bucket[] = times.map((tm, i) => {
      let allowed = 0;
      let blocked = 0;
      for (const s of series) {
        if (BLOCKED_ACTIONS.has(s.name)) blocked += s.data[i];
        else allowed += s.data[i];
      }
      return { t: tm, allowed, blocked };
    });
    return { buckets: list, step: st };
  }, [points, meta]);

  const max = Math.max(1, ...buckets.map((b) => b.allowed + b.blocked));
  const total = buckets.reduce((n, b) => n + b.allowed + b.blocked, 0);
  const box = useRef<HTMLDivElement>(null);
  const [sel, setSel] = useState<[number, number] | null>(null);
  const [hover, setHover] = useState<number | null>(null);
  const drag = useRef<{ a: number; b: number } | null>(null);
  const live = useRef({ buckets, step, onBrush });
  live.current = { buckets, step, onBrush };

  const idxAt = (clientX: number) => {
    const r = box.current?.getBoundingClientRect();
    const n = live.current.buckets.length;
    if (!r || r.width <= 0 || n === 0) return 0;
    return Math.min(n - 1, Math.max(0, Math.floor(((clientX - r.left) / r.width) * n)));
  };

  const [dragging, setDragging] = useState(false);
  useEffect(() => {
    if (!dragging) return;
    const move = (e: MouseEvent) => {
      if (!drag.current) return;
      drag.current.b = idxAt(e.clientX);
      setSel([drag.current.a, drag.current.b]);
    };
    const up = (e: MouseEvent) => {
      const d = drag.current;
      drag.current = null;
      setDragging(false);
      setSel(null);
      if (!d) return;
      d.b = idxAt(e.clientX);
      const { buckets: bs, step: st, onBrush: cb } = live.current;
      if (bs.length === 0) return;
      const [from, to] = bucketRange(bs.map((x) => x.t), st, d.a, d.b);
      cb(from, to);
    };
    window.addEventListener("mousemove", move);
    window.addEventListener("mouseup", up);
    return () => {
      window.removeEventListener("mousemove", move);
      window.removeEventListener("mouseup", up);
    };
  }, [dragging]);

  const span = meta ? meta.to - meta.from : undefined;
  const hb = hover !== null ? buckets[hover] : undefined;
  const lo = sel ? Math.min(sel[0], sel[1]) : 0;
  const hi = sel ? Math.max(sel[0], sel[1]) : 0;
  const n = buckets.length;

  let body: React.ReactNode;
  if (q.error && !q.data) {
    body = (
      <div role="alert" className="flex flex-col items-center gap-2 py-4 text-center text-sm text-muted">
        <p className="m-0">
          {t("hist.error")}: {translateServerMessage(q.error.message, lang)}
        </p>
        <Button variant="outline" size="sm" onClick={() => void q.refetch()}>
          {t("common.retry")}
        </Button>
      </div>
    );
  } else if (q.isLoading) {
    body = <Skeleton className="h-24 w-full" />;
  } else if (n === 0 || total === 0) {
    body = (
      <div className="flex h-24 flex-col items-center justify-center gap-1 text-sm text-muted">
        <BarChart3 size={20} aria-hidden="true" />
        {t("hist.empty")}
      </div>
    );
  } else {
    body = (
      <>
        <div
          ref={box}
          role="group"
          tabIndex={0}
          aria-label={t("hist.label")}
          aria-describedby="hist-live"
          data-testid="histogram"
          onKeyDown={(e) => {
            // Klavye: oklar kovalar arasında gezer, Enter/Boşluk seçili kovaya yakınlaştırır (fare fırçasının karşılığı).
            const last = buckets.length - 1;
            const cur = hover ?? (e.key === "ArrowLeft" || e.key === "End" ? last + 1 : -1);
            let nx: number | null = null;
            if (e.key === "ArrowRight") nx = Math.min(last, cur + 1);
            else if (e.key === "ArrowLeft") nx = Math.max(0, cur - 1);
            else if (e.key === "Home") nx = 0;
            else if (e.key === "End") nx = last;
            else if ((e.key === "Enter" || e.key === " ") && hover !== null) {
              e.preventDefault();
              const [from, to] = bucketRange(buckets.map((x) => x.t), step, hover, hover);
              onBrush(from, to);
              return;
            }
            if (nx === null) return;
            e.preventDefault();
            setHover(nx);
          }}
          onFocus={() => setHover((h) => h ?? 0)}
          onBlur={() => setHover(null)}
          data-buckets={n}
          onMouseDown={(e) => {
            if (e.button !== 0) return;
            e.preventDefault();
            const i = idxAt(e.clientX);
            drag.current = { a: i, b: i };
            setSel([i, i]);
            setDragging(true);
          }}
          onMouseMove={(e) => setHover(idxAt(e.clientX))}
          onMouseLeave={() => setHover(null)}
          className="relative flex h-24 cursor-crosshair select-none items-end gap-px"
        >
          {buckets.map((b, i) => {
            const h = ((b.allowed + b.blocked) / max) * 100;
            return (
              <div key={b.t} className={`flex h-full flex-1 flex-col justify-end ${hover === i ? "opacity-80" : ""}`}>
                <div className="flex w-full flex-col justify-end" style={{ height: `${h}%`, minHeight: b.allowed + b.blocked > 0 ? 2 : 0 }}>
                  <div className="bg-danger" style={{ flexGrow: b.blocked }} />
                  <div className="bg-accent" style={{ flexGrow: b.allowed }} />
                </div>
              </div>
            );
          })}
          {sel && (
            <div
              aria-hidden="true"
              className="pointer-events-none absolute inset-y-0 border-x border-accent bg-accent/20"
              style={{ left: `${(lo / n) * 100}%`, width: `${((hi - lo + 1) / n) * 100}%` }}
            />
          )}
        </div>
        <div aria-hidden="true" className="num mt-1 flex justify-between text-xs text-muted">
          <span>{formatTime(buckets[0].t, step, span)}</span>
          <span>{formatTime(buckets[Math.floor(n / 2)].t, step, span)}</span>
          <span>{formatTime(buckets[n - 1].t, step, span)}</span>
        </div>
      </>
    );
  }

  return (
    <Card data-testid="log-histogram" className="min-w-0">
      <CardHeader className="pb-1">
        <CardTitle>{t("hist.title")}</CardTitle>
        <div className="flex items-center gap-3 text-xs text-muted">
          <span id="hist-live" aria-live="polite" className="num hidden min-[560px]:inline">
            {hb ? t("hist.bucket", { time: formatDateTime(hb.t), allowed: formatInt(hb.allowed), blocked: formatInt(hb.blocked) }) : t("hist.hint")}
          </span>
          <span aria-hidden="true" className="flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-full bg-accent" />
            {t("dash.chart.allowed")}
            <span className="h-2 w-2 rounded-full bg-danger" />
            {t("dash.chart.blocked")}
          </span>
        </div>
      </CardHeader>
      <div className="p-4 pt-2">{body}</div>
    </Card>
  );
}
