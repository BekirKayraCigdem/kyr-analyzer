import { useState, type FormEvent } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Plus, X } from "lucide-react";
import { apiPut } from "../../api/client";
import { Panel } from "../../components/Panel";
import { Button } from "../../components/ui/button";
import { Field, FormError } from "../../components/ui/field";
import { NativeSelect } from "../../components/ui/native-select";
import { Switch } from "../../components/ui/switch";
import { Textarea } from "../../components/ui/textarea";
import { toast } from "../../components/ui/toaster";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { kindFull } from "../anomalies/anomaly";
import { BANS_KEY, HOURS, type BanConfig, type Scope, type ScopeRule } from "./bans";
import { hoursLabel } from "./BanForm";

const SEVERITIES = ["low", "medium", "high", "critical"] as const;

function ScopeBox({ scope, rule, kinds, onChange }: { scope: Scope; rule: ScopeRule; kinds: string[]; onChange: (r: ScopeRule) => void }) {
  const { t } = useT();
  return (
    <Panel title={t(`bans.${scope}.auto`)} description={t(`bans.${scope}.autoDesc`)} testId={`ban-rule-${scope}`} bodyClassName="grid content-start gap-4 p-4">
      <label className="flex items-center gap-2 text-sm font-medium">
        <Switch checked={rule.enabled} onCheckedChange={(enabled) => onChange({ ...rule, enabled })} />
        {t("bans.autoLabel")}
      </label>
      <Field label={t("bans.minSev")} htmlFor={`sev-${scope}`}>
        <NativeSelect id={`sev-${scope}`} value={rule.min_severity} onChange={(e) => onChange({ ...rule, min_severity: e.target.value })}>
          {SEVERITIES.map((s) => <option key={s} value={s}>{t(`sev.${s}`)}</option>)}
        </NativeSelect>
      </Field>
      <fieldset className="m-0 grid gap-1.5 border-0 p-0">
        <legend className="mb-1.5 p-0 text-sm font-medium">{t("bans.kinds")}</legend>
        {kinds.map((k) => (
          <label key={k} className="flex items-start gap-2 text-sm">
            <input type="checkbox" className="mt-1" checked={rule.kinds.includes(k)} onChange={(e) => onChange({ ...rule, kinds: e.target.checked ? [...rule.kinds, k] : rule.kinds.filter((x) => x !== k) })} />
            <span>{kindFull(k, t)}{k === "password_spray" && <span className="block text-xs text-muted">{t("bans.sprayHint")}</span>}{k === "beacon" && scope === "public" && <span className="block text-xs text-muted">{t("bans.beaconHint")}</span>}</span>
          </label>
        ))}
      </fieldset>
    </Panel>
  );
}

export function BanSettings({ config, kinds }: { config: BanConfig; kinds: Record<Scope, string[]> }) {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [c, setC] = useState(config);
  const [allow, setAllow] = useState(config.allow.join("\n"));
  const save = useMutation({
    mutationFn: () => apiPut("/api/ban-settings", { ...c, allow: allow.split(/[\s,;]+/).filter(Boolean) }),
    onSuccess: async () => {
      toast.success(t("bans.saved"));
      await qc.invalidateQueries({ queryKey: BANS_KEY });
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate();
  };
  const step = (i: number, h: number) => setC({ ...c, steps: c.steps.map((x, j) => (j === i ? h : x)) });
  return (
    <form onSubmit={submit} className="grid gap-4">
      <div className="grid items-start gap-4 lg:grid-cols-2">
        {(["public", "local"] as const).map((s) => <ScopeBox key={s} scope={s} rule={c[s]} kinds={kinds[s]} onChange={(r) => setC({ ...c, [s]: r })} />)}
        <Panel title={t("bans.more")} description={t("bans.more.desc")} testId="ban-rule-more" bodyClassName="grid content-start gap-4 p-4">
          {(["incidents", "attacks", "intel", "networks"] as const).map((k) => (
            <label key={k} className="flex items-start gap-3 text-sm">
              <Switch className="mt-0.5" checked={c[k]} onCheckedChange={(v) => setC({ ...c, [k]: v })} />
              <span><span className="block font-medium">{t(`bans.rule.${k}`)}</span><span className="text-xs text-muted">{t(`bans.rule.${k}.help`)}</span></span>
            </label>
          ))}
        </Panel>
        <Panel title={t("bans.steps")} description={t("bans.steps.desc")} bodyClassName="grid content-start gap-3 p-4">
          {c.steps.map((h, i) => (
            <div key={i} className="flex items-end gap-2">
              <Field label={t(i === c.steps.length - 1 ? "bans.stepLast" : "bans.step", { n: i + 1 })} htmlFor={`step-${i}`} className="flex-1">
                <NativeSelect id={`step-${i}`} value={h} onChange={(e) => step(i, Number(e.target.value))}>
                  {[...new Set([...HOURS, h])].filter((x) => x !== 0 || i === c.steps.length - 1).sort((a, b) => (a || 1e9) - (b || 1e9)).map((x) => <option key={x} value={x}>{hoursLabel(x, t)}</option>)}
                </NativeSelect>
              </Field>
              {c.steps.length > 1 && (
                <Button type="button" variant="ghost" size="sm" aria-label={t("bans.stepRemove", { n: i + 1 })} onClick={() => setC({ ...c, steps: c.steps.filter((_, j) => j !== i) })}>
                  <X size={14} aria-hidden="true" />
                </Button>
              )}
            </div>
          ))}
          {c.steps.length < 6 && (
            <div>
              <Button type="button" variant="outline" size="sm" onClick={() => setC({ ...c, steps: [1, ...c.steps] })}>
                <Plus size={14} aria-hidden="true" />
                {t("bans.stepAdd")}
              </Button>
            </div>
          )}
        </Panel>
        <Panel title={t("bans.allow")} description={t("bans.allow.desc")} bodyClassName="grid content-start gap-4 p-4">
          <Field label={t("bans.allow.label")} htmlFor="ban-allow" help={t("bans.allow.help")}>
            <Textarea id="ban-allow" rows={6} className="mono" value={allow} onChange={(e) => setAllow(e.target.value)} placeholder={"192.0.2.10\n10.0.0.0/24"} />
          </Field>
          <label className="flex items-center gap-2 text-sm">
            <Switch checked={c.include_watch} onCheckedChange={(v) => setC({ ...c, include_watch: v })} />
            {t("bans.watch")}
          </label>
        </Panel>
      </div>
      {save.error && <FormError>{translateServerMessage(save.error.message, lang)}</FormError>}
      <div><Button type="submit" disabled={save.isPending}>{t("common.save")}</Button></div>
    </form>
  );
}
