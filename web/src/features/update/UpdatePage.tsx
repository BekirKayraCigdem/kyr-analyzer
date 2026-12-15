import { useEffect, useRef, useState } from "react";
import { RefreshCw } from "lucide-react";
import { PageTitle } from "../../components/PageTitle";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiGet, apiGetText, apiPost } from "../../api/client";
import type { UpdateCommit, UpdateJobName, UpdateStatus } from "../../api/types";
import { AdminOnly } from "../../app/AdminOnly";
import { DetailDrawer } from "../../components/DetailDrawer";
import { Modal } from "../../components/Modal";
import { formatAgo, formatDateTime } from "../../lib/format";
import { useNow } from "../../lib/useNow";

export const JOB_LABEL: Record<string, string> = { check: "denetim", update: "güncelleme", backup: "yedek", unknown: "bilinmeyen iş" };
// jobLabel bilinmeyen iş adında "undefined" yerine adın kendisini döndürür.
export const jobLabel = (job: string) => JOB_LABEL[job] ?? job;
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
  const q = useQuery({
    queryKey: ["update-log", id],
    queryFn: () => apiGetText(`/api/update/jobs/${encodeURIComponent(id)}/log`),
    refetchInterval: live ? POLL_MS : false,
    retry: false,
  });
  return <pre className="update-log">{q.data ?? (q.error ? "Günlük okunamadı." : "Yükleniyor…")}</pre>;
}

export function UpdatePage() {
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
      setError(e instanceof ApiError ? e.message : "istek gönderilemedi");
    }
  }

  const behind = s?.behind ?? 0;
  const busy = polling;
  const disabled = noAgent || busy || !s;
  const lastCheck = ms(s?.last_check.at);
  const jobs = s?.last_jobs ?? [];

  return (
    <section className="page update">
      <PageTitle icon={RefreshCw}>Güncelleme</PageTitle>
      {noAgent && (
        <p role="alert" className="box-error">
          Güncelleme ajanı kurulu değil veya çalışmıyor. Kurulum: deploy/host/INSTALL.md
        </p>
      )}
      {!s && !polling && reconnecting && <p role="status"><strong>Yeniden bağlanıyor…</strong></p>}
      {!s && !noAgent && !reconnecting && st.error && !polling && <p className="box-error">{st.error.message}</p>}
      {!s && st.isLoading && <p className="muted">Yükleniyor…</p>}
      {error && (
        <p role="alert" className="form-error">
          {error}
        </p>
      )}
      {noAgent && (
        <AdminOnly>
          <p>
            <button type="button" disabled>
              Denetle
            </button>{" "}
            <button type="button" disabled>
              Güncelle
            </button>
          </p>
        </AdminOnly>
      )}
      {s && (
        <div className="update-body">
            <>
              <p>
                <strong>Kurulu sürüm</strong> <CommitLine c={s.current} />
              </p>
              <p>
                <strong>Son sürüm</strong> <CommitLine c={s.remote} />{" "}
                <AdminOnly>
                  <button type="button" disabled={disabled} onClick={() => void request("/api/update/check", "check")}>
                    Denetle
                  </button>{" "}
                </AdminOnly>
                <span className="muted">son denetim: {lastCheck === null ? "—" : formatAgo(lastCheck, now)}</span>
              </p>
              {s.last_check.error && <p className="form-error">Denetim hatası: {s.last_check.error}</p>}
              {behind > 0 ? (
                <>
                  <p>{`${behind} yeni değişiklik:`}</p>
                  <ul className="update-commits">
                    {(s.commits ?? []).map((c) => (
                      <li key={c.hash}>
                        <CommitLine c={c} />
                      </li>
                    ))}
                  </ul>
                </>
              ) : (
                <p>Güncel</p>
              )}
            </>
          <AdminOnly>
            {behind > 0 && (
              <p>
                <button type="button" disabled={disabled} onClick={() => setConfirming(true)}>
                  Güncelle
                </button>{" "}
                <span className="muted">Güncelleme sırasında panel ~1–3 dk erişilemez; loglar kaybolmaz.</span>
              </p>
            )}
          </AdminOnly>
        </div>
      )}

      {polling && (
        <div className="update-progress" role="status">
          <p>
            {jobLabel(running?.job ?? watch?.job ?? "update")} sürüyor…
            {reconnecting && <> <strong>Yeniden bağlanıyor…</strong></>}
          </p>
          <LogView id={activeId!} live />
        </div>
      )}
      {outcome &&
        (outcome.ok ? (
          <p role="status" className="update-done">
            {outcome.job === "update"
              ? "Güncelleme tamamlandı. Yeni sürümü yüklemek için sayfayı yenileyin."
              : `İşlem tamamlandı (${jobLabel(outcome.job)}).`}{" "}
            {outcome.job === "update" && (
              <button type="button" onClick={() => window.location.reload()}>
                Sayfayı yenile
              </button>
            )}
          </p>
        ) : (
          <p role="alert" className="form-error">
            İşlem başarısız ({jobLabel(outcome.job)}){outcome.error ? `: ${outcome.error}` : ""}
          </p>
        ))}

      {s && (
        <>
          <h3>Son işlemler</h3>
          {jobs.length === 0 ? (
            <p className="muted">Henüz işlem yok.</p>
          ) : (
            <table className="simple-table">
              <tbody>
                {jobs.map((j) => (
                  <tr key={j.id}>
                    <td>{when(j.started)}</td>
                    <td>{jobLabel(j.job)}</td>
                    <td>{j.ok ? "başarılı" : "başarısız"}</td>
                    <td>{j.requested_by}</td>
                    <td>{j.prev || j.new ? `${j.prev || "—"} → ${j.new || "—"}` : ""}</td>
                    <td>
                      <button type="button" className="link" onClick={() => setDrawer(j.id)}>
                        günlük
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
        <Modal title="Güncelleme onayı" onClose={() => setConfirming(false)}>
          <p>Panel güncellenirken ~1–3 dk erişilemez olacak. Devam edilsin mi?</p>
          <div className="modal-actions">
            <button
              type="button"
              onClick={() => {
                setConfirming(false);
                void request("/api/update/apply", "update");
              }}
            >
              Evet, güncelle
            </button>
            <button type="button" onClick={() => setConfirming(false)}>
              Vazgeç
            </button>
          </div>
        </Modal>
      )}
      {drawer && (
        <DetailDrawer title="İş günlüğü" onClose={() => setDrawer(null)}>
          <LogView id={drawer} live={false} />
        </DetailDrawer>
      )}
    </section>
  );
}
