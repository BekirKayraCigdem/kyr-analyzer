import { useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router";
import { ApiError, apiDelete, apiGet, apiPatch, apiPost, apiPut } from "../../api/client";
import type { SearchRule } from "../../api/types";
import { Bell, BellOff, ExternalLink, Mail, Save, Send, Trash2 } from "lucide-react";
import { toast } from "../../components/ui/toaster";
import { windowLabel } from "../logs/SearchAlertDialog";
import { LOG_TABS } from "../logs/tabs";
import { formatInt } from "../../lib/format";
import { Panel } from "../../components/Panel";
import { Button } from "../../components/ui/button";
import { Field, FormError } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { Switch } from "../../components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { LoadingState } from "../../components/ui/states";
import { ErrorState } from "../../components/ui/states";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";

type Rule = { enabled: boolean; threshold: number };
type AlertsView = {
  lang?: string;
  panel_url?: string;
  rules: Record<string, Rule>;
  telegram: { enabled: boolean; chat_id: string; bot_token_set: boolean };
  search_rules?: SearchRule[] | null;
  email: { enabled: boolean; host: string; port: number; username: string; from: string; to: string[]; tls: string; password_set: boolean };
};
type Form = {
  lang: string;
  panelUrl: string;
  rules: Record<string, Rule>;
  tgEnabled: boolean;
  chatId: string;
  botToken: string;
  botTokenClear: boolean;
  emEnabled: boolean;
  host: string;
  port: string;
  tls: string;
  username: string;
  password: string;
  passwordClear: boolean;
  from: string;
  to: string;
};

// Kural kimliği, çeviri anahtarı ön eki ve eşik birimi (eşiksiz kurallarda boş).
const RULES: { id: string; unit: TKey | null }[] = [
  { id: "device_silent", unit: "alerts.unit.min" },
  { id: "collector_down", unit: null },
  { id: "disk_low", unit: "alerts.unit.days" },
  { id: "threat_spike", unit: "alerts.unit.count" },
  { id: "unknown_sender", unit: null },
  { id: "incident", unit: null },
  { id: "anomaly", unit: null },
];

// Sunucu sınırlarıyla (backend config.go bounds) uyumlu üst sınırlar.
const RULE_MAX: Record<string, number> = { device_silent: 1440, disk_low: 365, threat_spike: 1000000 };

const SEVERITIES = ["low", "medium", "high", "critical"] as const;

// Kuralın API biçimli sorgusunu Log sayfasının URL'sine çevirir: tek `type` süzgeç olur, tür kümesi bir sekmeyle
// birebir eşleşirse sekme seçilir; from/to/limit/cursor/columns atılır, diğer anahtarlar olduğu gibi geçer.
export function searchRuleToLogsUrl(query: string): string {
  const src = new URLSearchParams(query);
  const out = new URLSearchParams();
  const types = src.getAll("type");
  for (const [k, v] of src) {
    if (["type", "from", "to", "limit", "cursor", "columns"].includes(k)) continue;
    out.append(k, v);
  }
  if (types.length === 1) out.append("f", `type:${types[0]}`);
  else if (types.length > 1) {
    const key = [...types].sort().join(",");
    const tab = LOG_TABS.find((x) => x.types.length > 0 && [...x.types].sort().join(",") === key);
    if (tab) out.set("tab", tab.id);
  }
  const qs = out.toString();
  return qs ? `/logs?${qs}` : "/logs";
}

function SearchAlertsSection({ rules }: { rules: SearchRule[] }) {
  const { t } = useT();
  const qc = useQueryClient();
  const setRules = (next: SearchRule[]) =>
    qc.setQueryData<{ data: AlertsView }>(["alerts"], (old) => (old ? { data: { ...old.data, search_rules: next } } : old));

  // Yalnız değişen kuralı günceller; araya giren başka değişiklikler korunur.
  const patchRule = (id: string, enabled: boolean) =>
    qc.setQueryData<{ data: AlertsView }>(["alerts"], (old) =>
      old ? { data: { ...old.data, search_rules: (old.data.search_rules ?? []).map((x) => (x.id === id ? { ...x, enabled } : x)) } } : old,
    );

  async function toggle(r: SearchRule, enabled: boolean) {
    patchRule(r.id, enabled);
    try {
      await apiPatch(`/api/alerts/search-rules/${encodeURIComponent(r.id)}`, { enabled });
    } catch {
      patchRule(r.id, !enabled);
      toast.error(t("sa.updateFailed"));
    }
  }
  async function remove(r: SearchRule) {
    try {
      await apiDelete(`/api/alerts/search-rules/${encodeURIComponent(r.id)}`);
      setRules(rules.filter((x) => x.id !== r.id));
      toast.success(t("sa.deleted"));
    } catch {
      toast.error(t("sa.updateFailed"));
    }
  }

  return (
    <Panel title={t("sa.title")} testId="alerts-search" bodyClassName={rules.length > 0 ? "p-0 pt-3" : undefined}>
      {rules.length === 0 ? (
        <p className="m-0 text-sm text-muted">{t("sa.empty")}</p>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t("common.name")}</TableHead>
              <TableHead>{t("alerts.description")}</TableHead>
              <TableHead>{t("alerts.enabled")}</TableHead>
              <TableHead>
                <span className="sr-only">{t("cmdk.actions")}</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rules.map((r) => (
              <TableRow key={r.id}>
                <TableCell className="font-medium">{r.name}</TableCell>
                <TableCell className="text-muted">
                  {t("sa.summary", { n: formatInt(r.threshold), w: windowLabel(r.window_min, t) })}
                </TableCell>
                <TableCell>
                  <Switch aria-label={t("sa.enabledFor", { name: r.name })} checked={r.enabled} onCheckedChange={(v) => void toggle(r, v)} />
                </TableCell>
                <TableCell>
                  <div className="flex items-center justify-end gap-1">
                    <Link
                      to={searchRuleToLogsUrl(r.query)}
                      className="inline-flex h-8 items-center gap-1.5 rounded-control px-2 text-xs font-medium text-accent hover:bg-surface-2"
                    >
                      <ExternalLink size={14} aria-hidden="true" />
                      {t("sa.open")}
                    </Link>
                    <Button variant="ghost" size="sm" className="size-8 px-0" aria-label={t("sa.delete", { name: r.name })} onClick={() => void remove(r)}>
                      <Trash2 size={14} aria-hidden="true" />
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </Panel>
  );
}

function toForm(v: AlertsView): Form {
  return {
    lang: v.lang || "en",
    panelUrl: v.panel_url ?? "",
    rules: JSON.parse(JSON.stringify(v.rules)) as Record<string, Rule>,
    tgEnabled: v.telegram.enabled,
    chatId: v.telegram.chat_id,
    botToken: "",
    botTokenClear: false,
    emEnabled: v.email.enabled,
    host: v.email.host,
    port: String(v.email.port),
    tls: v.email.tls,
    username: v.email.username,
    password: "",
    passwordClear: false,
    from: v.email.from,
    to: v.email.to.join(", "),
  };
}

const fetchAlerts = () => apiGet<{ data: AlertsView }>("/api/alerts");

export function AlertsTab() {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["alerts"],
    queryFn: fetchAlerts,
    retry: false,
  });
  const view = q.data?.data;
  const [base, setBase] = useState<Form | null>(null);
  const [form, setForm] = useState<Form | null>(null);
  const [msg, setMsg] = useState("");
  const [error, setError] = useState("");
  const [tests, setTests] = useState<Record<string, { ok: boolean; text: string }>>({});
  useEffect(() => {
    if (view && !base) {
      const f = toForm(view);
      setBase(f);
      setForm(f);
    }
  }, [view, base]);

  if (q.isLoading) return <LoadingState rows={5} />;
  if (q.error) return <ErrorState message={translateServerMessage(q.error.message, lang)} onRetry={() => void q.refetch()} />;
  if (!view || !form || !base) return null;

  const dirty = JSON.stringify(form) !== JSON.stringify(base);
  const set = (p: Partial<Form>) => setForm({ ...form, ...p });
  const setRule = (id: string, p: Partial<Rule>) => set({ rules: { ...form.rules, [id]: { ...form.rules[id], ...p } } });
  const errText = (e: unknown, fallback: string) => (e instanceof ApiError ? translateServerMessage(e.message, lang) : fallback);

  async function save() {
    if (!form) return;
    setMsg("");
    setError("");
    const telegram: Record<string, unknown> = { enabled: form.tgEnabled, chat_id: form.chatId };
    if (form.botToken) telegram.bot_token = form.botToken;
    if (form.botTokenClear) telegram.bot_token_clear = true;
    const email: Record<string, unknown> = {
      enabled: form.emEnabled,
      host: form.host,
      port: Number(form.port) || 0,
      tls: form.tls,
      username: form.username,
      from: form.from,
      to: form.to.split(",").map((s) => s.trim()).filter(Boolean),
    };
    if (form.password) email.password = form.password;
    if (form.passwordClear) email.password_clear = true;
    try {
      await apiPut("/api/alerts", { lang: form.lang, panel_url: form.panelUrl.trim(), rules: form.rules, telegram, email });
      setMsg(t("alerts.saved"));
      setTests({});
      // Önbellekteki eski yanıttan değil, taze yanıttan eşitle (aksi halde form eski değerlere döner).
      const fresh = await qc.fetchQuery({ queryKey: ["alerts"], queryFn: fetchAlerts, staleTime: 0 });
      const f = toForm(fresh.data);
      setBase(f);
      setForm(f);
    } catch (e) {
      setError(errText(e, t("common.saveFailed")));
    }
  }

  async function sendTest(channel: "telegram" | "email") {
    setTests((s) => ({ ...s, [channel]: { ok: true, text: "…" } }));
    try {
      await apiPost("/api/alerts/test", { channel });
      setTests((s) => ({ ...s, [channel]: { ok: true, text: t("alerts.testSent") } }));
    } catch (e) {
      setTests((s) => ({ ...s, [channel]: { ok: false, text: errText(e, t("common.opFailed")) } }));
    }
  }

  const testRow = (channel: "telegram" | "email") => (
    <div className="flex flex-wrap items-center gap-2">
      <Button variant="outline" size="sm" disabled={dirty || tests[channel]?.text === "…"} onClick={() => void sendTest(channel)}>
        <Send size={14} aria-hidden="true" />
        {t("alerts.test")}
      </Button>
      {dirty && <span className="text-xs text-muted">{t("alerts.saveFirst")}</span>}
      {tests[channel] && (
        <span role={tests[channel].ok ? "status" : "alert"} className={tests[channel].ok ? "text-sm text-success-text" : "form-error text-sm text-danger-text"}>
          {tests[channel].text}
        </span>
      )}
    </div>
  );

  const secretField = (id: string, label: string, set_: boolean, value: string, clear: boolean, onValue: (v: string) => void, onClear: () => void) => (
    <Field label={label} htmlFor={id}>
      <div className="flex gap-2">
        <Input
          id={id}
          type="password"
          autoComplete="new-password"
          value={value}
          placeholder={set_ && !clear ? t("alerts.secretSet") : ""}
          onChange={(e) => onValue(e.target.value)}
        />
        {set_ && (
          <Button variant="outline" size="sm" className="h-8 shrink-0" aria-label={`${label} — ${t("alerts.clear")}`} onClick={onClear} disabled={clear}>
            {t("alerts.clear")}
          </Button>
        )}
      </div>
    </Field>
  );

  const enableRow = (id: string, checked: boolean, onChange: (v: boolean) => void) => (
    <div className="flex items-center gap-2">
      <Switch id={id} checked={checked} onCheckedChange={onChange} />
      <label htmlFor={id} className="text-sm">
        {t("alerts.enabled")}
      </label>
    </div>
  );

  return (
    <div className="alerts grid gap-4">
      {!form.tgEnabled && !form.emEnabled && (
        <p role="note" className="m-0 flex items-center gap-2 rounded-control border border-warning/40 bg-warning/10 px-3 py-2 text-sm">
          <BellOff size={16} aria-hidden="true" className="shrink-0" />
          {t("alerts.noChannel")}
        </p>
      )}
      <Panel title={t("nav.sub.alerts")} testId="alerts-rules" bodyClassName="p-0 pt-3">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t("common.name")}</TableHead>
              <TableHead>{t("alerts.description")}</TableHead>
              <TableHead>{t("alerts.enabled")}</TableHead>
              <TableHead>{t("alerts.threshold")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {RULES.map(({ id, unit }) => {
              const name = t(`alerts.rule.${id}` as TKey);
              const r = form.rules[id] ?? { enabled: false, threshold: 0 };
              return (
                <TableRow key={id}>
                  <TableCell className="font-medium">{name}</TableCell>
                  <TableCell className="text-muted">{t(`alerts.rule.${id}.desc` as TKey)}</TableCell>
                  <TableCell>
                    <Switch aria-label={`${name} — ${t("alerts.enabled")}`} checked={r.enabled} onCheckedChange={(v) => setRule(id, { enabled: v })} />
                  </TableCell>
                  <TableCell>
                    {id === "incident" && (
                      <div className="w-44">
                        <NativeSelect
                          aria-label={`${name} — ${t("alerts.threshold")}`}
                          value={String(r.threshold)}
                          onChange={(e) => setRule(id, { threshold: Number(e.target.value) })}
                        >
                          {SEVERITIES.map((s, i) => (
                            <option key={s} value={i + 1}>
                              {s === "critical" ? t("alerts.onlyCritical") : t("alerts.sevMin", { s: t(`sev.${s}`) })}
                            </option>
                          ))}
                        </NativeSelect>
                      </div>
                    )}
                    {unit && (
                      <div className="flex items-center gap-2">
                        <Input
                          type="number"
                          className="w-24"
                          min={1}
                          max={RULE_MAX[id]}
                          aria-label={`${name} — ${t("alerts.threshold")}`}
                          value={r.threshold}
                          onChange={(e) => setRule(id, { threshold: Number(e.target.value) })}
                        />
                        <span className="text-sm text-muted">{t(unit)}</span>
                      </div>
                    )}
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      </Panel>

      <SearchAlertsSection rules={view.search_rules ?? []} />

      <Panel title={t("alerts.messages")} testId="alerts-messages">
        <div className="grid items-start gap-3 sm:grid-cols-[180px_1fr]">
          <Field label={t("alerts.lang")} htmlFor="al-lang">
            <NativeSelect id="al-lang" value={form.lang} onChange={(e) => set({ lang: e.target.value })}>
              <option value="tr">Türkçe</option>
              <option value="en">English</option>
            </NativeSelect>
          </Field>
          <Field label={t("alerts.panelUrl")} htmlFor="al-panel" help={t("alerts.panelUrl.hint")}>
            <div className="flex gap-2">
              <Input id="al-panel" type="url" value={form.panelUrl} placeholder={window.location.origin} onChange={(e) => set({ panelUrl: e.target.value })} />
              {form.panelUrl !== window.location.origin && (
                <Button variant="outline" onClick={() => set({ panelUrl: window.location.origin })}>
                  {t("alerts.panelUrl.use")}
                </Button>
              )}
            </div>
          </Field>
        </div>
      </Panel>

      <div className="grid gap-4 lg:grid-cols-2">
        <Panel title="Telegram" testId="alerts-telegram" aside={<Bell size={16} aria-hidden="true" className="text-muted" />}>
          <div className="grid gap-3">
            {enableRow("al-tg-enabled", form.tgEnabled, (v) => set({ tgEnabled: v }))}
            <Field label={t("alerts.chatId")} htmlFor="al-tg-chat">
              <Input id="al-tg-chat" value={form.chatId} onChange={(e) => set({ chatId: e.target.value })} />
            </Field>
            {secretField("al-tg-token", "Bot token", view.telegram.bot_token_set, form.botToken, form.botTokenClear, (v) => set({ botToken: v, botTokenClear: false }), () => set({ botToken: "", botTokenClear: true }))}
            {testRow("telegram")}
          </div>
        </Panel>

        <Panel title={t("alerts.email")} testId="alerts-email" aside={<Mail size={16} aria-hidden="true" className="text-muted" />}>
          <div className="grid gap-3">
            {enableRow("al-em-enabled", form.emEnabled, (v) => set({ emEnabled: v }))}
            <div className="grid grid-cols-[1fr_96px_120px] gap-2">
              <Field label={t("alerts.host")} htmlFor="al-em-host">
                <Input id="al-em-host" value={form.host} onChange={(e) => set({ host: e.target.value })} />
              </Field>
              <Field label={t("alerts.port")} htmlFor="al-em-port">
                <Input id="al-em-port" type="number" min={1} max={65535} value={form.port} onChange={(e) => set({ port: e.target.value })} />
              </Field>
              <Field label="TLS" htmlFor="al-em-tls">
                <NativeSelect
                  id="al-em-tls"
                  value={form.tls}
                  onChange={(e) => {
                    const v = e.target.value;
                    // Varsayılan port hâlâ ayarlıysa TLS kipine uygun portu öner.
                    if (v === "tls" && form.port === "587") set({ tls: v, port: "465" });
                    else if (v === "starttls" && form.port === "465") set({ tls: v, port: "587" });
                    else set({ tls: v });
                  }}
                >
                  <option value="starttls">STARTTLS</option>
                  <option value="tls">TLS</option>
                  <option value="none">{t("alerts.tlsNone")}</option>
                </NativeSelect>
              </Field>
            </div>
            <Field label={t("alerts.username")} htmlFor="al-em-user">
              <Input id="al-em-user" value={form.username} autoComplete="off" onChange={(e) => set({ username: e.target.value })} />
            </Field>
            {secretField("al-em-pass", t("alerts.password"), view.email.password_set, form.password, form.passwordClear, (v) => set({ password: v, passwordClear: false }), () => set({ password: "", passwordClear: true }))}
            <Field label={t("alerts.from")} htmlFor="al-em-from">
              <Input id="al-em-from" value={form.from} onChange={(e) => set({ from: e.target.value })} />
            </Field>
            <Field label={t("alerts.to")} htmlFor="al-em-to">
              <Input id="al-em-to" value={form.to} onChange={(e) => set({ to: e.target.value })} />
            </Field>
            {testRow("email")}
          </div>
        </Panel>
      </div>

      <div className="flex flex-wrap items-center justify-end gap-3">
        {msg && (
          <p role="status" className="m-0 text-sm text-success-text">
            {msg}
          </p>
        )}
        {error && <FormError>{error}</FormError>}
        <Button onClick={() => void save()} disabled={!dirty}>
          <Save size={14} aria-hidden="true" />
          {t("common.save")}
        </Button>
      </div>
    </div>
  );
}
