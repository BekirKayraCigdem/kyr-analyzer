import { useEffect, useRef, useState } from "react";
import { FILTER_FIELDS, type FieldFilter } from "../../lib/logQuery";

type Props = {
  filters: FieldFilter[];
  q: string;
  error: string | null;
  onAdd: (f: FieldFilter) => void;
  onRemove: (i: number) => void;
  onSearch: (q: string) => void;
};

const labelOf = (name: string) => FILTER_FIELDS.find((f) => f.name === name)?.label ?? name;

export function FilterBar({ filters, q, error, onAdd, onRemove, onSearch }: Props) {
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
        <select aria-label="Alan" value={field} onChange={(e) => setField(e.target.value)}>
          {FILTER_FIELDS.map((f) => (
            <option key={f.name} value={f.name}>
              {f.label}
            </option>
          ))}
        </select>
        <select aria-label="İşleç" value={op} onChange={(e) => setOp(e.target.value as FieldFilter["op"])}>
          <option value="eq">=</option>
          <option value="ne">≠</option>
        </select>
        <input
          aria-label="Değer"
          value={value}
          placeholder="Değer"
          onChange={(e) => setValue(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && add()}
        />
        <button type="button" onClick={add}>
          Ekle
        </button>
        <input
          type="search"
          aria-label="Ara"
          className="filter-search"
          value={text}
          placeholder="Serbest arama"
          onChange={(e) => setText(e.target.value)}
        />
      </div>
      {filters.length > 0 && (
        <ul className="chips">
          {filters.map((f, i) => (
            <li key={`${f.field}${f.op}${f.value}`} className="chip">
              <span>{`${labelOf(f.field)} ${f.op === "eq" ? "=" : "≠"} ${f.value}`}</span>
              <button type="button" aria-label={`Filtreyi sil: ${f.field}`} onClick={() => onRemove(i)}>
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
