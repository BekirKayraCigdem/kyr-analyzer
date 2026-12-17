import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router";
import { ShieldCheck } from "lucide-react";
import { toast } from "../../components/ui/toaster";
import { ApiError, apiDelete, apiGet, apiPost } from "../../api/client";
import type { SessionRow } from "../../api/types";
import { useMe } from "../../app/useMe";
import { ConfirmDialog } from "../../components/ConfirmDialog";
import { Panel } from "../../components/Panel";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { FormError } from "../../components/ui/field";
import { PageHeader } from "../../components/ui/page-header";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { SessionsTable } from "./SessionsTable";
import { EnableDialog, PasswordCodeDialog, RecoveryCodesDialog, type TotpSetup } from "./TotpDialogs";

type Dlg = { kind: "enable"; setup: TotpSetup } | { kind: "disable" } | { kind: "recovery" } | { kind: "codes"; codes: string[] } | null;

function TwoFactorPanel() {
  const { t, lang } = useT();
  const { me, isLoading } = useMe();
  const [dlg, setDlg] = useState<Dlg>(null);
  const [error, setError] = useState("");
  const on = me?.totp_enabled === true;
  const setup = useMutation({
    mutationFn: () => apiPost<{ data: TotpSetup }>("/api/auth/totp/setup"),
    onSuccess: (r) => setDlg({ kind: "enable", setup: r.data }),
    onError: (e) => setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("sec.setupFailed")),
  });
  return (
    <Panel title={t("sec.tfa")} testId="tfa" isLoading={isLoading} empty={!me} aside={me && <Badge variant={on ? "success" : "neutral"}>{on ? t("sec.tfaOn") : t("sec.tfaOff")}</Badge>}>
      <div className="grid gap-3">
        <p className="m-0 text-sm text-muted">{t("sec.tfaHelp")}</p>
        {error && <FormError>{error}</FormError>}
        <div className="flex flex-wrap gap-2">
          {on ? (
            <>
              <Button variant="outline" onClick={() => setDlg({ kind: "recovery" })}>
                {t("sec.regenerate")}
              </Button>
              <Button variant="destructive" onClick={() => setDlg({ kind: "disable" })}>
                {t("sec.disable")}
              </Button>
            </>
          ) : (
            <Button
              disabled={setup.isPending}
              onClick={() => {
                setError("");
                setup.mutate();
              }}
            >
              {t("sec.enable")}
            </Button>
          )}
        </div>
      </div>
      {dlg?.kind === "enable" && <EnableDialog setup={dlg.setup} onClose={() => setDlg(null)} onCodes={(codes) => setDlg({ kind: "codes", codes })} />}
      {dlg && (dlg.kind === "disable" || dlg.kind === "recovery") && (
        <PasswordCodeDialog mode={dlg.kind} onClose={() => setDlg(null)} onDone={() => setDlg(null)} onCodes={(codes) => setDlg({ kind: "codes", codes })} />
      )}
      {dlg?.kind === "codes" && <RecoveryCodesDialog codes={dlg.codes} onClose={() => setDlg(null)} />}
    </Panel>
  );
}

function SessionsPanel() {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [error, setError] = useState("");
  const [confirming, setConfirming] = useState<SessionRow | null>(null);
  const q = useQuery({ queryKey: ["sessions"], queryFn: () => apiGet<{ data: SessionRow[] }>("/api/auth/sessions"), retry: false });
  const rows = q.data?.data ?? [];
  const fail = (e: unknown) => setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("sec.failed"));
  const revoke = useMutation({
    mutationFn: (s: SessionRow) => apiDelete(`/api/auth/sessions/${encodeURIComponent(s.id)}`),
    onSuccess: async (_r, s) => {
      if (s.current) {
        // Kendi oturumu kapatıldı: çerez silindi, giriş ekranına dön.
        qc.clear();
        navigate("/login", { replace: true });
        return;
      }
      toast.success(t("sec.revoked"));
      await qc.invalidateQueries({ queryKey: ["sessions"] });
    },
    onError: fail,
  });
  const others = useMutation({
    mutationFn: () => apiPost("/api/auth/sessions/revoke-others"),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["sessions"] }),
    onError: fail,
  });
  const hasOthers = rows.some((s) => !s.current);
  return (
    <Panel
      title={t("sec.sessions")}
      testId="sessions"
      bodyClassName="p-0 pt-3"
      isLoading={q.isLoading}
      error={q.error}
      onRetry={() => void q.refetch()}
      empty={!!q.data && rows.length === 0}
      emptyText={t("sec.noSessions")}
      aside={
        <Button
          variant="outline"
          size="sm"
          disabled={!hasOthers || others.isPending}
          onClick={() => {
            setError("");
            others.mutate();
          }}
        >
          {t("sec.signOutOthers")}
        </Button>
      }
    >
      {error && (
        <div className="px-4 pb-3">
          <FormError>{error}</FormError>
        </div>
      )}
      <SessionsTable
        rows={rows}
        disabled={revoke.isPending}
        onRevoke={(s) => {
          setError("");
          if (s.current) setConfirming(s);
          else revoke.mutate(s);
        }}
      />
      {confirming && (
        <ConfirmDialog
          title={t("sec.revokeCurrentTitle")}
          message={t("sec.revokeCurrentConfirm")}
          confirmLabel={t("sec.revoke")}
          onClose={() => setConfirming(null)}
          onConfirm={() => {
            const s = confirming;
            setConfirming(null);
            revoke.mutate(s);
          }}
        />
      )}
    </Panel>
  );
}

export function SecurityPage() {
  const { t } = useT();
  return (
    <section className="page security grid gap-4">
      <PageHeader icon={ShieldCheck} title={t("sec.title")} summary={t("sec.summary")} />
      <TwoFactorPanel />
      <SessionsPanel />
    </section>
  );
}
