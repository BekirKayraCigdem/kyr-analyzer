import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSearchParams } from "react-router";
import { Ban as BanIcon, Building2, Globe, Hourglass, PlugZap, ShieldCheck } from "lucide-react";
import { apiDelete, apiGet, apiPost } from "../../api/client";
import type { Envelope } from "../../api/types";
import { useMe } from "../../app/useMe";
import { ConfirmDialog } from "../../components/ConfirmDialog";
import { Panel } from "../../components/Panel";
import { SeverityBadge } from "../../components/SeverityBadge";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Dialog, DialogContent, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { Field, FormError } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { PageHeader } from "../../components/ui/page-header";
import { StatCard } from "../../components/ui/stat-card";
import { EmptyState } from "../../components/ui/states";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../../components/ui/tabs";
import { Textarea } from "../../components/ui/textarea";
import { toast } from "../../components/ui/toaster";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatAgo, formatDateTime, formatInt } from "../../lib/format";
import { useNow } from "../../lib/useNow";
import { kindTitle } from "../anomalies/anomaly";
import { IpLink } from "../ip/IpLink";
import { BANS_KEY, HOURS, type Ban, type BanState, type Candidate, type Scope } from "./bans";
import { BanSettings } from "./BanSettings";
import { ConnectGuide } from "./ConnectGuide";

const TABS = ["public", "local", "history", "settings", "connect"] as const;
type T = ReturnType<typeof useT>["t"];

export function hoursLabel(h: number, t: T): string {
  if (h === 0) return t("bans.forever");
  return h % 24 === 0 ? t("bans.days", { n: formatInt(h / 24) }) : t("bans.hours", { n: formatInt(h) });
}

function Address({ ip, host }: { ip: string; host: string }) {
  return (
    <>
      <IpLink ip={ip} bare={!!host} />
      {host && <div className="text-xs text-muted">{host}</div>}
    </>
  );
}

