import { useDeferredValue, useMemo, useState } from "react";
import { Download, FileDiff, ListChecks, Trash2, Users, X } from "lucide-react";
import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query";
import { useSearchParams } from "react-router";
import { ApiError } from "../../api/client";
import type { Device } from "../../api/types";
import { Panel } from "../../components/Panel";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { FormError } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { PageHeader } from "../../components/ui/page-header";
import { StatCard } from "../../components/ui/stat-card";
import { EmptyState } from "../../components/ui/states";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { downloadText, toCsv } from "../../lib/csv";
import { formatCount, formatDateTime, formatInt } from "../../lib/format";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { deviceName } from "../dashboard/deviceStatus";
import { useDevices } from "../devices/useDevices";
import { IpLink } from "../ip/IpLink";
import { ACTIONS, actionText, CATEGORIES, collectChanges, EXPORT_LIMIT, fetchChanges, fieldText, target, type Change } from "./changes";

const NO_DEVICES: Device[] = [];
const SHOWN = 4;
const LONG = 240;

function Fields({ c }: { c: Change }) {
  const { t } = useT();
  const [all, setAll] = useState(false);
  const texts = c.fields.map((f) => fieldText(f, t));
  const cut = texts.length > SHOWN || texts.some((x) => x.length > LONG);
  const list = all ? texts : texts.slice(0, SHOWN).map((x) => (x.length > LONG ? `${x.slice(0, LONG)}…` : x));
  if (texts.length === 0) return <span className="text-xs text-muted">–</span>;
  return (
    <>
      <ul className="m-0 grid list-none gap-0.5 p-0 text-xs">
        {list.map((x, i) => <li key={i} className="break-words [overflow-wrap:anywhere]">{x}</li>)}
      </ul>
      {cut && (
        <Button variant="ghost" size="sm" className="-ml-2 h-6 px-2 text-xs" aria-expanded={all} onClick={() => setAll(!all)}>
          {t(all ? "changes.less" : "changes.more")}
        </Button>
      )}
    </>
  );
}

