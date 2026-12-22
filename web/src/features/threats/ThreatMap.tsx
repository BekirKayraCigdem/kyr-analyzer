import { useCallback, useMemo, useState } from "react";
import { useNavigate } from "react-router";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { Segmented } from "../../components/ui/segmented";
import { BarList } from "../../components/ui/viz/BarList";
import { WorldMap } from "../../components/ui/viz/WorldMap";
import { useT } from "../../i18n";
import { filterToSearch } from "../../lib/filter";
import { formatCount } from "../../lib/format";
import { logQueryToSearch } from "../../lib/logQuery";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { countryFlag, countryName } from "../ip/country";
import { Panel } from "./Panel";

type Side = "src" | "dst";
type Row = { cc: string; events: number; blocked: number };

// Ülke süzgeciyle Loglar adresi. Ülke GeoIP'ten gelir (src_cc/dst_cc); FortiGate'in ülke adı değildir.
export function countryLogsLink(global: URLSearchParams, side: Side, cc: string): string {
  return `/logs?${logQueryToSearch({ filters: [{ field: `${side}_cc`, op: "eq", value: cc }], q: "", cols: [] }, global).toString()}`;
}

// Saldırı ülkeleri: tehdit ve engellenen bağlantı kayıtlarındaki dış adresler. Kaynakta dış adres yoksa
// (yalnız iç ağdan çıkan bağlantılar engellenmişse) hedef ülkeler gösterilir.
export function ThreatMap({ title, className = "lg:col-span-2" }: { title?: string; className?: string }) {
  const { t, lang } = useT();
  const navigate = useNavigate();
  const { filter } = useGlobalFilter();
  const [picked, setPicked] = useState<Side | null>(null);
  const q = useOverviewQuery<Record<Side, Row[]>>("/api/threats/countries");
  const d = q.data?.data;
  const fallback = !!d && !d.src?.length && !!d.dst?.length;
  const side = picked ?? (fallback ? "dst" : "src");
  const rows = useMemo(() => d?.[side] ?? [], [d, side]);
  const data = useMemo(() => rows.map((r) => ({ cc: r.cc, value: r.events })), [rows]);
  const onSelect = useCallback((cc: string) => navigate(countryLogsLink(filterToSearch(filter), side, cc)), [navigate, filter, side]);
  return (
    <Panel
      title={title ?? t(`threats.map.${side}`)}
      testId="threat-map"
      q={q}
      empty={rows.length === 0}
      emptyText={t(`threats.map.empty.${side}`)}
      className={className}
      aside={
        <Segmented<Side>
          label={t("threats.map.side")}
          value={side}
          onChange={setPicked}
          options={[{ value: "src", label: t("threats.map.srcBtn") }, { value: "dst", label: t("threats.map.dstBtn") }]}
        />
      }
    >
      <p className="m-0 mb-2 text-xs text-muted">{t(fallback && picked === null ? "threats.map.fallback" : "threats.map.help")}</p>
      <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_220px]">
        <WorldMap data={data} onSelect={onSelect} />
        <BarList
          aria-label={t(`threats.map.${side}`)}
          valueFormatter={formatCount}
          data={rows.slice(0, 8).map((r) => ({ name: `${countryFlag(r.cc)} ${countryName(r.cc, lang)}`.trim(), value: r.events, onClick: () => onSelect(r.cc) }))}
        />
      </div>
    </Panel>
  );
}
