import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router";
import { RefreshCw, ScrollText, ShieldCheck, Trash2 } from "lucide-react";
import { apiDelete, apiGet, apiPost, apiPut } from "../../api/client";
import type { Envelope } from "../../api/types";
import { useMe } from "../../app/useMe";
import { ConfirmDialog } from "../../components/ConfirmDialog";
import { Panel } from "../../components/Panel";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Field, FormError } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { StatCard } from "../../components/ui/stat-card";
import { EmptyState } from "../../components/ui/states";
import { Switch } from "../../components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { toast } from "../../components/ui/toaster";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { filterToSearch } from "../../lib/filter";
import { formatAgo, formatDateTime, formatInt } from "../../lib/format";
import { logQueryToSearch } from "../../lib/logQuery";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { useNow } from "../../lib/useNow";
import { IpLink } from "../ip/IpLink";

type Kind = "botnet" | "criminal" | "attacker" | "tor" | "custom";
type Match = { value: string; domain: boolean; lists: string[]; kind: Kind; out: number; out_passed: number; in: number; in_passed: number; bytes: number; last: number };
type Matches = { items: Match[]; contacted: number; contacted_passed: number; inbound: number; inbound_passed: number };
type Contact = { devid: string; host: string; user: string; value: string; domain: boolean; lists: string[]; kind: Kind; sessions: number; passed: number; weak: boolean; services: string; last: number };
type Contacts = { items: Contact[]; total: number; weak: number; clipped: boolean; seen: Record<string, { sessions: number; passed: number }> };
type Source = { id: string; name: string; kind: Kind; home: string; host: string; custom: boolean; enabled: boolean; entries: number; updated: number; error: string };
type Status = { enabled: boolean; running: boolean; lists: Source[] };

const KEY = ["intel"];
const SERIOUS = new Set<Kind>(["botnet", "criminal", "custom"]);
const kindKey = (k: Kind): TKey => `intel.kind.${k}`;

function Counts({ total, passed, calm = false }: { total: number; passed: number; calm?: boolean }) {
  const { t } = useT();
  if (total === 0) return <span className="text-muted">—</span>;
  return (
    <>
      <span className="num font-medium">{formatInt(total)}</span>
      <div className={passed === 0 ? "text-xs text-success-text" : calm ? "text-xs text-muted" : "text-xs text-danger-text"}>{passed > 0 ? t("intel.passed", { n: formatInt(passed) }) : t("intel.allBlocked")}</div>
    </>
  );
}

function ListCell({ kind, lists }: { kind: Kind; lists: string[] }) {
  const { t } = useT();
  return (
    <TableCell>
      <Badge variant={SERIOUS.has(kind) ? "danger" : "warning"}>{t(kindKey(kind))}</Badge>
      <div className="mt-0.5 text-xs text-muted">{lists.join(", ")}</div>
    </TableCell>
  );
}

