import { useState, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Ban, Check, Eye, FileDown, RotateCcw, ScrollText, SearchX, Siren } from "lucide-react";
import { Link, useParams } from "react-router";
import { apiGet, apiGetBlob, apiPatch, apiPost } from "../../api/client";
import type { Envelope, UserRow } from "../../api/types";
import { useMe } from "../../app/useMe";
import { Panel } from "../../components/Panel";
import { SeverityBadge } from "../../components/SeverityBadge";
import { Badge } from "../../components/ui/badge";
import { Button, buttonVariants } from "../../components/ui/button";
import { Dialog, DialogContent, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { Field, FormError } from "../../components/ui/field";
import { NativeSelect } from "../../components/ui/native-select";
import { PageHeader } from "../../components/ui/page-header";
import { Segmented } from "../../components/ui/segmented";
import { EmptyState, LoadingState } from "../../components/ui/states";
import { Switch } from "../../components/ui/switch";
import { Textarea } from "../../components/ui/textarea";
import { toast } from "../../components/ui/toaster";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { downloadBlob } from "../../lib/csv";
import { formatDateTime, formatInt } from "../../lib/format";
import { normalizeSeverity, SEVERITY_VAR } from "../../lib/severity";
import { kindFull, subject, type Anomaly } from "../anomalies/anomaly";
import { AnomalySheet } from "../anomalies/AnomalySheet";
import { tacticKey } from "../anomalies/mitre";
import { BanForm } from "../bans/BanForm";
import { deviceName } from "../dashboard/deviceStatus";
import { useDevices } from "../devices/useDevices";
import { IpLink } from "../ip/IpLink";
import { Habits } from "./Habits";
import { bannable, exceptionsOf, INCIDENTS, incidentLogsUrl, keyText, STATUS_VARIANT, statusText, stepText, tacticsOf, timeline, typeKey, userOf, type Attack, type IncidentDetail, type IncidentStatus, type Resolution } from "./incident";

const NOTE_MAX = 1000;
type Patch = { status?: IncidentStatus; resolution?: Resolution; assignee?: string; note?: string };

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid gap-1 border-b border-border py-2 text-sm last:border-0">
      <dt className="text-xs text-muted">{label}</dt>
      <dd className="m-0 flex min-w-0 flex-wrap gap-x-3 gap-y-1 break-words">{children}</dd>
    </div>
  );
}

const Keys = ({ list }: { list: string[] }) => list.map((k) => (userOf(k) === null ? <IpLink key={k} ip={k} /> : <span key={k}>{keyText(k)}</span>));

