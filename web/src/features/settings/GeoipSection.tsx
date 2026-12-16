import { useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPost, apiGet, apiUpload } from "../../api/client";
import type { Envelope, GeoSet, GeoipStatus } from "../../api/types";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { Download, RefreshCw, Upload } from "lucide-react";
import { Panel } from "../../components/Panel";
import { Button } from "../../components/ui/button";
import { FormError } from "../../components/ui/field";
import { Table, TableBody, TableCell, TableRow } from "../../components/ui/table";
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
    <TableRow>
      <TableCell className="font-medium">{label}</TableCell>
      <TableCell className="mono">{loaded ? s.version : <span className="text-muted">{t("geoip.notLoaded")}</span>}</TableCell>
      <TableCell className="num">{loaded ? when(s.loaded_at) : "—"}</TableCell>
      <TableCell className="num">{loaded ? t("geoip.rows", { n: formatInt(s.rows), size: formatBytes(s.size) }) : "—"}</TableCell>
    </TableRow>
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
    <Panel
      title={t("geoip.title")}
      testId="geoip-section"
      id="settings-geoip"
      bodyClassName="p-0 pt-3"
      tabIndex={-1}
      isLoading={q.isLoading}
      error={q.error}
      onRetry={() => void q.refetch()}
      aside={
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" size="sm" disabled={running} onClick={() => void update()}>
            <RefreshCw size={14} aria-hidden="true" className={running ? "animate-spin" : undefined} />
            {running ? t("geoip.updating") : t("geoip.updateNow")}
          </Button>
          <label
            className={`inline-flex h-8 cursor-pointer items-center gap-2 rounded-control border border-border px-2.5 text-xs font-medium hover:bg-surface-2 focus-within:outline-2 focus-within:outline-offset-2 focus-within:outline-accent ${uploading ? "pointer-events-none opacity-50" : ""}`}
          >
            <Upload size={14} aria-hidden="true" />
            {t("geoip.upload")}
            <input
              type="file"
              multiple
              accept=".csv,.gz,.mmdb"
              disabled={uploading}
              className="sr-only"
              onChange={(e) => {
                void upload(e.target.files);
                e.target.value = "";
              }}
            />
          </label>
        </div>
      }
    >
      <div className="grid gap-3">
        {st && (
          <>
            <Table>
              <TableBody>
                {SETS.map((x) => (
                  <SetRow key={x.key} label={t(x.label)} s={st.sets[x.key]} />
                ))}
              </TableBody>
            </Table>
            <p className="m-0 px-4 text-xs text-muted">{t("geoip.lastCheck", { v: when(st.last_check) })}</p>
            {st.last_error && (
              <div className="px-4">
                <FormError>{t("geoip.lastError", { v: translateServerMessage(st.last_error, lang) })}</FormError>
              </div>
            )}
          </>
        )}
        <div className="grid gap-2 px-4 pb-4">
          {msg && <FormError>{msg}</FormError>}
          {results.length > 0 && (
            <ul aria-live="polite" className="m-0 grid list-none gap-1 p-0 text-sm">
              {results.map((r, i) => (
                <li key={i} className={r.ok ? "text-success-text" : "form-error text-danger-text"}>
                  {r.name}: {r.text}
                </li>
              ))}
            </ul>
          )}
          <p className="m-0 flex items-start gap-2 text-xs text-muted">
            <Download size={14} aria-hidden="true" className="mt-0.5 shrink-0" />
            {t("geoip.offlineNote")}
          </p>
          <p className="m-0 text-xs text-muted">
            <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">
              {t("log.dbipCredit")}
            </a>
          </p>
        </div>
      </div>
    </Panel>
  );
}
