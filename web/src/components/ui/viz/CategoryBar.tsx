import { cn } from "../../../lib/cn";

// Tremor CategoryBar: tek çubukta orantılı parçalar. `colors` Tailwind arka plan sınıflarıdır.
export function CategoryBar({
  values,
  colors,
  labels,
  className,
}: {
  values: number[];
  colors: string[];
  labels?: string[];
  className?: string;
}) {
  const total = values.reduce((a, b) => a + b, 0);
  return (
    <div className={cn("flex h-2 w-full gap-0.5 overflow-hidden rounded-full bg-surface-2", className)}>
      {values.map((v, i) =>
        v > 0 && total > 0 ? (
          <div
            key={i}
            data-seg
            title={labels?.[i]}
            className={cn("h-full first:rounded-l-full last:rounded-r-full", colors[i % colors.length])}
            style={{ width: `${(v / total) * 100}%` }}
          />
        ) : null,
      )}
    </div>
  );
}
