import { BellOff } from "lucide-react";
import { Link } from "react-router";
import { useMe } from "../../app/useMe";
import { Badge } from "../../components/ui/badge";
import { Card, CardHeader, CardTitle } from "../../components/ui/card";
import { EmptyState, ErrorState, LoadingState } from "../../components/ui/states";
import { buttonVariants } from "../../components/ui/button";
import { type FeedItem, useAlertFeed } from "../../components/NotificationsBell";
import { useT, type TKey } from "../../i18n";
import { feedTitle } from "../anomalies/anomaly";
import { filterToSearch } from "../../lib/filter";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { formatAgo } from "../../lib/format";
import { useNow } from "../../lib/useNow";

const MAX_EVENTS = 50;

const RULES = new Set(["device_silent", "collector_down", "disk_low", "threat_spike", "unknown_sender"]);
const ruleName = (r: string, t: (k: TKey) => string) => (RULES.has(r) ? t(`alerts.rule.${r}` as TKey) : r);

function Row({ item, now, active }: { item: FeedItem; now: number; active?: boolean }) {
  const { t } = useT();
  const ms = Date.parse(item.at);
  const firing = item.state === "firing";
  return (
    <li className="flex items-start gap-2 rounded-control px-2 py-2 text-sm transition-colors duration-150 ease-out hover:bg-surface-2">
      <Badge variant={active ? "danger" : firing ? "warning" : "success"} className="mt-0.5 shrink-0">
        {active ? t("dash.feed.activeBadge") : firing ? t("bell.firing") : t("bell.resolved")}
      </Badge>
      <div className="min-w-0 flex-1">
        <div className="truncate">
          {item.incident ? (
            <Link to={`/incidents/${item.incident.id}`} className="text-fg hover:text-accent">
              {feedTitle(item, t)}
            </Link>
          ) : (
            feedTitle(item, t)
          )}
        </div>
        <div className="truncate text-xs text-muted">{item.rule === "anomaly" ? t("nav.anomalies") : item.incident ? `${t("nav.incidents")} · ${t(`sev.${item.incident.severity}` as TKey)}` : ruleName(item.rule, t)}</div>
      </div>
      <time dateTime={item.at} title={item.at} className="num shrink-0 text-xs text-muted">
        {Number.isNaN(ms) ? "" : formatAgo(ms, now)}
      </time>
    </li>
  );
}

// #alerts: bildirim zilinin "Tümünü gör" bağlantısı buraya iner.
export function AlertFeed() {
  const { t } = useT();
  const { isAdmin } = useMe();
  const feed = useAlertFeed();
  const { filter } = useGlobalFilter();
  const alertsSearch = (() => {
    const p = filterToSearch(filter);
    p.set("tab", "alerts");
    return p.toString();
  })();
  const now = useNow(30_000);
  const active = feed.data?.data.active ?? [];
  const events = (feed.data?.data.events ?? []).slice(0, MAX_EVENTS);

  let body: React.ReactNode;
  if (feed.isError && !feed.data) body = <ErrorState message={t("dash.feed.error")} onRetry={() => void feed.refetch()} />;
  else if (feed.isLoading) body = <LoadingState rows={5} />;
  else
    body = (
      <div className="max-h-[420px] overflow-y-auto p-2">
        <h4 className="m-0 px-2 py-1 text-xs font-medium text-muted">{t("dash.feed.active")}</h4>
        {active.length === 0 ? (
          <EmptyState
            icon={<BellOff size={22} />}
            title={t("dash.feed.empty")}
            body={t("dash.feed.emptyBody")}
            action={
              isAdmin ? (
                <Link to={{ pathname: "/settings", search: alertsSearch }} className={buttonVariants({ variant: "outline", size: "sm" })}>
                  {t("dash.feed.configure")}
                </Link>
              ) : undefined
            }
          />
        ) : (
          <ul className="m-0 list-none p-0">
            {active.map((a) => (
              <Row key={a.key} item={a} now={now} active />
            ))}
          </ul>
        )}
        <h4 className="m-0 mt-2 px-2 py-1 text-xs font-medium text-muted">{t("dash.feed.recent")}</h4>
        {events.length === 0 ? (
          <p className="m-0 px-2 py-2 text-sm text-muted">{t("dash.feed.noEvents")}</p>
        ) : (
          <ul className="m-0 list-none p-0">
            {events.map((e, i) => (
              <Row key={`${e.key}-${e.at}-${i}`} item={e} now={now} />
            ))}
          </ul>
        )}
      </div>
    );

  return (
    <Card id="alerts" data-testid="alert-feed" className="min-w-0 scroll-mt-4">
      <CardHeader>
        <CardTitle>{t("dash.feed.title")}</CardTitle>
        {active.length > 0 && <Badge variant="danger" className="num">{active.length}</Badge>}
      </CardHeader>
      {body}
    </Card>
  );
}
