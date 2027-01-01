import type { Device } from "../../api/types";
import type { TKey } from "../../i18n";
import type { BanEffects, BanState } from "../bans/bans";
import { deviceName, statusOf } from "../dashboard/deviceStatus";
import type { RiskHost } from "../hostrisk/hostrisk";
import { keyText, typeKey, type Incident } from "../incidents/incident";
import type { Posture } from "../posture/posture";

export type TaskIcon = "incident" | "ban" | "leak" | "connect" | "silent" | "host" | "exposed";
// Yapılacak tek iş: ne oldu (title), neden önemli (text), nereye gidilir (to) ve varsa engellenecek adres.
export type Task = { id: string; icon: TaskIcon; tone: "danger" | "warning" | "accent"; title: string; text: string; to: string; action: TKey; ban?: string };
export type TaskInput = {
  incidents?: Incident[];
  bans?: BanState;
  effects?: BanEffects;
  hosts?: RiskHost[];
  devices?: Device[];
  posture?: Posture;
};

type T = (key: TKey, vars?: Record<string, string | number>) => string;
const RANK: Record<string, number> = { critical: 2, high: 1 };

// Sıra önceliktir: süren saldırı, karar bekleyen cihaz, çalışmayan engel, susan cihaz, sonra durum bilgisi.
export function buildTasks(x: TaskInput, t: T, now: number): Task[] {
  const out: Task[] = [];
  const device = (id: string) => {
    const d = x.devices?.find((v) => v.devid === id);
    return d ? deviceName(d) : id;
  };
  const named = (ip: string, host: string) => (host ? `${host} (${ip})` : ip);
  const asks = (x.bans?.candidates ?? []).filter((c) => c.why === "ask" && c.scope === "local");
  const told = new Set<string>();
  const banned = new Set((x.bans?.active ?? []).map((b) => b.ip));
  const open = (x.incidents ?? []).filter((i) => i.status !== "closed" && RANK[i.severity]).sort((a, b) => RANK[b.severity] - RANK[a.severity] || b.last_seen - a.last_seen);
  for (const i of open) {
    const ask = asks.filter((c) => c.incident === i.id);
    const ban = ask.length === 1 ? ask[0] : undefined;
    if (ban) told.add(ban.ip);
    out.push({
      id: `inc-${i.id}`,
      icon: "incident",
      tone: i.severity === "critical" ? "danger" : "warning",
      title: `${t(typeKey(i.type))}: ${keyText(i.subject)}`,
      text: [t("inc.title", { n: i.number }), t(i.status === "new" ? "today.inc.new" : "today.inc.open", { who: i.assignee || t("inc.nobody") }), banned.has(i.subject) ? t("today.inc.banned") : "", ban && ban.ip !== i.subject ? t("today.inc.ask", { host: named(ban.ip, ban.host) }) : ""].filter(Boolean).join(" · "),
      to: `/incidents/${i.id}`,
      action: "today.act.review",
      ban: ban?.ip,
    });
  }
  for (const c of asks) {
    if (told.has(c.ip)) continue;
    told.add(c.ip);
    out.push({ id: `ask-${c.ip}`, icon: "ban", tone: "warning", title: t("today.ask", { host: named(c.ip, c.host) }), text: t("today.ask.text", { n: c.incident_number }), to: c.incident ? `/incidents/${c.incident}` : "/bans?tab=local", action: "today.act.review", ban: c.ip });
  }
  const active = x.bans?.active ?? [];
  const leaks = active.filter((b) => (x.effects?.[b.id]?.recent ?? 0) > 0);
  if (active.length > 0 && x.bans && !x.bans.feed.ready) {
    out.push({ id: "feed", icon: "connect", tone: "warning", title: t("today.feed"), text: t("today.feed.text", { n: active.length }), to: "/bans?tab=connect", action: "today.act.connect" });
  } else if (leaks.length > 0 && Object.keys(x.bans?.feed.pulls ?? {}).length === 0) {
    out.push({ id: "feed", icon: "connect", tone: "danger", title: t("today.unread"), text: t("today.unread.text", { n: leaks.length }), to: "/bans?tab=connect", action: "today.act.look" });
  } else if (leaks.length > 0) {
    const where = [...new Set(leaks.flatMap((b) => x.effects?.[b.id]?.devids ?? []))].map(device).join(", ");
    out.push({ id: "leak", icon: "leak", tone: "danger", title: t("today.leak", { n: leaks.length }), text: t("today.leak.text", { where: where || "–" }), to: "/bans", action: "today.act.look" });
  }
  for (const d of x.devices ?? []) {
    if (statusOf(d, now) === "silent" && d.last_seen > 0) out.push({ id: `dev-${d.devid}`, icon: "silent", tone: "warning", title: t("today.silent", { name: deviceName(d) }), text: t("today.silent.text"), to: "/health", action: "today.act.look" });
  }
  for (const h of (x.hosts ?? []).filter((v) => v.level === "high" && v.incidents.length === 0).slice(0, 3)) {
    out.push({ id: `host-${h.ip}`, icon: "host", tone: "warning", title: t("today.host", { host: named(h.ip, h.name), n: h.score }), text: t("today.host.text"), to: `/hosts?q=${encodeURIComponent(h.ip)}`, action: "today.act.look" });
  }
  const exposed = x.posture?.reasons?.find((r) => r.kind === "exposed_high");
  if (exposed) out.push({ id: "exposed", icon: "exposed", tone: "accent", title: t("today.exposed", { n: exposed.count }), text: t("today.exposed.text"), to: "/exposed?tab=risky", action: "today.act.look" });
  return out;
}
