import { useQuery } from "@tanstack/react-query";
import { TrendingUp } from "lucide-react";
import { apiGet } from "../../api/client";
import type { Envelope } from "../../api/types";
import { Panel } from "../../components/Panel";
import { Badge } from "../../components/ui/badge";
import { useT } from "../../i18n";
import { formatInt } from "../../lib/format";
import { kindTitle } from "../anomalies/anomaly";
import { IpLink } from "../ip/IpLink";

export type Habit = { ip: string; role: "dc" | "scanner" | "dns" | ""; days: number; targets: number; today: number; clients: number; surged: boolean; covered: string[]; open: string[] };

// Olaydaki cihazın her günkü davranışı. Bulguyu susturmaz; neyin işinin gereği olabileceğini, neyin açıkta kaldığını söyler.
export function Habits({ path }: { path: string }) {
  const { t } = useT();
  const q = useQuery({ queryKey: ["incident-habits", path], queryFn: () => apiGet<Envelope<Habit[]>>(`${path}/habits`), retry: false, staleTime: 5 * 60_000 });
  const rows = q.data?.data ?? [];
  if (!Array.isArray(rows) || rows.length === 0) return null;
  const names = (kinds: string[]) => kinds.map((k) => kindTitle(k, t)).join(", ");
  return (
    <Panel title={t("inc.habit")} description={t("inc.habit.desc")} testId="incident-habits">
      <ul className="m-0 grid list-none gap-4 p-0">
        {rows.map((h) => (
          <li key={h.ip} className="grid gap-1 text-sm">
            <div className="flex flex-wrap items-center gap-2">
              <IpLink ip={h.ip} />
              {h.role && <Badge>{t(`sug.role.${h.role}`)}</Badge>}
            </div>
            <p className="m-0">{h.role ? t(`sug.why.${h.role}`, { clients: formatInt(h.clients), targets: formatInt(h.targets), days: formatInt(h.days) }) : t("inc.habit.none", { targets: formatInt(h.targets) })}</p>
            {h.surged && (
              <p className="m-0 flex items-start gap-1.5 font-medium text-danger-text">
                <TrendingUp size={15} className="mt-0.5 shrink-0" aria-hidden="true" />
                {t("inc.habit.surged", { n: formatInt(h.today) })}
              </p>
            )}
            {h.covered.length > 0 && <p className="m-0 text-xs text-muted">{t("inc.habit.covered", { kinds: names(h.covered) })}</p>}
            {h.role && h.open.length > 0 && <p className="m-0 text-xs font-medium">{t("inc.habit.open", { kinds: names(h.open) })}</p>}
          </li>
        ))}
      </ul>
    </Panel>
  );
}
