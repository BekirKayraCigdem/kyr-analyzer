import { useState } from "react";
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
    <div className="ov-editbar">
      <button type="button" disabled={!canAdd(draft)} onClick={() => setAdding(true)}>
        {t("ov.addWidget")}
      </button>
      <button
        type="button"
        onClick={() => {
          if (window.confirm(t("ov.confirmReset"))) onReset();
        }}
      >
        {t("common.resetDefault")}
      </button>
      <button type="button" onClick={onCancel}>
        {t("ov.discard")}
      </button>
      <button type="button" className="primary" disabled={saving} onClick={onSave}>
        {t("ov.save")}
      </button>
      {error && (
        <span role="alert" className="box-error">
          {error}
        </span>
      )}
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
