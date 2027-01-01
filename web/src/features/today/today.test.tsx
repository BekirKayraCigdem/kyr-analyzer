import { describe, expect, it } from "vitest";
import { tr } from "../../i18n/tr";
import type { TKey } from "../../i18n";
import type { Device } from "../../api/types";
import type { BanState } from "../bans/bans";
import type { RiskHost } from "../hostrisk/hostrisk";
import type { Incident } from "../incidents/incident";
import type { Posture } from "../posture/posture";
import { buildTasks } from "./today";

const NOW = 1_800_000_000_000;
const t = (k: TKey, v?: Record<string, string | number>) => Object.entries(v ?? {}).reduce((s, [a, b]) => s.replaceAll(`{${a}}`, String(b)), tr[k] as string);
const inc = (id: string, over: Partial<Incident>): Incident => ({ id, number: 3, type: "attack", subject: "10.0.0.5", severity: "high", status: "new", resolution: "", assignee: "", kinds: [], devids: [], findings: 1, first_seen: NOW, last_seen: NOW, ...over });
const cand = (ip: string, incident: string, why = "ask") => ({ ip, host: "pc5", scope: "local" as const, kind: "incident", severity: "high", devid: "", why, last: NOW, incident, incident_number: 3 });
const bans = (over: object) => ({ active: [], history: [], candidates: [], feed: { user: "", ready: true, pulls: { public: { at: 1, ip: "" } } }, ...over }) as unknown as BanState;
const dev = (devid: string, ago: number) => ({ devid, devname: `fw-${devid}`, status: "active", last_seen: NOW - ago }) as unknown as Device;

describe("Bugün ne yapmalıyım", () => {
  it("işleri önem sırasıyla verir, olayın cihazını aynı satırda engelletir", () => {
    const list = buildTasks({
      incidents: [inc("a", {}), inc("b", { severity: "critical", subject: "user:ali" }), inc("c", { severity: "medium" }), inc("d", { status: "closed" })],
      bans: bans({ candidates: [cand("10.0.0.5", "a"), cand("10.0.0.6", "z"), cand("10.0.0.7", "", "off")], active: [{ id: "x", ip: "5.5.5.5" }] }),
      effects: { x: { blocked: 1, passed: 2, recent: 2, devids: ["B"] } },
      devices: [dev("A", 3 * 3_600_000), dev("B", 1000)],
      hosts: [{ ip: "10.0.0.8", name: "", score: 70, level: "high", incidents: [] }, { ip: "10.0.0.9", name: "", score: 90, level: "high", incidents: [{}] }, { ip: "10.0.0.1", name: "", score: 30, level: "medium", incidents: [] }] as unknown as RiskHost[],
      posture: { reasons: [{ kind: "exposed_high", count: 2 }] } as unknown as Posture,
    }, t, NOW);
    expect(list.map((x) => x.id)).toEqual(["inc-b", "inc-a", "ask-10.0.0.6", "leak", "dev-A", "host-10.0.0.8", "exposed"]);
    expect(list[1].ban).toBe("10.0.0.5");
    expect(list[2].title).toBe("pc5 (10.0.0.6) engellensin mi?");
    expect(list[3].text).toContain("fw-B");
  });

  it("bağlı olmayan listeyi söyler; iş yoksa boştur", () => {
    expect(buildTasks({ bans: bans({ active: [{ id: "x", ip: "5.5.5.5" }], feed: { user: "", ready: false, pulls: {} } }) }, t, NOW).map((x) => x.id)).toEqual(["feed"]);
    const old = bans({ active: [{ id: "x", ip: "5.5.5.5" }] });
    expect(buildTasks({ bans: old, effects: { x: { blocked: 0, passed: 9, recent: 0, devids: [] } } }, t, NOW)).toEqual([]); // eskiden geçmiş, artık geçmiyor
    const unread = bans({ active: [{ id: "x", ip: "5.5.5.5" }], feed: { user: "", ready: true, pulls: {} } });
    expect(buildTasks({ bans: unread, effects: { x: { blocked: 0, passed: 9, recent: 9, devids: ["B"] } } }, t, NOW)[0].title).toBe("Güvenlik duvarı engel listesini okumuyor");
    expect(buildTasks({}, t, NOW)).toEqual([]);
  });
});
