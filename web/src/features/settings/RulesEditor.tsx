import { Plus, Trash2 } from "lucide-react";
import type { Rule } from "../../api/types";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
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
    <div className="rules-editor grid gap-2">
      {value.map((r, i) => (
        <div className="rule-row grid grid-cols-[repeat(3,minmax(0,1fr))_auto] gap-2" key={i}>
          {COLS.map((c) => (
            <Input
              key={c.f}
              type="text"
              placeholder={t(c.label)}
              aria-label={t("settings.rules.cell", { n: i + 1, col: t(c.label) })}
              value={r[c.f]}
              onChange={(e) => set(i, c.f, e.target.value)}
            />
          ))}
          <Button
            variant="outline"
            size="icon"
            className="h-8 w-8"
            aria-label={t("settings.rules.delete", { n: i + 1 })}
            title={t("common.delete")}
            onClick={() => onChange(value.filter((_, j) => j !== i))}
          >
            <Trash2 size={14} aria-hidden="true" />
          </Button>
        </div>
      ))}
      <div>
        <Button variant="outline" size="sm" onClick={() => onChange([...value, { type: "", subtype: "", action: "" }])}>
          <Plus size={14} aria-hidden="true" />
          {t("settings.rules.add")}
        </Button>
      </div>
    </div>
  );
}
