import { useState, type FormEvent } from "react";
import { Archive, Database, Gauge, HardDrive, RotateCcw, Trash2, Undo2 } from "lucide-react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiDelete, apiGet, apiPost } from "../../api/client";
import type { ArchiveRow, StorageGroupKey, StorageInfo } from "../../api/types";
import { AdminOnly } from "../../app/AdminOnly";
import { Panel } from "../../components/Panel";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { DataTableCard, TableFooter } from "../../components/ui/data-table";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { Field } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { StatCard } from "../../components/ui/stat-card";
import { CardHeader, CardTitle } from "../../components/ui/card";
import { EmptyState, ErrorState, LoadingState } from "../../components/ui/states";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { toast } from "../../components/ui/toaster";
import { CategoryBar } from "../../components/ui/viz/CategoryBar";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatBytes, formatCount, formatDateTime, formatInt, formatMax1 } from "../../lib/format";

// Grup anahtarı -> etiket ve nötr (önem derecesi taşımayan) tema rengi; çubuk ve gösterge aynı sınıfı paylaşır.
const GROUPS: { key: StorageGroupKey; label: TKey; bg: string }[] = [
  { key: "logs", label: "storage.group.logs", bg: "bg-accent" },
  { key: "rollups", label: "storage.group.rollups", bg: "bg-accent/60" },
  { key: "geo", label: "storage.group.geo", bg: "bg-accent/35" },
  { key: "archive", label: "storage.group.archive", bg: "bg-muted" },
  { key: "system", label: "storage.group.system", bg: "bg-muted/60" },
  { key: "other", label: "storage.group.other", bg: "bg-muted/30" },
];

const STAT_GRID = "grid grid-cols-[repeat(auto-fit,minmax(min(100%,140px),1fr))] gap-3";
const finite = (n: number | null | undefined): n is number => typeof n === "number" && Number.isFinite(n);

function StatsSection({ q }: { q: ReturnType<typeof useStorageQuery> }) {
  const { t, lang } = useT();
  const body = (() => {
    if (q.error) return <ErrorState message={translateServerMessage(q.error.message, lang)} onRetry={() => void q.refetch()} />;
    if (q.isLoading || !q.data) return <LoadingState rows={2} />;
    const s = q.data.data;
    // En az bir tam gün veri yoksa (days < 1) ya da tahmin boşsa NaN/Infinity yerine "yetersiz veri" gösterilir.
    const enough = s.rate.days >= 1 && finite(s.estimate.raw_days_fit) && s.logs.rows > 0;
    const fit = enough ? formatInt(Math.round(s.estimate.raw_days_fit as number)) : null;
    return (
      <div className="grid gap-3">
        <p data-testid="storage-summary" className="m-0 text-sm">
          {fit !== null
            ? t("storage.summary", { logs: formatCount(s.rate.logs_per_day), bytes: formatBytes(s.rate.bytes_per_day), days: fit })
            : t("storage.summaryNone")}
        </p>
        <div className={STAT_GRID} role="group" aria-label={t("storage.statsLabel")}>
          <StatCard icon={Gauge} label={t("storage.stat.ratio")} value={s.logs.ratio > 0 && finite(s.logs.ratio) ? `${formatMax1(s.logs.ratio)}×` : "—"} />
          <StatCard icon={Database} label={t("storage.stat.perLog")} value={s.logs.rows > 0 && finite(s.logs.bytes_per_log) ? formatBytes(s.logs.bytes_per_log) : "—"} />
          <StatCard icon={HardDrive} label={t("storage.stat.perDay")} value={s.rate.days >= 1 ? formatCount(s.rate.logs_per_day) : "—"} />
          <StatCard icon={Archive} label={t("storage.stat.fit")} value={fit !== null ? t("storage.fitDays", { n: fit }) : "—"} />
        </div>
      </div>
    );
  })();
  return <div data-testid="storage-stats">{body}</div>;
}

