import { useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiGet, apiPost, apiPut } from "../../api/client";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";

type Rule = { enabled: boolean; threshold: number };
type AlertsView = {
  rules: Record<string, Rule>;
  telegram: { enabled: boolean; chat_id: string; bot_token_set: boolean };
  email: { enabled: boolean; host: string; port: number; username: string; from: string; to: string[]; tls: string; password_set: boolean };
};
type Form = {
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
];

// Sunucu sınırlarıyla (backend config.go bounds) uyumlu üst sınırlar.
const RULE_MAX: Record<string, number> = { device_silent: 1440, disk_low: 365, threat_spike: 1000000 };

function toForm(v: AlertsView): Form {
  return {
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

  if (q.isLoading) return <p className="muted">{t("common.loading")}</p>;
  if (q.error) return <p className="box-error">{translateServerMessage(q.error.message, lang)}</p>;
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
      await apiPut("/api/alerts", { rules: form.rules, telegram, email });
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
    <p>
      <button type="button" disabled={dirty || tests[channel]?.text === "…"} onClick={() => void sendTest(channel)}>
        {t("alerts.test")}
      </button>{" "}
      {dirty && <span className="muted">{t("alerts.saveFirst")}</span>}
      {tests[channel] && (
        <span role={tests[channel].ok ? "status" : "alert"} className={tests[channel].ok ? undefined : "form-error"}>
          {" "}
          {tests[channel].text}
        </span>
      )}
    </p>
  );

  const secretField = (label: string, set_: boolean, value: string, clear: boolean, onValue: (v: string) => void, onClear: () => void) => (
    <>
      <label>
        {label}{" "}
        <input
          type="password"
          autoComplete="new-password"
          value={value}
          placeholder={set_ && !clear ? t("alerts.secretSet") : ""}
          onChange={(e) => onValue(e.target.value)}
        />
      </label>{" "}
      {set_ && (
        <button type="button" aria-label={`${label} — ${t("alerts.clear")}`} onClick={onClear} disabled={clear}>
          {t("alerts.clear")}
        </button>
      )}
    </>
  );

  return (
    <div className="alerts">
      <table className="simple-table">
        <thead>
          <tr>
            <th>{t("common.name")}</th>
            <th>{t("alerts.description")}</th>
            <th>{t("alerts.enabled")}</th>
            <th>{t("alerts.threshold")}</th>
          </tr>
        </thead>
        <tbody>
          {RULES.map(({ id, unit }) => {
            const name = t(`alerts.rule.${id}` as TKey);
            const r = form.rules[id] ?? { enabled: false, threshold: 0 };
            return (
              <tr key={id}>
                <td>{name}</td>
                <td className="muted">{t(`alerts.rule.${id}.desc` as TKey)}</td>
                <td>
                  <input type="checkbox" aria-label={`${name} — ${t("alerts.enabled")}`} checked={r.enabled} onChange={(e) => setRule(id, { enabled: e.target.checked })} />
                </td>
                <td>
                  {unit && (
                    <>
                      <input
                        type="number"
                        min={1}
                        max={RULE_MAX[id]}
                        aria-label={`${name} — ${t("alerts.threshold")}`}
                        value={r.threshold}
                        onChange={(e) => setRule(id, { threshold: Number(e.target.value) })}
                      />{" "}
                      {t(unit)}
                    </>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>

      <fieldset>
        <legend>Telegram</legend>
        <p>
          <label>
            <input type="checkbox" checked={form.tgEnabled} onChange={(e) => set({ tgEnabled: e.target.checked })} /> {t("alerts.enabled")}
          </label>
        </p>
        <p>
          <label>
            {t("alerts.chatId")} <input value={form.chatId} onChange={(e) => set({ chatId: e.target.value })} />
          </label>
        </p>
        <p>
          {secretField("Bot token", view.telegram.bot_token_set, form.botToken, form.botTokenClear, (v) => set({ botToken: v, botTokenClear: false }), () => set({ botToken: "", botTokenClear: true }))}
        </p>
        {testRow("telegram")}
      </fieldset>

      <fieldset>
        <legend>{t("alerts.email")}</legend>
        <p>
          <label>
            <input type="checkbox" checked={form.emEnabled} onChange={(e) => set({ emEnabled: e.target.checked })} /> {t("alerts.enabled")}
          </label>
        </p>
        <p>
          <label>
            {t("alerts.host")} <input value={form.host} onChange={(e) => set({ host: e.target.value })} />
          </label>{" "}
          <label>
            {t("alerts.port")} <input type="number" min={1} max={65535} value={form.port} onChange={(e) => set({ port: e.target.value })} />
          </label>{" "}
          <label>
            TLS{" "}
            <select value={form.tls} onChange={(e) => {
                const v = e.target.value;
                // Varsayılan port hâlâ ayarlıysa TLS kipine uygun portu öner.
                if (v === "tls" && form.port === "587") set({ tls: v, port: "465" });
                else if (v === "starttls" && form.port === "465") set({ tls: v, port: "587" });
                else set({ tls: v });
              }}>
              <option value="starttls">STARTTLS</option>
              <option value="tls">TLS</option>
              <option value="none">{t("alerts.tlsNone")}</option>
            </select>
          </label>
        </p>
        <p>
          <label>
            {t("alerts.username")} <input value={form.username} autoComplete="off" onChange={(e) => set({ username: e.target.value })} />
          </label>
        </p>
        <p>
          {secretField(t("alerts.password"), view.email.password_set, form.password, form.passwordClear, (v) => set({ password: v, passwordClear: false }), () => set({ password: "", passwordClear: true }))}
        </p>
        <p>
          <label>
            {t("alerts.from")} <input value={form.from} onChange={(e) => set({ from: e.target.value })} />
          </label>
        </p>
        <p>
          <label>
            {t("alerts.to")} <input value={form.to} onChange={(e) => set({ to: e.target.value })} />
          </label>
        </p>
        {testRow("email")}
      </fieldset>

      <p>
        <button type="button" className="primary" onClick={() => void save()} disabled={!dirty}>
          {t("common.save")}
        </button>
      </p>
      {msg && <p role="status">{msg}</p>}
      {error && (
        <p role="alert" className="form-error">
          {error}
        </p>
      )}
    </div>
  );
}
