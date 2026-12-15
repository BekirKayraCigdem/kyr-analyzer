import { useState } from "react";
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
  const [adding, setAdding] = useState(false);
  return (
    <div className="ov-editbar">
      <button type="button" disabled={!canAdd(draft)} onClick={() => setAdding(true)}>
        Widget ekle
      </button>
      <button
        type="button"
        onClick={() => {
          if (window.confirm("Düzen varsayılana dönsün mü?")) onReset();
        }}
      >
        Varsayılana dön
      </button>
      <button type="button" onClick={onCancel}>
        Vazgeç
      </button>
      <button type="button" className="primary" disabled={saving} onClick={onSave}>
        Kaydet
      </button>
      {error && (
        <span role="alert" className="error">
          Düzen kaydedilemedi: {error}
        </span>
      )}
      {adding && (
        <AddWidget
          onPick={(t) => {
            onAdd(t);
            setAdding(false);
          }}
          onClose={() => setAdding(false)}
        />
      )}
    </div>
  );
}
