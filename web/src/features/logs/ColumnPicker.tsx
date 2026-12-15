import { useT } from "../../i18n";
import { columnLabel, LOG_COLUMNS } from "../../lib/logQuery";

type Props = { cols: string[]; defaultCols: string[]; onChange: (cols: string[]) => void };

// cols boşsa varsayılan sütunlar geçerlidir.
export function ColumnPicker({ cols, defaultCols, onChange }: Props) {
  const { t } = useT();
  const active = cols.length > 0 ? cols : defaultCols;
  const toggle = (c: string) => {
    const next = active.includes(c) ? active.filter((x) => x !== c) : [...active, c];
    onChange(next);
  };
  return (
    <details className="colpicker">
      <summary>{t("cols.title")}</summary>
      <div className="colpicker-body">
        <button type="button" onClick={() => onChange([])}>
          {t("common.resetDefault")}
        </button>
        <div className="colpicker-grid">
          {LOG_COLUMNS.map((c) => (
            <label key={c}>
              <input type="checkbox" checked={active.includes(c)} onChange={() => toggle(c)} />
              {columnLabel(c, t)}
            </label>
          ))}
        </div>
      </div>
    </details>
  );
}
