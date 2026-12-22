import { useCallback, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Download, ExternalLink, FileText } from "lucide-react";
import { useSearchParams } from "react-router";
import { apiGet, apiGetBlob } from "../../api/client";
import type { LogCount } from "../../api/types";
import { useMe } from "../../app/useMe";
import { Panel } from "../../components/Panel";
import { Button } from "../../components/ui/button";
import { Field, FormError } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { PageHeader } from "../../components/ui/page-header";
import { Segmented } from "../../components/ui/segmented";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { cn } from "../../lib/cn";
import { downloadBlob } from "../../lib/csv";
import type { Range } from "../../lib/filter";
import { formatDateTime, formatInt } from "../../lib/format";
import { logQueryToSearch, parseLogQuery, type LogQueryState } from "../../lib/logQuery";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { FilterBar } from "../logs/FilterBar";
import { SavedSearches } from "../logs/SavedSearches";
import { LOG_TABS, tabById } from "../logs/tabs";
import { reportParams, ROW_OPTIONS, sameSections, SECTIONS, TEMPLATES, type ReportOptions, type Section } from "./report";
import { Schedules } from "./Schedules";

const HEAT_MIN = 48 * 3_600_000; // backend heatMinSpan

export function ReportsPage() {
  const { t, lang } = useT();
  const { isAdmin } = useMe();
  const [search, setSearch] = useSearchParams();
  const { filter, apiParams, setRange } = useGlobalFilter();
  const [opts, setOpts] = useState<ReportOptions>(() => ({ title: "", lang, sections: [...(TEMPLATES.find((x) => x.id === search.get("tpl"))?.sections ?? SECTIONS)], rows: 100 }));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const state = useMemo(() => parseLogQuery(search), [search]);
  const update = useCallback((fn: (s: LogQueryState) => LogQueryState) => setSearch((prev) => logQueryToSearch(fn(parseLogQuery(prev)), prev)), [setSearch]);
  const set = (p: Partial<ReportOptions>) => setOpts((o) => ({ ...o, ...p }));

  const params = useMemo(() => reportParams(search, apiParams, opts), [search, apiParams, opts]);
  // Sayım yalnız süzgece bağlıdır; bölüm ya da başlık değişince yeniden istenmez.
  const countParams = useMemo(() => {
    const p = reportParams(search, apiParams, { title: "", lang: "tr", sections: [], rows: 0 });
    p.delete("sections");
    p.delete("lang");
    return p;
  }, [search, apiParams]);
  const count = useQuery({
    queryKey: ["logs-count", countParams.toString()],
    queryFn: () => apiGet<{ data: LogCount }>("/api/logs/count", countParams).then((r) => r.data),
    staleTime: 30_000,
    retry: false,
  });
  const total = count.data?.total;

  const toggle = (s: Section, on: boolean) => set({ sections: on ? [...opts.sections, s] : opts.sections.filter((x) => x !== s) });
  const none = opts.sections.length === 0;

  const download = async () => {
    setBusy(true);
    setError("");
    try {
      const p = new URLSearchParams(params);
      p.set("download", "1");
      const { blob, name } = await apiGetBlob("/api/reports/pdf", p);
      downloadBlob(name || "kyr-rapor.pdf", blob);
    } catch (e) {
      setError(e instanceof Error ? translateServerMessage(e.message, lang) : t("common.opFailed"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="page grid content-start gap-4">
      <PageHeader icon={FileText} title={t("rep.title")} summary={t("rep.summary")} />
      <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_320px] lg:items-start">
        <div className="grid min-w-0 gap-4">
          <Panel title={t("rep.what")} description={t("rep.what.desc")}>
            <div className="grid gap-3">
              <div className="flex flex-wrap items-center gap-3">
                <Segmented<Range | "">
                  label={t("range.label")}
                  value={filter.range ?? ""}
                  onChange={(r) => r && setRange(r)}
                  options={(["24h", "7d", "30d"] as const).map((r) => ({ value: r, label: t(`range.${r}`) }))}
                />
                <span className="num text-sm text-muted">{`${formatDateTime(filter.from)} – ${formatDateTime(filter.to)}`}</span>
              </div>
              <Field label={t("rep.type")} htmlFor="rep-type" className="max-w-60">
                <NativeSelect
                  id="rep-type"
                  value={tabById(search.get("tab")).id}
                  onChange={(e) =>
                    setSearch((prev) => {
                      const p = new URLSearchParams(prev);
                      p.delete("sub");
                      if (e.target.value === "all") p.delete("tab");
                      else p.set("tab", e.target.value);
                      return p;
                    })
                  }
                >
                  {LOG_TABS.map((x) => (
                    <option key={x.id} value={x.id}>
                      {t(x.labelKey)}
                    </option>
                  ))}
                </NativeSelect>
              </Field>
              <FilterBar
                filters={state.filters}
                q={state.q}
                error={null}
                onAdd={(f) => update((s) => (s.filters.some((x) => x.field === f.field && x.op === f.op && x.value === f.value) ? s : { ...s, filters: [...s.filters, f] }))}
                onRemove={(i) => update((s) => ({ ...s, filters: s.filters.filter((_, j) => j !== i) }))}
                onSearch={(q) => update((s) => ({ ...s, q }))}
                actions={<SavedSearches search={search} defaultName={state.q} onApply={(q) => setSearch(new URLSearchParams(q))} />}
              />
            </div>
          </Panel>

          <Panel title={t("rep.content")} description={t("rep.content.desc")}>
            <div className="grid gap-4">
              <div role="group" aria-label={t("rep.templates")} className="grid gap-2 sm:grid-cols-3">
                {TEMPLATES.map((x) => {
                  const on = sameSections(opts.sections, x.sections);
                  return (
                    <button
                      key={x.id}
                      type="button"
                      aria-pressed={on}
                      onClick={() => set({ sections: x.sections })}
                      className={cn(
                        "grid content-start gap-1 rounded-control border p-3 text-left text-fg shadow-none transition-colors focus-visible:outline-2 focus-visible:outline-accent",
                        on ? "border-accent bg-accent-soft" : "border-border bg-transparent hover:bg-surface-2",
                      )}
                    >
                      <span className="text-sm font-semibold">{t(x.label)}</span>
                      <span className="text-xs text-muted">{t(x.desc)}</span>
                    </button>
                  );
                })}
              </div>
              <fieldset className="m-0 grid min-w-0 gap-x-4 gap-y-2 border-0 p-0 sm:grid-cols-2">
                <legend className="mb-2 p-0 text-sm font-medium">{t("rep.sections")}</legend>
                {SECTIONS.map((s) => (
                  <label key={s} className="flex items-center gap-2 text-sm">
                    <input type="checkbox" checked={opts.sections.includes(s)} onChange={(e) => toggle(s, e.target.checked)} />
                    {t(`rep.sec.${s}` as TKey)}
                  </label>
                ))}
              </fieldset>
              {opts.sections.includes("heatmap") && filter.to - filter.from < HEAT_MIN && <p className="m-0 text-xs text-muted">{t("rep.heatHint")}</p>}
              <div className="grid gap-3 sm:grid-cols-3">
                <Field label={t("rep.name")} htmlFor="rep-title" className="sm:col-span-3">
                  <Input id="rep-title" maxLength={80} placeholder={t("rep.name.ph")} value={opts.title} onChange={(e) => set({ title: e.target.value })} />
                </Field>
                <Field label={t("rep.lang")} htmlFor="rep-lang">
                  <NativeSelect id="rep-lang" value={opts.lang} onChange={(e) => set({ lang: e.target.value as "tr" | "en" })}>
                    <option value="tr">Türkçe</option>
                    <option value="en">English</option>
                  </NativeSelect>
                </Field>
                {opts.sections.includes("logs") && (
                  <Field label={t("rep.rows")} htmlFor="rep-rows">
                    <NativeSelect id="rep-rows" value={opts.rows} onChange={(e) => set({ rows: Number(e.target.value) })}>
                      {ROW_OPTIONS.map((n) => (
                        <option key={n} value={n}>
                          {formatInt(n)}
                        </option>
                      ))}
                    </NativeSelect>
                  </Field>
                )}
              </div>
            </div>
          </Panel>
        </div>

        <aside className="grid gap-3 rounded-card border border-border bg-surface p-4 lg:sticky lg:top-4">
          {/* Kapağın küçük örneği: raporun başlığı ve dönemi. */}
          <div aria-hidden="true" className="relative mx-auto flex aspect-[210/297] w-44 flex-col justify-end overflow-hidden rounded-control bg-linear-to-br from-[#0b1220] to-[#162d5c] p-4 text-white shadow-md">
            <svg viewBox="0 0 100 70" className="absolute inset-x-0 top-0 w-full" stroke="#38bdf8" fill="#38bdf8">
              <path d="M40 10 62 24 84 12M62 24 54 46 78 54 90 34 62 24M54 46 34 32 40 10" fill="none" strokeWidth=".5" opacity=".5" />
              {[[40, 10], [62, 24], [84, 12], [54, 46], [78, 54], [90, 34], [34, 32]].map(([x, y]) => (
                <circle key={`${x}-${y}`} cx={x} cy={y} r="1.8" stroke="none" />
              ))}
            </svg>
            <span className="mb-2 h-0.5 w-6 bg-[#38bdf8]" />
            <span className="break-words text-sm font-bold leading-tight">{opts.title.trim() || (opts.lang === "tr" ? "Ağ Güvenliği Raporu" : "Network Security Report")}</span>
            <span className="num mt-1 text-[0.5625rem] text-[#bacfeb]">{`${formatDateTime(filter.from)} – ${formatDateTime(filter.to)}`}</span>
          </div>
          <p className="m-0 text-center text-sm text-muted" data-testid="report-count">
            {typeof total === "number" ? t("rep.count", { n: formatInt(total) }) : count.isLoading ? t("rep.counting") : t("rep.countUnknown")}
          </p>
          {none && <p className="m-0 text-center text-xs text-danger-text">{t("rep.noSection")}</p>}
          {error && <FormError>{error}</FormError>}
          <Button disabled={busy || none} onClick={() => void download()}>
            <Download size={16} aria-hidden="true" />
            {busy ? t("rep.building") : t("rep.download")}
          </Button>
          <Button variant="outline" disabled={none} onClick={() => window.open(`/api/reports/pdf?${params.toString()}`, "_blank", "noopener")}>
            <ExternalLink size={16} aria-hidden="true" />
            {t("rep.preview")}
          </Button>
        </aside>
      </div>
      {isAdmin && (
        <Schedules
          currentQuery={() => {
            const base = new URLSearchParams();
            for (const d of filter.devids) base.append("devid", d);
            return reportParams(search, base, opts).toString();
          }}
          defaultName={opts.title.trim()}
          canUse={!none}
        />
      )}
    </section>
  );
}
