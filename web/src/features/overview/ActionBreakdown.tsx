import type { TopRow } from "../../api/types";
import { useT } from "../../i18n";
import { formatCount, formatMax1 } from "../../lib/format";
import { Panel } from "../../components/Panel";
import { Donut, type DonutSlice } from "../../components/ui/viz/Donut";
import { useOverviewQuery } from "../../components/useOverviewQuery";

const BLOCK = new Set(["deny", "block", "blocked", "drop", "dropped", "reset", "reject"]);
const PALETTE = ["var(--sev-info)", "var(--warning)", "var(--sev-medium)", "var(--text-muted)"];

// Aksiyon renkleri: kabul = vurgu, engel = tehlike, diğerleri paletten (sıraya göre).
export function actionColor(action: string, i: number): string {
  if (action === "accept") return "var(--accent)";
  if (BLOCK.has(action)) return "var(--danger)";
  return PALETTE[i % PALETTE.length];
}

export function ActionBreakdown({ title }: { title?: string }) {
  const { t } = useT();
  const q = useOverviewQuery<TopRow[]>("/api/stats/top", { dim: "action", metric: "logs" });
  const rows = q.data?.data ?? [];
  const total = rows.reduce((a, r) => a + r.logs, 0);
  const slices: DonutSlice[] = rows.map((r, i) => ({ name: r.key || "—", value: r.logs, color: actionColor(r.key, i) }));
  const heading = title ?? t("ov.cat.actions");
  return (
    <Panel title={heading} testId="actions" isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty={total === 0}>
      <div className="flex flex-wrap items-center gap-6">
        <Donut data={slices} aria-label={heading} valueFormatter={formatCount}>
          <span className="num text-base font-semibold">{formatCount(total)}</span>
        </Donut>
        <ul className="toplist m-0 grid min-w-[160px] flex-1 list-none gap-1.5 p-0 text-sm">
          {slices.map((s, i) => (
            <li key={`${s.name}-${i}`} className="flex items-center justify-between gap-3">
              <span className="flex min-w-0 items-center gap-2">
                <span aria-hidden="true" className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ background: s.color }} />
                <span className="truncate">{s.name}</span>
              </span>
              <span className="num shrink-0 text-muted">
                {formatMax1((s.value / total) * 100)}% · {formatCount(s.value)}
              </span>
            </li>
          ))}
        </ul>
      </div>
    </Panel>
  );
}
