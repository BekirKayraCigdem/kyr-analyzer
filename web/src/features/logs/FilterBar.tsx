import { useEffect, useRef, useState, type ReactNode } from "react";
import { Plus, Search, X } from "lucide-react";
import { Button } from "../../components/ui/button";
import { fieldClass, Input } from "../../components/ui/input";
import { Toolbar } from "../../components/ui/toolbar";
import { useT } from "../../i18n";
import { cn } from "../../lib/cn";
import { columnLabel, FILTER_FIELDS, type FieldFilter } from "../../lib/logQuery";

type Props = {
  actions?: ReactNode;
  filters: FieldFilter[];
  q: string;
  error: string | null;
  onAdd: (f: FieldFilter) => void;
  onRemove: (i: number) => void;
  onSearch: (q: string) => void;
};

export function FilterBar({ actions, filters, q, error, onAdd, onRemove, onSearch }: Props) {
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

  const sel = cn(fieldClass, "w-auto min-w-0");
  const chips =
    filters.length > 0 || error ? (
      <>
        {filters.length > 0 && (
          <ul className="m-0 flex list-none flex-wrap gap-1.5 p-0">
            {filters.map((f, i) => (
              <li
                key={`${f.field}${f.op}${f.value}`}
                className={cn(
                  "inline-flex items-center gap-1 rounded-full border py-0.5 pl-2.5 pr-1 text-xs",
                  f.op === "eq" ? "border-accent/40 bg-accent/10 text-fg" : "border-danger/40 bg-danger/10 text-fg",
                )}
              >
                <span className="mono">{`${columnLabel(f.field, t)} ${f.op === "eq" ? "=" : "≠"} ${f.value}`}</span>
                <button
                  type="button"
                  aria-label={t("filter.remove", { field: f.field })}
                  onClick={() => onRemove(i)}
                  className="grid size-5 place-items-center rounded-full border-0 bg-transparent p-0 text-muted shadow-none hover:bg-surface-2 hover:text-fg focus-visible:outline-2 focus-visible:outline-accent"
                >
                  <X size={12} aria-hidden="true" />
                </button>
              </li>
            ))}
          </ul>
        )}
        {error && (
          <p role="alert" className="m-0 rounded-control border border-danger/40 bg-danger/10 px-3 py-2 text-sm text-danger-text">
            {error}
          </p>
        )}
      </>
    ) : null;
  return (
    <Toolbar label={t("filter.toolbar")} end={actions} below={chips}>
      <select aria-label={t("filter.field")} className={sel} value={field} onChange={(e) => setField(e.target.value)}>
        {FILTER_FIELDS.map((f) => (
          <option key={f.name} value={f.name}>
            {columnLabel(f.name, t)}
          </option>
        ))}
      </select>
      <select aria-label={t("filter.op")} className={cn(sel, "w-16")} value={op} onChange={(e) => setOp(e.target.value as FieldFilter["op"])}>
        <option value="eq">=</option>
        <option value="ne">≠</option>
      </select>
      <Input
        aria-label={t("filter.value")}
        className="w-44 max-w-full"
        value={value}
        placeholder={t("filter.value")}
        onChange={(e) => setValue(e.target.value)}
        onKeyDown={(e) => e.key === "Enter" && add()}
      />
      <Button size="sm" onClick={add}>
        <Plus size={14} aria-hidden="true" />
        {t("filter.add")}
      </Button>
      <div className="relative min-w-[200px] max-w-sm flex-1">
        <Search size={14} aria-hidden="true" className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
        <Input
          type="search"
          aria-label={t("filter.search")}
          className="pl-8"
          value={text}
          placeholder={t("filter.freeSearch")}
          onChange={(e) => setText(e.target.value)}
        />
      </div>
    </Toolbar>
  );
}