// Güvenlik duvarında kimin neyi değiştirdiği; cihazların yapılandırma loglarından.
export function ChangesPage() {
  const { t, lang } = useT();
  const { apiParams } = useGlobalFilter();
  const [params, setParams] = useSearchParams();
  const [f, setF] = useState({ user: "", category: "", action: "", q: params.get("q") ?? "" });
  const [exporting, setExporting] = useState(false);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const set = (p: Partial<typeof f>) => setF((x) => ({ ...x, ...p }));
  const path = params.get("path") ?? "";
  const obj = params.get("obj") ?? "";
  const filter = { ...f, q: useDeferredValue(f.q), path, obj };
  const base = apiParams.toString();
  const list = useInfiniteQuery({
    queryKey: ["changes", base, filter],
    queryFn: ({ pageParam }) => fetchChanges(new URLSearchParams(base), filter, pageParam, 100),
    initialPageParam: "",
    getNextPageParam: (p) => p.next || undefined,
    placeholderData: keepPreviousData,
    retry: false,
  });
  const devs = useDevices().data?.data ?? NO_DEVICES;
  const names = useMemo(() => new Map(devs.map((d) => [d.devid, deviceName(d)])), [devs]);
  const device = (id: string) => names.get(id) ?? id;
  const first = list.data?.pages[0];
  const rows = list.data?.pages.flatMap((p) => p.rows) ?? [];
  const known = first?.users ?? [];
  const users = f.user && !known.includes(f.user) ? [f.user, ...known] : known;
  const filtered = !!(f.user || f.category || f.action || f.q.trim() || path || obj);
  const totals = first?.totals;
  const clearObject = () =>
    setParams((p) => {
      const n = new URLSearchParams(p);
      n.delete("path");
      n.delete("obj");
      return n;
    }, { replace: true });

  const exportCsv = async () => {
    setExporting(true);
    setError("");
    setNotice("");
    try {
      const r = await collectChanges(new URLSearchParams(base), { ...f, path, obj });
      const cols: [TKey, (c: Change) => string][] = [
        ["changes.col.time", (c) => formatDateTime(c.at)],
        ["changes.col.user", (c) => c.user],
        ["changes.col.src", (c) => c.src],
        ["changes.col.via", (c) => c.via],
        ["changes.col.device", (c) => device(c.devid)],
        ["changes.col.vd", (c) => c.vd],
        ["changes.col.cat", (c) => t(`changes.c.${c.category}`)],
        ["changes.col.action", (c) => actionText(c.action, t)],
        ["changes.col.target", target],
        ["changes.col.fields", (c) => c.fields.map((x) => fieldText(x, t)).join("; ")],
      ];
      downloadText(`kyr-${t("changes.file")}.csv`, toCsv(cols.map(([k]) => t(k)), r.rows.map((c) => Object.fromEntries(cols.map(([k, get]) => [t(k), get(c)])))));
      if (r.more) setNotice(t("audit.exportCut", { n: formatInt(EXPORT_LIMIT) }));
    } catch (e) {
      setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("common.opFailed"));
    } finally {
      setExporting(false);
    }
  };

  const kpi = (n?: number) => (n === undefined ? "–" : formatCount(n));
  return (
    <section className="page grid content-start gap-4">
      <PageHeader icon={FileDiff} title={t("nav.changes")} summary={t("changes.summary")} />
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard icon={FileDiff} label={t("changes.kpi.count")} value={kpi(totals?.count)} />
        <StatCard icon={Users} tone="neutral" label={t("changes.kpi.users")} value={kpi(totals?.users)} />
        <StatCard icon={ListChecks} tone="warning" label={t("changes.kpi.policy")} value={kpi(totals?.policy)} />
        <StatCard icon={Trash2} tone={totals?.deleted ? "danger" : "neutral"} label={t("changes.kpi.deleted")} value={kpi(totals?.deleted)} />
      </div>
      <Panel
        title={t("nav.changes")}
        description={t("changes.desc")}
        testId="changes"
        bodyClassName="p-0 pt-3"
        isLoading={list.isLoading}
        error={list.data ? null : list.error}
        onRetry={() => void list.refetch()}
        aside={
          <Button variant="outline" size="sm" disabled={exporting || rows.length === 0} onClick={() => void exportCsv()}>
            <Download size={14} aria-hidden="true" />
            {t(exporting ? "audit.exporting" : "changes.csv")}
          </Button>
        }
      >
        <div className="grid gap-2 px-4 pb-3 sm:grid-cols-2 lg:grid-cols-4">
          <Input type="search" aria-label={t("changes.search")} placeholder={t("changes.search")} maxLength={200} value={f.q} onChange={(e) => set({ q: e.target.value })} />
          <NativeSelect aria-label={t("changes.col.user")} value={f.user} onChange={(e) => set({ user: e.target.value })}>
            <option value="">{t("changes.allUsers")}</option>
            {users.map((u) => <option key={u} value={u}>{u}</option>)}
          </NativeSelect>
          <NativeSelect aria-label={t("changes.col.cat")} value={f.category} onChange={(e) => set({ category: e.target.value })}>
            <option value="">{t("changes.allCats")}</option>
            {CATEGORIES.map((c) => <option key={c} value={c}>{t(`changes.c.${c}`)}</option>)}
          </NativeSelect>
          <NativeSelect aria-label={t("changes.col.action")} value={f.action} onChange={(e) => set({ action: e.target.value })}>
            <option value="">{t("changes.allActions")}</option>
            {ACTIONS.map((a) => <option key={a} value={a}>{t(`changes.a.${a}`)}</option>)}
          </NativeSelect>
        </div>
        {(path || obj) && (
          <div className="px-4 pb-3">
            <Button variant="outline" size="sm" onClick={clearObject} aria-label={t("changes.clearObject")}>
              {t("changes.only", { target: `${path} ${obj}`.trim() })}
              <X size={14} aria-hidden="true" />
            </Button>
          </div>
        )}
        {(error || (list.data && list.error)) && <div className="px-4 pb-3"><FormError>{error || translateServerMessage(list.error?.message ?? "", lang)}</FormError></div>}
        {notice && <p role="status" className="m-0 px-4 pb-3 text-sm text-muted">{notice}</p>}
        {rows.length === 0 ? (
          <EmptyState icon={<FileDiff size={24} />} title={t(filtered ? "changes.noMatch" : "changes.none")} body={t("changes.none.body")} />
        ) : (
          <div className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("changes.col.time")}</TableHead>
                  <TableHead>{t("changes.col.user")}</TableHead>
                  <TableHead>{t("changes.col.device")}</TableHead>
                  <TableHead>{t("changes.col.target")}</TableHead>
                  <TableHead>{t("changes.col.fields")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((c) => (
                  <TableRow key={c.id} data-testid="change-row">
                    <TableCell className="num whitespace-nowrap align-top text-sm">{formatDateTime(c.at)}</TableCell>
                    <TableCell className="align-top">
                      <div className="text-sm font-medium break-all">{c.user || "–"}</div>
                      <div className="flex flex-wrap gap-x-1.5 text-xs text-muted">{c.via}{c.src && <IpLink ip={c.src} />}</div>
                    </TableCell>
                    <TableCell className="align-top text-sm">
                      {device(c.devid)}
                      {c.vd && c.vd !== "root" && <span className="block text-xs text-muted">{c.vd}</span>}
                    </TableCell>
                    <TableCell className="min-w-56 align-top">
                      <div className="flex flex-wrap items-center gap-1.5 text-sm">
                        <Badge variant={c.action === "delete" ? "danger" : "neutral"}>{actionText(c.action, t)}</Badge>
                        {t(`changes.c.${c.category}`)}
                      </div>
                      {c.path !== "commit" && <div className="mono mt-0.5 max-w-96 text-xs text-muted [overflow-wrap:anywhere]">{target(c)}</div>}
                    </TableCell>
                    <TableCell className="min-w-64 max-w-xl align-top"><Fields c={c} /></TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            {list.hasNextPage && (
              <div className="flex justify-center p-3">
                <Button variant="outline" size="sm" disabled={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>
                  {t(list.isFetchingNextPage ? "common.loading" : "audit.more")}
                </Button>
              </div>
            )}
          </div>
        )}
      </Panel>
    </section>
  );
}