function CloseDialog({ busy, onSave, onClose }: { busy: boolean; onSave: (p: Patch, mute: boolean) => void; onClose: () => void }) {
  const { t } = useT();
  const [resolution, setResolution] = useState<Resolution>("handled");
  const [note, setNote] = useState("");
  const [mute, setMute] = useState(false);
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent aria-describedby={undefined}>
        <DialogTitle>{t("inc.close.title")}</DialogTitle>
        <form
          className="grid gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            onSave({ status: "closed", resolution, note: note.trim() }, resolution === "false_positive" && mute);
          }}
        >
          <Segmented<Resolution> label={t("inc.close.result")} value={resolution} onChange={setResolution} options={(["handled", "false_positive"] as const).map((v) => ({ value: v, label: t(`inc.res.${v}`) }))} />
          <p className="m-0 text-sm text-muted">{t(resolution === "handled" ? "inc.close.handledHelp" : "inc.close.falseHelp")}</p>
          {resolution === "false_positive" && (
            <label className="flex items-start gap-3 text-sm">
              <Switch className="mt-0.5" checked={mute} onCheckedChange={setMute} />
              <span><span className="block font-medium">{t("inc.close.mute")}</span><span className="text-xs text-muted">{t("inc.close.muteHelp")}</span></span>
            </label>
          )}
          <Field label={t("inc.note.optional")} htmlFor="close-note">
            <Textarea id="close-note" rows={3} maxLength={NOTE_MAX} value={note} onChange={(e) => setNote(e.target.value)} />
          </Field>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>{t("common.dismiss")}</Button>
            <Button type="submit" disabled={busy}>{t("inc.close.title")}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function Track({ x, busy, onSave }: { x: IncidentDetail; busy: boolean; onSave: (p: Patch, done?: () => void, mute?: boolean) => void }) {
  const { t } = useT();
  const { me, isAdmin } = useMe();
  const [note, setNote] = useState("");
  const [closing, setClosing] = useState(false);
  const users = useQuery({ queryKey: ["users"], queryFn: () => apiGet<{ data: UserRow[] }>("/api/users"), enabled: isAdmin });
  if (!isAdmin) return <dl className="m-0"><Row label={t("inc.assignee")}>{x.assignee || t("inc.nobody")}</Row></dl>;
  const names = (users.data?.data ?? []).filter((u) => !u.disabled).map((u) => u.username);
  if (x.assignee && !names.includes(x.assignee)) names.push(x.assignee);
  return (
    <div className="grid gap-4">
      <div className="flex flex-wrap gap-2">
        {x.status === "new" && (
          <Button size="sm" disabled={busy} onClick={() => onSave({ status: "investigating", ...(!x.assignee && me ? { assignee: me.username } : {}) })}>
            <Eye size={14} aria-hidden="true" />
            {t("inc.start")}
          </Button>
        )}
        {x.status === "closed" ? (
          <Button size="sm" variant="outline" disabled={busy} onClick={() => onSave({ status: "investigating" })}>
            <RotateCcw size={14} aria-hidden="true" />
            {t("inc.reopen")}
          </Button>
        ) : (
          <Button size="sm" variant={x.status === "new" ? "outline" : "default"} disabled={busy} onClick={() => setClosing(true)}>
            <Check size={14} aria-hidden="true" />
            {t("inc.close")}
          </Button>
        )}
      </div>
      <Field label={t("inc.assignee")} htmlFor="inc-assignee">
        <NativeSelect id="inc-assignee" value={x.assignee} disabled={busy} onChange={(e) => onSave({ assignee: e.target.value })}>
          <option value="">{t("inc.nobody")}</option>
          {names.map((n) => <option key={n} value={n}>{n}</option>)}
        </NativeSelect>
      </Field>
      {me && x.assignee !== me.username && (
        <Button size="sm" variant="outline" className="justify-self-start" disabled={busy} onClick={() => onSave({ assignee: me.username })}>{t("inc.takeMe")}</Button>
      )}
      <form
        className="grid gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          onSave({ note: note.trim() }, () => setNote(""));
        }}
      >
        <Field label={t("inc.note")} htmlFor="inc-note">
          <Textarea id="inc-note" rows={3} maxLength={NOTE_MAX} value={note} onChange={(e) => setNote(e.target.value)} />
        </Field>
        <Button type="submit" size="sm" variant="outline" className="justify-self-start" disabled={busy || note.trim() === ""}>{t("inc.note.add")}</Button>
      </form>
      {closing && <CloseDialog busy={busy} onClose={() => setClosing(false)} onSave={(p, mute) => onSave(p, () => setClosing(false), mute)} />}
    </div>
  );
}

