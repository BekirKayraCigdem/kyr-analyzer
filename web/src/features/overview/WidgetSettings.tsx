import { useState } from "react";
import { Button } from "../../components/ui/button";
import { Dialog, DialogContent, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { Field } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { useT, type TKey } from "../../i18n";
import { CATALOG, localizeTitle, type OptValue, type Opts, type Widget } from "./layout";

const OPT_LABELS: Record<string, TKey> = { kind: "ov.opt.kind", dim: "ov.opt.dim", metric: "ov.opt.metric", limit: "ov.opt.limit" };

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
  "site",
  "who",
  "cat",
  "attack",
  "policy",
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
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent aria-describedby={undefined}>
        <DialogTitle>{t("ov.settings.title")}</DialogTitle>
        <form
          className="grid gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            // düzenlenmemiş yerelleştirilmiş varsayılan başlık, ham (kayıtlı) başlık olarak geri gider
            onApply({ title: title === initialTitle ? (widget.title ?? "") : title, opts: keys.length > 0 ? opts : undefined });
          }}
        >
          <Field label={t("ov.settings.titleField")} htmlFor="ws-title">
            <Input id="ws-title" value={title} maxLength={60} placeholder={t(cat.nameKey)} onChange={(e) => setTitle(e.target.value)} />
          </Field>
          {keys.map((k) => (
            <Field key={k} label={OPT_LABELS[k] ? t(OPT_LABELS[k]) : k} htmlFor={`ws-${k}`}>
              <NativeSelect
                id={`ws-${k}`}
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
              </NativeSelect>
            </Field>
          ))}
          <DialogFooter>
            <Button variant="outline" onClick={onClose}>
              {t("common.cancel")}
            </Button>
            <Button type="submit">{t("common.apply")}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
