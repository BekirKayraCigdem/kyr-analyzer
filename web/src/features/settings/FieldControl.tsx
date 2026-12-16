import type { Rule, SettingDef } from "../../api/types";
import { Badge } from "../../components/ui/badge";
import { Input } from "../../components/ui/input";
import { Label } from "../../components/ui/label";
import { NativeSelect } from "../../components/ui/native-select";
import { Switch } from "../../components/ui/switch";
import { useT } from "../../i18n";
import { defHelp, defLabel, optLabel, unitLabel } from "./defText";
import { RulesEditor } from "./RulesEditor";

type Props = { def: SettingDef; value: unknown; onChange: (v: unknown) => void; applying: boolean; error?: string; onBlur?: () => void };

// Tek ayar satırı: solda etiket + yardım metni, sağda denetim. Dar ekranda alt alta dizilir.
export function FieldControl({ def, value, onChange, applying, error, onBlur }: Props) {
  const { t } = useT();
  const id = `set-${def.key}`;
  const pending = def.key === "retention.disk_cap_gb" && value === 0;
  let control;
  switch (def.kind) {
    case "int":
      control = (
        <>
          <Input
            id={id}
            type="number"
            className="w-32"
            min={def.key === "retention.disk_cap_gb" ? 1 : (def.min ?? undefined)}
            max={def.max ?? undefined}
            placeholder={pending ? t("sys.computing") : undefined}
            value={pending || value === "" ? "" : String(value)}
            aria-invalid={error ? true : undefined}
            aria-describedby={error ? `${id}-err` : undefined}
            onBlur={onBlur}
            onChange={(e) => onChange(e.target.value === "" ? "" : Number(e.target.value))}
          />
          {def.unit && <span className="unit text-sm text-muted">{unitLabel(t, def.unit)}</span>}
        </>
      );
      break;
    case "bool":
      control = <Switch id={id} checked={value === true} onCheckedChange={(v) => onChange(v)} />;
      break;
    case "enum":
      control = (
        <NativeSelect id={id} className="w-56 max-w-full" value={String(value)} onChange={(e) => onChange(e.target.value)}>
          {def.enum.map((o) => (
            <option key={o.value} value={o.value}>
              {optLabel(t, def, o)}
            </option>
          ))}
        </NativeSelect>
      );
      break;
    default:
      control = <RulesEditor value={(value as Rule[]) ?? []} onChange={onChange} />;
  }
  const label = defLabel(t, def);
  const help = defHelp(t, def);
  const isRules = def.kind === "rules";
  const rawOff = def.key === "ingest.store_raw" && value === false;
  return (
    <div className="field grid gap-2 border-b border-border py-3 last:border-b-0 md:grid-cols-[minmax(0,260px)_1fr] md:gap-x-8" data-key={def.key}>
      <div className="grid content-start gap-1">
        {isRules ? <span className="field-label text-sm font-medium">{label}</span> : <Label htmlFor={id}>{label}</Label>}
        {help && !rawOff && <p className="field-help m-0 text-xs text-muted">{help}</p>}
      </div>
      <div className="grid min-w-0 content-start gap-2">
        <div className="flex flex-wrap items-center gap-2">
          {control}
          {applying && <Badge variant="warning">{t("settings.applying")}</Badge>}
        </div>
        {error && (
          <p id={`${id}-err`} role="alert" className="field-error m-0 text-xs text-danger-text">
            {error}
          </p>
        )}
        {rawOff && <p className="field-warn m-0 text-xs text-danger-text">{t("settings.rawWarn")}</p>}
      </div>
    </div>
  );
}
