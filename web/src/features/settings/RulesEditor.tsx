import type { Rule } from "../../api/types";
import { useT, type TKey } from "../../i18n";

const COLS: { f: keyof Rule; label: TKey }[] = [
  { f: "type", label: "settings.rules.type" },
  { f: "subtype", label: "settings.rules.subtype" },
  { f: "action", label: "settings.rules.action" },
];

export function RulesEditor({ value, onChange }: { value: Rule[]; onChange: (v: Rule[]) => void }) {
  const { t } = useT();
  const set = (i: number, f: keyof Rule, v: string) =>
    onChange(value.map((r, j) => (j === i ? { type: r.type, subtype: r.subtype, action: r.action, [f]: v } : r)));
  return (
    <div className="rules-editor">
      {value.map((r, i) => (
        <div className="rule-row" key={i}>
          {COLS.map((c) => (
            <input
              key={c.f}
              type="text"
              placeholder={t(c.label)}
              aria-label={t("settings.rules.cell", { n: i + 1, col: t(c.label) })}
              value={r[c.f]}
              onChange={(e) => set(i, c.f, e.target.value)}
            />
          ))}
          <button type="button" aria-label={t("settings.rules.delete", { n: i + 1 })} onClick={() => onChange(value.filter((_, j) => j !== i))}>
            {t("common.delete")}
          </button>
        </div>
      ))}
      <button type="button" onClick={() => onChange([...value, { type: "", subtype: "", action: "" }])}>
        {t("settings.rules.add")}
      </button>
    </div>
  );
}
