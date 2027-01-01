import { useState, type ReactNode } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { BellOff, Check, DoorOpen, Eye, KeyRound, RotateCcw, ScrollText, ShieldBan, ThumbsDown, Upload, UserRoundCheck } from "lucide-react";
import { Link } from "react-router";
import { apiPatch, apiPost } from "../../api/client";
import { SeverityBadge } from "../../components/SeverityBadge";
import { Badge } from "../../components/ui/badge";
import { Button, buttonVariants } from "../../components/ui/button";
import { Field } from "../../components/ui/field";
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "../../components/ui/sheet";
import { Textarea } from "../../components/ui/textarea";
import { toast } from "../../components/ui/toaster";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatDateTime, formatInt, formatMax1 } from "../../lib/format";
import { countryFlag, countryName } from "../ip/country";
import { IpLink } from "../ip/IpLink";
import { BanButton } from "../bans/BanButton";
import { ACCOUNT_KINDS, banTargets, current, expectedLabel, formatObserved, kindFull, kindText, kindTitle, logsUrl, splitHost, statusKey, subject, UPLOAD_KINDS, type Anomaly, type AnomalyStatus } from "./anomaly";
import { channelKey, type Channel } from "../uploads/uploads";
import { BlockScript } from "./BlockScript";
import { tacticKey, techniqueOf, techniqueUrl } from "./mitre";
import { LIST_KEY } from "./SecurityLists";

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-4 border-b border-border py-2 text-sm last:border-0">
      <dt className="shrink-0 text-muted">{label}</dt>
      <dd className="m-0 min-w-0 break-words text-right">{children}</dd>
    </div>
  );
}