function UsageCard({ q }: { q: ReturnType<typeof useStorageQuery> }) {
  const { t } = useT();
  const s = q.data?.data;
  const groups = GROUPS.map((g) => ({ ...g, bytes: s?.groups.find((x) => x.key === g.key)?.bytes ?? 0 }));
  const total = groups.reduce((a, g) => a + g.bytes, 0);
  return (
    <Panel
      title={t("storage.usage.title")}
      testId="storage-usage"
      isLoading={q.isLoading}
      error={q.error}
      onRetry={() => void q.refetch()}
      empty={!!s && total === 0}
      aside={total > 0 ? <span className="num text-xs text-muted">{t("storage.usage.total", { v: formatBytes(total) })}</span> : undefined}
    >
      <div className="grid gap-3">
        <CategoryBar values={groups.map((g) => g.bytes)} colors={groups.map((g) => g.bg)} labels={groups.map((g) => t(g.label))} className="h-3" />
        <ul className="m-0 grid list-none grid-cols-[repeat(auto-fit,minmax(min(100%,160px),1fr))] gap-x-4 gap-y-2 p-0 text-sm">
          {groups.map((g) => (
            <li key={g.key} data-group={g.key} className="flex min-w-0 items-center gap-2">
              <span aria-hidden="true" className={`size-2.5 shrink-0 rounded-full ${g.bg}`} />
              <span className="truncate text-muted">{t(g.label)}</span>
              <span className="num ml-auto shrink-0">{formatBytes(g.bytes)}</span>
            </li>
          ))}
        </ul>
      </div>
    </Panel>
  );
}

function useStorageQuery() {
  return useQuery({
    queryKey: ["storage"],
    queryFn: () => apiGet<{ data: StorageInfo }>("/api/storage"),
    refetchInterval: 60_000,
    retry: false,
  });
}

function useActionError() {
  const { t, lang } = useT();
  // 409'un anlamı uç noktaya göre değişir (restore: gün zaten veritabanında / geri yükleme sürüyor;
  // release: geri yükleme sürüyor; delete: gün sabitli ya da hâlâ veritabanında).
  return (e: unknown, kind: "restore" | "release" | "delete") => {
    if (e instanceof ApiError && e.status === 409) {
      if (/in progress/i.test(e.message)) toast.error(t("storage.err.restoring"));
      else if (kind === "delete") toast.error(t("storage.err.deleteBlocked"));
      else toast.error(t("storage.err.exists"));
    } else toast.error(t("storage.err.generic", { msg: e instanceof ApiError ? translateServerMessage(e.message, lang) : String(e) }));
  };
}

const MAX_KEEP = 30;

