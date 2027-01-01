import type { Device } from "../../api/types";
import { Panel } from "../../components/Panel";
import { Badge } from "../../components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { useT } from "../../i18n";
import { formatAgo, formatCount } from "../../lib/format";
import { deviceName } from "../dashboard/deviceStatus";
import { FAMILIES, useCoverage } from "./coverage";

// last saatlik özetin başlangıcıdır: içinde bulunulan saatte dakika yazmak akan kaydı gecikmiş gösterirdi.
const HOUR = 3_600_000;

// Hangi log türü geliyor, hangisi gelmiyor ve gelmeyenin hangi tespitleri kör bıraktığı.
export function CoveragePanel({ device, now }: { device: Device; now: number }) {
  const { t } = useT();
  const q = useCoverage();
  const c = q.data?.data;
  const have = c?.devices?.[device.devid] ?? {};
  const vendor = device.vendor === "paloalto" ? "paloalto" : device.vendor === "fortinet" ? "fortinet" : null;
  return (
    <Panel title={t("cov.title", { name: deviceName(device) })} description={t("cov.desc", { n: c?.days ?? 7 })} testId="health-coverage" className="lg:col-span-2" isLoading={q.isLoading} error={c ? null : q.error} onRetry={() => void q.refetch()} bodyClassName="overflow-x-auto p-0 pt-3">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t("cov.col.family")}</TableHead>
            <TableHead>{t("health.col.status")}</TableHead>
            <TableHead className="text-right">{t("cov.col.count")}</TableHead>
            <TableHead>{t("cov.col.uses")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {FAMILIES.map((f) => {
            const x = have[f];
            return (
              <TableRow key={f} data-testid={`cov-${f}`}>
                <TableCell className="align-top font-medium">{t(`cov.f.${f}`)}</TableCell>
                <TableCell className="align-top"><Badge variant={x ? "success" : f === "vpn" ? "neutral" : "warning"}>{t(x ? "cov.on" : "cov.off")}</Badge></TableCell>
                <TableCell className="num whitespace-nowrap text-right align-top text-muted">{x ? <>{formatCount(x.count)}<span className="block text-xs">{now - x.last < HOUR ? t("cov.hour") : formatAgo(x.last, now)}</span></> : "–"}</TableCell>
                <TableCell className="min-w-72 align-top text-sm">
                  {t(`cov.uses.${f}`)}
                  {!x && vendor && f !== "traffic" && <span className="mt-1 block max-w-prose text-xs text-muted">{t(`cov.fix.${vendor}.${f}`)}</span>}
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
    </Panel>
  );
}
