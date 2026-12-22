import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CircleCheck, CircleX, RefreshCw } from "lucide-react";
import { apiGet, apiPost, apiPut } from "../../api/client";
import type { Envelope } from "../../api/types";
import { Panel } from "../../components/Panel";
import { Button } from "../../components/ui/button";
import { Field, FormError } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { Switch } from "../../components/ui/switch";
import { Textarea } from "../../components/ui/textarea";
import { toast } from "../../components/ui/toaster";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatDateTime, formatInt } from "../../lib/format";

type Config = {
  enabled: boolean; domain: string; servers: string[]; tls: "ldaps" | "starttls" | "none"; skip_verify: boolean; ca: string; base_dn: string;
  user: string; password: string; dns_enabled: boolean; dns_servers: string[]; hours: number; password_set: boolean;
};
type Status = { running: boolean; last_try: number; last_sync: number; error: string; users: number; hosts: number };
type View = { config: Config; status: Status };
type Step = { name: "find" | "login" | "read" | "dns"; ok: boolean; detail: string };
const KEY = ["directory"];
const list = (s: string) => s.split(/[\s,;]+/).filter(Boolean);

function DirectoryForm({ config }: { config: Config }) {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [c, setC] = useState(config);
  const [servers, setServers] = useState(config.servers.join(", "));
  const [dns, setDns] = useState(config.dns_servers.join(", "));
  const set = (p: Partial<Config>) => setC((x) => ({ ...x, ...p }));
  const body = () => {
    const { password_set: _, ...rest } = c;
    return { ...rest, servers: list(servers), dns_servers: list(dns) };
  };
  const test = useMutation({ mutationFn: () => apiPost<Envelope<Step[]>>("/api/directory/test", body()) });
  const save = useMutation({
    mutationFn: () => apiPut("/api/directory", body()),
    onSuccess: async () => {
      toast.success(t("dir.saved"));
      set({ password: "" });
      if (c.enabled || c.dns_enabled) await apiPost("/api/directory/sync").catch(() => undefined); // sürüyorsa sorun değil
      await qc.invalidateQueries({ queryKey: KEY });
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate();
  };
  const err = save.error ?? test.error;
  const off = !c.enabled && !c.dns_enabled;
  return (
    <form onSubmit={submit} className="grid gap-4">
      <div className="grid items-start gap-4 lg:grid-cols-2">
        <Panel title={t("dir.ad")} description={t("dir.ad.desc")} testId="dir-ad" bodyClassName="grid content-start gap-3 p-4">
          <label className="flex items-center gap-2 text-sm font-medium">
            <Switch checked={c.enabled} onCheckedChange={(enabled) => set({ enabled })} />
            {t("dir.ad.on")}
          </label>
          <Field label={t("dir.domain")} htmlFor="dir-domain">
            <Input id="dir-domain" value={c.domain} placeholder="corp.local" onChange={(e) => set({ domain: e.target.value })} />
          </Field>
          <Field label={t("dir.servers")} htmlFor="dir-servers" help={t("dir.servers.help")}>
            <Input id="dir-servers" value={servers} placeholder="dc1.corp.local" onChange={(e) => setServers(e.target.value)} />
          </Field>
          <Field label={t("dir.user")} htmlFor="dir-user" help={t("dir.user.help")}>
            <Input id="dir-user" autoComplete="off" value={c.user} placeholder="kyr-reader" onChange={(e) => set({ user: e.target.value })} />
          </Field>
          <Field label={t("dir.password")} htmlFor="dir-password" help={config.password_set ? t("dir.password.set") : undefined}>
            <Input id="dir-password" type="password" autoComplete="new-password" value={c.password} onChange={(e) => set({ password: e.target.value })} />
          </Field>
          <Field label={t("dir.tls")} htmlFor="dir-tls" help={c.tls === "none" ? t("dir.tls.warn") : undefined}>
            <NativeSelect id="dir-tls" value={c.tls} onChange={(e) => set({ tls: e.target.value as Config["tls"] })}>
              <option value="ldaps">LDAPS (636)</option>
              <option value="starttls">StartTLS (389)</option>
              <option value="none">{t("dir.tls.none")}</option>
            </NativeSelect>
          </Field>
          <details className="text-sm">
            <summary className="cursor-pointer font-medium">{t("dir.more")}</summary>
            <div className="mt-3 grid gap-3">
              <Field label={t("dir.base")} htmlFor="dir-base" help={t("dir.base.help")}>
                <Input id="dir-base" value={c.base_dn} placeholder="DC=corp,DC=local" onChange={(e) => set({ base_dn: e.target.value })} />
              </Field>
              <Field label={t("dir.ca")} htmlFor="dir-ca" help={t("dir.ca.help")}>
                <Textarea id="dir-ca" rows={4} className="mono" value={c.ca} placeholder="-----BEGIN CERTIFICATE-----" onChange={(e) => set({ ca: e.target.value })} />
              </Field>
              {c.tls !== "none" && (
                <label className="flex items-center gap-2">
                  <Switch checked={c.skip_verify} onCheckedChange={(v) => set({ skip_verify: v })} />
                  {t("dir.skip")}
                </label>
              )}
              {c.tls !== "none" && c.skip_verify && <p className="m-0 text-xs text-danger-text">{t("dir.skip.warn")}</p>}
            </div>
          </details>
        </Panel>
        <Panel title={t("dir.dns")} description={t("dir.dns.desc")} testId="dir-dns" bodyClassName="grid content-start gap-3 p-4">
          <label className="flex items-center gap-2 text-sm font-medium">
            <Switch checked={c.dns_enabled} onCheckedChange={(v) => set({ dns_enabled: v })} />
            {t("dir.dns.on")}
          </label>
          <Field label={t("dir.dnsServers")} htmlFor="dir-dns-servers" help={t("dir.dnsServers.help")}>
            <Input id="dir-dns-servers" value={dns} placeholder="10.0.0.2, 10.0.0.3" onChange={(e) => setDns(e.target.value)} />
          </Field>
          <Field label={t("dir.hours")} htmlFor="dir-hours">
            <NativeSelect id="dir-hours" value={c.hours} onChange={(e) => set({ hours: Number(e.target.value) })}>
              {[...new Set([1, 6, 12, 24, c.hours])].sort((a, b) => a - b).map((h) => <option key={h} value={h}>{t("bans.hours", { n: formatInt(h) })}</option>)}
            </NativeSelect>
          </Field>
        </Panel>
      </div>
      {err && <FormError>{translateServerMessage(err.message, lang)}</FormError>}
      {test.data && (
        <ul aria-label={t("dir.result")} data-testid="dir-steps" className="m-0 grid list-none gap-1 rounded-control border border-border p-3 text-sm">
          {test.data.data.map((s) => (
            <li key={s.name} className="flex items-start gap-2">
              {s.ok ? <CircleCheck size={16} aria-hidden="true" className="mt-0.5 shrink-0 text-success" /> : <CircleX size={16} aria-hidden="true" className="mt-0.5 shrink-0 text-danger" />}
              <span className="min-w-0">
                <span className="sr-only">{t(s.ok ? "dir.ok" : "dir.fail")} </span>
                {t(`dir.step.${s.name}` as TKey)}
                <span className="block break-words text-xs text-muted">{s.detail}</span>
              </span>
            </li>
          ))}
        </ul>
      )}
      <div className="flex gap-2">
        <Button type="submit" disabled={save.isPending}>{t("common.save")}</Button>
        <Button type="button" variant="outline" disabled={test.isPending || off} onClick={() => test.mutate()}>{t(test.isPending ? "dir.testing" : "dir.test")}</Button>
      </div>
    </form>
  );
}

export function DirectoryTab() {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: KEY,
    queryFn: () => apiGet<Envelope<View>>("/api/directory"),
    refetchInterval: (x) => (x.state.data?.data.status.running ? 2000 : 30_000),
    retry: false,
  });
  const sync = useMutation({
    mutationFn: () => apiPost("/api/directory/sync"),
    onError: (e) => toast.error(translateServerMessage(e.message, lang)),
    onSettled: () => qc.invalidateQueries({ queryKey: KEY }),
  });
  const d = q.data?.data;
  const s = d?.status;
  return (
    <div className="grid gap-4">
      <Panel title={t("dir.status")} testId="dir-status" isLoading={q.isLoading} error={d ? null : q.error} onRetry={() => void q.refetch()} bodyClassName="flex flex-wrap items-center justify-between gap-3 p-4 text-sm">
        {d && s && (
          <>
            <div>
              <p className="m-0">{s.last_sync ? t("dir.counts", { u: formatInt(s.users), h: formatInt(s.hosts), at: formatDateTime(s.last_sync) }) : t("dir.never")}</p>
              {s.error && <p role="alert" className="m-0 mt-1 break-words text-danger-text">{translateServerMessage(s.error, lang)}</p>}
            </div>
            <Button variant="outline" size="sm" disabled={s.running || sync.isPending || !(d.config.enabled || d.config.dns_enabled)} onClick={() => sync.mutate()}>
              <RefreshCw size={14} aria-hidden="true" />
              {t(s.running ? "dir.syncing" : "dir.sync")}
            </Button>
          </>
        )}
      </Panel>
      {d && <DirectoryForm config={d.config} />}
      <Panel title={t("dir.fsso")} testId="dir-fsso" bodyClassName="p-4 text-sm">
        <p className="m-0">{t("dir.fsso.body")}</p>
      </Panel>
    </div>
  );
}
