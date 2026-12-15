import { useState } from "react";
import { Modal } from "../../components/Modal";
import { CATALOG, type OptValue, type Opts, type Widget } from "./layout";

const OPT_LABELS: Record<string, string> = { dim: "Boyut", metric: "Metrik", limit: "Satır sayısı" };

const CHOICE_LABELS: Record<string, string> = {
  logs: "Log sayısı",
  sessions: "Oturum",
  bytes: "Bayt",
  srcip: "Kaynak IP",
  dstip: "Hedef IP",
  app: "Uygulama",
  appcat: "Uygulama kategorisi",
  srccountry: "Kaynak ülke",
  dstcountry: "Hedef ülke",
  action: "Aksiyon",
  type: "Tür",
  subtype: "Alt tür",
  devid: "Cihaz",
  vd: "VDOM",
  signature: "İmza",
  severity: "Önem",
};

const choiceLabel = (v: OptValue) => CHOICE_LABELS[String(v)] ?? String(v);

export function WidgetSettings({
  widget,
  onApply,
  onClose,
}: {
  widget: Widget;
  onApply: (patch: { title: string; opts?: Opts }) => void;
  onClose: () => void;
}) {
  const cat = CATALOG[widget.type];
  const keys = Object.keys(cat.optChoices);
  const [title, setTitle] = useState(widget.title ?? "");
  const [opts, setOpts] = useState<Opts>({ ...cat.defaultOpts, ...widget.opts });

  return (
    <Modal title="Widget ayarları" onClose={onClose}>
      <form
        className="modal-form"
        onSubmit={(e) => {
          e.preventDefault();
          onApply({ title, opts: keys.length > 0 ? opts : undefined });
        }}
      >
        <label>
          Başlık
          <input value={title} maxLength={60} placeholder={cat.name} onChange={(e) => setTitle(e.target.value)} />
        </label>
        {keys.map((k) => (
          <label key={k}>
            {OPT_LABELS[k] ?? k}
            <select
              value={String(opts[k])}
              onChange={(e) => {
                const v = cat.optChoices[k].find((c) => String(c) === e.target.value);
                if (v !== undefined) setOpts({ ...opts, [k]: v });
              }}
            >
              {cat.optChoices[k].map((c) => (
                <option key={String(c)} value={String(c)}>
                  {choiceLabel(c)}
                </option>
              ))}
            </select>
          </label>
        ))}
        <div className="modal-actions">
          <button type="submit" className="primary">
            Uygula
          </button>
          <button type="button" onClick={onClose}>
            İptal
          </button>
        </div>
      </form>
    </Modal>
  );
}
