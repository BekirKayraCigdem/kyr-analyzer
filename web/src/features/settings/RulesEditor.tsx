import type { Rule } from "../../api/types";

const COLS: { f: keyof Rule; label: string }[] = [
  { f: "type", label: "tip" },
  { f: "subtype", label: "alt tip" },
  { f: "action", label: "aksiyon" },
];

export function RulesEditor({ value, onChange }: { value: Rule[]; onChange: (v: Rule[]) => void }) {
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
              placeholder={c.label}
              aria-label={`Kural ${i + 1} ${c.label}`}
              value={r[c.f]}
              onChange={(e) => set(i, c.f, e.target.value)}
            />
          ))}
          <button type="button" aria-label={`Kural ${i + 1} sil`} onClick={() => onChange(value.filter((_, j) => j !== i))}>
            Sil
          </button>
        </div>
      ))}
      <button type="button" onClick={() => onChange([...value, { type: "", subtype: "", action: "" }])}>
        Kural ekle
      </button>
    </div>
  );
}