function Timeline({ anomalies, attacks, device, onOpen }: { anomalies: Anomaly[]; attacks: Attack[]; device: (id: string) => string; onOpen: (id: string) => void }) {
  const { t } = useT();
  return (
    <ol className="m-0 grid list-none gap-4 border-l border-border p-0 pl-4" data-testid="incident-timeline">
      {timeline(anomalies, attacks).map((r) => {
        const sev = "anomaly" in r ? r.anomaly.severity : normalizeSeverity(r.attack.severity);
        return (
          <li key={r.key} className="relative text-sm">
            <span aria-hidden="true" className="absolute -left-[21px] top-1.5 size-2.5 rounded-full" style={{ background: SEVERITY_VAR[sev as keyof typeof SEVERITY_VAR] ?? "var(--muted)" }} />
            <div className="flex flex-wrap items-center gap-2">
              <time className="num text-xs text-muted">{formatDateTime(r.at)}</time>
              <SeverityBadge level={sev} />
              <span className="text-xs text-muted">{t("anomaly" in r ? "inc.finding" : "inc.attack")}</span>
            </div>
            {"anomaly" in r ? (
              <>
                <button type="button" className="mt-1 border-0 bg-transparent p-0 text-left text-sm font-medium text-fg shadow-none hover:underline focus-visible:outline-2 focus-visible:outline-accent" onClick={() => onOpen(r.anomaly.id)}>
                  {kindFull(r.anomaly.kind, t)}
                </button>
                <div className="flex flex-wrap items-baseline gap-x-2 text-xs text-muted">
                  {r.anomaly.entity && <IpLink ip={subject(r.anomaly.kind, r.anomaly.entity)} />}
                  <span>{device(r.anomaly.devid)}</span>
                  {r.anomaly.last_seen > r.at && <span className="num">{t("inc.until", { t: formatDateTime(r.anomaly.last_seen) })}</span>}
                </div>
              </>
            ) : (
              <>
                <div className="mt-1 break-words">{r.attack.signature || "–"}</div>
                <div className="flex flex-wrap items-baseline gap-x-2 text-xs text-muted">
                  <span className="inline-flex flex-wrap items-baseline gap-1"><IpLink ip={r.attack.src} /> → <IpLink ip={r.attack.dst} /></span>
                  <span className="num">{t("inc.records", { n: formatInt(r.attack.events) })}</span>
                  {r.attack.passed > 0 && <span className="num font-semibold text-danger-text">{t("inc.passed", { n: formatInt(r.attack.passed) })}</span>}
                </div>
              </>
            )}
          </li>
        );
      })}
    </ol>
  );
}

