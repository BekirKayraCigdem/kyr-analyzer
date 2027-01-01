import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { apiGet } from "../../api/client";
import type { IpInfo } from "../../api/types";
import { useT, type Lang } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { useMe } from "../../app/useMe";
import { Badge } from "../../components/ui/badge";
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "../../components/ui/sheet";
import { LoadingState } from "../../components/ui/states";
import { BarList } from "../../components/ui/viz/BarList";
import { WorldMap } from "../../components/ui/viz/WorldMap";
import { formatAgo, formatBytes, formatDateTime, formatInt } from "../../lib/format";
import { BanButton } from "../bans/BanButton";
import { countryFlag, countryName } from "./country";
import { useHostName } from "./HostNames";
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

export function IpCardBody({ ip, onClose }: { ip: string; onClose: () => void }) {
  const { t, lang } = useT();
  const { isAdmin } = useMe();
  const { open } = useIpCard();
  const hostName = useHostName();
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
    <Sheet open onOpenChange={(o) => !o && onClose()}>
      <SheetContent className="w-[min(480px,100vw)]">
        <SheetTitle className="mono m-0 text-base">{ip}</SheetTitle>
        {d?.host && <p className="m-0 text-sm text-muted">{d.host}</p>}
        <SheetDescription className="sr-only">{t("ip.map")}</SheetDescription>
        {isLoading && <LoadingState rows={5} />}
        {error && (
          <p role="alert" className="m-0 rounded-control border border-danger/40 bg-danger/10 px-3 py-2 text-sm text-danger-text">
            {translateServerMessage(error.message, lang)}
          </p>
        )}
        {d && s && (
          <div className="ip-card grid gap-4">
            {!!d.intel?.length && (
              <p className="m-0 rounded-control border border-danger/40 bg-danger/10 px-3 py-2 text-sm text-danger-text">{t("intel.ipListed", { v: d.intel.join(", ") })}</p>
            )}
            {loaded ? (
              <div className="grid gap-1">
                <p className="m-0 flex items-center gap-2 text-base">
                  {flag && <span aria-hidden>{flag}</span>}
                  <strong>{`${countryName(d.country_code, lang)}${place}`}</strong>
                </p>
                <p className="m-0 flex flex-wrap items-center gap-2 text-sm text-muted">
                  {d.asn > 0 && <span>{`AS${d.asn} ${d.org}`.trim()}</span>}
                  <Badge variant={d.scope === "public" ? "accent" : "neutral"}>
                    {SCOPES.has(d.scope) ? t(`ip.scope.${d.scope}` as "ip.scope.public") : d.scope}
                  </Badge>
                </p>
                {d.scope === "public" && d.fgt_country && fgtDiffers(d.fgt_country, d.country_code, lang) && (
                  <p className="m-0 text-xs text-muted">{`${t("ip.fwCountry")}: ${d.fgt_country}`}</p>
                )}
              </div>
            ) : (
              <p className="m-0 text-sm text-muted">
                {t("ip.notLoaded")}
                {isAdmin && (
                  <>
                    {" "}
                    <Link to="/settings">{t("nav.settings")}</Link>
                  </>
                )}
              </p>
            )}

            {loaded && flag && d.scope === "public" && (
              <div data-testid="ip-map" className="mx-auto w-3/4 overflow-hidden rounded-control border border-border bg-surface-2 p-1">
                <WorldMap interactive={false} maxBubble={9} data={[{ cc: d.country_code, value: Math.max(1, s.count) }]} />
              </div>
            )}

            {s.count === 0 ? (
              <p className="m-0 text-sm text-muted">{t("ip.noRecords")}</p>
            ) : (
              <section className="grid gap-1 text-sm">
                <h3 className="m-0 text-sm font-medium text-muted">{t("ip.ours")}</h3>
                <p className="m-0">
                  {t("ip.seenLine", {
                    first: s.first ? formatDateTime(s.first) : "—",
                    last: s.last ? formatAgo(s.last, Date.now()) : "—",
                    count: formatInt(s.count),
                    src: formatInt(s.as_src),
                    dst: formatInt(s.as_dst),
                  })}
                </p>
                <p className="m-0">{t("ip.bytesLine", { sent: formatBytes(s.sent_bytes), rcvd: formatBytes(s.rcvd_bytes) })}</p>
                <p className="m-0">{t("ip.verdictLine", { allowed: formatInt(s.allowed), blocked: formatInt(s.blocked) })}</p>
                {d.threats > 0 && <p className="ip-threats m-0 font-medium text-danger-text">{t("ip.threats", { n: formatInt(d.threats) })}</p>}
              </section>
            )}

            {d.top_ports.length > 0 && (
              <section className="grid gap-2">
                <h3 className="m-0 text-sm font-medium text-muted">{t("ip.topPorts")}</h3>
                <BarList
                  aria-label={t("ip.topPorts")}
                  valueFormatter={formatInt}
                  data={d.top_ports.map((p) => ({ name: String(p.port), value: p.count }))}
                />
              </section>
            )}
            {d.top_peers.length > 0 && (
              <section className="grid gap-2">
                <h3 className="m-0 text-sm font-medium text-muted">{t("ip.topPeers")}</h3>
                <BarList
                  aria-label={t("ip.topPeers")}
                  valueFormatter={formatInt}
                  data={d.top_peers.map((p) => ({ name: p.ip, hint: hostName(p.ip), value: p.count, onClick: () => open(p.ip) }))}
                />
              </section>
            )}

            <div className="ip-actions flex flex-wrap items-center gap-3 text-sm">
              {d.scope !== "reserved" && <BanButton ips={[ip]} />}
              <Link to={logsHref("srcip", ip)}>{t("ip.asSrc")}</Link>
              <Link to={logsHref("dstip", ip)}>{t("ip.asDst")}</Link>
              {d.scope === "public" && (
                <a href={`https://www.abuseipdb.com/check/${encodeURIComponent(ip)}`} target="_blank" rel="noopener noreferrer">
                  {t("ip.abuse")}
                </a>
              )}
            </div>
            <p className="m-0 text-xs text-muted">
              <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">{t("log.dbipCredit")}</a>
            </p>
          </div>
        )}
      </SheetContent>
    </Sheet>
  );
}