function ContactsPanel({ q }: { q: ReturnType<typeof useOverviewQuery<Contacts>> }) {
  const { t } = useT();
  const { filter } = useGlobalFilter();
  const now = useNow(60_000);
  const d = q.data?.data;
  const rows = d?.items ?? [];
  const logs = (c: Contact) => {
    const filters = [{ field: "srcip", op: "eq" as const, value: c.host }];
    if (!c.domain) filters.push({ field: "dstip", op: "eq", value: c.value });
    return `/logs?${logQueryToSearch({ filters, q: c.domain ? c.value : "", cols: [] }, filterToSearch(filter)).toString()}`;
  };
  return (
    <Panel title={t("intel.hosts")} description={t(d?.clipped ? "intel.hosts.clipped" : "intel.hosts.desc")} testId="intel-hosts" isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} bodyClassName="p-0 pt-3">
      {rows.length === 0 ? (
        <EmptyState icon={<ShieldCheck size={24} />} title={t("intel.hosts.none")} body={t("intel.hosts.none.body")} />
      ) : (
        <>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("intel.host")}</TableHead>
                <TableHead>{t("intel.address")}</TableHead>
                <TableHead>{t("intel.list")}</TableHead>
                <TableHead>{t("intel.service")}</TableHead>
                <TableHead>{t("intel.sessions")}</TableHead>
                <TableHead>{t("anom.last")}</TableHead>
                <TableHead><span className="sr-only">{t("anom.openLogs")}</span></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((c) => (
                <TableRow key={`${c.devid}|${c.host}|${c.value}`}>
                  <TableCell>
                    <IpLink ip={c.host} />
                    {c.user && <div className="text-xs text-muted">{c.user}</div>}
                  </TableCell>
                  <TableCell>{c.domain ? <span className="mono break-all text-xs">{c.value}</span> : <IpLink ip={c.value} />}</TableCell>
                  <ListCell kind={c.kind} lists={c.lists} />
                  <TableCell className="text-sm">
                    {c.services || "—"}
                    {c.weak && <div className="text-xs text-muted">{t("intel.weak")}</div>}
                  </TableCell>
                  <TableCell><Counts total={c.sessions} passed={c.passed} calm={c.weak} /></TableCell>
                  <TableCell className="num whitespace-nowrap text-sm">{formatAgo(Math.min(c.last, now), now)}</TableCell>
                  <TableCell className="text-right">
                    <Link to={logs(c)} aria-label={t("intel.logsOf", { v: `${c.host} → ${c.value}` })} title={t("anom.openLogs")} className="inline-flex text-accent-text"><ScrollText size={16} aria-hidden="true" /></Link>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          {d && d.total > rows.length && <p className="m-0 px-4 py-3 text-xs text-muted">{t("intel.hosts.limited", { n: formatInt(rows.length), total: formatInt(d.total) })}</p>}
        </>
      )}
    </Panel>
  );
}

// seen: ağdan dışarı giden bağlantıların oturum sayıları; varsa kayıt sayısının yerine gösterilir.
function MatchesPanel({ q, ready, seen }: { q: ReturnType<typeof useOverviewQuery<Matches>>; ready: boolean; seen?: Contacts["seen"] }) {
  const { t } = useT();
  const { filter } = useGlobalFilter();
  const now = useNow(60_000);
  const rows = q.data?.data.items ?? [];
  const total = q.data ? q.data.data.items.length : 0;
  const logs = (m: Match) => {
    const field = m.out > 0 ? "dstip" : "srcip";
    return `/logs?${logQueryToSearch({ filters: m.domain ? [] : [{ field, op: "eq", value: m.value }], q: m.domain ? m.value : "", cols: [] }, filterToSearch(filter)).toString()}`;
  };
  return (
    <Panel title={t("intel.matches")} description={t("intel.matches.desc")} testId="intel-matches" isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} bodyClassName="p-0 pt-3">
      {rows.length === 0 ? (
        <EmptyState icon={<ShieldCheck size={24} />} title={t(ready ? "intel.none" : "intel.notReady")} body={t(ready ? "intel.none.body" : "intel.notReady.body")} />
      ) : (
        <>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("intel.address")}</TableHead>
                <TableHead>{t("intel.list")}</TableHead>
                <TableHead>{t("intel.out")}</TableHead>
                <TableHead>{t("intel.in")}</TableHead>
                <TableHead>{t("anom.last")}</TableHead>
                <TableHead><span className="sr-only">{t("anom.openLogs")}</span></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((m) => (
                <TableRow key={m.value}>
                  <TableCell>{m.domain ? <span className="mono break-all text-xs">{m.value}</span> : <IpLink ip={m.value} />}</TableCell>
                  <ListCell kind={m.kind} lists={m.lists} />
                  <TableCell><Counts total={seen?.[m.value]?.sessions ?? m.out} passed={seen?.[m.value]?.passed ?? m.out_passed} /></TableCell>
                  <TableCell><Counts total={m.in} passed={m.in_passed} /></TableCell>
                  <TableCell className="num whitespace-nowrap text-sm">{formatAgo(Math.min(m.last, now), now)}</TableCell>
                  <TableCell className="text-right">
                    <Link to={logs(m)} aria-label={t("intel.logsOf", { v: m.value })} title={t("anom.openLogs")} className="inline-flex text-accent-text"><ScrollText size={16} aria-hidden="true" /></Link>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          {total >= 200 && <p className="m-0 px-4 py-3 text-xs text-muted">{t("intel.limited", { n: formatInt(total) })}</p>}
        </>
      )}
    </Panel>
  );
}

