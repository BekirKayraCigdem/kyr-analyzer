import { columnLabel, LOG_COLUMNS } from "../../lib/logQuery";

type Props = { cols: string[]; defaultCols: string[]; onChange: (cols: string[]) => void };

// cols boşsa varsayılan sütunlar geçerlidir.
export function ColumnPicker({ cols, defaultCols, onChange }: Props) {
  const active = cols.length > 0 ? cols : defaultCols;
  const toggle = (c: string) => {
    const next = active.includes(c) ? active.filter((x) => x !== c) : LOG_COLUMNS.filter((x) => x === c || active.includes(x));
    onChange(next);
  };
  return (
    <details className="colpicker">
      <summary>Sütunlar</summary>
      <div className="colpicker-body">
        <button type="button" onClick={() => onChange([])}>
          Varsayılana dön
        </button>
        <div className="colpicker-grid">
          {LOG_COLUMNS.map((c) => (
            <label key={c}>
              <input type="checkbox" checked={active.includes(c)} onChange={() => toggle(c)} />
              {columnLabel(c)}
            </label>
          ))}
        </div>
      </div>
    </details>
  );
}
