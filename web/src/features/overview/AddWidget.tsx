import { Modal } from "../../components/Modal";
import { useT } from "../../i18n";
import { CATALOG, type WidgetType } from "./layout";

export function AddWidget({ onPick, onClose }: { onPick: (t: WidgetType) => void; onClose: () => void }) {
  const { t } = useT();
  return (
    <Modal title={t("ov.addWidget")} onClose={onClose}>
      <ul className="ov-catalog">
        {(Object.keys(CATALOG) as WidgetType[]).map((w) => (
          <li key={w}>
            <button type="button" onClick={() => onPick(w)}>
              {t(CATALOG[w].nameKey)}
            </button>
          </li>
        ))}
      </ul>
      <div className="modal-actions">
        <button type="button" onClick={onClose}>
          {t("common.close")}
        </button>
      </div>
    </Modal>
  );
}
