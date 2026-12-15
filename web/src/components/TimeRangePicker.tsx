import { useGlobalFilter } from "../lib/useGlobalFilter";
import { useT, type TKey } from "../i18n";
import type { Range } from "../lib/filter";

const OPTIONS: [Range, TKey][] = [
  ["1h", "range.1h"],
  ["24h", "range.24h"],
  ["7d", "range.7d"],
  ["30d", "range.30d"],
];

export function TimeRangePicker() {
  const { filter, setRange } = useGlobalFilter();
  const { t } = useT();
  return (
    <select
      aria-label={t("range.label")}
      value={filter.range ?? "custom"}
      onChange={(e) => setRange(e.target.value as Range)}
    >
      {!filter.range && (
        <option value="custom" disabled>
          {t("range.custom")}
        </option>
      )}
      {OPTIONS.map(([v, l]) => (
        <option key={v} value={v}>
          {t(l)}
        </option>
      ))}
    </select>
  );
}