function RestoreDialog({ row, onClose, onDone }: { row: ArchiveRow | null; onClose: () => void; onDone: () => void }) {
  const { t } = useT();
  const fail = useActionError();
  const [keep, setKeep] = useState("7");
  const [busy, setBusy] = useState(false);
  const [touched, setTouched] = useState(false);
  // Kapanış animasyonu/odak yaşam döngüsü için son satır korunur.
  const [last, setLast] = useState<ArchiveRow | null>(null);
  if (row && row !== last) {
    setLast(row);
    setKeep("7");
    setTouched(false);
  }
  const r = row ?? last;
  const n = Number(keep);
  const valid = keep.trim() !== "" && Number.isInteger(n) && n >= 1 && n <= MAX_KEEP;
  async function submit(e: FormEvent) {
    e.preventDefault();
    setTouched(true);
    if (!r || !valid || busy) return;
    setBusy(true);
    try {
      // Eşzamanlı ve dakikalar sürebilir: istek kısa süreyle zaman aşımına uğratılmaz; düğme bekleme durumunu gösterir.
      const res = await apiPost<{ data?: { keep_until?: string } } | undefined>(`/api/archives/${r.id}/restore`, { keep_days: n });
      const until = res?.data?.keep_until;
      toast.success(t("storage.restore.done", { day: r.day, date: until ? formatDateTime(Date.parse(until)) : "—" }));
      onDone();
      onClose();
    } catch (err) {
      fail(err, "restore");
      onDone();
      if (err instanceof ApiError && err.status === 409) onClose();
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog open={!!row} onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent>
        {r && (
          <form onSubmit={(e) => void submit(e)} className="grid gap-3" noValidate>
            <DialogTitle>{t("storage.restore.title", { day: r.day })}</DialogTitle>
            <DialogDescription>{t("storage.restore.body", { day: r.day })}</DialogDescription>
            <Field label={t("storage.restore.keepDays")} htmlFor="keep-days" help={t("storage.restore.keepHelp")} error={touched && !valid ? t("storage.restore.invalid") : undefined}>
              <Input id="keep-days" type="number" inputMode="numeric" min={1} max={MAX_KEEP} step={1} value={keep} onChange={(e) => setKeep(e.target.value)} aria-invalid={touched && !valid} disabled={busy} />
            </Field>
            <DialogFooter>
              <Button variant="outline" onClick={onClose} disabled={busy}>
                {t("common.cancel")}
              </Button>
              <Button type="submit" disabled={busy} aria-busy={busy}>
                {busy ? t("storage.restore.pending") : t("storage.restore.confirm")}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}

function DeleteDialog({ row, onClose, onDone }: { row: ArchiveRow | null; onClose: () => void; onDone: () => void }) {
  const { t } = useT();
  const fail = useActionError();
  const [busy, setBusy] = useState(false);
  const [last, setLast] = useState<ArchiveRow | null>(null);
  if (row && row !== last) setLast(row);
  const r = row ?? last;
  async function confirm() {
    if (!r || busy) return;
    setBusy(true);
    try {
      const res = await apiDelete<{ data?: { pending?: boolean } } | undefined>(`/api/archives/${r.id}`);
      toast.success(res?.data?.pending ? t("storage.delete.queued") : t("storage.delete.done", { day: r.day }));
      onDone();
      onClose();
    } catch (err) {
      fail(err, "delete");
      onDone();
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog open={!!row} onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent>
        {r && (
          <>
            <DialogTitle>{t("storage.delete.title", { day: r.day })}</DialogTitle>
            <DialogDescription>{t("storage.delete.body", { day: r.day })}</DialogDescription>
            <DialogFooter>
              <Button variant="outline" onClick={onClose} disabled={busy}>
                {t("common.cancel")}
              </Button>
              <Button variant="destructive" onClick={() => void confirm()} disabled={busy}>
                {t("storage.delete.confirm")}
              </Button>
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}

function ArchiveCard({ onOpenRetention }: { onOpenRetention: () => void }) {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const fail = useActionError();
  const [restoring, setRestoring] = useState<ArchiveRow | null>(null);
  const [deleting, setDeleting] = useState<ArchiveRow | null>(null);
  const [releasing, setReleasing] = useState<string | null>(null);
  const list = useQuery({
    queryKey: ["archives"],
    queryFn: () => apiGet<{ data: ArchiveRow[] | null }>("/api/archives"),
    retry: false,
  });
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ["archives"] });
    void qc.invalidateQueries({ queryKey: ["storage"] });
  };
  async function release(r: ArchiveRow) {
    setReleasing(r.id);
    try {
      await apiPost(`/api/archives/${r.id}/release`);
      toast.success(t("storage.release.done", { day: r.day }));
    } catch (e) {
      fail(e, "release");
    } finally {
      setReleasing(null);
      refresh();
    }
  }
  const rows = list.data?.data ?? [];
  let body;
  if (list.error) body = <ErrorState message={translateServerMessage(list.error.message, lang)} onRetry={() => void list.refetch()} />;
  else if (list.isLoading || !list.data) body = <LoadingState rows={3} />;
  else if (rows.length === 0)
    body = (
      <EmptyState
        icon={<Archive size={22} />}
        title={t("storage.archive.emptyTitle")}
        action={
          <Button variant="outline" size="sm" onClick={onOpenRetention}>
            {t("storage.archive.goRetention")}
          </Button>
        }
      />
    );
  else {
    const total = rows.reduce((a, r) => a + r.bytes, 0);
    body = (
      <>
        <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="sticky left-0 bg-surface-2">{t("storage.archive.col.day")}</TableHead>
                <TableHead className="text-right">{t("storage.archive.col.size")}</TableHead>
                <TableHead>{t("storage.archive.col.created")}</TableHead>
                <TableHead>{t("storage.archive.col.status")}</TableHead>
                <TableHead>{t("storage.archive.col.actions")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((r) => (
                <TableRow key={r.id} data-archive={r.id}>
                  <TableCell className="num sticky left-0 whitespace-nowrap bg-surface font-medium">{r.day}</TableCell>
                  <TableCell className="num whitespace-nowrap text-right">{r.bytes > 0 ? formatBytes(r.bytes) : "—"}</TableCell>
                  <TableCell className="num whitespace-nowrap">{formatDateTime(Date.parse(r.created_at))}</TableCell>
                  <TableCell className="whitespace-nowrap">
                    {r.restored ? (
                      <Badge variant="warning">{t("storage.archive.status.restored", { date: r.keep_until ? formatDateTime(Date.parse(r.keep_until)) : "—" })}</Badge>
                    ) : (
                      <Badge>{t("storage.archive.status.archived")}</Badge>
                    )}
                  </TableCell>
                  <TableCell>
                    <div role="group" aria-label={t("storage.rowActions", { day: r.day })} className="flex gap-1.5">
                      {r.restored ? (
                        <Button variant="outline" size="sm" disabled={releasing === r.id} onClick={() => void release(r)}>
                          <Undo2 size={14} aria-hidden="true" />
                          {t("storage.release")}
                        </Button>
                      ) : (
                        <>
                          <Button variant="outline" size="sm" onClick={() => setRestoring(r)}>
                            <RotateCcw size={14} aria-hidden="true" />
                            {t("storage.restore")}
                          </Button>
                          <Button variant="outline" size="sm" onClick={() => setDeleting(r)}>
                            <Trash2 size={14} aria-hidden="true" />
                            {t("storage.delete")}
                          </Button>
                        </>
                      )}
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
        </Table>
        <TableFooter text={t("storage.archive.count", { n: formatInt(rows.length), size: formatBytes(total) })} />
      </>
    );
  }
  return (
    <DataTableCard data-testid="storage-archive">
      <CardHeader className="pb-3">
        <CardTitle>{t("storage.archive.title")}</CardTitle>
      </CardHeader>
      {body}
      <RestoreDialog row={restoring} onClose={() => setRestoring(null)} onDone={refresh} />
      <DeleteDialog row={deleting} onClose={() => setDeleting(null)} onDone={refresh} />
    </DataTableCard>
  );
}

function ArchiveFailuresBanner({ q }: { q: ReturnType<typeof useStorageQuery> }) {
  const { t } = useT();
  const n = q.data?.data.archive_failures_24h;
  if (typeof n !== "number" || !(n > 0)) return null;
  return (
    <p
      role="alert"
      data-testid="archive-failures"
      className="m-0 rounded-control border border-warning/50 bg-warning/10 px-3 py-2 text-sm text-warning-text"
    >
      {t("storage.archiveFailures", { n: formatInt(n) })}
    </p>
  );
}

export function StorageTab({ onOpenRetention }: { onOpenRetention: () => void }) {
  const q = useStorageQuery();
  return (
    <div className="storage grid min-w-0 gap-4">
      <ArchiveFailuresBanner q={q} />
      <StatsSection q={q} />
      <UsageCard q={q} />
      <AdminOnly>
        <ArchiveCard onOpenRetention={onOpenRetention} />
      </AdminOnly>
    </div>
  );
}
