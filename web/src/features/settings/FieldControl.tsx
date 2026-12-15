import type { Rule, SettingDef } from "../../api/types";
import { useT } from "../../i18n";
import { defHelp, defLabel, optLabel, unitLabel } from "./defText";
import { RulesEditor } from "./RulesEditor";

type Props = { def: SettingDef; value: unknown; onChange: (v: unknown) => void; applying: boolean };

export function FieldControl({ def, value, onChange, applying }: Props) {
  const { t } = useT();
  const id = `set-${def.key}`;
  const pending = def.key === "retention.disk_cap_gb" && value === 0;
  let control;
  switch (def.kind) {
    case "int":
      control = (
        <>
          <input
            id={id}
            type="number"
            min={def.key === "retention.disk_cap_gb" ? 1 : (def.min ?? undefined)}
            max={def.max ?? undefined}
            placeholder={pending ? t("sys.computing") : undefined}
            value={pending || value === "" ? "" : String(value)}
            onChange={(e) => onChange(e.target.value === "" ? "" : Number(e.target.value))}
          />
          {def.unit && <span className="unit"> {unitLabel(t, def.unit)}</span>}
        </>
      );
      break;
    case "bool":
      control = <input id={id} type="checkbox" checked={value === true} onChange={(e) => onChange(e.target.checked)} />;
      break;
    case "enum":
      control = (
        <select id={id} value={String(value)} onChange={(e) => onChange(e.target.value)}>
          {def.enum.map((o) => (
            <option key={o.value} value={o.value}>
              {optLabel(t, def, o)}
            </option>
          ))}
        </select>
      );
      break;
    default:
      control = <RulesEditor value={(value as Rule[]) ?? []} onChange={onChange} />;
  }
  const label = defLabel(t, def);
  const help = defHelp(t, def);
  const isRules = def.kind === "rules";
  return (
    <div className="field" data-key={def.key}>
      {isRules ? <span className="field-label">{label}</span> : <label htmlFor={id}>{label}</label>}
      {control}
      {applying && <span className="badge-silent">{t("settings.applying")}</span>}
      {help && !(def.key === "ingest.store_raw" && value === false) && <p className="muted field-help">{help}</p>}
      {def.key === "ingest.store_raw" && value === false && <p className="field-warn">{t("settings.rawWarn")}</p>}
    </div>
  );
}
