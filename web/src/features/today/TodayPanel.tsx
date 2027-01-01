import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { CircleCheck, DoorOpen, MonitorX, PlugZap, ShieldBan, ShieldX, Siren, Unplug, type LucideIcon } from "lucide-react";
import { Link } from "react-router";
import { apiGet } from "../../api/client";
import type { Envelope } from "../../api/types";
import { Panel } from "../../components/Panel";
import { Button, buttonVariants } from "../../components/ui/button";
import { useT } from "../../i18n";
import { cn } from "../../lib/cn";
import { useNow } from "../../lib/useNow";
import { BanButton, useBanEffects, useBans } from "../bans/BanButton";
import { useDevices } from "../devices/useDevices";
import type { RiskHosts } from "../hostrisk/hostrisk";
import { INCIDENTS, type Incident } from "../incidents/incident";
import type { Posture } from "../posture/posture";
import { buildTasks, type TaskIcon } from "./today";

const ICON: Record<TaskIcon, LucideIcon> = { incident: Siren, ban: ShieldBan, leak: ShieldX, connect: PlugZap, silent: Unplug, host: MonitorX, exposed: DoorOpen };
const TONE = { danger: "bg-danger/15 text-danger-text", warning: "bg-warning/15 text-warning-text", accent: "bg-accent/15 text-accent-text" } as const;
const SHOWN = 5;
const SLOW = { staleTime: 5 * 60_000, refetchInterval: 5 * 60_000, retry: false } as const;
const list = <X,>(v: unknown): X[] | undefined => (Array.isArray(v) ? (v as X[]) : undefined);

// Genel bakışın başındaki iş listesi: bütün sayfalardaki sorunlardan bugün ilgilenilmesi gerekenler.
export function TodayPanel() {
  const { t } = useT();
  const now = useNow(60_000);
  const [all, setAll] = useState(false);
  const incidents = useQuery({ queryKey: ["overview", INCIDENTS, "today"], queryFn: () => apiGet<Envelope<Incident[]>>(INCIDENTS), refetchInterval: 60_000, retry: false });
  const bans = useBans();
  const effects = useBanEffects();
  const devices = useDevices();
  const hosts = useQuery({ queryKey: ["risk-hosts", "today"], queryFn: () => apiGet<Envelope<RiskHosts>>("/api/risk/hosts", new URLSearchParams({ days: "7" })), ...SLOW });
  const posture = useQuery({ queryKey: ["posture", "today"], queryFn: () => apiGet<Envelope<Posture>>("/api/posture", new URLSearchParams({ days: "30" })), ...SLOW });
  const parts = [incidents, bans, effects, devices, hosts, posture];
  const b = bans.data?.data;
  const tasks = buildTasks({
    incidents: list<Incident>(incidents.data?.data),
    bans: b?.feed ? b : undefined,
    effects: effects.data?.data,
    hosts: list(hosts.data?.data.hosts),
    devices: list(devices.data?.data),
    posture: posture.data?.data,
  }, t, now);
  const failed = parts.some((q) => q.error && !q.data);
  return (
    <Panel
      title={t("today.title")}
      description={tasks.length > 0 ? t("today.desc", { n: tasks.length }) : undefined}
      testId="today"
      isLoading={tasks.length === 0 && parts.some((q) => q.isLoading)}
      bodyClassName="p-0 pt-2"
    >
      {tasks.length === 0 ? (
        <p className="m-0 flex items-center gap-2 px-4 pb-4 pt-1 text-sm">
          {!failed && <CircleCheck size={18} aria-hidden="true" className="text-success-text" />}
          {t(failed ? "today.failed" : "today.none")}
        </p>
      ) : (
        <ul className="m-0 list-none p-0">
          {tasks.slice(0, all ? undefined : SHOWN).map((x) => {
            const Icon = ICON[x.icon];
            return (
              <li key={x.id} data-testid="task" className="flex flex-wrap items-center gap-3 border-t border-border px-4 py-3">
                <span aria-hidden="true" className={cn("grid size-9 shrink-0 place-items-center rounded-control", TONE[x.tone])}><Icon size={18} /></span>
                <div className="min-w-0 flex-1 basis-64">
                  <div className="break-words font-medium">{x.title}</div>
                  <div className="text-xs text-muted">{x.text}</div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  {x.ban && <BanButton ips={[x.ban]} label={t("today.act.ban")} />}
                  <Link to={x.to} aria-label={`${t(x.action)}: ${x.title}`} className={buttonVariants({ variant: "outline", size: "sm" })}>{t(x.action)}</Link>
                </div>
              </li>
            );
          })}
        </ul>
      )}
      {failed && tasks.length > 0 && <p className="m-0 border-t border-border px-4 py-2 text-xs text-muted">{t("today.failed")}</p>}
      {tasks.length > SHOWN && (
        <div className="border-t border-border p-2 text-center">
          <Button variant="ghost" size="sm" onClick={() => setAll(!all)}>{all ? t("today.less") : t("today.more", { n: tasks.length - SHOWN })}</Button>
        </div>
      )}
    </Panel>
  );
}
