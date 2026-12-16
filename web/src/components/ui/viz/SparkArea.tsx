import { useId } from "react";
import { Area, AreaChart, ResponsiveContainer, YAxis } from "recharts";

// Eksenleri olmayan küçük alan grafiği. `color` bir CSS rengi/değişkenidir.
export function SparkArea({
  data,
  color = "var(--accent)",
  height = 32,
  "aria-label": ariaLabel,
}: {
  data: number[];
  color?: string;
  height?: number;
  "aria-label"?: string;
}) {
  const id = useId();
  const rows = data.map((v, i) => ({ i, v }));
  return (
    <div role="img" aria-label={ariaLabel} style={{ height }} className="w-full">
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={rows} margin={{ top: 2, right: 0, bottom: 0, left: 0 }}>
          <defs>
            <linearGradient id={id} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={color} stopOpacity={0.35} />
              <stop offset="100%" stopColor={color} stopOpacity={0} />
            </linearGradient>
          </defs>
          <YAxis hide domain={[0, "dataMax"]} />
          <Area type="monotone" dataKey="v" stroke={color} strokeWidth={1.5} fill={`url(#${id})`} isAnimationActive={false} dot={false} />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}