function AddList({ onDone }: { onDone: () => void }) {
  const { t, lang } = useT();
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const add = useMutation({
    mutationFn: () => apiPost("/api/intel/lists", { name: name.trim(), url: url.trim() }),
    onSuccess: () => {
      setName("");
      setUrl("");
      toast.success(t("intel.added"));
      onDone();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    add.mutate();
  };
  return (
    <form onSubmit={submit} className="grid gap-3 border-t border-border p-4">
      <h3 className="m-0 text-sm font-semibold">{t("intel.add.title")}</h3>
      <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
        <Field label={t("intel.add.name")} htmlFor="intel-name"><Input id="intel-name" maxLength={60} value={name} onChange={(e) => setName(e.target.value)} /></Field>
        <Field label={t("intel.add.url")} htmlFor="intel-url" help={t("intel.add.help")}><Input id="intel-url" type="url" autoComplete="off" value={url} placeholder="https://" onChange={(e) => setUrl(e.target.value)} /></Field>
      </div>
      {add.error && <FormError>{translateServerMessage(add.error.message, lang)}</FormError>}
      <div><Button type="submit" size="sm" disabled={!name.trim() || !url.trim() || add.isPending}>{t("intel.add.do")}</Button></div>
    </form>
  );
}

function Sources({ q }: { q: { data?: Envelope<Status>; isLoading: boolean; error: Error | null; refetch: () => unknown } }) {
  const { t, lang } = useT();
  const { isAdmin } = useMe();
  const qc = useQueryClient();
  const [removing, setRemoving] = useState<Source | null>(null);
  const st = q.data?.data;
  const refresh = () => Promise.all([qc.invalidateQueries({ queryKey: KEY }), ...["matches", "contacts"].map((p) => qc.invalidateQueries({ queryKey: ["overview", `/api/intel/${p}`] }))]);
  const fail = (e: Error) => toast.error(translateServerMessage(e.message, lang));
  const save = useMutation({ mutationFn: (b: { enabled: boolean; lists?: Record<string, boolean> }) => apiPut("/api/intel", b), onError: fail, onSettled: refresh });
  const update = useMutation({ mutationFn: () => apiPost("/api/intel/update"), onSuccess: () => toast.success(t("intel.updating")), onError: fail, onSettled: refresh });
  const remove = useMutation({ mutationFn: (id: string) => apiDelete(`/api/intel/lists/${encodeURIComponent(id)}`), onSuccess: () => toast.success(t("intel.removed")), onError: fail, onSettled: refresh });
  const on = !!st?.enabled;
  return (
    <Panel
      title={t("intel.sources")}
      description={t("intel.sources.desc")}
      testId="intel-sources"
      isLoading={q.isLoading}
      error={q.error}
      onRetry={() => void q.refetch()}
      bodyClassName="p-0 pt-3"
      aside={
        isAdmin && st && (
          <div className="flex flex-wrap items-center gap-3">
            <label className="flex items-center gap-2 text-sm">
              <Switch checked={on} disabled={save.isPending} onCheckedChange={(v) => save.mutate({ enabled: v })} aria-label={t("intel.enabled")} />
              {t("intel.enabled")}
            </label>
            <Button variant="outline" size="sm" disabled={!on || st.running || update.isPending} onClick={() => update.mutate()}>
              <RefreshCw size={14} aria-hidden="true" className={st.running ? "animate-spin" : undefined} />
              {t("geoip.updateNow")}
            </Button>
          </div>
        )
      }
    >
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t("intel.list")}</TableHead>
            <TableHead>{t("intel.kind")}</TableHead>
            <TableHead>{t("intel.entries")}</TableHead>
            <TableHead>{t("intel.updated")}</TableHead>
            <TableHead>{t("intel.use")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {st?.lists.map((l) => (
            <TableRow key={l.id}>
              <TableCell>
                {l.home ? <a href={l.home} target="_blank" rel="noopener noreferrer" className="text-sm font-medium text-accent-text">{l.name}</a> : <span className="text-sm font-medium">{l.name}</span>}
                <div className="text-xs text-muted">{l.host}</div>
                {l.enabled && on && l.error && <div role="status" className="text-xs text-danger-text">{translateServerMessage(l.error, lang)}</div>}
              </TableCell>
              <TableCell className="text-sm">{t(kindKey(l.kind))}</TableCell>
              <TableCell className="num">{l.updated ? formatInt(l.entries) : "—"}</TableCell>
              <TableCell className="num whitespace-nowrap text-sm">{l.updated ? formatDateTime(l.updated) : t("intel.never")}</TableCell>
              <TableCell>
                <div className="flex items-center gap-2">
                  {isAdmin ? (
                    <Switch checked={l.enabled} disabled={!on || save.isPending} onCheckedChange={(v) => save.mutate({ enabled: on, lists: { [l.id]: v } })} aria-label={t("intel.useOf", { v: l.name })} />
                  ) : (
                    <Badge variant={l.enabled && on ? "success" : "neutral"}>{t(l.enabled && on ? "intel.on" : "intel.off")}</Badge>
                  )}
                  {isAdmin && l.custom && (
                    <Button variant="ghost" size="sm" aria-label={t("lists.removeOf", { v: l.name })} onClick={() => setRemoving(l)}><Trash2 size={14} aria-hidden="true" /></Button>
                  )}
                </div>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {isAdmin && on && <AddList onDone={() => void refresh()} />}
      {removing && (
        <ConfirmDialog
          title={t("intel.remove.title")}
          message={t("intel.remove.msg", { v: removing.name })}
          confirmLabel={t("common.delete")}
          onClose={() => setRemoving(null)}
          onConfirm={() => {
            remove.mutate(removing.id);
            setRemoving(null);
          }}
        />
      )}
    </Panel>
  );
}

// Tehdit listeleri: listelerdeki adreslerle seçili aralıkta kurulan bağlantılar ve listelerin durumu.
export function IntelTab() {
  const { t } = useT();
  const status = useQuery({
    queryKey: KEY,
    queryFn: () => apiGet<Envelope<Status>>("/api/intel"),
    refetchInterval: (query) => (query.state.data?.data.running ? 3000 : 60_000),
    retry: false,
  });
  const st = status.data?.data;
  // Listeler inince eşleşmeler yeniden sorgulanır (anahtar son güncelleme anını taşır).
  const stamp = st ? String(st.lists.reduce((m, l) => Math.max(m, l.updated), 0)) : "0";
  const q = useOverviewQuery<Matches>("/api/intel/matches", { v: stamp });
  const contacts = useOverviewQuery<Contacts>("/api/intel/contacts", { v: stamp });
  const d = q.data?.data;
  // Kısaltılmış aralığın oturumları bütün aralığın kayıtlarının yerine geçmez.
  const seen = contacts.data?.data.clipped ? undefined : contacts.data?.data.seen;
  const contactedPassed = seen ? Object.values(seen).filter((s) => s.passed > 0).length : d?.contacted_passed;
  const entries = st?.enabled ? st.lists.reduce((n, l) => n + (l.enabled ? l.entries : 0), 0) : 0;
  const n = (v: number | undefined) => (v === undefined ? "–" : formatInt(v));
  return (
    <>
      <p className="m-0 text-sm text-muted">{t("intel.help")}</p>
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard data-testid="intel-contacted" label={t("intel.kpi.contacted")} value={n(d?.contacted)} />
        <StatCard data-testid="intel-contacted-passed" label={t("intel.kpi.contactedPassed")} value={<span className={contactedPassed ? "text-danger-text" : undefined}>{n(contactedPassed)}</span>} />
        <StatCard data-testid="intel-inbound-passed" label={t("intel.kpi.inboundPassed")} value={n(d?.inbound_passed)} />
        <StatCard data-testid="intel-entries" label={t("intel.kpi.entries")} value={st ? formatInt(entries) : "–"} />
      </div>
      {entries > 0 && <ContactsPanel q={contacts} />}
      <MatchesPanel q={q} ready={entries > 0} seen={seen} />
      <Sources q={status} />
    </>
  );
}
