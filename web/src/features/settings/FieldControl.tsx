import type { Rule, SettingDef } from "../../api/types";
import { RulesEditor } from "./RulesEditor";

type Props = { def: SettingDef; value: unknown; onChange: (v: unknown) => void; applying: boolean };

const CODEC_NOTE = "Yeni gelen verilere uygulanır; eski veriler birleştirmelerle zamanla geçer.";
const RAW_WARN = "Kapatırsanız yeni loglarda ham mesaj saklanmaz.";

export function FieldControl({ def, value, onChange, applying }: Props) {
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
            placeholder={pending ? "hesaplanıyor…" : undefined}
            value={pending || value === "" ? "" : String(value)}
            onChange={(e) => onChange(e.target.value === "" ? "" : Number(e.target.value))}
          />
          {def.unit && <span className="unit"> {def.unit}</span>}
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
              {o.label}
            </option>
          ))}
        </select>
      );
      break;
    default:
      control = <RulesEditor value={(value as Rule[]) ?? []} onChange={onChange} />;
  }
  // Codec notu şema yardımıyla aynı metindir; tek kez gösterilir.
  const help = def.key === "compression.level" ? CODEC_NOTE : def.help;
  const isRules = def.kind === "rules";
  return (
    <div className="field" data-key={def.key}>
      {isRules ? <span className="field-label">{def.label}</span> : <label htmlFor={id}>{def.label}</label>}
      {control}
      {applying && <span className="badge-silent">uygulanıyor</span>}
      {help && !(def.key === "ingest.store_raw" && value === false) && <p className="muted field-help">{help}</p>}
      {def.key === "ingest.store_raw" && value === false && <p className="field-warn">{RAW_WARN}</p>}
    </div>
  );
}
