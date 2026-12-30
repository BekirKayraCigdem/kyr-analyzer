import { Link, useNavigate, useSearchParams } from "react-router";
import { ShieldAlert, ShieldCheck } from "lucide-react";
import { useT } from "../../i18n";
import { Card } from "../../components/ui/card";
import { PageHeader } from "../../components/ui/page-header";
import { EmptyState } from "../../components/ui/states";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../../components/ui/tabs";
import { BarList } from "../../components/ui/viz/BarList";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import type { Summary, ThreatRow } from "../../api/types";
import { formatCount } from "../../lib/format";
import { filterToSearch } from "../../lib/filter";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { AttackOverview } from "./AttackOverview";
import { IntelTab } from "./IntelTab";
import type { ThreatKind } from "./kind";
import { Panel } from "./Panel";
import { RecentThreats } from "./RecentThreats";
import { SeverityStrip } from "./SeverityStrip";
import { ThreatUsers } from "./ThreatUsers";
import { ThreatMap } from "./ThreatMap";
import { ThreatTimeline } from "./ThreatTimeline";
import { logsLink, ThreatTable } from "./ThreatTable";

// Alt tür / imza: tıklanınca Log Gezgini (type:utm + alan filtresi ya da serbest arama).
function BarBox({ kind, title, dim, testId, field, limit, className }: {
  kind: ThreatKind; title: string; dim: string; testId: string; field: string | null; limit: number; className?: string;
}) {
  const { t } = useT();
  const navigate = useNavigate();
  const { filter } = useGlobalFilter();
  const q = useOverviewQuery<ThreatRow[]>("/api/threats/top", { dim, limit: String(limit), threats: kind });
  const rows = q.data?.data ?? [];
  const global = filterToSearch(filter);
  return (
    <Panel title={title} testId={testId} q={q} empty={rows.length === 0} emptyText={t(`threats.empty.${kind}`)} className={className}>
      <BarList
        aria-label={title}
        valueFormatter={formatCount}
        data={rows.filter((r) => r.key !== "").map((r) => ({ name: r.key, value: r.logs, onClick: () => navigate(logsLink(global, field, r.key)) }))}
      />
    </Panel>
  );
}

function TableBox({ kind, title, dim, testId, field, label, limit }: {
  kind: ThreatKind; title: string; dim: string; testId: string; field: string | null; label: string; limit: number;
}) {
  const { t } = useT();
  const { filter } = useGlobalFilter();
  const q = useOverviewQuery<ThreatRow[]>("/api/threats/top", { dim, limit: String(limit), threats: kind });
  const rows = q.data?.data ?? [];
  return (
    <Panel title={title} testId={testId} q={q} empty={rows.length === 0} emptyText={t(`threats.empty.${kind}`)}>
      <ThreatTable rows={rows} field={field} global={filterToSearch(filter)} label={label} />
    </Panel>
  );
}

function Attacks({ total, blocked }: { total: number | undefined; blocked: number }) {
  const { t } = useT();
  if (total === 0) {
    return (
      <>
        <Card data-testid="no-attacks">
          <EmptyState icon={<ShieldCheck size={24} />} title={t("threats.empty.attack")} body={t("threats.none.body", { n: formatCount(blocked) })} action={<Link to="/devices">{t("threats.none.devices")}</Link>} />
        </Card>
        <ThreatMap title={t("threats.map.blocked")} className="" />
      </>
    );
  }
  return (
    <>
      <AttackOverview />
      <SeverityStrip />
      <div className="grid gap-4 lg:grid-cols-3">
        <ThreatMap />
        <BarBox kind="attack" title={t("threats.bySubtype")} dim="subtype" testId="threat-subtype" field="subtype" limit={10} />
      </div>
      <ThreatTimeline kind="attack" />
      <ThreatUsers kind="attack" />
      <div className="grid gap-4 lg:grid-cols-3">
        <BarBox kind="attack" title={t("threats.topSignatures")} dim="signature" testId="threat-signatures" field={null} limit={20} />
        <TableBox kind="attack" title={t("threats.srcIps")} dim="srcip" testId="threat-srcip" field="srcip" label={t("ov.choice.srcip")} limit={10} />
        <TableBox kind="attack" title={t("threats.dstIps")} dim="dstip" testId="threat-dstip" field="dstip" label={t("ov.choice.dstip")} limit={10} />
      </div>
      <RecentThreats kind="attack" />
    </>
  );
}

function Policy() {
  const { t } = useT();
  return (
    <>
      <p className="m-0 text-sm text-muted">{t("threats.policy.help")}</p>
      <ThreatTimeline kind="policy" />
      <div className="grid gap-4 lg:grid-cols-3">
        <BarBox kind="policy" title={t("threats.policy.names")} dim="signature" testId="policy-names" field={null} limit={15} />
        <BarBox kind="policy" title={t("threats.bySubtype")} dim="subtype" testId="policy-subtype" field="subtype" limit={10} />
        <TableBox kind="policy" title={t("threats.srcIps")} dim="srcip" testId="policy-srcip" field="srcip" label={t("ov.choice.srcip")} limit={15} />
      </div>
      <ThreatUsers kind="policy" />
      <RecentThreats kind="policy" />
    </>
  );
}

const TABS = ["attack", "policy", "intel"] as const;

export function ThreatsPage() {
  const { t } = useT();
  const [params, setParams] = useSearchParams();
  const sum = useOverviewQuery<Summary>("/api/stats/summary").data?.data;
  const n = { attack: sum?.attacks, policy: sum ? Math.max(0, sum.threats - sum.attacks) : undefined };
  const kind = TABS.find((k) => k === params.get("kind")) ?? "attack";
  const setKind = (k: string) => {
    const p = new URLSearchParams(params);
    if (k === "attack") p.delete("kind");
    else p.set("kind", k);
    setParams(p, { replace: true });
  };
  return (
    <section className="page grid content-start gap-4">
      <PageHeader icon={ShieldAlert} title={t("threats.title")} summary={t("threats.lead")} />
      <Tabs value={kind} onValueChange={setKind}>
        <TabsList aria-label={t("threats.title")}>
          {TABS.map((k) => (
            <TabsTrigger key={k} value={k}>
              {t(`threats.tab.${k}`)}
              {k !== "intel" && n[k] !== undefined && <span className="num ml-1.5 text-xs text-muted">{formatCount(n[k])}</span>}
            </TabsTrigger>
          ))}
        </TabsList>
        <TabsContent value="attack" className="grid gap-4"><Attacks total={n.attack} blocked={n.policy ?? 0} /></TabsContent>
        <TabsContent value="policy" className="grid gap-4"><Policy /></TabsContent>
        <TabsContent value="intel" className="grid gap-4"><IntelTab /></TabsContent>
      </Tabs>
    </section>
  );
}
