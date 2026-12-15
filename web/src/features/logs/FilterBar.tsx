import { useEffect, useRef, useState } from "react";
import { useT } from "../../i18n";
import { columnLabel, FILTER_FIELDS, type FieldFilter } from "../../lib/logQuery";

type Props = {
  filters: FieldFilter[];
  q: string;
  error: string | null;
  onAdd: (f: FieldFilter) => void;
  onRemove: (i: number) => void;
  onSearch: (q: string) => void;
};

export function FilterBar({ filters, q, error, onAdd, onRemove, onSearch }: Props) {
  const { t } = useT();
  const [field, setField] = useState(FILTER_FIELDS[0].name);
  const [op, setOp] = useState<FieldFilter["op"]>("eq");
  const [value, setValue] = useState("");
  const [text, setText] = useState(q);
  const lastQ = useRef(q);
  const send = useRef(onSearch);
  send.current = onSearch;

  // URL'den gelen dış değişiklik (geri tuşu vb.) kutuya yansır.
  useEffect(() => {
    if (q !== lastQ.current) {
      lastQ.current = q;
      setText(q);
    }
  }, [q]);

  // Serbest arama 400 ms gecikmeyle URL'ye yazılır.
  useEffect(() => {
    if (text === lastQ.current) return;
    const t = setTimeout(() => {
      lastQ.current = text;
      send.current(text);
    }, 400);
    return () => clearTimeout(t);
  }, [text]);

  const add = () => {
    const v = value.trim();
    if (v === "") return;
    onAdd({ field, op, value: v });
    setValue("");
  };

  return (
    <div className="filterbar">
      <div className="filter-row">
        <select aria-label={t("filter.field")} value={field} onChange={(e) => setField(e.target.value)}>
          {FILTER_FIELDS.map((f) => (
            <option key={f.name} value={f.name}>
              {columnLabel(f.name, t)}
            </option>
          ))}
        </select>
        <select aria-label={t("filter.op")} value={op} onChange={(e) => setOp(e.target.value as FieldFilter["op"])}>
          <option value="eq">=</option>
          <option value="ne">≠</option>
        </select>
        <input
          aria-label={t("filter.value")}
          value={value}
          placeholder={t("filter.value")}
          onChange={(e) => setValue(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && add()}
        />
        <button type="button" onClick={add}>
          {t("filter.add")}
        </button>
        <input
          type="search"
          aria-label={t("filter.search")}
          className="filter-search"
          value={text}
          placeholder={t("filter.freeSearch")}
          onChange={(e) => setText(e.target.value)}
        />
      </div>
      {filters.length > 0 && (
        <ul className="chips">
          {filters.map((f, i) => (
            <li key={`${f.field}${f.op}${f.value}`} className="chip">
              <span>{`${columnLabel(f.field, t)} ${f.op === "eq" ? "=" : "≠"} ${f.value}`}</span>
              <button type="button" aria-label={t("filter.remove", { field: f.field })} onClick={() => onRemove(i)}>
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
      {error && (
        <p role="alert" className="box-error">
          {error}
        </p>
      )}
    </div>
  );
}
