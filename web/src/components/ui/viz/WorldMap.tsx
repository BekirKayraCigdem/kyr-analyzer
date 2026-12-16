import { useEffect, useMemo, useState } from "react";
import { geoCentroid, geoEqualEarth, geoPath } from "d3-geo";
import { feature } from "topojson-client";
import type { Feature, FeatureCollection, Geometry } from "geojson";
import type { Topology, GeometryCollection } from "topojson-specification";
import { CENTROID_OVERRIDES, numericOf } from "../../../lib/countryNumeric";
import { useT } from "../../../i18n";
import { cn } from "../../../lib/cn";
import { Skeleton } from "../skeleton";

export type MapDatum = { cc: string; value: number };

const W = 960;
const H = 500;

type Geo = { paths: { id: string; d: string }[]; centroid: Map<string, [number, number]>; project: (p: [number, number]) => [number, number] | null };

// Harita geometrisi ilk kullanımda bir kez yüklenir: TopoJSON (~100 kB) ana pakette değil, ayrı parçadadır.
let geo: Geo | null = null;
let geoLoad: Promise<Geo> | null = null;
function loadGeo(): Promise<Geo> {
  geoLoad ??= import("world-atlas/countries-110m.json").then((mod) => {
    const topo = (mod.default ?? mod) as unknown as Topology<{ countries: GeometryCollection }>;
    const fc = feature(topo, topo.objects.countries) as FeatureCollection<Geometry>;
    const projection = geoEqualEarth().fitSize([W, H], fc);
    const path = geoPath(projection);
    const paths: { id: string; d: string }[] = [];
    const centroid = new Map<string, [number, number]>();
    for (const f of fc.features as Feature<Geometry>[]) {
      const id = String(f.id);
      paths.push({ id, d: path(f) ?? "" });
      centroid.set(id, geoCentroid(f));
    }
    geo = { paths, centroid, project: (p) => projection(p) as [number, number] | null };
    return geo;
  });
  return geoLoad;
}

// Sabit konumu olan ülkeler (CENTROID_OVERRIDES) 110m haritada çokgeni olmasa da (SG, HK, BH, MT…) balonla çizilir.
function lonLat(g: Geo, cc: string): [number, number] | null {
  const fixed = CENTROID_OVERRIDES[cc];
  if (fixed) return fixed;
  const num = numericOf(cc);
  if (!num || !g.centroid.has(num)) return null;
  return g.centroid.get(num)!;
}

export function WorldMap({
  data,
  onSelect,
  className,
  interactive = true,
  maxBubble = 20,
}: {
  data: MapDatum[];
  onSelect?: (cc: string) => void;
  className?: string;
  // false: salt gösterim (düğme rolü, odak ve ipucu yok); küçük kartlardaki mini harita için.
  interactive?: boolean;
  maxBubble?: number;
}) {
  const { t, lang } = useT();
  const [active, setActive] = useState<string | null>(null);
  const [g, setG] = useState<Geo | null>(geo);
  useEffect(() => {
    if (g) return;
    let live = true;
    void loadGeo().then((v) => live && setG(v));
    return () => {
      live = false;
    };
  }, [g]);

  const names = useMemo(() => {
    try {
      return new Intl.DisplayNames([lang], { type: "region" });
    } catch {
      return null;
    }
  }, [lang]);
  const nameOf = (cc: string) => {
    try {
      return names?.of(cc) ?? cc;
    } catch {
      return cc;
    }
  };

  const { bubbles, unknown } = useMemo(() => {
    if (!g) return { bubbles: [], unknown: [] as MapDatum[] };
    // Aynı ülke kodu birden çok kez gelirse toplanır (anahtar çakışması olmasın).
    const merged = new Map<string, number>();
    for (const d of data) merged.set(d.cc.toUpperCase(), (merged.get(d.cc.toUpperCase()) ?? 0) + d.value);
    const max = Math.max(1, ...merged.values());
    const bubbles: { cc: string; value: number; x: number; y: number; r: number }[] = [];
    const unknown: MapDatum[] = [];
    for (const [cc, value] of merged) {
      const ll = lonLat(g, cc);
      const xy = ll ? g.project(ll) : null;
      if (xy) bubbles.push({ cc, value, x: xy[0], y: xy[1], r: 3 + (maxBubble - 4) * Math.sqrt(value / max) });
      else unknown.push({ cc, value });
    }
    bubbles.sort((a, b) => b.value - a.value); // büyükler altta, küçükler tıklanabilir kalsın
    return { bubbles, unknown: unknown.sort((a, b) => b.value - a.value) };
  }, [data, g, maxBubble]);

  const tip = bubbles.find((b) => b.cc === active);
  const label = (cc: string, v: number) => `${nameOf(cc)} (${cc}): ${t("map.events", { n: v.toLocaleString(lang) })}`;

  if (!g) {
    return (
      <div className={cn("flex flex-col gap-2", className)} role="status">
        <span className="sr-only">{t("common.loading")}</span>
        <Skeleton className="aspect-[960/500] w-full" />
      </div>
    );
  }

  return (
    <div className={cn("flex flex-col gap-2", className)}>
      <div className="relative w-full">
        <svg viewBox={`0 0 ${W} ${H}`} role={interactive ? "group" : "img"} aria-label={t("map.label")} className="block h-auto w-full">
          <g className="fill-surface-2 stroke-border" strokeWidth={0.5}>
            {g.paths.map((p, i) => (
              <path key={`${p.id}-${i}`} data-country={p.id} d={p.d} />
            ))}
          </g>
          {bubbles.map((b) =>
            interactive ? (
              <g
                key={b.cc}
                role="button"
                tabIndex={0}
                aria-label={label(b.cc, b.value)}
                className="cursor-pointer outline-none [&:focus-visible>circle]:stroke-accent [&:focus-visible>circle]:stroke-[3]"
                onMouseEnter={() => setActive(b.cc)}
                onMouseLeave={() => setActive((a) => (a === b.cc ? null : a))}
                onFocus={() => setActive(b.cc)}
                onBlur={() => setActive((a) => (a === b.cc ? null : a))}
                onClick={() => onSelect?.(b.cc)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault();
                    onSelect?.(b.cc);
                  }
                }}
              >
                <circle data-cc={b.cc} cx={b.x} cy={b.y} r={b.r} className="fill-sev-critical/40 stroke-sev-critical" strokeWidth={1.5} />
              </g>
            ) : (
              <circle key={b.cc} data-cc={b.cc} aria-hidden="true" cx={b.x} cy={b.y} r={b.r} className="pointer-events-none fill-sev-critical/40 stroke-sev-critical" strokeWidth={1.5} />
            ),
          )}
        </svg>
        {interactive && tip && (
          <div
            role="tooltip"
            className="pointer-events-none absolute z-10 -translate-x-1/2 -translate-y-full whitespace-nowrap rounded-control border border-border bg-surface-2 px-2 py-1 text-xs text-fg"
            style={{ left: `${(tip.x / W) * 100}%`, top: `${((tip.y - tip.r - 4) / H) * 100}%` }}
          >
            {label(tip.cc, tip.value)}
          </div>
        )}
      </div>
      {unknown.length > 0 && (
        <div className="text-xs text-muted">
          <div className="mb-1 font-medium">{t("map.unknown")}</div>
          <ul aria-label={t("map.unknown")} className="m-0 flex list-none flex-wrap gap-x-4 gap-y-1 p-0">
            {unknown.map((u) => (
              <li key={u.cc} className="num">
                <span className="font-medium text-fg">{u.cc}</span> {u.value.toLocaleString(lang)}
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