// Tek anomalinin ayrıntısı: ne oldu, neden işaretlendi, ne yapılmalı ve durum işlemleri.
export function AnomalySheet({ item, lastScan = 0, device, isAdmin, onClose }: { item: Anomaly; lastScan?: number; device: string; isAdmin: boolean; onClose: () => void }) {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [note, setNote] = useState(item.note);
  const [asking, setAsking] = useState(false);
  const save = useMutation({
    mutationFn: (status: AnomalyStatus) => apiPatch(`/api/anomalies/${encodeURIComponent(item.id)}`, { status, note: note.trim() }),
    onSuccess: async (_r, status) => {
      await Promise.all([qc.invalidateQueries({ queryKey: ["overview", "/api/anomalies"] }), qc.invalidateQueries({ queryKey: ["overview", "/api/risk/entities"] }), qc.invalidateQueries({ queryKey: ["alerts-feed"] })]);
      toast.success(t("anom.saved", { status: t(statusKey(status)) }));
      onClose();
    },
    onError: (e) => toast.error(translateServerMessage(e.message, lang)),
  });
  // Kalıcı istisna: aynı tür, cihaz ve konu bir daha bildirilmez; kayıt da hemen kapanır.
  const except = useMutation({
    mutationFn: async () => {
      await apiPost("/api/security/list", { type: "exception", kind: item.kind, devid: item.devid, values: [item.entity], note: note.trim().slice(0, 200) });
      await apiPatch(`/api/anomalies/${encodeURIComponent(item.id)}`, { status: "dismissed", note: note.trim() });
    },
    onSuccess: async () => {
      await Promise.all([["overview", "/api/anomalies"], ["overview", "/api/risk/entities"], ["alerts-feed"], LIST_KEY].map((queryKey) => qc.invalidateQueries({ queryKey })));
      toast.success(t("anom.excepted"));
      onClose();
    },
    onError: (e) => toast.error(translateServerMessage(e.message, lang)),
  });
  const busy = save.isPending || except.isPending;
  const d = item.details;
  const tech = techniqueOf(item.kind);
  const on = subject(item.kind, item.entity);
  const exp = expectedLabel(item.kind);
  const act = (status: AnomalyStatus, icon: ReactNode, label: string, primary = false) => (
    <Button size="sm" variant={primary ? "default" : "outline"} disabled={busy} onClick={() => save.mutate(status)}>
      {icon}
      {label}
    </Button>
  );
  const active = item.status === "open" || item.status === "ack";
  const targets = banTargets(item);
  const cur = current(item, lastScan);
  return (
    <Sheet open onOpenChange={(o) => !o && onClose()}>
      <SheetContent>
        <div className="flex items-center gap-2 pr-8">
          <SeverityBadge level={item.severity} />
          <Badge>{t(statusKey(item.status))}</Badge>
        </div>
        <SheetTitle>{kindFull(item.kind, t)}</SheetTitle>
        <SheetDescription>{kindText(item.kind, "why", t)}</SheetDescription>
        <dl className="m-0">
          {on && <Row label={t("anom.subject")}>{item.kind === "password_spray" ? on : <IpLink ip={splitHost(on).ip} />}{splitHost(on).port && <span className="num">:{splitHost(on).port}</span>}</Row>}
          <Row label={t("anom.device")}>{device}</Row>
          <Row label={t(cur ? "anom.peak" : "anom.observed")}><strong className="num">{formatObserved(item.kind, item.observed)}</strong>{cur && !!d.peak_at && <span className="num block text-xs text-muted">{formatDateTime(d.peak_at)}</span>}</Row>
          {cur && <Row label={t("anom.now")}>{cur.gone ? t("anom.nowGone") : <><span className="num">{formatObserved(item.kind, cur.value)}</span>{cur.severity !== item.severity && <span className="ml-2 inline-flex"><SeverityBadge level={cur.severity} /></span>}</>}</Row>}
          {exp && <Row label={t(exp)}><span className="num">{formatObserved(item.kind, item.expected)}</span></Row>}
          {!!d.ratio && <Row label={t("anom.ratio")}><span className="num">{t("anom.times", { n: formatMax1(d.ratio) })}</span></Row>}
          {d.target && <Row label={t(item.kind === "host_sweep" ? "anom.targetPort" : "anom.targetIp")}>{item.kind === "host_sweep" ? d.target : <IpLink ip={d.target} />}</Row>}
          {d.from_cc && <Row label={t("anom.countryFrom")}>{countryFlag(d.from_cc)} {countryName(d.from_cc)}{d.source && <> · <IpLink ip={d.source} /></>}</Row>}
          {d.cc && <Row label={t("anom.country")}>{countryFlag(d.cc)} {countryName(d.cc)}{d.peer && <> · <IpLink ip={d.peer} /></>}</Row>}
          {d.known && <Row label={t("anom.knownCountries")}>{d.known.split(", ").map((c) => countryName(c)).join(", ")}</Row>}
          {!!d.km && <Row label={t("anom.km")}><span className="num">{t("anom.kmValue", { n: formatInt(d.km) })}</span></Row>}
          {d.source && !d.from_cc && <Row label={t("anom.source")}><IpLink ip={d.source} /></Row>}
          {d.peer && !d.cc && !d.entered && <Row label={t("ent.peer")}><IpLink ip={d.peer} /></Row>}
          {d.org && <Row label={t("anom.org")}>{d.org}</Row>}
          {d.channel && <Row label={t("anom.channel")}>{t(channelKey(d.channel as Channel))}{d.app && <span className="text-muted"> · {d.app}</span>}</Row>}
          {item.kind === "new_upload_dest" && (d.targets ?? 0) > 1 && <Row label={t("anom.moreDests")}><span className="num">{d.targets}</span></Row>}
          {d.peers && <Row label={t("anom.otherPeers")}><span className="mono break-words text-xs">{d.peers}</span></Row>}
          {d.lists && <Row label={t("intel.list")}>{d.lists}</Row>}
          {d.direction && <Row label={t("anom.direction")}>{t(d.direction === "out" ? "anom.dirOut" : "anom.dirIn")}</Row>}
          {d.domain && <Row label={t("anom.domain")}><span className="mono text-xs">{d.domain}</span></Row>}
          {(item.kind === "compromised_host" || item.kind === "dns_tunnel") && d.value && <Row label={t(item.kind === "dns_tunnel" ? "anom.sampleQuery" : "threats.signature")}><span className="mono break-all text-xs">{d.value}</span></Row>}
          {d.ports && <Row label={t("anom.ports")}><span className="num">{d.ports}</span></Row>}
          {!!d.interval && <Row label={t("anom.interval")}><span className="num">{t("anom.seconds", { n: formatInt(d.interval) })}</span></Row>}
          {d.actions && <Row label={t("anom.actions")}>{d.actions}</Row>}
          {d.passed !== undefined && <Row label={t("ent.passed")}><span className="num">{formatInt(d.passed)}</span></Row>}
          {!!d.attempts && <Row label={t("anom.attempts")}><span className="num">{formatInt(d.attempts)}</span></Row>}
          {!!d.open && <Row label={t("anom.openPorts")}><strong className="num">{formatInt(d.open)}</strong></Row>}
          {!!d.repeats && <Row label={t("anom.repeats")}><span className="num">{t("anom.repeatsN", { n: d.repeats })}</span></Row>}
          {d.role && <Row label={t("anom.role")}>{t(`sug.role.${d.role}` as TKey)}</Row>}
          {item.kind === "upload_spike" && !!d.others && <Row label={t("anom.others")}><span className="num">{formatInt(d.others)}</span></Row>}
          {d.users && <Row label={t(item.kind === "config_change" ? "anom.changedBy" : item.kind === "new_upload_dest" ? "uploads.col.users" : "anom.users")}>{d.users}</Row>}
          {!!d.sources && <Row label={t("anom.sources")}><span className="num">{formatInt(d.sources)}</span></Row>}
          {d.ips && <Row label={t(item.kind === "outbreak" ? "anom.hosts" : "anom.topSources")}>{d.ips.split(", ").map((ip) => <div key={ip}><IpLink ip={ip} /></div>)}</Row>}
          {d.countries && <Row label={t("anom.countries")}>{d.countries.split(", ").map((c) => countryName(c)).join(", ")}</Row>}
          {!!d.names && <Row label={t("anom.names")}><span className="num">{formatInt(d.names)}</span></Row>}
          {d.accounts && <Row label={t("anom.realAccounts")}><strong>{d.accounts}</strong></Row>}
          {d.entered && <Row label={t("anom.entered")}><Badge variant="danger">{d.entered}</Badge>{d.peer && <> · <IpLink ip={d.peer} /></>}</Row>}
          {d.success && !d.entered && <Row label={t("anom.success")}><Badge variant="danger">{t("anom.successYes")}</Badge>{d.known_source && <div className="text-xs text-muted">{t("anom.knownSource")}</div>}</Row>}
          {tech && (
            <Row label="MITRE ATT&CK">
              <a href={techniqueUrl(tech.id)} target="_blank" rel="noreferrer" className="text-accent-text">{tech.id}</a> {tech.name}
              <div className="text-xs text-muted">{t(tacticKey(tech.tactic))}</div>
            </Row>
          )}
          <Row label={t("anom.first")}><span className="num">{formatDateTime(item.first_seen)}</span></Row>
          <Row label={t("anom.last")}><span className="num">{formatDateTime(item.last_seen)}</span></Row>
          {item.updated_by && <Row label={t("anom.by")}>{item.updated_by}</Row>}
          {!isAdmin && item.note && <Row label={t("anom.note")}>{item.note}</Row>}
        </dl>
        <div className="rounded-control bg-accent-soft p-3 text-sm">
          <h3 className="m-0 mb-1 text-sm font-semibold">{t("anom.doTitle")}</h3>
          <p className="m-0">{kindText(item.kind, "do", t)}</p>
        </div>
        <Link to={logsUrl(item, Date.now())} className={buttonVariants({ variant: "outline", size: "sm", className: "shrink-0" })}>
          <ScrollText size={14} aria-hidden="true" />
          {t("anom.openLogs")}
        </Link>
        {ACCOUNT_KINDS.has(item.kind) && (
          <Link to={`/accounts?q=${encodeURIComponent(item.entity)}`} className={buttonVariants({ variant: "outline", size: "sm", className: "shrink-0" })}>
            <UserRoundCheck size={14} aria-hidden="true" />
            {t("anom.openAccount")}
          </Link>
        )}
        {item.kind === "password_spray" && (
          <Link to={d.entered ? `/accounts?q=${encodeURIComponent(d.entered)}` : item.entity === "vpn" ? "/vpn?tab=fails" : "/accounts"} className={buttonVariants({ variant: "outline", size: "sm", className: "shrink-0" })}>
            <KeyRound size={14} aria-hidden="true" />
            {t(d.entered ? "anom.openAccount" : item.entity === "vpn" ? "anom.openFails" : "anom.openAccounts")}
          </Link>
        )}
        {UPLOAD_KINDS.has(item.kind) && (
          <Link to={`/uploads?q=${encodeURIComponent(item.entity)}`} className={buttonVariants({ variant: "outline", size: "sm", className: "shrink-0" })}>
            <Upload size={14} aria-hidden="true" />
            {t("anom.openUploads")}
          </Link>
        )}
        {item.kind === "new_exposure" && (
          <Link to={`/exposed?q=${encodeURIComponent(splitHost(item.entity).ip)}`} className={buttonVariants({ variant: "outline", size: "sm", className: "shrink-0" })}>
            <DoorOpen size={14} aria-hidden="true" />
            {t("anom.openExposed")}
          </Link>
        )}
        {active && targets.length > 0 && <div className="flex"><BanButton ips={targets} label={targets.length === 1 ? t("bans.banOf", { ip: targets[0] }) : undefined} /></div>}
        {active && item.kind !== "new_exposure" && !ACCOUNT_KINDS.has(item.kind) && <BlockScript ip={item.kind === "threat_passed" ? (d.source ?? "") : item.kind === "beacon" ? (d.target ?? "") : item.kind.startsWith("intel_") || item.kind === "password_spray" ? (d.peer ?? "") : item.entity} />}
        {isAdmin && (
          <div className="grid gap-3 border-t border-border pt-3">
            <Field label={t("anom.note")} htmlFor="anom-note" help={t("anom.dismissHint")}>
              <Textarea id="anom-note" rows={3} maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} />
            </Field>
            <div className="flex flex-wrap gap-2">
              {active ? (
                <>
                  {act("resolved", <Check size={14} aria-hidden="true" />, t("anom.do.resolve"), true)}
                  {act("ack", <Eye size={14} aria-hidden="true" />, item.status === "ack" ? t("anom.do.saveNote") : t("anom.do.ack"))}
                  <Button size="sm" variant="outline" disabled={busy} aria-expanded={asking} onClick={() => setAsking(!asking)}>
                    <ThumbsDown size={14} aria-hidden="true" />
                    {t("anom.do.dismiss")}
                  </Button>
                </>
              ) : (
                act("open", <RotateCcw size={14} aria-hidden="true" />, t("anom.do.reopen"))
              )}
            </div>
            {active && asking && (
              <div role="group" aria-label={t("anom.do.dismiss")} data-testid="dismiss-ask" ref={(el) => el?.scrollIntoView?.({ block: "nearest" })} className="grid gap-2 rounded-control border border-border bg-surface-2 p-3 text-sm">
                <p className="m-0 font-medium">{t("anom.ask.title")}</p>
                <div className="flex flex-wrap gap-2">
                  {act("dismissed", <BellOff size={14} aria-hidden="true" />, t("anom.ask.once"))}
                  <Button size="sm" variant="outline" disabled={busy} onClick={() => except.mutate()}>
                    <ShieldBan size={14} aria-hidden="true" />
                    {t("anom.ask.always")}
                  </Button>
                </div>
                <p className="m-0 text-xs text-muted">{on ? t("anom.ask.help", { kind: kindTitle(item.kind, t), on }) : t("anom.ask.helpAll", { kind: kindTitle(item.kind, t), device })}</p>
              </div>
            )}
          </div>
        )}
      </SheetContent>
    </Sheet>
  );
}
