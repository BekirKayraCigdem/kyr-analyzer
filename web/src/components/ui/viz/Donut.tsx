import type { ReactNode } from "react";
import { Cell, Pie, PieChart, ResponsiveContainer, Tooltip } from "recharts";

export type DonutSlice = { name: string; value: number; color: string };

// Halka grafik; ortadaki `children` toplam/etiket içindir. Dilim renkleri CSS renkleridir.
export function Donut({
  data,
  size = 140,
  children,
  valueFormatter = (v) => String(v),
  "aria-label": ariaLabel,
}: {
  data: DonutSlice[];
  size?: number;
  children?: ReactNode;
  valueFormatter?: (v: number) => string;
  "aria-label"?: string;
}) {
  return (
    <div role="img" aria-label={ariaLabel} className="relative" style={{ width: size, height: size }}>
      <ResponsiveContainer width="100%" height="100%">
        <PieChart>
          <Pie
            data={data}
            dataKey="value"
            nameKey="name"
            innerRadius="68%"
            outerRadius="100%"
            stroke="var(--surface)"
            strokeWidth={2}
            isAnimationActive={false}
          >
            {data.map((d) => (
              <Cell key={d.name} fill={d.color} />
            ))}
          </Pie>
          <Tooltip
            formatter={(v) => valueFormatter(Number(v))}
            contentStyle={{ background: "var(--surface-2)", border: "1px solid var(--border)", borderRadius: 8, fontSize: 12 }}
            itemStyle={{ color: "var(--text)" }}
          />
        </PieChart>
      </ResponsiveContainer>
      {children && <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center text-center">{children}</div>}
    </div>
  );
}
