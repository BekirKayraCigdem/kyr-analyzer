import { useState } from "react";
import { useNavigate } from "react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiDelete, apiGet } from "../../api/client";
import type { AdminSessionRow, SessionRow } from "../../api/types";
import { ConfirmDialog } from "../../components/ConfirmDialog";
import { Panel } from "../../components/Panel";
import { FormError } from "../../components/ui/field";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { SessionsTable } from "../account/SessionsTable";

// Yönetici: tüm kullanıcıların etkin oturumları.
export function AdminSessions() {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [error, setError] = useState("");
  const [confirming, setConfirming] = useState<SessionRow | null>(null);
  const q = useQuery({ queryKey: ["admin-sessions"], queryFn: () => apiGet<{ data: AdminSessionRow[] }>("/api/sessions"), retry: false });
  const rows = q.data?.data ?? [];
  const revoke = useMutation({
    mutationFn: (s: SessionRow) => apiDelete(`/api/sessions/${encodeURIComponent(s.id)}`),
    onSuccess: async (_r, s) => {
      if (s.current) {
        // Kendi oturumu kapatıldı: çerez silindi, giriş ekranına dön.
        qc.clear();
        navigate("/login", { replace: true });
        return;
      }
      await qc.invalidateQueries({ queryKey: ["admin-sessions"] });
    },
    onError: (e) => setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("sec.failed")),
  });
  return (
    <Panel
      title={t("sec.adminSessions")}
      testId="admin-sessions"
      bodyClassName="p-0 pt-3"
      isLoading={q.isLoading}
      error={q.error}
      onRetry={() => void q.refetch()}
      empty={!!q.data && rows.length === 0}
      emptyText={t("sec.noSessions")}
    >
      {error && (
        <div className="px-4 pb-3">
          <FormError>{error}</FormError>
        </div>
      )}
      <SessionsTable
        rows={rows}
        showUser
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
