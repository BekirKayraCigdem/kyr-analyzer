import { useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPost, apiGet, apiUpload } from "../../api/client";
import type { Envelope, GeoSet, GeoipStatus } from "../../api/types";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatBytes, formatDateTime, formatInt } from "../../lib/format";

const SETS: { key: keyof GeoipStatus["sets"]; label: TKey }[] = [
  { key: "country", label: "geoip.country" },
  { key: "asn", label: "geoip.asn" },
  { key: "city", label: "geoip.city" },
];

const when = (s: string | null) => (s ? formatDateTime(Date.parse(s)) : "—");

function SetRow({ label, s }: { label: string; s: GeoSet }) {
  const { t } = useT();
  const loaded = s.version !== "";
  return (
    <tr>
      <td>{label}</td>
      <td>{loaded ? s.version : t("geoip.notLoaded")}</td>
      <td>{loaded ? when(s.loaded_at) : "—"}</td>
      <td>{loaded ? t("geoip.rows", { n: formatInt(s.rows), size: formatBytes(s.size) }) : "—"}</td>
    </tr>
  );
}

export function GeoipSection() {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [started, setStarted] = useState(false);
  const startedAt = useRef(0);
  const [msg, setMsg] = useState("");
  const [results, setResults] = useState<{ name: string; ok: boolean; text: string }[]>([]);
  const [uploading, setUploading] = useState(false);
  const q = useQuery({
    queryKey: ["geoip"],
    queryFn: () => apiGet<Envelope<GeoipStatus>>("/api/geoip"),
    // Güncelleme sürerken (veya yeni başlatılmışken) 3 sn'de bir sorgulanır.
    refetchInterval: (query) => (started || query.state.data?.data.running ? 3000 : false),
    retry: false,
  });
  const st = q.data?.data;
  const running = started || !!st?.running;
  // Sunucu çalışmıyor diyorsa yerel "başlatıldı" bayrağı düşer.
  useEffect(() => {
    if (started && st && !st.running && q.dataUpdatedAt > startedAt.current) setStarted(false);
  }, [started, st, q.dataUpdatedAt]);

  async function update() {
    setMsg("");
    try {
      await apiPost("/api/geoip/update");
      startedAt.current = Date.now();
      setStarted(true);
      void qc.invalidateQueries({ queryKey: ["geoip"] });
    } catch (e) {
      setMsg(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("geoip.updateFailed"));
    }
  }

  async function upload(files: FileList | null) {
    if (!files || files.length === 0) return;
    const list = Array.from(files);
    setUploading(true);
    setResults([]);
    for (const f of list) {
      try {
        await apiUpload("/api/geoip/upload", f);
        setResults((r) => [...r, { name: f.name, ok: true, text: t("geoip.uploaded") }]);
      } catch (e) {
        setResults((r) => [...r, { name: f.name, ok: false, text: e instanceof ApiError ? translateServerMessage(e.message, lang) : t("geoip.uploadFailed") }]);
      }
    }
    setUploading(false);
    void qc.invalidateQueries({ queryKey: ["geoip"] });
  }

  return (
    <div className="geoip" data-testid="geoip-section">
      <h3>{t("geoip.title")}</h3>
      {q.isLoading && <p className="muted">{t("common.loading")}</p>}
      {q.error && <p className="box-error">{translateServerMessage(q.error.message, lang)}</p>}
      {st && (
        <>
          <table className="simple-table">
            <tbody>
              {SETS.map((x) => (
                <SetRow key={x.key} label={t(x.label)} s={st.sets[x.key]} />
              ))}
            </tbody>
          </table>
          <p className="muted">{t("geoip.lastCheck", { v: when(st.last_check) })}</p>
          {st.last_error && <p className="form-error">{t("geoip.lastError", { v: translateServerMessage(st.last_error, lang) })}</p>}
        </>
      )}
      <p>
        <button type="button" disabled={running} onClick={() => void update()}>
          {running ? t("geoip.updating") : t("geoip.updateNow")}
        </button>
      </p>
      {msg && (
        <p role="alert" className="form-error">
          {msg}
        </p>
      )}
      <p>
        <label>
          {t("geoip.upload")}{" "}
          <input
            type="file"
            multiple
            accept=".csv,.gz,.mmdb"
            disabled={uploading}
            onChange={(e) => {
              void upload(e.target.files);
              e.target.value = "";
            }}
          />
        </label>
      </p>
      {results.length > 0 && (
        <ul aria-live="polite">
          {results.map((r, i) => (
            <li key={i} className={r.ok ? undefined : "form-error"}>
              {r.name}: {r.text}
            </li>
          ))}
        </ul>
      )}
      <p className="muted">{t("geoip.offlineNote")}</p>
      <p className="muted">
        <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">
          {t("log.dbipCredit")}
        </a>
      </p>
    </div>
  );
}
