import { useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPost, apiGet, apiUpload } from "../../api/client";
import type { Envelope, GeoSet, GeoipStatus } from "../../api/types";
import { formatBytes, formatDateTime } from "../../lib/format";

const SETS: { key: keyof GeoipStatus["sets"]; label: string }[] = [
  { key: "country", label: "Ülke" },
  { key: "asn", label: "Kurum (ASN)" },
  { key: "city", label: "Şehir" },
];

const when = (s: string | null) => (s ? formatDateTime(Date.parse(s)) : "—");

function SetRow({ label, s }: { label: string; s: GeoSet }) {
  const loaded = s.version !== "";
  return (
    <tr>
      <td>{label}</td>
      <td>{loaded ? s.version : "Yüklenmedi"}</td>
      <td>{loaded ? when(s.loaded_at) : "—"}</td>
      <td>{loaded ? `${s.rows.toLocaleString("tr-TR")} satır / ${formatBytes(s.size)}` : "—"}</td>
    </tr>
  );
}

export function GeoipSection() {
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
      setMsg(e instanceof ApiError ? e.message : "güncelleme başlatılamadı");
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
        setResults((r) => [...r, { name: f.name, ok: true, text: "yüklendi" }]);
      } catch (e) {
        setResults((r) => [...r, { name: f.name, ok: false, text: e instanceof ApiError ? e.message : "yüklenemedi" }]);
      }
    }
    setUploading(false);
    void qc.invalidateQueries({ queryKey: ["geoip"] });
  }

  return (
    <div className="geoip" data-testid="geoip-section">
      <h3>IP veritabanı (DB-IP Lite)</h3>
      {q.isLoading && <p className="muted">Yükleniyor…</p>}
      {q.error && <p className="box-error">{q.error.message}</p>}
      {st && (
        <>
          <table className="simple-table">
            <tbody>
              {SETS.map((x) => (
                <SetRow key={x.key} label={x.label} s={st.sets[x.key]} />
              ))}
            </tbody>
          </table>
          <p className="muted">Son denetim: {when(st.last_check)}</p>
          {st.last_error && <p className="form-error">Son hata: {st.last_error}</p>}
        </>
      )}
      <p>
        <button type="button" disabled={running} onClick={() => void update()}>
          {running ? "Güncelleniyor…" : "Şimdi güncelle"}
        </button>
      </p>
      {msg && (
        <p role="alert" className="form-error">
          {msg}
        </p>
      )}
      <p>
        <label>
          Dosya yükle{" "}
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
      <p className="muted">İnternete kapalı kurulumlarda dosyaları db-ip.com/db/lite'tan indirip buradan yükleyin.</p>
      <p className="muted">
        <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">
          IP verisi: DB-IP.com
        </a>
      </p>
    </div>
  );
}
