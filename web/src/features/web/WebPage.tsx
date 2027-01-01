import type { ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link, useSearchParams } from "react-router";
import { Ban, Download, FileText, Globe2, MousePointerClick, Users, X } from "lucide-react";
import { apiGet } from "../../api/client";
import type { Envelope } from "../../api/types";
import { CopyBlock } from "../../components/CopyBlock";
import { Panel } from "../../components/Panel";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { Button } from "../../components/ui/button";
import { PageHeader } from "../../components/ui/page-header";
import { Segmented } from "../../components/ui/segmented";
import { StatCard } from "../../components/ui/stat-card";
import { EmptyState } from "../../components/ui/states";
import { Switch } from "../../components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../../components/ui/tabs";
import { BarList } from "../../components/ui/viz/BarList";
import { SparkArea } from "../../components/ui/viz/SparkArea";
import { useT } from "../../i18n";
import { downloadText, toCsv } from "../../lib/csv";
import { formatBytes, formatCount, formatDateTime, formatInt } from "../../lib/format";
import { filterToSearch } from "../../lib/filter";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { userLabel } from "../../lib/users";
import { isValidIp } from "../ip/useIpCard";
import { IpLink } from "../ip/IpLink";
import { LOG_CLI, type WebKind, type WebOverview, type WebUrl, type WebUser } from "./web";

const TABS = ["sites", "users", "urls"] as const;
type Tab = (typeof TABS)[number];
const FILTERS = ["who", "site", "cat"] as const;

const linkCls = "border-0 bg-transparent p-0 text-left text-sm font-medium text-fg shadow-none hover:underline focus-visible:outline-2 focus-visible:outline-accent";

function Blocked({ n }: { n: number }) {
  return <TableCell className={n > 0 ? "num text-right text-danger-text" : "num text-right text-muted"}>{formatCount(n)}</TableCell>;
}

