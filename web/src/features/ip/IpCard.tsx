import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { apiGet } from "../../api/client";
import type { IpInfo } from "../../api/types";
import { useT, type Lang } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { useMe } from "../../app/useMe";
import { DetailDrawer } from "../../components/DetailDrawer";
import { formatAgo, formatBytes, formatDateTime, formatInt } from "../../lib/format";
import { countryFlag, countryName } from "./country";
import { IpLink } from "./IpLink";
import { useIpCard } from "./useIpCard";

const SCOPES = new Set(["public", "private", "reserved"]);
const logsHref = (field: string, ip: string) => `/logs?f=${encodeURIComponent(`${field}:${ip}`)}`;

const en = new Intl.DisplayNames(["en"], { type: "region" });
// FortiGate'in bildirdiği ülke (genelde İngilizce ad) DB-IP sonucundan farklı mı?
function fgtDiffers(fgt: string, cc: string, lang: Lang): boolean {
  const f = fgt.trim().toLowerCase();
  let n = "";
  try {
    n = (en.of(cc) ?? "").toLowerCase();
  } catch {
    /* geçersiz kod */
  }
  return f !== cc.toLowerCase() && f !== n && f !== countryName(cc, lang).toLowerCase();
}

export function IpCard() {
  const { ip, close } = useIpCard();
  if (!ip) return null;
  return <IpCardBody ip={ip} onClose={close} />;
}

function IpCardBody({ ip, onClose }: { ip: string; onClose: () => void }) {
  const { t, lang } = useT();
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
      {isLoading && <p className="muted">{t("common.loading")}</p>}
      {error && <p className="box-error">{translateServerMessage(error.message, lang)}</p>}
      {d && s && (
        <div className="ip-card">
          {loaded ? (
            <>
              <p className="ip-head">
                {flag && <span aria-hidden>{flag} </span>}
                <strong>{`${countryName(d.country_code, lang)}${place}`}</strong>
              </p>
              <p className="ip-sub">
                {d.asn > 0 && <span>{`AS${d.asn} ${d.org}`.trim()}</span>}{" "}
                <span className="badge">{SCOPES.has(d.scope) ? t(`ip.scope.${d.scope}` as "ip.scope.public") : d.scope}</span>
              </p>
              {d.scope === "public" && d.fgt_country && fgtDiffers(d.fgt_country, d.country_code, lang) && (
                <p className="muted small">{`FortiGate: ${d.fgt_country}`}</p>
              )}
            </>
          ) : (
            <p className="muted">
              {t("ip.notLoaded")}
              {isAdmin && (
                <>
                  {" "}
                  <Link to="/settings">{t("nav.settings")}</Link>
                </>
              )}
            </p>
          )}

          {s.count === 0 ? (
            <p className="muted">{t("ip.noRecords")}</p>
          ) : (
            <section>
              <h3>{t("ip.ours")}</h3>
              <p>
                {t("ip.seenLine", {
                  first: s.first ? formatDateTime(s.first) : "—",
                  last: s.last ? formatAgo(s.last, Date.now()) : "—",
                  count: formatInt(s.count),
                  src: formatInt(s.as_src),
                  dst: formatInt(s.as_dst),
                })}
              </p>
              <p>{t("ip.bytesLine", { sent: formatBytes(s.sent_bytes), rcvd: formatBytes(s.rcvd_bytes) })}</p>
              <p>{t("ip.verdictLine", { allowed: formatInt(s.allowed), blocked: formatInt(s.blocked) })}</p>
              {d.threats > 0 && <p className="ip-threats" style={{ color: "var(--danger)" }}>{t("ip.threats", { n: formatInt(d.threats) })}</p>}
            </section>
          )}

          {d.top_ports.length > 0 && (
            <section>
              <h3>{t("ip.topPorts")}</h3>
              <ul className="plain">
                {d.top_ports.map((p) => (
                  <li key={p.port}>{`${p.port} · ${formatInt(p.count)}`}</li>
                ))}
              </ul>
            </section>
          )}
          {d.top_peers.length > 0 && (
            <section>
              <h3>{t("ip.topPeers")}</h3>
              <ul className="plain">
                {d.top_peers.map((p) => (
                  <li key={p.ip}>
                    <IpLink ip={p.ip} /> <span className="muted">{formatInt(p.count)}</span>
                  </li>
                ))}
              </ul>
            </section>
          )}

          <div className="ip-actions">
            <Link to={logsHref("srcip", ip)}>{t("ip.asSrc")}</Link>
            <Link to={logsHref("dstip", ip)}>{t("ip.asDst")}</Link>
            {d.scope === "public" && (
              <a href={`https://www.abuseipdb.com/check/${encodeURIComponent(ip)}`} target="_blank" rel="noopener noreferrer">
                {t("ip.abuse")}
              </a>
            )}
          </div>
          <p className="muted small"><a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">{t("log.dbipCredit")}</a></p>
        </div>
      )}
    </DetailDrawer>
  );
}