function BanForm({ ips, onClose }: { ips: string; onClose: () => void }) {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [text, setText] = useState(ips);
  const [hours, setHours] = useState("24");
  const [note, setNote] = useState("");
  const add = useMutation({
    mutationFn: () => apiPost<Envelope<{ added: number }>>("/api/bans", { ips: text.split(/[\s,;]+/).filter(Boolean), hours: Number(hours), note: note.trim() }),
    onSuccess: (r) => {
      toast.success(t("bans.added", { n: formatInt(r.data.added) }));
      onClose();
    },
    onSettled: () => qc.invalidateQueries({ queryKey: BANS_KEY }),
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    add.mutate();
  };
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent aria-describedby={undefined}>
        <DialogTitle>{t("bans.add")}</DialogTitle>
        <form onSubmit={submit} className="grid gap-3">
          <Field label={t("bans.addresses")} htmlFor="ban-ips" help={t("bans.addresses.help")}>
            <Textarea id="ban-ips" rows={3} className="mono" value={text} onChange={(e) => setText(e.target.value)} placeholder={"203.0.113.7\n198.51.100.0/24"} />
          </Field>
          <Field label={t("bans.duration")} htmlFor="ban-hours">
            <NativeSelect id="ban-hours" value={hours} onChange={(e) => setHours(e.target.value)}>
              {HOURS.map((h) => <option key={h} value={h}>{hoursLabel(h, t)}</option>)}
            </NativeSelect>
          </Field>
          <Field label={t("anom.note")} htmlFor="ban-note">
            <Input id="ban-note" maxLength={200} value={note} onChange={(e) => setNote(e.target.value)} />
          </Field>
          {add.error && <FormError>{translateServerMessage(add.error.message, lang)}</FormError>}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>{t("common.dismiss")}</Button>
            <Button type="submit" disabled={text.trim() === "" || add.isPending}>{t("bans.ban")}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function reason(b: Ban, t: T): string {
  return b.source === "manual" ? t("bans.manual") : kindTitle(b.kind, t);
}

function ActiveTable({ rows, isAdmin, onRelease }: { rows: Ban[]; isAdmin: boolean; onRelease: (b: Ban) => void }) {
  const { t } = useT();
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t("bans.address")}</TableHead>
          <TableHead>{t("bans.reason")}</TableHead>
          <TableHead>{t("bans.start")}</TableHead>
          <TableHead>{t("bans.end")}</TableHead>
          {isAdmin && <TableHead><span className="sr-only">{t("bans.release")}</span></TableHead>}
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((b) => (
          <TableRow key={b.id}>
            <TableCell><Address ip={b.ip} host={b.host} /></TableCell>
            <TableCell>
              {reason(b, t)}
              <div className="text-xs text-muted">{[b.level > 1 ? t("bans.level", { n: formatInt(b.level) }) : "", b.note, b.created_by].filter(Boolean).join(" · ")}</div>
            </TableCell>
            <TableCell className="num whitespace-nowrap text-xs text-muted">{formatDateTime(b.created_at)}</TableCell>
            <TableCell className="num whitespace-nowrap text-xs">{b.expires_at ? formatDateTime(b.expires_at) : <Badge>{t("bans.forever")}</Badge>}</TableCell>
            {isAdmin && (
              <TableCell className="text-right">
                <Button variant="outline" size="sm" aria-label={t("bans.releaseOf", { ip: b.ip })} onClick={() => onRelease(b)}>{t("bans.release")}</Button>
              </TableCell>
            )}
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

function Candidates({ rows, isAdmin, onBan }: { rows: Candidate[]; isAdmin: boolean; onBan: (ip: string) => void }) {
  const { t } = useT();
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t("bans.address")}</TableHead>
          <TableHead>{t("anom.colSev")}</TableHead>
          <TableHead>{t("bans.reason")}</TableHead>
          <TableHead>{t("bans.why")}</TableHead>
          {isAdmin && <TableHead><span className="sr-only">{t("bans.ban")}</span></TableHead>}
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((c) => (
          <TableRow key={c.ip}>
            <TableCell><Address ip={c.ip} host={c.host} /></TableCell>
            <TableCell><SeverityBadge level={c.severity} /></TableCell>
            <TableCell>
              {kindTitle(c.kind, t)}
              <div className="num text-xs text-muted">{formatDateTime(c.last)}</div>
            </TableCell>
            <TableCell className="text-sm text-muted">{t(`bans.why.${c.why}` as TKey)}</TableCell>
            {isAdmin && (
              <TableCell className="text-right">
                {c.why !== "protected" && <Button variant="outline" size="sm" aria-label={t("bans.banOf", { ip: c.ip })} onClick={() => onBan(c.ip)}>{t("bans.ban")}</Button>}
              </TableCell>
            )}
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

export function BansPage() {
  const { t, lang } = useT();
  const { isAdmin } = useMe();
  const qc = useQueryClient();
  const now = useNow(30_000);
  const [params, setParams] = useSearchParams();
  const tabs = TABS.filter((x) => isAdmin || (x !== "settings" && x !== "connect"));
  const tab = tabs.find((x) => x === params.get("tab")) ?? "public";
  const setTab = (v: string) =>
    setParams((p) => {
      const n = new URLSearchParams(p);
      if (v === "public") n.delete("tab");
      else n.set("tab", v);
      return n;
    }, { replace: true });
  const [adding, setAdding] = useState<string | null>(null);
  const [releasing, setReleasing] = useState<Ban | null>(null);
  const q = useQuery({ queryKey: BANS_KEY, queryFn: () => apiGet<Envelope<BanState>>("/api/bans"), refetchInterval: 30_000, retry: false });
  const release = useMutation({
    mutationFn: (b: Ban) => apiDelete(`/api/bans/${encodeURIComponent(b.id)}`),
    onSuccess: () => toast.success(t("bans.released")),
    onError: (e) => toast.error(translateServerMessage(e.message, lang)),
    onSettled: () => qc.invalidateQueries({ queryKey: BANS_KEY }),
  });
  const d = q.data?.data;
  const active = (s: Scope) => d?.active.filter((b) => b.scope === s) ?? [];
  const wait = (s: Scope) => d?.candidates.filter((c) => c.scope === s) ?? [];
  const pull = d ? Math.max(0, ...Object.values(d.feed.pulls).map((p) => p?.at ?? 0)) : 0;
  const box = { isLoading: q.isLoading, error: q.data ? null : q.error, onRetry: () => void q.refetch(), bodyClassName: "p-0 pt-3" };
  return (
    <section className="page grid content-start gap-4">
      <PageHeader
        icon={BanIcon}
        title={t("bans.title")}
        summary={t("bans.summary")}
        actions={isAdmin && <Button size="sm" onClick={() => setAdding("")}>{t("bans.add")}</Button>}
      />
      {d && pull === 0 && (
        <div data-testid="feed-warning" role="status" className="flex flex-wrap items-center justify-between gap-2 rounded-control border border-border bg-surface-2 px-3 py-2 text-sm">
          <span>{t(d.feed.ready ? "bans.notPulled" : "bans.notConnected")}</span>
          {isAdmin && tab !== "connect" && <Button variant="outline" size="sm" onClick={() => setTab("connect")}>{t("bans.connectBtn")}</Button>}
        </div>
      )}
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard icon={Globe} label={t("bans.activePublic")} value={d ? formatInt(active("public").length) : "–"} />
        <StatCard icon={Building2} label={t("bans.activeLocal")} value={d ? formatInt(active("local").length) : "–"} />
        <StatCard icon={Hourglass} label={t("bans.waiting")} value={d ? formatInt(d.candidates.length) : "–"} />
        <StatCard icon={PlugZap} label={t("bans.lastPull")} value={<span className="text-base">{pull ? formatAgo(pull, now) : t("bans.never")}</span>} />
      </div>
      <Tabs value={tab} onValueChange={setTab}>
        <TabsList aria-label={t("bans.title")} className="flex-wrap">
          {tabs.map((x) => {
            const n = x === "public" || x === "local" ? wait(x).length : 0;
            return (
              <TabsTrigger key={x} value={x}>
                {t(`bans.tab.${x}`)}
                {n > 0 && <span className="num ml-1.5 rounded-full bg-surface-2 px-1.5 text-xs text-muted" title={t("bans.tab.waiting", { n })}>{n}</span>}
              </TabsTrigger>
            );
          })}
        </TabsList>
        {(["public", "local"] as const).map((s) => (
          <TabsContent key={s} value={s} className="grid gap-4">
            <Panel
              title={t(`bans.${s}.title`)}
              description={d ? t(d.config[s].enabled ? "bans.autoOn" : "bans.autoOff") : undefined}
              testId={`bans-${s}`}
              {...box}
            >
              {active(s).length === 0 ? <EmptyState icon={<ShieldCheck size={24} />} title={t("bans.none")} /> : <ActiveTable rows={active(s)} isAdmin={isAdmin} onRelease={setReleasing} />}
            </Panel>
            <Panel title={t("bans.candidates")} description={t("bans.candidates.desc")} testId={`cand-${s}`} {...box}>
              {wait(s).length === 0 ? <EmptyState icon={<ShieldCheck size={24} />} title={t("bans.noCandidates")} /> : <Candidates rows={wait(s)} isAdmin={isAdmin} onBan={setAdding} />}
            </Panel>
          </TabsContent>
        ))}
        <TabsContent value="history">
          <Panel title={t("bans.history")} description={t("bans.history.desc")} testId="bans-history" {...box} empty={!d?.history.length} emptyText={t("bans.noHistory")}>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("bans.address")}</TableHead>
                  <TableHead>{t("bans.reason")}</TableHead>
                  <TableHead>{t("bans.start")}</TableHead>
                  <TableHead>{t("bans.end")}</TableHead>
                  <TableHead>{t("bans.how")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {d?.history.map((b) => (
                  <TableRow key={b.id}>
                    <TableCell><Address ip={b.ip} host={b.host} /></TableCell>
                    <TableCell>{reason(b, t)}</TableCell>
                    <TableCell className="num whitespace-nowrap text-xs text-muted">{formatDateTime(b.created_at)}</TableCell>
                    <TableCell className="num whitespace-nowrap text-xs text-muted">{formatDateTime(b.released_at || b.expires_at)}</TableCell>
                    <TableCell className="text-sm">{b.released_at ? t("bans.releasedBy", { u: b.released_by }) : t("bans.expired")}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Panel>
        </TabsContent>
        {isAdmin && <TabsContent value="settings">{d && <BanSettings key={JSON.stringify(d.config)} config={d.config} kinds={d.kinds} />}</TabsContent>}
        {isAdmin && <TabsContent value="connect">{d && <ConnectGuide feed={d.feed} />}</TabsContent>}
      </Tabs>
      {adding !== null && <BanForm ips={adding} onClose={() => setAdding(null)} />}
      {releasing && (
        <ConfirmDialog
          title={t("bans.releaseTitle")}
          message={t("bans.releaseMsg", { ip: releasing.ip })}
          confirmLabel={t("bans.release")}
          onClose={() => setReleasing(null)}
          onConfirm={() => {
            release.mutate(releasing);
            setReleasing(null);
          }}
        />
      )}
    </section>
  );
}