export function IncidentPage() {
  const { t, lang } = useT();
  const { id = "" } = useParams();
  const { isAdmin } = useMe();
  const qc = useQueryClient();
  const [selected, setSelected] = useState<string | null>(null);
  const [banning, setBanning] = useState(false);
  const path = `${INCIDENTS}/${encodeURIComponent(id)}`;
  const key = ["overview", INCIDENTS, "detail", id];
  const q = useQuery({ queryKey: key, queryFn: () => apiGet<Envelope<IncidentDetail>>(path), refetchInterval: 60_000, retry: false });
  const attacks = useQuery({ queryKey: [...key, "attacks"], queryFn: () => apiGet<Envelope<Attack[]>>(`${path}/attacks`), retry: false });
  const devs = useDevices().data?.data;
  const device = (d: string) => {
    const x = devs?.find((v) => v.devid === d);
    return x ? deviceName(x) : d;
  };
  const save = useMutation({
    mutationFn: async ({ mute, ...p }: Patch & { mute?: boolean }) => {
      if (mute) for (const e of exceptionsOf(x?.anomalies ?? [])) await apiPost("/api/security/list", { type: "exception", ...e, note: t("inc.title", { n: x?.number ?? 0 }) });
      return apiPatch(path, p);
    },
    onSuccess: async () => {
      toast.success(t("inc.saved"));
      await Promise.all([INCIDENTS, "/api/anomalies", "/api/risk/entities"].map((k) => qc.invalidateQueries({ queryKey: ["overview", k] })));
    },
    onError: (e) => toast.error(translateServerMessage(e.message, lang)),
  });
  const pdf = useMutation({
    mutationFn: () => apiGetBlob(`${path}/pdf`, new URLSearchParams({ lang })),
    onSuccess: ({ blob, name }) => downloadBlob(name || "kyr-olay.pdf", blob),
    onError: (e) => toast.error(translateServerMessage(e.message, lang)),
  });
  const x = q.data?.data;
  const back = (
    <Link to="/incidents" className="inline-flex items-center gap-1 justify-self-start text-sm">
      <ArrowLeft size={14} aria-hidden="true" />
      {t("inc.back")}
    </Link>
  );
  if (!x) {
    return (
      <section className="page grid content-start gap-4">
        {back}
        {q.isLoading ? <LoadingState rows={6} /> : <EmptyState icon={<SearchX size={24} />} title={t("inc.missing")} body={q.error ? translateServerMessage(q.error.message, lang) : undefined} />}
      </section>
    );
  }
  const current = x.anomalies.find((a) => a.id === selected);
  const ips = bannable(x.actors);
  const stages = tacticsOf(x.kinds);
  return (
    <section className="page grid content-start gap-4">
      {back}
      <PageHeader
        icon={Siren}
        title={t(typeKey(x.type))}
        summary={`${t("inc.title", { n: x.number })} · ${keyText(x.subject)}`}
        actions={
          <div className="flex flex-wrap gap-2">
            <Link to={incidentLogsUrl(x, Date.now())} className={buttonVariants({ variant: "outline", size: "sm" })}>
              <ScrollText size={14} aria-hidden="true" />
              {t("inc.logs")}
            </Link>
            {isAdmin && ips.length > 0 && (
              <Button variant="outline" size="sm" onClick={() => setBanning(true)}>
                <Ban size={14} aria-hidden="true" />
                {t("inc.ban")}
              </Button>
            )}
            <Button variant="outline" size="sm" disabled={pdf.isPending} onClick={() => pdf.mutate()}>
              <FileDown size={14} aria-hidden="true" />
              {t("inc.pdf")}
            </Button>
          </div>
        }
      />
      <div className="flex flex-wrap items-center gap-2">
        <SeverityBadge level={x.severity} />
        <Badge variant={STATUS_VARIANT[x.status]}>{statusText(x, t)}</Badge>
        {x.status === "closed" && x.resolution === "quiet" && <span className="text-sm text-muted">{t("inc.quietNote")}</span>}
      </div>
      <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_340px]">
        <Panel title={t("inc.timeline")} description={t("inc.timeline.desc")}>
          {attacks.error && <FormError>{t("inc.attacksFailed")}</FormError>}
          <Timeline anomalies={x.anomalies} attacks={attacks.data?.data ?? []} device={device} onOpen={setSelected} />
        </Panel>
        <div className="grid gap-4">
          <Panel title={t("inc.track")} testId="incident-track">
            <Track x={x} busy={save.isPending} onSave={(p, done, mute) => save.mutate({ ...p, mute }, { onSuccess: done })} />
          </Panel>
          <Habits path={path} />
          <Panel title={t("inc.scope")} testId="incident-scope">
            <dl className="m-0">
              <Row label={t("inc.first")}><span className="num">{formatDateTime(x.first_seen)}</span></Row>
              <Row label={t("inc.last")}><span className="num">{formatDateTime(x.last_seen)}</span></Row>
              <Row label={t("inc.devices")}>{x.devids.map(device).join(", ") || "–"}</Row>
              <Row label={t("inc.actors")}><Keys list={x.actors} /></Row>
              {x.victims.length > 0 && <Row label={t("inc.victims")}><Keys list={x.victims} /></Row>}
              {stages.length > 0 && <Row label={t("inc.stages")}>{stages.map((s) => <Badge key={s}>{t(tacticKey(s))}</Badge>)}</Row>}
            </dl>
          </Panel>
          {x.previous.length > 0 && (
            <Panel title={t("inc.prev")} description={t("inc.prev.desc")} testId="incident-previous">
              <ul className="m-0 grid list-none gap-3 p-0">
                {x.previous.map((p) => (
                  <li key={p.id} className="grid gap-1 text-sm">
                    <div className="flex flex-wrap items-center gap-2">
                      <SeverityBadge level={p.severity} />
                      <Link to={`/incidents/${encodeURIComponent(p.id)}`}>#{p.number} {t(typeKey(p.type))}</Link>
                    </div>
                    <div className="text-xs text-muted"><span className="num">{formatDateTime(p.last_seen)}</span> · {statusText(p, t)}</div>
                  </li>
                ))}
              </ul>
            </Panel>
          )}
          <Panel title={t("inc.history")} testId="incident-history">
            <ol className="m-0 grid list-none gap-3 p-0">
              {[...x.history].reverse().map((s, i) => (
                <li key={`${s.at}-${i}`} className="text-sm">
                  <div className="text-xs text-muted"><span className="num">{formatDateTime(s.at)}</span> · {s.by || t("inc.system")}</div>
                  <div className="whitespace-pre-wrap break-words">{stepText(s, t)}</div>
                </li>
              ))}
            </ol>
          </Panel>
        </div>
      </div>
      {current && (
        <AnomalySheet
          key={current.id}
          item={current}
          device={device(current.devid)}
          isAdmin={isAdmin}
          onClose={() => {
            setSelected(null);
            void qc.invalidateQueries({ queryKey: key });
          }}
        />
      )}
      {banning && <BanForm ips={ips.join("\n")} onClose={() => setBanning(false)} />}
    </section>
  );
}
