import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BellOff, ShieldBan } from "lucide-react";
import { apiGet, apiPost } from "../../api/client";
import type { Envelope } from "../../api/types";
import { Panel } from "../../components/Panel";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { toast } from "../../components/ui/toaster";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatInt } from "../../lib/format";
import { IpLink } from "../ip/IpLink";
import { kindTitle } from "./anomaly";
import { LIST_KEY } from "./SecurityLists";

type Suggestion = { entity: string; role: "dc" | "scanner" | "dns" | "repeat"; kinds: { kind: string; count: number }[]; days: number; targets: number; clients: number; last: number };
export const SUGGEST_KEY = ["anomaly-suggestions"];

// Normal işini yaptığı anlaşılan sunucular için istisna önerileri. Yönetici onaylamadan hiçbir şey susturulmaz.
export function Suggestions() {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: SUGGEST_KEY, queryFn: () => apiGet<Envelope<Suggestion[]>>("/api/anomalies/suggestions"), retry: false, staleTime: 5 * 60_000 });
  const refresh = () => Promise.all([SUGGEST_KEY, LIST_KEY, ["overview", "/api/anomalies"], ["overview", "/api/risk/entities"], ["alerts-feed"]].map((queryKey) => qc.invalidateQueries({ queryKey })));
  const accept = useMutation({
    mutationFn: async (s: Suggestion) => {
      for (const k of s.kinds) await apiPost("/api/security/list", { type: "exception", kind: k.kind, devid: "", values: [s.entity], note: t(`sug.role.${s.role}`) });
      // Açık kayıtlar taramada kapanır; tarama şu an yapılamazsa beş dakika içinde kendiliğinden çalışır.
      await apiPost("/api/anomalies/scan").catch(() => undefined);
    },
    onSuccess: () => toast.success(t("anom.excepted")),
    onError: (e) => toast.error(translateServerMessage(e.message, lang)),
    onSettled: refresh,
  });
  const ignore = useMutation({
    mutationFn: (s: Suggestion) => apiPost("/api/security/list", { type: "no_suggest", values: [s.entity] }),
    onSuccess: () => toast.success(t("sug.ignored")),
    onError: (e) => toast.error(translateServerMessage(e.message, lang)),
    onSettled: refresh,
  });
  const rows = q.data?.data ?? [];
  if (rows.length === 0) return null;
  const busy = accept.isPending || ignore.isPending;
  const why = (s: Suggestion) => t(`sug.why.${s.role}`, { clients: formatInt(s.clients), targets: formatInt(s.targets), days: formatInt(s.days), n: formatInt(s.kinds.reduce((n, k) => n + k.count, 0)) });
  return (
    <Panel title={t("sug.title")} description={t("sug.desc")} testId="anomaly-suggestions" bodyClassName="p-0 pt-3">
      <ul className="m-0 list-none p-0">
        {rows.map((s) => (
          <li key={`${s.entity}|${s.role}|${s.kinds[0]?.kind}`} className="flex flex-wrap items-center justify-between gap-3 border-t border-border px-4 py-3">
            <div className="grid min-w-0 flex-1 basis-80 gap-1">
              <div className="flex flex-wrap items-center gap-2">
                <IpLink ip={s.entity} />
                <Badge>{t(`sug.role.${s.role}`)}</Badge>
              </div>
              <p className="m-0 text-sm">{why(s)}</p>
              <p className="m-0 text-xs text-muted">{t(s.role === "repeat" ? "sug.mutesKind" : "sug.mutes", { kinds: s.kinds.map((k) => `${kindTitle(k.kind, t)} (${formatInt(k.count)})`).join(", ") })}</p>
            </div>
            <div className="flex flex-wrap gap-2">
              <Button size="sm" variant="outline" disabled={busy} aria-label={`${t("anom.do.except")}: ${s.entity}`} onClick={() => accept.mutate(s)}>
                <ShieldBan size={14} aria-hidden="true" />
                {t("anom.do.except")}
              </Button>
              <Button size="sm" variant="ghost" disabled={busy} aria-label={`${t("sug.ignore")}: ${s.entity}`} onClick={() => ignore.mutate(s)}>
                <BellOff size={14} aria-hidden="true" />
                {t("sug.ignore")}
              </Button>
            </div>
          </li>
        ))}
      </ul>
    </Panel>
  );
}
