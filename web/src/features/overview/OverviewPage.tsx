import { useState } from "react";
import { LayoutDashboard } from "lucide-react";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { PageTitle } from "../../components/PageTitle";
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
    <section className="page overview">
      <div className="ov-header">
        <PageTitle icon={LayoutDashboard}>{t("ov.title")}</PageTitle>
        {!editing && (
          <button type="button" disabled={isLoading || isError} onClick={() => setDraft(layout)}>
            {t("ov.edit")}
          </button>
        )}
        {!editing && isError && <span className="muted">{t("ov.layoutLoadFailed")}</span>}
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
        <div className="ov-grid">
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
              <div key={w.id} className={`ov-item w-${w.w}`}>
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
