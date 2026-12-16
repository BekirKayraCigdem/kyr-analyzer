import { useState } from "react";
import { Archive, Download, HardDriveDownload, RefreshCw } from "lucide-react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiGet, apiPost } from "../../api/client";
import type { BackupRow } from "../../api/types";
import { Panel } from "../../components/Panel";
import { Button } from "../../components/ui/button";
import { FormError } from "../../components/ui/field";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatBytes, formatDateTime } from "../../lib/format";

export function BackupsTab() {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [msg, setMsg] = useState("");
  const [error, setError] = useState("");
  const list = useQuery({
    queryKey: ["backups"],
    queryFn: () => apiGet<{ data: BackupRow[] | null }>("/api/backups"),
    retry: false,
  });
  async function create() {
    setMsg("");
    setError("");
    try {
      await apiPost("/api/backups");
      setMsg(t("backup.started"));
      void qc.invalidateQueries({ queryKey: ["backups"] });
    } catch (e) {
      setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("backup.failed"));
    }
  }
  const rows = list.data?.data ?? [];
  return (
    <div className="backups grid gap-3">
      <Panel
        title={t("nav.sub.backups")}
        testId="backups"
        bodyClassName="p-0 pt-3"
        isLoading={list.isLoading}
        error={list.error}
        onRetry={() => void list.refetch()}
        empty={!!list.data && rows.length === 0}
        emptyText={t("common.noData")}
        aside={
          <div className="flex gap-2">
            <Button variant="outline" size="sm" onClick={() => void list.refetch()}>
              <RefreshCw size={14} aria-hidden="true" />
              {t("common.refresh")}
            </Button>
            <Button size="sm" onClick={() => void create()}>
              <HardDriveDownload size={14} aria-hidden="true" />
              {t("backup.now")}
            </Button>
          </div>
        }
      >
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t("common.name")}</TableHead>
              <TableHead className="text-right">{t("backup.size")}</TableHead>
              <TableHead>{t("backup.date")}</TableHead>
              <TableHead>{t("common.download")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((b) => (
              <TableRow key={b.name}>
                <TableCell className="mono">{b.name}</TableCell>
                <TableCell className="num text-right">{formatBytes(b.size)}</TableCell>
                <TableCell className="num">{formatDateTime(Date.parse(b.created))}</TableCell>
                <TableCell>
                  <a href={`/api/backups/${encodeURIComponent(b.name)}`} download className="inline-flex items-center gap-1.5">
                    <Download size={14} aria-hidden="true" />
                    {t("common.download")}
                  </a>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </Panel>
      {msg && (
        <p role="status" className="m-0 text-sm text-success-text">
          {msg}
        </p>
      )}
      {error && <FormError>{error}</FormError>}
      <p className="m-0 flex items-center gap-2 text-sm text-muted">
        <Archive size={14} aria-hidden="true" />
        {t("backup.restoreNote")}
      </p>
    </div>
  );
}
