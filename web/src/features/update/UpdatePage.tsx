import { useEffect, useRef, useState } from "react";
import { CheckCircle2, FileText, GitCommitHorizontal, RefreshCw, SearchCheck, XCircle } from "lucide-react";
import { PageTitle } from "../../components/PageTitle";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiGet, apiGetText, apiPost } from "../../api/client";
import type { UpdateCommit, UpdateJobName, UpdateStatus } from "../../api/types";
import { AdminOnly } from "../../app/AdminOnly";
import { Panel } from "../../components/Panel";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { FormError } from "../../components/ui/field";
import { Sheet, SheetContent, SheetTitle } from "../../components/ui/sheet";
import { Table, TableBody, TableCell, TableRow } from "../../components/ui/table";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatAgo, formatDateTime } from "../../lib/format";
import { useNow } from "../../lib/useNow";

const JOB_KEYS = new Set(["check", "update", "backup", "unknown"]);
// jobLabel bilinmeyen iş adında "undefined" yerine adın kendisini döndürür.
export const jobLabel = (job: string, t: (key: TKey) => string) => (JOB_KEYS.has(job) ? t(`update.job.${job}` as TKey) : job);
const POLL_MS = 2000;
const SLOW_POLL_MS = 10_000;

const ms = (iso: string | null | undefined) => {
  const t = iso ? Date.parse(iso) : NaN;
  return Number.isNaN(t) ? null : t;
};
const when = (iso: string | null | undefined) => {
  const t = ms(iso);
  return t === null ? "—" : formatDateTime(t).slice(0, 16);
};
const day = (iso: string | null | undefined) => {
  const t = ms(iso);
  return t === null ? "—" : formatDateTime(t).slice(0, 10);
};

function CommitLine({ c }: { c: UpdateCommit }) {
  return (
    <>
      <code className="mono text-xs">{c.hash}</code> · {day(c.date)} · {c.subject}
    </>
  );
}

// Günlüğün son satırlarını verilen aralıkla yeniler (yalnız live iken); hata sessizce yutulur.
function LogView({ id, live }: { id: string; live: boolean }) {
  const { t } = useT();
  const q = useQuery({
    queryKey: ["update-log", id],
    queryFn: () => apiGetText(`/api/update/jobs/${encodeURIComponent(id)}/log`),
    refetchInterval: live ? POLL_MS : false,
    retry: false,
  });
  return <pre className="update-log m-0 max-h-[60vh] overflow-auto whitespace-pre-wrap break-words rounded-control border border-border bg-surface-2 p-3 font-mono text-xs">{q.data ?? (q.error ? t("update.logFailed") : t("common.loading"))}</pre>;
}

