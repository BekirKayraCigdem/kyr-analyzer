import { Modal } from "../../components/Modal";
import { CATALOG, type WidgetType } from "./layout";

export function AddWidget({ onPick, onClose }: { onPick: (t: WidgetType) => void; onClose: () => void }) {
  return (
    <Modal title="Widget ekle" onClose={onClose}>
      <ul className="ov-catalog">
        {(Object.keys(CATALOG) as WidgetType[]).map((t) => (
          <li key={t}>
            <button type="button" onClick={() => onPick(t)}>
              {CATALOG[t].name}
            </button>
          </li>
        ))}
      </ul>
      <div className="modal-actions">
        <button type="button" onClick={onClose}>
          Kapat
        </button>
      </div>
    </Modal>
  );
}
