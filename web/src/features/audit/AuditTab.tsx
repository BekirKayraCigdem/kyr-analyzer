import { useDeferredValue, useState } from "react";
import { Download, History } from "lucide-react";
import { keepPreviousData, useInfiniteQuery } from "@tanstack/react-query";
import { ApiError } from "../../api/client";
import { Panel } from "../../components/Panel";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { FormError } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { EmptyState } from "../../components/ui/states";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { downloadText, toCsv } from "../../lib/csv";
import { formatDateTime, formatInt } from "../../lib/format";
import { actionText, CATEGORIES, changeText, collectAudit, csvRow, DAYS, EXPORT_LIMIT, fetchAudit, who, type AuditFilter, type AuditRow } from "./audit";

const VARIANT = { ok: "success", denied: "warning", failed: "danger" } as const;
const SHOWN = 3;

function Changes({ row }: { row: AuditRow }) {
  const { t } = useT();
  const [all, setAll] = useState(false);
  const list = all ? row.changes : row.changes.slice(0, SHOWN);
  return (
    <>
      <ul className="m-0 grid list-none gap-0.5 p-0 text-xs text-muted">
        {list.map((c) => <li key={c.key} className="break-words">{changeText(c, t)}</li>)}
      </ul>
      {row.changes.length > SHOWN && (
        <Button variant="ghost" size="sm" className="-ml-2 h-6 px-2 text-xs" aria-expanded={all} onClick={() => setAll(!all)}>
          {all ? t("audit.less") : t("audit.moreFields", { n: row.changes.length - SHOWN })}
        </Button>
      )}
    </>
  );
}

// Panelde yapılan işlemler; yalnız yönetici görür. Kayıtlar arayüzden silinemez.
export function AuditTab() {
  const { t, lang } = useT();
  const [f, setF] = useState<AuditFilter>({ days: 30, user: "", category: "", result: "", q: "" });
  const [exporting, setExporting] = useState(false);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const set = (p: Partial<AuditFilter>) => setF((x) => ({ ...x, ...p }));
  const q = useDeferredValue(f.q);
  const filter = { ...f, q };
  const list = useInfiniteQuery({
    queryKey: ["audit", filter],
    queryFn: ({ pageParam }) => fetchAudit(filter, pageParam, 100),
    initialPageParam: "",
    getNextPageParam: (p) => p.next || undefined,
    placeholderData: keepPreviousData,
    retry: false,
  });
  const pages = list.data?.pages ?? [];
  const rows = pages.flatMap((p) => p.rows);
  const names = pages[0]?.users ?? [];
  const users = f.user && !names.includes(f.user) ? [f.user, ...names] : names;
  const filtered = !!(f.user || f.category || f.result || f.q.trim());
  const exportCsv = async () => {
    setExporting(true);
    setError("");
    setNotice("");
    try {
      const r = await collectAudit(f);
      const out = r.rows.map((x) => csvRow(x, t));
      if (out.length > 0) downloadText(`kyr-${t("audit.file")}.csv`, toCsv(Object.keys(out[0]), out));
      if (r.more) setNotice(t("audit.exportCut", { n: formatInt(EXPORT_LIMIT) }));
    } catch (e) {
      setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("common.opFailed"));
    } finally {
      setExporting(false);
    }
  };
  return (
    <Panel
      title={t("nav.sub.audit")}
      description={t("audit.desc")}
      testId="audit"
      bodyClassName="p-0 pt-3"
      isLoading={list.isLoading}
      error={list.data ? null : list.error}
      onRetry={() => void list.refetch()}
      aside={
        <Button variant="outline" size="sm" disabled={exporting || rows.length === 0} onClick={() => void exportCsv()}>
          <Download size={14} aria-hidden="true" />
          {t(exporting ? "audit.exporting" : "audit.export")}
        </Button>
      }
    >
      <div className="grid gap-2 px-4 pb-3 sm:grid-cols-2 lg:grid-cols-5">
        <Input type="search" aria-label={t("audit.search")} placeholder={t("audit.search")} maxLength={200} value={f.q} onChange={(e) => set({ q: e.target.value })} />
        <NativeSelect aria-label={t("audit.period")} value={f.days} onChange={(e) => set({ days: Number(e.target.value) })}>
          {DAYS.map((d) => <option key={d} value={d}>{t(`audit.d.${d}`)}</option>)}
        </NativeSelect>
        <NativeSelect aria-label={t("audit.col.user")} value={f.user} onChange={(e) => set({ user: e.target.value })}>
          <option value="">{t("audit.allUsers")}</option>
          {users.map((u) => <option key={u} value={u}>{u}</option>)}
        </NativeSelect>
        <NativeSelect aria-label={t("audit.col.action")} value={f.category} onChange={(e) => set({ category: e.target.value })}>
          <option value="">{t("audit.allActions")}</option>
          {CATEGORIES.map((c) => <option key={c} value={c}>{t(`audit.c.${c}`)}</option>)}
        </NativeSelect>
        <NativeSelect aria-label={t("audit.col.result")} value={f.result} onChange={(e) => set({ result: e.target.value })}>
          <option value="">{t("audit.allResults")}</option>
          {(["ok", "denied", "failed"] as const).map((r) => <option key={r} value={r}>{t(`audit.r.${r}`)}</option>)}
        </NativeSelect>
      </div>
      {(error || (list.data && list.error)) && (
        <div className="px-4 pb-3">
          <FormError>{error || translateServerMessage(list.error?.message ?? "", lang)}</FormError>
        </div>
      )}
      {notice && <p role="status" className="m-0 px-4 pb-3 text-sm text-muted">{notice}</p>}
      {rows.length === 0 ? (
        <EmptyState icon={<History size={24} />} title={t(filtered ? "audit.noMatch" : "audit.empty.title")} body={filtered ? undefined : t("audit.empty.body")} />
      ) : (
        <div className="overflow-x-auto">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("audit.col.time")}</TableHead>
                <TableHead>{t("audit.col.user")}</TableHead>
                <TableHead>{t("audit.col.action")}</TableHead>
                <TableHead>{t("audit.col.changes")}</TableHead>
                <TableHead>{t("audit.col.result")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((r) => (
                <TableRow key={r.id} data-testid="audit-row">
                  <TableCell className="num whitespace-nowrap align-top text-sm">{formatDateTime(r.at)}</TableCell>
                  <TableCell className="align-top">
                    <div className={r.user ? "text-sm font-medium" : "text-sm text-muted"}>{who(r, t)}</div>
                    {r.ip && <div className="num text-xs text-muted">{r.ip}</div>}
                  </TableCell>
                  <TableCell className="min-w-44 align-top">
                    <div className="text-sm">{actionText(r.action, t)}</div>
                    {r.target && <div className="max-w-80 break-words text-xs text-muted">{r.target}</div>}
                  </TableCell>
                  <TableCell className="min-w-56 max-w-md align-top"><Changes row={r} /></TableCell>
                  <TableCell className="align-top"><Badge variant={VARIANT[r.result]}>{t(`audit.r.${r.result}`)}</Badge></TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          {list.hasNextPage && (
            <div className="flex justify-center p-3">
              <Button variant="outline" size="sm" disabled={list.isFetchingNextPage} onClick={() => void list.fetchNextPage()}>
                {t(list.isFetchingNextPage ? "common.loading" : "audit.more")}
              </Button>
            </div>
          )}
        </div>
      )}
    </Panel>
  );
}
