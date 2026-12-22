import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CalendarClock, Pencil, Send, Trash2 } from "lucide-react";
import { Link } from "react-router";
import { apiDelete, apiGet, apiPost, apiPut } from "../../api/client";
import { ConfirmDialog } from "../../components/ConfirmDialog";
import { Panel } from "../../components/Panel";
import { Button } from "../../components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { Field, FormError } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { Switch } from "../../components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { toast } from "../../components/ui/toaster";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatDateTime } from "../../lib/format";
import type { Schedule, ScheduleList } from "./report";

const KEY = ["report-schedules"];
const MAX = 10; // backend maxSchedules
const blank = (name: string, query: string): Schedule => ({
  id: "", name, every: "weekly", hour: 8, weekday: 1, day: 1, query, to: [], enabled: true, last_run: 0, last_try: 0, last_error: "",
});
// Sunucu bilinmeyen/salt okunur alanları yok sayar; yalnız düzenlenebilir alanlar gönderilir.
const body = ({ name, every, hour, weekday, day, query, to, enabled }: Schedule) => ({ name, every, hour, weekday, day, query, to, enabled });
const save = (s: Schedule) => (s.id ? apiPut(`/api/reports/schedules/${encodeURIComponent(s.id)}`, body(s)) : apiPost("/api/reports/schedules", body(s)));
const range = (from: number, to: number) => Array.from({ length: to - from + 1 }, (_, i) => from + i);
const clock = (h: number) => `${String(h).padStart(2, "0")}:00`;

