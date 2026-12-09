import { useGlobalFilter } from "../lib/useGlobalFilter";
import type { Range } from "../lib/filter";

const OPTIONS: [Range, string][] = [
  ["1h", "Son 1 saat"],
  ["24h", "Son 24 saat"],
  ["7d", "Son 7 gün"],
  ["30d", "Son 30 gün"],
];

export function TimeRangePicker() {
  const { filter, setRange } = useGlobalFilter();
  return (
    <select
      aria-label="Zaman aralığı"
      value={filter.range ?? "custom"}
      onChange={(e) => setRange(e.target.value as Range)}
    >
      {!filter.range && (
        <option value="custom" disabled>
          Özel aralık
        </option>
      )}
      {OPTIONS.map(([v, l]) => (
        <option key={v} value={v}>
          {l}
        </option>
      ))}
    </select>
  );
}
