import { useState } from "react";
import { Modal } from "../../components/Modal";
import { useT, type TKey } from "../../i18n";
import { CATALOG, localizeTitle, type OptValue, type Opts, type Widget } from "./layout";

const OPT_LABELS: Record<string, TKey> = { dim: "ov.opt.dim", metric: "ov.opt.metric", limit: "ov.opt.limit" };

const CHOICES = new Set([
  "logs",
  "sessions",
  "bytes",
  "srcip",
  "dstip",
  "app",
  "appcat",
  "srccountry",
  "dstcountry",
  "action",
  "type",
  "subtype",
  "devid",
  "vd",
  "signature",
  "severity",
]);

const choiceLabel = (v: OptValue, t: (k: TKey) => string) => (CHOICES.has(String(v)) ? t(`ov.choice.${v}` as TKey) : String(v));

export function WidgetSettings({
  widget,
  onApply,
  onClose,
}: {
  widget: Widget;
  onApply: (patch: { title: string; opts?: Opts }) => void;
  onClose: () => void;
}) {
  const { t } = useT();
  const cat = CATALOG[widget.type];
  const keys = Object.keys(cat.optChoices);
  const initialTitle = localizeTitle(widget.title, t) ?? "";
  const [title, setTitle] = useState(initialTitle);
  const [opts, setOpts] = useState<Opts>({ ...cat.defaultOpts, ...widget.opts });

  return (
    <Modal title={t("ov.settings.title")} onClose={onClose}>
      <form
        className="modal-form"
        onSubmit={(e) => {
          e.preventDefault();
          // düzenlenmemiş yerelleştirilmiş varsayılan başlık, ham (kayıtlı) başlık olarak geri gider
          onApply({ title: title === initialTitle ? (widget.title ?? "") : title, opts: keys.length > 0 ? opts : undefined });
        }}
      >
        <label>
          {t("ov.settings.titleField")}
          <input value={title} maxLength={60} placeholder={t(cat.nameKey)} onChange={(e) => setTitle(e.target.value)} />
        </label>
        {keys.map((k) => (
          <label key={k}>
            {OPT_LABELS[k] ? t(OPT_LABELS[k]) : k}
            <select
              value={String(opts[k])}
              onChange={(e) => {
                const v = cat.optChoices[k].find((c) => String(c) === e.target.value);
                if (v !== undefined) setOpts({ ...opts, [k]: v });
              }}
            >
              {cat.optChoices[k].map((c) => (
                <option key={String(c)} value={String(c)}>
                  {choiceLabel(c, t)}
                </option>
              ))}
            </select>
          </label>
        ))}
        <div className="modal-actions">
          <button type="submit" className="primary">
            {t("common.apply")}
          </button>
          <button type="button" onClick={onClose}>
            {t("common.cancel")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