export function UpdatePage() {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const now = useNow(30_000);
  const [watch, setWatch] = useState<{ id: string; job: UpdateJobName } | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState("");
  const [drawer, setDrawer] = useState<string | null>(null);
  const [outcome, setOutcome] = useState<{ ok: boolean; job: UpdateJobName; error: string } | null>(null);
  const watchRef = useRef(watch);
  watchRef.current = watch;
  const runningRef = useRef(false);

  const st = useQuery({
    queryKey: ["update-status"],
    queryFn: () => apiGet<{ data: UpdateStatus }>("/api/update/status"),
    retry: false,
    // Dönen iş varken 2 sn; ağ/502 hatasında 2 sn (yeniden başlatma sürüyor olabilir);
    // 503 ("ajan yok") ve diğer hatalarda 10 sn, böylece sonradan kurulan ajan kendiliğinden bulunur.
    refetchInterval: (q) => {
      if (watchRef.current || runningRef.current) return POLL_MS;
      const e = q.state.error;
      if (!e) return false;
      return e instanceof ApiError && e.status !== 502 ? SLOW_POLL_MS : POLL_MS;
    },
  });
  const s = st.data?.data;
  const running = s?.running ?? null;
  runningRef.current = !!running;

  // Beklenen iş bitti mi: last_jobs içinde kimliği görününce.
  const finished = watch ? s?.last_jobs?.find((j) => j.id === watch.id) : undefined;
  useEffect(() => {
    if (watch && finished) {
      setOutcome({ ok: finished.ok, job: finished.job, error: finished.error });
      setWatch(null);
    }
  }, [watch, finished]);

  const activeId = running?.id ?? watch?.id ?? null;
  const polling = !!activeId;
  const status = st.error instanceof ApiError ? st.error.status : 0;
  const noAgent = !s && status === 503 && !polling;
  const transient = !!st.error && (!(st.error instanceof ApiError) || status === 502);
  const reconnecting = (polling && !!st.error) || (!s && transient);

  async function request(path: string, job: UpdateJobName) {
    setError("");
    setOutcome(null);
    try {
      const r = await apiPost<{ data: { job: string } }>(path);
      setWatch({ id: r.data.job, job });
      void qc.invalidateQueries({ queryKey: ["update-status"] });
    } catch (e) {
      setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("update.requestFailed"));
    }
  }

  const behind = s?.behind ?? 0;
  const busy = polling;
  const disabled = noAgent || busy || !s;
  const lastCheck = ms(s?.last_check.at);
  const jobs = s?.last_jobs ?? [];

  return (
    <section className="page update grid gap-4">
      <PageTitle icon={RefreshCw} summary={t("update.summary")}>
        {t("nav.update")}
      </PageTitle>
      {noAgent && (
        <p role="alert" className="m-0 rounded-control border border-warning/50 bg-warning/10 px-3 py-2 text-sm text-warning-text">
          {t("update.noAgent")}
        </p>
      )}
      {!s && !polling && reconnecting && (
        <p role="status" className="m-0">
          <strong>{t("common.reconnecting")}</strong>
        </p>
      )}
      {!s && !noAgent && !reconnecting && st.error && !polling && <FormError>{translateServerMessage(st.error.message, lang)}</FormError>}
      {!s && st.isLoading && (
        <Panel title={t("update.releaseTitle")} isLoading>
          {null}
        </Panel>
      )}
      {error && <FormError>{error}</FormError>}
      {noAgent && (
        <AdminOnly>
          <div className="flex gap-2">
            <Button variant="outline" disabled>
              <SearchCheck size={14} aria-hidden="true" />
              {t("update.check")}
            </Button>
            <Button disabled>{t("update.apply")}</Button>
          </div>
        </AdminOnly>
      )}
      {s && (
        <Panel
          title={behind > 0 ? t("update.available") : t("update.releaseTitle")}
          testId="release-card"
          aside={
            <div className="flex items-center gap-2">
              <span className="text-xs text-muted">{t("update.lastCheck", { v: lastCheck === null ? "—" : formatAgo(lastCheck, now) })}</span>
              <AdminOnly>
                <Button variant="outline" size="sm" disabled={disabled} onClick={() => void request("/api/update/check", "check")}>
                  <SearchCheck size={14} aria-hidden="true" />
                  {t("update.check")}
                </Button>
              </AdminOnly>
            </div>
          }
        >
          <div className="update-body grid gap-4">
            <dl className="m-0 grid gap-3 sm:grid-cols-2">
              <div className="grid gap-1">
                <dt className="text-xs font-semibold uppercase tracking-wide text-muted">{t("update.installed")}</dt>
                <dd className="m-0 text-sm">
                  <CommitLine c={s.current} />
                </dd>
              </div>
              <div className="grid gap-1">
                <dt className="text-xs font-semibold uppercase tracking-wide text-muted">{t("update.latest")}</dt>
                <dd className="m-0 text-sm">
                  <CommitLine c={s.remote} />
                </dd>
              </div>
            </dl>
            {s.last_check.error && <FormError>{t("update.checkError", { msg: translateServerMessage(s.last_check.error, lang) })}</FormError>}
            {behind > 0 ? (
              <div className="grid gap-2">
                <p className="m-0 text-sm font-medium">{t("update.behind", { n: behind })}</p>
                <ol className="update-commits m-0 grid list-none gap-0 p-0">
                  {(s.commits ?? []).map((c, i, arr) => (
                    <li key={c.hash} className="relative flex gap-3 pb-3 text-sm last:pb-0">
                      {i < arr.length - 1 && <span aria-hidden="true" className="absolute bottom-0 left-[7px] top-5 w-px bg-border" />}
                      <GitCommitHorizontal size={16} aria-hidden="true" className="relative mt-0.5 shrink-0 bg-surface text-accent" />
                      <span className="min-w-0">
                        <CommitLine c={c} />
                      </span>
                    </li>
                  ))}
                </ol>
              </div>
            ) : (
              <p className="m-0 flex items-center gap-2 text-sm">
                <CheckCircle2 size={16} aria-hidden="true" className="text-success" />
                {t("update.upToDate")}
              </p>
            )}
            <AdminOnly>
              {behind > 0 && (
                <div className="flex flex-wrap items-center gap-3">
                  <Button disabled={disabled} onClick={() => setConfirming(true)}>
                    {t("update.apply")}
                  </Button>
                  <span className="text-xs text-muted">{t("update.downtime")}</span>
                </div>
              )}
            </AdminOnly>
          </div>
        </Panel>
      )}

      {polling && (
        <div className="update-progress grid gap-2 rounded-card border border-border bg-surface p-4" role="status">
          <p className="m-0 flex items-center gap-2 text-sm">
            <RefreshCw size={14} aria-hidden="true" className="animate-spin text-accent" />
            <span>
              {t("update.running", { job: jobLabel(running?.job ?? watch?.job ?? "update", t) })}
              {reconnecting && (
                <>
                  {" "}
                  <strong>{t("common.reconnecting")}</strong>
                </>
              )}
            </span>
          </p>
          <LogView id={activeId!} live />
        </div>
      )}
      {outcome &&
        (outcome.ok ? (
          <p role="status" className="update-done m-0 flex flex-wrap items-center gap-3 rounded-control border border-success/40 bg-success/10 px-3 py-2 text-sm">
            <span>
              {outcome.job === "update" ? t("update.doneUpdate") : t("update.doneJob", { job: jobLabel(outcome.job, t) })}
            </span>
            {outcome.job === "update" && (
              <Button variant="outline" size="sm" onClick={() => window.location.reload()}>
                {t("update.reload")}
              </Button>
            )}
          </p>
        ) : (
          <FormError>
            {t("update.failed", { job: jobLabel(outcome.job, t) })}
            {outcome.error ? `: ${translateServerMessage(outcome.error, lang)}` : ""}
          </FormError>
        ))}

      {s && (
        <Panel title={t("update.recent")} bodyClassName="p-0 pt-3" empty={jobs.length === 0} emptyText={t("update.noJobs")}>
          <Table>
            <TableBody>
              {jobs.map((j) => (
                <TableRow key={j.id}>
                  <TableCell className="num whitespace-nowrap text-muted">{when(j.started)}</TableCell>
                  <TableCell>{jobLabel(j.job, t)}</TableCell>
                  <TableCell>
                    <Badge variant={j.ok ? "success" : "danger"}>
                      {j.ok ? <CheckCircle2 size={12} aria-hidden="true" /> : <XCircle size={12} aria-hidden="true" />}
                      {j.ok ? t("update.ok") : t("update.fail")}
                    </Badge>
                  </TableCell>
                  <TableCell className="text-muted">{j.requested_by}</TableCell>
                  <TableCell className="mono text-xs">{j.prev || j.new ? `${j.prev || "—"} → ${j.new || "—"}` : ""}</TableCell>
                  <TableCell className="text-right">
                    <Button variant="ghost" size="sm" onClick={() => setDrawer(j.id)}>
                      <FileText size={14} aria-hidden="true" />
                      {t("update.log")}
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </Panel>
      )}

      {confirming && (
        <Dialog open onOpenChange={(o) => !o && setConfirming(false)}>
          <DialogContent>
            <DialogTitle>{t("update.confirmTitle")}</DialogTitle>
            <DialogDescription>{t("update.confirmBody")}</DialogDescription>
            <DialogFooter>
              <Button variant="outline" onClick={() => setConfirming(false)}>
                {t("common.dismiss")}
              </Button>
              <Button
                onClick={() => {
                  setConfirming(false);
                  void request("/api/update/apply", "update");
                }}
              >
                {t("update.confirmYes")}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
      <Sheet open={drawer !== null} onOpenChange={(o) => !o && setDrawer(null)}>
        <SheetContent aria-describedby={undefined}>
          <SheetTitle>{t("update.jobLog")}</SheetTitle>
          {drawer && <LogView id={drawer} live={false} />}
        </SheetContent>
      </Sheet>
    </section>
  );
}
