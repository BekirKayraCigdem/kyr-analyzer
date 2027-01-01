import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Bell } from "lucide-react";
import { Link, useLocation } from "react-router";
import { apiGet } from "../api/client";
import { formatAgo } from "../lib/format";
import { feedTitle, type FeedIncident } from "../features/anomalies/anomaly";
import { useT } from "../i18n";
import { Badge } from "./ui/badge";
import { EmptyState, ErrorState, LoadingState } from "./ui/states";

export type FeedItem = { key: string; rule: string; title: string; state: "firing" | "resolved"; at: string; incident?: FeedIncident };
export type Feed = { active: FeedItem[]; events: FeedItem[] };

export function useAlertFeed() {
  return useQuery({
    queryKey: ["alerts-feed"],
    queryFn: () => apiGet<{ data: Feed }>("/api/alerts/feed"),
    refetchInterval: 30_000,
    retry: false,
  });
}

const ago = (at: string) => {
  const ms = Date.parse(at);
  return Number.isNaN(ms) ? "" : formatAgo(ms, Date.now());
};

export function NotificationsBell() {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const feed = useAlertFeed();
  const { search } = useLocation();
  const active = feed.data?.data.active ?? [];
  const events = (feed.data?.data.events ?? []).slice(0, 5);

  useEffect(() => {
    if (!open) return;
    const close = (e: PointerEvent) => {
      if (!root.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("pointerdown", close);
    return () => document.removeEventListener("pointerdown", close);
  }, [open]);

  const label = active.length > 0 ? t("bell.labelCount", { n: active.length }) : t("bell.label");

  return (
    <div
      ref={root}
      className="sm:relative"
      onKeyDown={(e) => {
        if (e.key === "Escape" && open) {
          setOpen(false);
          root.current?.querySelector<HTMLElement>("button")?.focus();
        }
      }}
    >
      <button
        type="button"
        className="icon-btn relative"
        aria-label={label}
        aria-expanded={open}
        aria-haspopup="dialog"
        onClick={() => setOpen((o) => !o)}
      >
        <Bell size={18} aria-hidden="true" />
        {active.length > 0 && (
          <span className="num absolute -right-1 -top-1 grid min-w-4 place-items-center rounded-full bg-danger px-1 text-[0.625rem] font-semibold leading-4 text-on-danger">
            {active.length}
          </span>
        )}
      </button>
      {open && (
        <div
          role="dialog"
          aria-label={t("bell.label")}
          className="absolute right-0 top-full z-20 mt-2 w-80 max-w-[calc(100vw-24px)] max-sm:left-3 max-sm:right-3 max-sm:w-auto rounded-card border border-border bg-surface text-fg shadow-md"
        >
          {feed.isLoading ? (
            <LoadingState />
          ) : feed.isError ? (
            <ErrorState message={t("bell.error")} onRetry={() => void feed.refetch()} />
          ) : (
            <div className="max-h-96 overflow-y-auto p-2">
              <h3 className="m-0 px-2 py-1 text-xs font-medium text-muted">{t("bell.active")}</h3>
              {active.length === 0 ? (
                <EmptyState title={t("bell.none")} />
              ) : (
                <ul className="m-0 list-none p-0">
                  {active.map((a) => (
                    <FeedRow key={a.key} item={a} onOpen={() => setOpen(false)} />
                  ))}
                </ul>
              )}
              <h3 className="m-0 px-2 py-1 text-xs font-medium text-muted">{t("bell.recent")}</h3>
              {events.length === 0 ? (
                <p className="m-0 px-2 py-2 text-sm text-muted">{t("bell.noEvents")}</p>
              ) : (
                <ul className="m-0 list-none p-0">
                  {events.map((e, i) => (
                    <FeedRow key={`${e.key}-${e.at}-${i}`} item={e} onOpen={() => setOpen(false)} />
                  ))}
                </ul>
              )}
            </div>
          )}
          <div className="border-t border-border p-2 text-right">
            <Link to={{ pathname: "/", search, hash: "alerts" }} className="text-sm text-accent" onClick={() => setOpen(false)}>
              {t("bell.viewAll")}
            </Link>
          </div>
        </div>
      )}
    </div>
  );
}

function FeedRow({ item, onOpen }: { item: FeedItem; onOpen: () => void }) {
  const { t } = useT();
  return (
    <li className="flex items-center gap-2 rounded px-2 py-1.5 text-sm hover:bg-surface-2">
      <Badge variant={item.state === "firing" ? "danger" : "success"}>{item.state === "firing" ? t("bell.firing") : t("bell.resolved")}</Badge>
      {item.incident ? (
        <Link to={`/incidents/${item.incident.id}`} title={feedTitle(item, t)} onClick={onOpen} className="min-w-0 flex-1 truncate text-fg hover:text-accent">
          {feedTitle(item, t)}
        </Link>
      ) : (
        <span className="min-w-0 flex-1 truncate">{feedTitle(item, t)}</span>
      )}
      <span className="num shrink-0 text-xs text-muted">{ago(item.at)}</span>
    </li>
  );
}
