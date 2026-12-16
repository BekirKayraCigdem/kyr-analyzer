import { useState } from "react";
import { Plus, RotateCcw, Save, Undo2 } from "lucide-react";
import { Button } from "../../components/ui/button";
import { FormError } from "../../components/ui/field";
import { useT } from "../../i18n";
import { AddWidget } from "./AddWidget";
import { canAdd, type Layout, type WidgetType } from "./layout";

export function EditBar({
  draft,
  saving,
  error,
  onAdd,
  onReset,
  onCancel,
  onSave,
}: {
  draft: Layout;
  saving: boolean;
  error: string;
  onAdd: (t: WidgetType) => void;
  onReset: () => void;
  onCancel: () => void;
  onSave: () => void;
}) {
  const { t } = useT();
  const [adding, setAdding] = useState(false);
  return (
    <div className="ov-editbar flex flex-wrap items-center gap-2 rounded-card border border-border bg-surface px-3 py-2">
      <Button variant="outline" disabled={!canAdd(draft)} onClick={() => setAdding(true)}>
        <Plus size={14} aria-hidden="true" />
        {t("ov.addWidget")}
      </Button>
      <Button
        variant="outline"
        onClick={() => {
          if (window.confirm(t("ov.confirmReset"))) onReset();
        }}
      >
        <RotateCcw size={14} aria-hidden="true" />
        {t("common.resetDefault")}
      </Button>
      <span className="flex-1" />
      {error && <FormError>{error}</FormError>}
      <Button variant="outline" onClick={onCancel}>
        <Undo2 size={14} aria-hidden="true" />
        {t("ov.discard")}
      </Button>
      <Button disabled={saving} onClick={onSave}>
        <Save size={14} aria-hidden="true" />
        {t("ov.save")}
      </Button>
      {adding && (
        <AddWidget
          onPick={(w) => {
            onAdd(w);
            setAdding(false);
          }}
          onClose={() => setAdding(false)}
        />
      )}
    </div>
  );
}
