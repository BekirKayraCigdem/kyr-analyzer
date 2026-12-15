import { useEffect, useRef, useState } from "react";
import { RefreshCw } from "lucide-react";
import { PageTitle } from "../../components/PageTitle";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiGet, apiGetText, apiPost } from "../../api/client";
import type { UpdateCommit, UpdateJobName, UpdateStatus } from "../../api/types";
import { AdminOnly } from "../../app/AdminOnly";
import { DetailDrawer } from "../../components/DetailDrawer";
import { Modal } from "../../components/Modal";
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
      <code>{c.hash}</code> · {day(c.date)} · {c.subject}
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
  return <pre className="update-log">{q.data ?? (q.error ? t("update.logFailed") : t("common.loading"))}</pre>;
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
    <section className="page update">
      <PageTitle icon={RefreshCw}>{t("nav.update")}</PageTitle>
      {noAgent && (
        <p role="alert" className="box-error">
          {t("update.noAgent")}
        </p>
      )}
      {!s && !polling && reconnecting && <p role="status"><strong>{t("common.reconnecting")}</strong></p>}
      {!s && !noAgent && !reconnecting && st.error && !polling && <p className="box-error">{translateServerMessage(st.error.message, lang)}</p>}
      {!s && st.isLoading && <p className="muted">{t("common.loading")}</p>}
      {error && (
        <p role="alert" className="form-error">
          {error}
        </p>
      )}
      {noAgent && (
        <AdminOnly>
          <p>
            <button type="button" disabled>
              {t("update.check")}
            </button>{" "}
            <button type="button" disabled>
              {t("update.apply")}
            </button>
          </p>
        </AdminOnly>
      )}
      {s && (
        <div className="update-body">
            <>
              <p>
                <strong>{t("update.installed")}</strong> <CommitLine c={s.current} />
              </p>
              <p>
                <strong>{t("update.latest")}</strong> <CommitLine c={s.remote} />{" "}
                <AdminOnly>
                  <button type="button" disabled={disabled} onClick={() => void request("/api/update/check", "check")}>
                    {t("update.check")}
                  </button>{" "}
                </AdminOnly>
                <span className="muted">{t("update.lastCheck", { v: lastCheck === null ? "—" : formatAgo(lastCheck, now) })}</span>
              </p>
              {s.last_check.error && <p className="form-error">{t("update.checkError", { msg: translateServerMessage(s.last_check.error, lang) })}</p>}
              {behind > 0 ? (
                <>
                  <p>{t("update.behind", { n: behind })}</p>
                  <ul className="update-commits">
                    {(s.commits ?? []).map((c) => (
                      <li key={c.hash}>
                        <CommitLine c={c} />
                      </li>
                    ))}
                  </ul>
                </>
              ) : (
                <p>{t("update.upToDate")}</p>
              )}
            </>
          <AdminOnly>
            {behind > 0 && (
              <p>
                <button type="button" disabled={disabled} onClick={() => setConfirming(true)}>
                  {t("update.apply")}
                </button>{" "}
                <span className="muted">{t("update.downtime")}</span>
              </p>
            )}
          </AdminOnly>
        </div>
      )}

      {polling && (
        <div className="update-progress" role="status">
          <p>
            {t("update.running", { job: jobLabel(running?.job ?? watch?.job ?? "update", t) })}
            {reconnecting && <> <strong>{t("common.reconnecting")}</strong></>}
          </p>
          <LogView id={activeId!} live />
        </div>
      )}
      {outcome &&
        (outcome.ok ? (
          <p role="status" className="update-done">
            {outcome.job === "update"
              ? t("update.doneUpdate")
              : t("update.doneJob", { job: jobLabel(outcome.job, t) })}{" "}
            {outcome.job === "update" && (
              <button type="button" onClick={() => window.location.reload()}>
                {t("update.reload")}
              </button>
            )}
          </p>
        ) : (
          <p role="alert" className="form-error">
            {t("update.failed", { job: jobLabel(outcome.job, t) })}{outcome.error ? `: ${translateServerMessage(outcome.error, lang)}` : ""}
          </p>
        ))}

      {s && (
        <>
          <h3>{t("update.recent")}</h3>
          {jobs.length === 0 ? (
            <p className="muted">{t("update.noJobs")}</p>
          ) : (
            <table className="simple-table">
              <tbody>
                {jobs.map((j) => (
                  <tr key={j.id}>
                    <td>{when(j.started)}</td>
                    <td>{jobLabel(j.job, t)}</td>
                    <td>{j.ok ? t("update.ok") : t("update.fail")}</td>
                    <td>{j.requested_by}</td>
                    <td>{j.prev || j.new ? `${j.prev || "—"} → ${j.new || "—"}` : ""}</td>
                    <td>
                      <button type="button" className="link" onClick={() => setDrawer(j.id)}>
                        {t("update.log")}
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </>
      )}

      {confirming && (
        <Modal title={t("update.confirmTitle")} onClose={() => setConfirming(false)}>
          <p>{t("update.confirmBody")}</p>
          <div className="modal-actions">
            <button
              type="button"
              onClick={() => {
                setConfirming(false);
                void request("/api/update/apply", "update");
              }}
            >
              {t("update.confirmYes")}
            </button>
            <button type="button" onClick={() => setConfirming(false)}>
              {t("common.dismiss")}
            </button>
          </div>
        </Modal>
      )}
      {drawer && (
        <DetailDrawer title={t("update.jobLog")} onClose={() => setDrawer(null)}>
          <LogView id={drawer} live={false} />
        </DetailDrawer>
      )}
    </section>
  );
}