function Urls({ params }: { params: Record<string, string> }) {
  const { t } = useT();
  const { apiParams } = useGlobalFilter();
  const p = new URLSearchParams(apiParams);
  for (const [k, v] of Object.entries(params)) p.set(k, v);
  const q = useQuery({ queryKey: ["web-urls", p.toString()], queryFn: () => apiGet<Envelope<WebUrl[]>>("/api/web/urls", p), retry: false });
  const rows = q.data?.data ?? [];
  return (
    <Panel title={t("web.urls")} description={t("web.urls.desc")} testId="web-urls" isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty={rows.length === 0} emptyText={t("web.urls.empty")} bodyClassName="p-0 pt-3">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t("web.url")}</TableHead>
            <TableHead className="text-right">{t("web.visits")}</TableHead>
            <TableHead className="text-right">{t("web.blocked")}</TableHead>
            <TableHead className="text-right">{t("web.users")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((r) => (
            <TableRow key={r.url}>
              <TableCell className="mono max-w-xl break-all text-xs">{r.url}</TableCell>
              <TableCell className="num text-right">{formatInt(r.count)}</TableCell>
              <Blocked n={r.blocked} />
              <TableCell className="num text-right">{formatInt(r.users)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </Panel>
  );
}

// Kayıt gelmiyorsa neyin açılması gerektiğini anlatır.
function Setup() {
  const { t } = useT();
  return (
    <div data-testid="web-setup" className="grid gap-4 rounded-card border border-border bg-surface p-4">
      <EmptyState icon={<Globe2 size={24} />} title={t("web.none")} body={t("web.none.body")} />
      <details className="text-sm" open>
        <summary className="cursor-pointer font-medium">{t("web.setup")}</summary>
        <ol className="my-3 grid gap-1 pl-5 text-muted">
          <li>{t("web.setup.1")}</li>
          <li>{t("web.setup.2")}</li>
          <li>{t("web.setup.3")}</li>
          <li>{t("web.setup.4")}</li>
        </ol>
        <CopyBlock text={LOG_CLI} label={t("web.setup")} />
        <p className="mb-0 mt-3">{t("web.setup.pan")}</p>
      </details>
    </div>
  );
}

export function WebPage() {
  const { t } = useT();
  const [params, setParams] = useSearchParams();
  const { filter } = useGlobalFilter();
  const tab: Tab = TABS.find((x) => x === params.get("tab")) ?? "sites";
  const set = (o: Record<string, string | null>) =>
    setParams((p) => {
      const n = new URLSearchParams(p);
      for (const [k, v] of Object.entries(o)) {
        if (v === null) n.delete(k);
        else n.set(k, v);
      }
      return n;
    });
  const extra: Record<string, string> = {};
  for (const k of [...FILTERS, "kind", "blocked"]) if (params.get(k)) extra[k] = params.get(k)!;
  const q = useOverviewQuery<WebOverview>("/api/web/overview", extra);
  const d = q.data?.data;
  // Site trafiği yavaş hesaplanır: sayfa beklemez, sütun sonradan dolar. Süzgeç değişince eski değer gösterilmez.
  const { apiParams } = useGlobalFilter();
  const bytesParams = new URLSearchParams(apiParams);
  for (const [k, v] of Object.entries(extra)) bytesParams.set(k, v);
  const scope = JSON.stringify([extra, apiParams.getAll("devid")]);
  const bytesQ = useQuery({
    queryKey: ["web-bytes", scope, bytesParams.toString()],
    queryFn: () => apiGet<Envelope<Record<string, number>>>("/api/web/bytes", bytesParams),
    enabled: !!d?.sized && !q.isPlaceholderData,
    placeholderData: (prev, prevQ) => (prevQ?.queryKey[1] === scope ? prev : undefined),
    retry: false,
  });
  const siteBytes = bytesQ.data?.data;
  const sized = !!d?.sized && !bytesQ.isError;
  const sources = (["web", "dns", "app"] as const).filter((k) => (d?.kinds[k] ?? 0) > 0);
  const traffic = (d?.kinds.traffic ?? 0) > 0;
  const filtered = FILTERS.some((k) => params.get(k)) || params.get("blocked") === "1";
  const none = !!d && sources.length === 0 && !traffic;
  const hasUser = (d?.users ?? []).some((u) => !isValidIp(u.key));
  const who = params.get("who");
  const report = filterToSearch(filter);
  report.set("tpl", "user");
  if (who) report.set("who", who);
  const chip = (k: (typeof FILTERS)[number]) => {
    const v = params.get(k);
    if (!v) return null;
    const label = k === "who" && d?.identity?.name ? `${d.identity.name} (${v})` : v;
    return (
      <Button key={k} variant="outline" size="sm" aria-label={t("web.clear", { v: label })} onClick={() => set({ [k]: null })}>
        {t(`web.f.${k}`)}: {label}
        <X size={12} aria-hidden="true" />
      </Button>
    );
  };
  const exportCsv = () => {
    if (!d) return;
    if (tab === "users") downloadText("web-kullanicilar.csv", toCsv(["user", "name", "department", "host", "visits", "blocked", "sites", "bytes"], d.users.map((u) => ({ ...u, user: u.key, visits: u.count }))));
    else downloadText("web-siteler.csv", toCsv(["site", "category", "visits", "blocked", "users", ...(siteBytes ? ["bytes"] : [])], d.sites.map((s) => ({ ...s, bytes: siteBytes?.[s.key] ?? 0, site: s.key, category: s.cat, visits: s.count }))));
  };
  const panel = { isLoading: q.isLoading, error: q.error, onRetry: () => void q.refetch(), bodyClassName: "p-0 pt-3" };
  let content: ReactNode;
  if (none) content = <Setup />;
  else
    content = (
      <>
        <div className="flex flex-wrap items-center gap-2">
          {sources.length > 1 && d && (
            <Segmented<WebKind> label={t("web.source")} value={d.kind} onChange={(v) => set({ kind: v })} options={sources.map((k) => ({ value: k, label: t(`web.kind.${k}`) }))} />
          )}
          <label className="flex items-center gap-2 text-sm">
            <Switch checked={params.get("blocked") === "1"} onCheckedChange={(v) => set({ blocked: v ? "1" : null })} />
            {t("web.onlyBlocked")}
          </label>
          {FILTERS.map(chip)}
        </div>
        <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
          <StatCard icon={MousePointerClick} label={t("web.visits")} value={d ? formatCount(d.totals.count) : "–"} />
          <StatCard icon={Globe2} onClick={() => set({ tab: null })} label={t("web.sites")} value={d ? formatCount(d.totals.sites) : "–"} />
          <StatCard icon={Users} onClick={() => set({ tab: "users" })} label={t("web.users")} value={d ? formatCount(d.totals.users) : "–"} />
          <StatCard icon={Ban} tone={d?.totals.blocked ? "danger" : "success"} label={t("web.blocked")} value={d ? formatCount(d.totals.blocked) : "–"} />
        </div>
        {who && d?.identity && (
          <Panel title={d.identity.name || d.identity.host || who} testId="web-identity" aside={
            <Link to={`/reports?${report.toString()}`} className="inline-flex items-center gap-1.5 text-sm">
              <FileText size={14} aria-hidden="true" />
              {t("web.userReport")}
            </Link>
          } bodyClassName="grid gap-4 p-4 md:grid-cols-2">
            <dl className="m-0 grid grid-cols-[auto_1fr] content-start gap-x-4 gap-y-1 text-sm">
              {([["web.account", who], ["web.dept", d.identity.department], ["web.titleCol", d.identity.title], ["web.mail", d.identity.mail], ["web.host", d.identity.host]] as const)
                .filter(([, v]) => v)
                .map(([k, v]) => (
                  <div key={k} className="contents">
                    <dt className="text-muted">{t(k)}</dt>
                    <dd className="m-0 break-all">{v}</dd>
                  </div>
                ))}
            </dl>
            {d.apps.length > 0 && (
              <div>
                <h3 className="m-0 mb-2 text-sm font-medium">{t("web.apps")}</h3>
                <BarList aria-label={t("web.apps")} valueFormatter={formatBytes} data={d.apps.slice(0, 8).map((a) => ({ name: a.key, value: a.bytes }))} />
              </div>
            )}
          </Panel>
        )}
        <Tabs value={tab} onValueChange={(v) => set({ tab: v === "sites" ? null : v })}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <TabsList aria-label={t("web.title")}>
              {TABS.map((x) => <TabsTrigger key={x} value={x}>{t(`web.tab.${x}`)}</TabsTrigger>)}
            </TabsList>
            {tab !== "urls" && (
              <Button variant="outline" size="sm" disabled={!d || (tab === "sites" && sized && !siteBytes)} onClick={exportCsv}>
                <Download size={14} aria-hidden="true" />
                {t("web.csv")}
              </Button>
            )}
          </div>
          <TabsContent value="sites" className="grid items-start gap-4 lg:grid-cols-3">
            <Panel title={t("web.topSites")} description={t("web.topSites.desc")} testId="web-sites" className="lg:col-span-2" {...panel} empty={!d?.sites.length} emptyText={t(filtered ? "web.noMatch" : "web.noVisits")}>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("web.site")}</TableHead>
                    <TableHead className="text-right">{t("web.visits")}</TableHead>
                    <TableHead className="text-right">{t("web.blocked")}</TableHead>
                    <TableHead className="text-right">{t("web.users")}</TableHead>
                    {sized && <TableHead className="text-right" title={t("web.approx")}>{t("web.bytes")} ≈</TableHead>}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {d?.sites.map((s) => (
                    <TableRow key={s.key}>
                      <TableCell>
                        <button type="button" className={linkCls} onClick={() => set({ site: s.key, tab: "users" })}>{s.key}</button>
                        {s.cat && <div className="text-xs text-muted">{s.cat}</div>}
                      </TableCell>
                      <TableCell className="num text-right">{formatCount(s.count)}</TableCell>
                      <Blocked n={s.blocked} />
                      <TableCell className="num text-right">{formatInt(s.users)}</TableCell>
                      {sized && <TableCell className="num text-right">{!siteBytes ? "…" : siteBytes[s.key] ? formatBytes(siteBytes[s.key]) : "—"}</TableCell>}
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </Panel>
            <div className="grid gap-4">
              {!who && (
                <Panel
                  title={t("web.topUsers")}
                  testId="web-top-users"
                  {...panel}
                  bodyClassName="p-4 pt-3"
                  empty={!d?.users.some((u) => u.count > 0)}
                  emptyText={t(filtered ? "web.noMatch" : "web.noVisits")}
                  aside={<Button variant="ghost" size="sm" onClick={() => set({ tab: "users" })}>{t("web.allUsers")}</Button>}
                >
                  <BarList aria-label={t("web.topUsers")} valueFormatter={formatCount} data={(d?.users ?? []).filter((u) => u.count > 0).slice(0, 10).map((u) => ({ id: u.key, name: userLabel(u).title, value: u.count, onClick: () => set({ who: u.key }) }))} />
                </Panel>
              )}
              <Panel title={t("web.cats")} testId="web-cats" {...panel} bodyClassName="p-4 pt-3" empty={!d?.cats.length} emptyText={t("web.noCats")}>
                <BarList aria-label={t("web.cats")} valueFormatter={formatCount} data={(d?.cats ?? []).map((c) => ({ name: c.key, value: c.count, onClick: () => set({ cat: c.key }) }))} />
              </Panel>
              {(d?.series.length ?? 0) > 1 && (
                <Panel title={t("web.trend")} bodyClassName="p-4 pt-3">
                  <SparkArea data={d!.series.map((x) => x[1])} height={80} />
                  <div className="num mt-1 flex justify-between text-xs text-muted">
                    <span>{formatDateTime(d!.series[0][0])}</span>
                    <span>{formatDateTime(d!.series[d!.series.length - 1][0])}</span>
                  </div>
                </Panel>
              )}
            </div>
          </TabsContent>
          <TabsContent value="users" className="grid gap-3">
            {d && d.users.length > 0 && !hasUser && <p className="m-0 rounded-control border border-border bg-surface-2 px-3 py-2 text-sm text-muted">{t("web.noNames")}</p>}
            <Panel title={t("web.byUser")} description={t("web.byUser.desc")} testId="web-users" {...panel} empty={!d?.users.length} emptyText={t(filtered ? "web.noMatch" : "web.noVisits")}>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("web.user")}</TableHead>
                    <TableHead>{t("web.dept")}</TableHead>
                    <TableHead className="text-right">{t("web.visits")}</TableHead>
                    <TableHead className="text-right">{t("web.sites")}</TableHead>
                    <TableHead className="text-right">{t("web.blocked")}</TableHead>
                    <TableHead className="text-right">{t("web.bytes")}</TableHead>
                    <TableHead>{t("web.last")}</TableHead>
                    <TableHead><span className="sr-only">{t("web.openIp")}</span></TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {d?.users.map((u) => {
                    const l = userLabel(u);
                    const ip = isValidIp(u.key) ? u.key : u.ips[0];
                    return (
                      <TableRow key={u.key}>
                        <TableCell>
                          <button type="button" className={linkCls} onClick={() => set({ who: u.key, tab: null })}>{l.title}</button>
                          {l.sub && <div className="text-xs text-muted">{l.sub}</div>}
                        </TableCell>
                        <TableCell className="text-sm text-muted">{u.department || "—"}</TableCell>
                        <TableCell className="num text-right">{formatCount(u.count)}</TableCell>
                        <TableCell className="num text-right">{formatInt(u.sites)}</TableCell>
                        <Blocked n={u.blocked} />
                        <TableCell className="num text-right">{u.bytes ? formatBytes(u.bytes) : "—"}</TableCell>
                        <TableCell className="num whitespace-nowrap text-xs text-muted">{formatDateTime(u.last)}</TableCell>
                        <TableCell className="text-right">{ip && <IpLink ip={ip} bare />}</TableCell>
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            </Panel>
          </TabsContent>
          <TabsContent value="urls"><Urls params={extra} /></TabsContent>
        </Tabs>
      </>
    );
  return (
    <section className="page grid content-start gap-4">
      <PageHeader
        icon={Globe2}
        title={t("web.title")}
        summary={t("web.summary")}
      />
      {content}
    </section>
  );
}
