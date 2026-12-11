import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { apiGet } from "../../api/client";
import type { IpInfo } from "../../api/types";
import { useMe } from "../../app/useMe";
import { DetailDrawer } from "../../components/DetailDrawer";
import { formatAgo, formatBytes, formatDateTime } from "../../lib/format";
import { countryFlag, countryName } from "./country";
import { IpLink } from "./IpLink";
import { useIpCard } from "./useIpCard";

const SCOPE_LABEL: Record<string, string> = { public: "Genel IP", private: "Yerel ağ", reserved: "Ayrılmış" };
const nf = new Intl.NumberFormat("tr-TR");
const logsHref = (field: string, ip: string) => `/logs?f=${encodeURIComponent(`${field}:${ip}`)}`;

const en = new Intl.DisplayNames(["en"], { type: "region" });
// FortiGate'in bildirdiği ülke (genelde İngilizce ad) DB-IP sonucundan farklı mı?
function fgtDiffers(fgt: string, cc: string): boolean {
  const f = fgt.trim().toLowerCase();
  let n = "";
  try {
    n = (en.of(cc) ?? "").toLowerCase();
  } catch {
    /* geçersiz kod */
  }
  return f !== cc.toLowerCase() && f !== n && f !== countryName(cc).toLowerCase();
}

export function IpCard() {
  const { ip, close } = useIpCard();
  if (!ip) return null;
  return <IpCardBody ip={ip} onClose={close} />;
}

function IpCardBody({ ip, onClose }: { ip: string; onClose: () => void }) {
  const { isAdmin } = useMe();
  const { data, error, isLoading } = useQuery({
    queryKey: ["ip", ip],
    queryFn: () => apiGet<{ data: IpInfo }>(`/api/ip/${encodeURIComponent(ip)}`),
    retry: false,
  });
  const d = data?.data;
  const s = d?.seen;
  const loaded = d?.geo.loaded ?? true;
  const flag = d ? countryFlag(d.country_code) : "";
  const place = d?.city ? ` · ${d.city}${d.region ? ` (${d.region})` : ""}` : "";
  return (
    <DetailDrawer title={ip} onClose={onClose}>
      {isLoading && <p className="muted">Yükleniyor…</p>}
      {error && <p className="box-error">{error.message}</p>}
      {d && s && (
        <div className="ip-card">
          {loaded ? (
            <>
              <p className="ip-head">
                {flag && <span aria-hidden>{flag} </span>}
                <strong>{`${countryName(d.country_code)}${place}`}</strong>
              </p>
              <p className="ip-sub">
                {d.asn > 0 && <span>{`AS${d.asn} ${d.org}`.trim()}</span>}{" "}
                <span className="badge">{SCOPE_LABEL[d.scope] ?? d.scope}</span>
              </p>
              {d.scope === "public" && d.fgt_country && fgtDiffers(d.fgt_country, d.country_code) && (
                <p className="muted small">{`FortiGate: ${d.fgt_country}`}</p>
              )}
            </>
          ) : (
            <p className="muted">
              IP veritabanı henüz yüklenmedi
              {isAdmin && (
                <>
                  {" "}
                  <Link to="/settings">Ayarlar</Link>
                </>
              )}
            </p>
          )}

          {s.count === 0 ? (
            <p className="muted">Bu IP için kayıt yok</p>
          ) : (
            <section>
              <h3>Bizde</h3>
              <p>
                {`ilk ${s.first ? formatDateTime(s.first) : "—"} · son ${s.last ? formatAgo(s.last, Date.now()) : "—"} · ${nf.format(s.count)} kayıt (kaynak ${nf.format(s.as_src)} / hedef ${nf.format(s.as_dst)})`}
              </p>
              <p>{`Gönderilen ${formatBytes(s.sent_bytes)} · alınan ${formatBytes(s.rcvd_bytes)}`}</p>
              <p>{`İzin ${nf.format(s.allowed)} · engel ${nf.format(s.blocked)}`}</p>
              {d.threats > 0 && <p className="ip-threats" style={{ color: "var(--danger)" }}>{`Tehdit: ${nf.format(d.threats)}`}</p>}
            </section>
          )}

          {d.top_ports.length > 0 && (
            <section>
              <h3>En çok portlar</h3>
              <ul className="plain">
                {d.top_ports.map((p) => (
                  <li key={p.port}>{`${p.port} · ${nf.format(p.count)}`}</li>
                ))}
              </ul>
            </section>
          )}
          {d.top_peers.length > 0 && (
            <section>
              <h3>En çok karşı IP&apos;ler</h3>
              <ul className="plain">
                {d.top_peers.map((p) => (
                  <li key={p.ip}>
                    <IpLink ip={p.ip} /> <span className="muted">{nf.format(p.count)}</span>
                  </li>
                ))}
              </ul>
            </section>
          )}

          <div className="ip-actions">
            <Link to={logsHref("srcip", ip)}>Kaynak olarak logları</Link>
            <Link to={logsHref("dstip", ip)}>Hedef olarak logları</Link>
            {d.scope === "public" && (
              <a href={`https://www.abuseipdb.com/check/${encodeURIComponent(ip)}`} target="_blank" rel="noopener noreferrer">
                AbuseIPDB&apos;de aç ↗
              </a>
            )}
          </div>
          <p className="muted small"><a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">IP verisi: DB-IP.com</a></p>
        </div>
      )}
    </DetailDrawer>
  );
}