function ScheduleDialog({ initial, currentQuery, timezone, onClose }: { initial: Schedule; currentQuery: () => string; timezone: string; onClose: () => void }) {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [s, setS] = useState(initial);
  const [to, setTo] = useState(initial.to.join(", "));
  const [useCurrent, setUseCurrent] = useState(false);
  const set = (p: Partial<Schedule>) => setS((o) => ({ ...o, ...p }));
  const m = useMutation({
    mutationFn: () => save({ ...s, name: s.name.trim(), query: useCurrent ? currentQuery() : s.query, to: to.split(/[,;\s]+/).filter(Boolean) }),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: KEY });
      toast.success(t("rep.sch.saved"));
      onClose();
    },
  });
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogTitle>{t(s.id ? "rep.sch.edit" : "rep.sch.new")}</DialogTitle>
        <DialogDescription>{t("rep.sch.newDesc")}</DialogDescription>
        <form
          className="grid gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            m.mutate();
          }}
        >
          {m.error && <FormError>{translateServerMessage(m.error.message, lang)}</FormError>}
          <Field label={t("common.name")} htmlFor="sch-name">
            <Input id="sch-name" autoFocus required maxLength={80} value={s.name} onChange={(e) => set({ name: e.target.value })} />
          </Field>
          <div className="grid gap-3 sm:grid-cols-3">
            <Field label={t("rep.sch.every")} htmlFor="sch-every">
              <NativeSelect id="sch-every" value={s.every} onChange={(e) => set({ every: e.target.value as Schedule["every"], weekday: s.weekday || 1, day: s.day || 1 })}>
                {(["daily", "weekly", "monthly"] as const).map((x) => (
                  <option key={x} value={x}>
                    {t(`rep.sch.${x}`)}
                  </option>
                ))}
              </NativeSelect>
            </Field>
            {s.every === "weekly" && (
              <Field label={t("rep.sch.weekday")} htmlFor="sch-weekday">
                <NativeSelect id="sch-weekday" value={s.weekday} onChange={(e) => set({ weekday: Number(e.target.value) })}>
                  {range(1, 7).map((d) => (
                    <option key={d} value={d}>
                      {t(`rep.day.${d}` as TKey)}
                    </option>
                  ))}
                </NativeSelect>
              </Field>
            )}
            {s.every === "monthly" && (
              <Field label={t("rep.sch.day")} htmlFor="sch-day">
                <NativeSelect id="sch-day" value={s.day} onChange={(e) => set({ day: Number(e.target.value) })}>
                  {range(1, 28).map((d) => (
                    <option key={d} value={d}>
                      {d}
                    </option>
                  ))}
                </NativeSelect>
              </Field>
            )}
            <Field label={t("rep.sch.hour")} htmlFor="sch-hour" help={timezone}>
              <NativeSelect id="sch-hour" value={s.hour} onChange={(e) => set({ hour: Number(e.target.value) })}>
                {range(0, 23).map((h) => (
                  <option key={h} value={h}>
                    {clock(h)}
                  </option>
                ))}
              </NativeSelect>
            </Field>
          </div>
          <p className="m-0 text-xs text-muted">{t(`rep.sch.${s.every}.covers`)}</p>
          <Field label={t("rep.sch.to")} htmlFor="sch-to" help={t("rep.sch.toHelp")}>
            <Input id="sch-to" value={to} placeholder="ad@firma.com" onChange={(e) => setTo(e.target.value)} />
          </Field>
          {s.id && (
            <label className="flex items-center gap-2 text-sm">
              <input type="checkbox" checked={useCurrent} onChange={(e) => setUseCurrent(e.target.checked)} />
              {t("rep.sch.useCurrent")}
            </label>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={onClose}>
              {t("common.cancel")}
            </Button>
            <Button type="submit" disabled={m.isPending || s.name.trim() === ""}>
              {t("common.save")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

// Zamanlanmış raporlar: sayfadaki geçerli seçimler plan olarak kaydedilir ve e-postayla gönderilir.
export function Schedules({ currentQuery, defaultName, canUse }: { currentQuery: () => string; defaultName: string; canUse: boolean }) {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [editing, setEditing] = useState<Schedule | null>(null);
  const [removing, setRemoving] = useState<Schedule | null>(null);
  const q = useQuery({ queryKey: KEY, queryFn: () => apiGet<{ data: ScheduleList }>("/api/reports/schedules").then((r) => r.data), retry: false });
  const refresh = () => qc.invalidateQueries({ queryKey: KEY });
  const fail = (e: Error) => toast.error(translateServerMessage(e.message, lang));
  const toggle = useMutation({ mutationFn: save, onError: fail, onSettled: refresh });
  const send = useMutation({
    mutationFn: (s: Schedule) => apiPost(`/api/reports/schedules/${encodeURIComponent(s.id)}/send`),
    onSuccess: () => toast.success(t("rep.sch.sent")),
    onError: fail,
    onSettled: refresh,
  });
  const remove = useMutation({
    mutationFn: (s: Schedule) => apiDelete(`/api/reports/schedules/${encodeURIComponent(s.id)}`),
    onSuccess: () => toast.success(t("rep.sch.deleted")),
    onError: fail,
    onSettled: refresh,
  });
  const list = q.data?.schedules ?? [];
  const when = (s: Schedule) =>
    s.every === "daily"
      ? t("rep.sch.when.daily", { h: clock(s.hour) })
      : s.every === "weekly"
        ? t("rep.sch.when.weekly", { d: t(`rep.day.${s.weekday}` as TKey), h: clock(s.hour) })
        : t("rep.sch.when.monthly", { d: s.day, h: clock(s.hour) });

  return (
    <Panel
      title={t("rep.sch.title")}
      description={t("rep.sch.desc")}
      testId="report-schedules"
      isLoading={q.isLoading}
      error={q.error}
      onRetry={() => void q.refetch()}
      aside={
        <Button variant="outline" size="sm" disabled={!q.data || !canUse || list.length >= MAX} onClick={() => setEditing(blank(defaultName, currentQuery()))}>
          <CalendarClock size={14} aria-hidden="true" />
          {t("rep.sch.add")}
        </Button>
      }
    >
      <div className="grid gap-3">
        {q.data && !q.data.email_ready && (
          <p className="m-0 rounded-control border border-warning/40 bg-warning/10 px-3 py-2 text-sm">
            {t("rep.sch.noEmail")}{" "}
            <Link to="/settings?tab=alerts" className="text-accent-text underline">
              {t("rep.sch.setupEmail")}
            </Link>
          </p>
        )}
        {list.length === 0 ? (
          <p className="m-0 text-sm text-muted">{t("rep.sch.empty")}</p>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("common.name")}</TableHead>
                <TableHead>{t("rep.sch.whenCol")}</TableHead>
                <TableHead>{t("rep.sch.last")}</TableHead>
                <TableHead>{t("alerts.enabled")}</TableHead>
                <TableHead>
                  <span className="sr-only">{t("cmdk.actions")}</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {list.map((s) => (
                <TableRow key={s.id}>
                  <TableCell className="font-medium">{s.name}</TableCell>
                  <TableCell className="text-muted">{when(s)}</TableCell>
                  <TableCell>
                    {s.last_error ? (
                      <span className="text-danger-text" title={translateServerMessage(s.last_error, lang)}>
                        {t("rep.sch.failed", { at: formatDateTime(s.last_try) })}
                      </span>
                    ) : (
                      <span className="num text-muted">{s.last_run ? formatDateTime(s.last_run) : t("rep.sch.never")}</span>
                    )}
                  </TableCell>
                  <TableCell>
                    <Switch
                      aria-label={t("rep.sch.enabledFor", { name: s.name })}
                      checked={s.enabled}
                      disabled={toggle.isPending}
                      onCheckedChange={(v) => toggle.mutate({ ...s, enabled: v })}
                    />
                  </TableCell>
                  <TableCell>
                    <div className="flex items-center justify-end gap-1">
                      <Button variant="ghost" size="sm" disabled={send.isPending || !q.data?.email_ready} onClick={() => send.mutate(s)}>
                        <Send size={14} aria-hidden="true" />
                        {t("rep.sch.sendNow")}
                      </Button>
                      <Button variant="ghost" size="sm" className="size-8 px-0" aria-label={t("rep.sch.editAria", { name: s.name })} onClick={() => setEditing(s)}>
                        <Pencil size={14} aria-hidden="true" />
                      </Button>
                      <Button variant="ghost" size="sm" className="size-8 px-0" aria-label={t("rep.sch.deleteAria", { name: s.name })} onClick={() => setRemoving(s)}>
                        <Trash2 size={14} aria-hidden="true" />
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </div>
      {editing && <ScheduleDialog initial={editing} currentQuery={currentQuery} timezone={q.data?.timezone ?? ""} onClose={() => setEditing(null)} />}
      {removing && (
        <ConfirmDialog
          title={t("rep.sch.deleteTitle")}
          message={t("rep.sch.deleteMsg", { name: removing.name })}
          confirmLabel={t("common.delete")}
          onConfirm={() => {
            remove.mutate(removing);
            setRemoving(null);
          }}
          onClose={() => setRemoving(null)}
        />
      )}
    </Panel>
  );
}
