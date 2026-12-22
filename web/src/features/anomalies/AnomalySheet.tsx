import { useState, type ReactNode } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Check, Eye, RotateCcw, ScrollText, ThumbsDown } from "lucide-react";
import { Link } from "react-router";
import { apiPatch } from "../../api/client";
import { SeverityBadge } from "../../components/SeverityBadge";
import { Badge } from "../../components/ui/badge";
import { Button, buttonVariants } from "../../components/ui/button";
import { Field } from "../../components/ui/field";
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "../../components/ui/sheet";
import { Textarea } from "../../components/ui/textarea";
import { toast } from "../../components/ui/toaster";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatDateTime, formatInt, formatMax1 } from "../../lib/format";
import { IpLink } from "../ip/IpLink";
import { expectedLabel, formatObserved, kindText, kindTitle, logsUrl, statusKey, subject, type Anomaly, type AnomalyStatus } from "./anomaly";

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-4 border-b border-border py-2 text-sm last:border-0">
      <dt className="shrink-0 text-muted">{label}</dt>
      <dd className="m-0 min-w-0 break-words text-right">{children}</dd>
    </div>
  );
}

// Tek anomalinin ayrıntısı: ne oldu, neden işaretlendi, ne yapılmalı ve durum işlemleri.
export function AnomalySheet({ item, device, isAdmin, onClose }: { item: Anomaly; device: string; isAdmin: boolean; onClose: () => void }) {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [note, setNote] = useState(item.note);
  const save = useMutation({
    mutationFn: (status: AnomalyStatus) => apiPatch(`/api/anomalies/${encodeURIComponent(item.id)}`, { status, note: note.trim() }),
    onSuccess: async (_r, status) => {
      await Promise.all([qc.invalidateQueries({ queryKey: ["overview", "/api/anomalies"] }), qc.invalidateQueries({ queryKey: ["alerts-feed"] })]);
      toast.success(t("anom.saved", { status: t(statusKey(status)) }));
      onClose();
    },
    onError: (e) => toast.error(translateServerMessage(e.message, lang)),
  });
  const d = item.details;
  const on = subject(item.kind, item.entity);
  const exp = expectedLabel(item.kind);
  const act = (status: AnomalyStatus, icon: ReactNode, label: string, primary = false) => (
    <Button size="sm" variant={primary ? "default" : "outline"} disabled={save.isPending} onClick={() => save.mutate(status)}>
      {icon}
      {label}
    </Button>
  );
  const active = item.status === "open" || item.status === "ack";
  return (
    <Sheet open onOpenChange={(o) => !o && onClose()}>
      <SheetContent>
        <div className="flex items-center gap-2 pr-8">
          <SeverityBadge level={item.severity} />
          <Badge>{t(statusKey(item.status))}</Badge>
        </div>
        <SheetTitle>{kindTitle(item.kind, t)}</SheetTitle>
        <SheetDescription>{kindText(item.kind, "why", t)}</SheetDescription>
        <dl className="m-0">
          {on && <Row label={t("anom.subject")}><IpLink ip={on} /></Row>}
          <Row label={t("anom.device")}>{device}</Row>
          <Row label={t("anom.observed")}><strong className="num">{formatObserved(item.kind, item.observed)}</strong></Row>
          {exp && <Row label={t(exp)}><span className="num">{formatObserved(item.kind, item.expected)}</span></Row>}
          {!!d.ratio && <Row label={t("anom.ratio")}><span className="num">{t("anom.times", { n: formatMax1(d.ratio) })}</span></Row>}
          {d.target && <Row label={t(item.kind === "host_sweep" ? "anom.targetPort" : "anom.targetIp")}>{item.kind === "host_sweep" ? d.target : <IpLink ip={d.target} />}</Row>}
          {!!d.attempts && <Row label={t("anom.attempts")}><span className="num">{formatInt(d.attempts)}</span></Row>}
          {d.users && <Row label={t("anom.users")}>{d.users}</Row>}
          {d.success && <Row label={t("anom.success")}><Badge variant="danger">{t("anom.successYes")}</Badge></Row>}
          <Row label={t("anom.first")}><span className="num">{formatDateTime(item.first_seen)}</span></Row>
          <Row label={t("anom.last")}><span className="num">{formatDateTime(item.last_seen)}</span></Row>
          {item.updated_by && <Row label={t("anom.by")}>{item.updated_by}</Row>}
          {!isAdmin && item.note && <Row label={t("anom.note")}>{item.note}</Row>}
        </dl>
        <div className="rounded-control bg-accent-soft p-3 text-sm">
          <h3 className="m-0 mb-1 text-sm font-semibold">{t("anom.doTitle")}</h3>
          <p className="m-0">{kindText(item.kind, "do", t)}</p>
        </div>
        <Link to={logsUrl(item, Date.now())} className={buttonVariants({ variant: "outline", size: "sm" })}>
          <ScrollText size={14} aria-hidden="true" />
          {t("anom.openLogs")}
        </Link>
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
                  {act("dismissed", <ThumbsDown size={14} aria-hidden="true" />, t("anom.do.dismiss"))}
                </>
              ) : (
                act("open", <RotateCcw size={14} aria-hidden="true" />, t("anom.do.reopen"))
              )}
            </div>
          </div>
        )}
      </SheetContent>
    </Sheet>
  );
}
