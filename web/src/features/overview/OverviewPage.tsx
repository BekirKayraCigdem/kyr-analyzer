import { useState } from "react";
import { LayoutDashboard, Pencil } from "lucide-react";
import { Button } from "../../components/ui/button";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { PageHeader } from "../../components/ui/page-header";
import type { Device } from "../../api/types";
import { UdpWarning } from "../devices/UdpWarning";
import { useDevices } from "../devices/useDevices";
import { EditBar } from "./EditBar";
import {
  addWidget,
  moveWidget,
  moveWidgetTo,
  removeWidget,
  resizeWidget,
  updateWidget,
  type Layout,
} from "./layout";
import { useOverviewLayout } from "./useOverviewLayout";
import { WidgetFrame } from "./WidgetFrame";
import { WidgetSettings } from "./WidgetSettings";
import { renderWidget } from "./widgets/registry";
import { SPAN } from "./WidgetFrame";

const NO_DEVICES: Device[] = [];

export function OverviewPage() {
  const { t, lang } = useT();
  const devs = useDevices();
  const { layout, isLoading, isError, save, reset } = useOverviewLayout();
  const [draft, setDraft] = useState<Layout | null>(null);
  const [settingsId, setSettingsId] = useState<string | null>(null);
  const [dragId, setDragId] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  const editing = draft !== null;
  const shown = draft ?? layout;
  const msg = (e: unknown) => translateServerMessage(e instanceof Error ? e.message : String(e), lang);
  const edit = (fn: (l: Layout) => Layout) => setDraft((d) => (d ? fn(d) : d));

  const stopEditing = () => {
    setDraft(null);
    setSettingsId(null);
    setError("");
  };
  const doSave = async () => {
    if (!draft) return;
    setSaving(true);
    setError("");
    try {
      await save(draft);
      stopEditing();
    } catch (e) {
      setError(t("ov.saveFailed", { msg: msg(e) }));
    } finally {
      setSaving(false);
    }
  };
  const doReset = async () => {
    try {
      await reset();
      stopEditing();
    } catch (e) {
      setError(t("ov.resetFailed", { msg: msg(e) }));
    }
  };

  const settingsWidget = draft?.widgets.find((w) => w.id === settingsId);

  return (
    <section className="page overview grid gap-4">
      <div className="ov-header flex flex-wrap items-start justify-between gap-3">
        <PageHeader icon={LayoutDashboard} title={t("ov.title")} summary={t("ov.summary")} />
        <div className="flex items-center gap-3">
          {!editing && isError && <span className="text-sm text-muted">{t("ov.layoutLoadFailed")}</span>}
          {!editing && (
            <Button variant="outline" disabled={isLoading || isError} onClick={() => setDraft(layout)}>
              <Pencil size={14} aria-hidden="true" />
              {t("ov.edit")}
            </Button>
          )}
        </div>
      </div>
      <UdpWarning devices={devs.data?.data ?? NO_DEVICES} />
      {draft && (
        <EditBar
          draft={draft}
          saving={saving}
          error={error}
          onAdd={(wt) => edit((l) => addWidget(l, wt))}
          onReset={doReset}
          onCancel={stopEditing}
          onSave={doSave}
        />
      )}
        <div className="ov-grid grid grid-cols-12 gap-3">
          {shown.widgets.map((w, i) =>
            draft ? (
              <WidgetFrame
                key={w.id}
                id={w.id}
                w={w.w}
                first={i === 0}
                last={i === shown.widgets.length - 1}
                actions={{
                  onUp: () => edit((l) => moveWidget(l, w.id, -1)),
                  onDown: () => edit((l) => moveWidget(l, w.id, 1)),
                  onResize: (x) => edit((l) => resizeWidget(l, w.id, x)),
                  onSettings: () => setSettingsId(w.id),
                  onRemove: () => edit((l) => removeWidget(l, w.id)),
                  onDragStart: () => setDragId(w.id),
                  onDragEnd: () => setDragId(null),
                  onDrop: () => {
                    if (dragId && dragId !== w.id) edit((l) => moveWidgetTo(l, dragId, i));
                    setDragId(null);
                  },
                }}
              >
                {renderWidget(w)}
              </WidgetFrame>
            ) : (
              <div key={w.id} className={`ov-item ov-w-${w.w} @container min-w-0 ${SPAN[w.w]}`}>
                {renderWidget(w)}
              </div>
            ),
          )}
        </div>
      {settingsWidget && (
        <WidgetSettings
          widget={settingsWidget}
          onClose={() => setSettingsId(null)}
          onApply={(patch) => {
            edit((l) => updateWidget(l, settingsWidget.id, patch));
            setSettingsId(null);
          }}
        />
      )}
    </section>
  );
}
