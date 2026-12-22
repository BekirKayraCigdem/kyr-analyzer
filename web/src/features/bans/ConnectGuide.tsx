import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { KeyRound } from "lucide-react";
import { apiPost } from "../../api/client";
import type { Envelope } from "../../api/types";
import { ConfirmDialog } from "../../components/ConfirmDialog";
import { CopyBlock } from "../../components/CopyBlock";
import { Panel } from "../../components/Panel";
import { Button } from "../../components/ui/button";
import { toast } from "../../components/ui/toaster";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatDateTime } from "../../lib/format";
import { BANS_KEY, connectorCli, LOCALIN_CLI, POLICY_CLI, type BanState, type FeedName } from "./bans";

// Bağlama adımları: parola, bağlayıcı, politika. Komutları yönetici FortiGate'te kendisi çalıştırır.
export function ConnectGuide({ feed }: { feed: BanState["feed"] }) {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [password, setPassword] = useState("");
  const [asking, setAsking] = useState(false);
  const make = useMutation({
    mutationFn: () => apiPost<Envelope<{ password: string }>>("/api/ban-settings/token"),
    onSuccess: (r) => {
      setPassword(r.data.password);
      void qc.invalidateQueries({ queryKey: BANS_KEY });
    },
    onError: (e) => toast.error(translateServerMessage(e.message, lang)),
  });
  const origin = window.location.origin;
  const https = origin.startsWith("https:");
  return (
    <div className="grid gap-4">
      <Panel title={t("con.1")} description={t("con.1.desc")} testId="con-password" bodyClassName="grid gap-3 p-4">
        <div>
          <Button size="sm" variant={feed.ready ? "outline" : "default"} disabled={make.isPending} onClick={() => (feed.ready ? setAsking(true) : make.mutate())}>
            <KeyRound size={14} aria-hidden="true" />
            {t(feed.ready ? "con.renew" : "con.create")}
          </Button>
        </div>
        {password && (
          <>
            <p role="status" className="m-0 text-sm">{t("con.once")}</p>
            <CopyBlock text={password} label={t("con.password")} />
          </>
        )}
      </Panel>
      <Panel title={t("con.2")} description={t("con.2.desc")} testId="con-feed" bodyClassName="grid gap-3 p-4">
        {!https && <p className="m-0 rounded-control border border-border bg-surface-2 px-3 py-2 text-sm">{t("con.http")}</p>}
        <CopyBlock text={connectorCli(origin, feed.user, password)} label={t("con.2")} />
        <p className="m-0 text-xs text-muted">{t("con.gui")}</p>
      </Panel>
      <Panel title={t("con.3")} description={t("con.3.desc")} testId="con-policy" bodyClassName="grid gap-3 p-4">
        <CopyBlock text={POLICY_CLI} label={t("con.3")} />
        <p className="m-0 text-sm">{t("con.localin")}</p>
        <CopyBlock text={LOCALIN_CLI} label="local-in-policy" />
      </Panel>
      <Panel title={t("con.4")} description={t("con.4.desc")} testId="con-status" bodyClassName="p-4">
        <dl className="m-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
          {(["public", "local", "domains"] as FeedName[]).map((f) => {
            const p = feed.pulls[f];
            return (
              <div key={f} className="contents">
                <dt className="mono text-muted">{f}.txt</dt>
                <dd className="num m-0">{p ? t("con.pulled", { at: formatDateTime(p.at), ip: p.ip }) : t("con.notYet")}</dd>
              </div>
            );
          })}
        </dl>
      </Panel>
      {asking && (
        <ConfirmDialog
          title={t("con.renewTitle")}
          message={t("con.renewMsg")}
          confirmLabel={t("con.renew")}
          onClose={() => setAsking(false)}
          onConfirm={() => {
            setAsking(false);
            make.mutate();
          }}
        />
      )}
    </div>
  );
}
