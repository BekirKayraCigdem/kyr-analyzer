import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ListFilter, Trash2 } from "lucide-react";
import { apiDelete, apiGet, apiPost } from "../../api/client";
import type { Envelope } from "../../api/types";
import { ConfirmDialog } from "../../components/ConfirmDialog";
import { Panel } from "../../components/Panel";
import { Button } from "../../components/ui/button";
import { Field, FormError } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { EmptyState } from "../../components/ui/states";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { Textarea } from "../../components/ui/textarea";
import { toast } from "../../components/ui/toaster";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatDateTime, formatInt } from "../../lib/format";
import { KINDS, kindTitle, subject } from "./anomaly";

export type ListType = "watch" | "exception";
type Entry = { id: string; type: ListType | "no_suggest"; kind: string; devid: string; value: string; note: string; created_by: string; created_at: number };
export const LIST_KEY = ["security-list"];

// Sunucu gövdeyi 4 KB ile sınırlar; uzun yapıştırmalar parçalanır.
export function chunks(values: string[], max = 2500): string[][] {
  const out: string[][] = [];
  let size = 0;
  for (const v of values) {
    if (out.length === 0 || size + v.length + 3 > max) {
      out.push([]);
      size = 0;
    }
    out[out.length - 1].push(v);
    size += v.length + 3;
  }
  return out;
}

function ListPanel({ type, rows, q, isAdmin }: { type: ListType; rows: Entry[]; q: { isLoading: boolean; error: Error | null; refetch: () => unknown }; isAdmin: boolean }) {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [text, setText] = useState("");
  const [kind, setKind] = useState("");
  const [note, setNote] = useState("");
  const [removing, setRemoving] = useState<Entry | null>(null);
  const refresh = () => Promise.all([LIST_KEY, ["anomaly-suggestions"]].map((queryKey) => qc.invalidateQueries({ queryKey })));
  const label = (e: Entry) => (e.value ? subject(e.kind, e.value) : t("lists.anyValue"));
  const add = useMutation({
    mutationFn: async () => {
      const values = text.split(/[\s,;]+/).filter(Boolean);
      let added = 0;
      for (const part of values.length ? chunks(values) : [[]]) {
        const r = await apiPost<Envelope<{ added: number }>>("/api/security/list", { type, kind: type === "exception" ? kind : "", values: part, note: note.trim() });
        added += r.data.added;
      }
      return added;
    },
    onSuccess: (n) => {
      setText("");
      setNote("");
      toast.success(t("lists.added", { n: formatInt(n) }));
    },
    onSettled: refresh,
  });
  const remove = useMutation({
    mutationFn: (e: Entry) => apiDelete(`/api/security/list/${encodeURIComponent(e.id)}`),
    onSuccess: () => toast.success(t("lists.removed")),
    onError: (e) => toast.error(translateServerMessage(e.message, lang)),
    onSettled: refresh,
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    add.mutate();
  };
  const ready = text.trim() !== "" || (type === "exception" && kind !== "");
  return (
    <Panel title={t(`lists.${type}`)} description={t(`lists.${type}.desc`)} testId={`list-${type}`} isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} bodyClassName="grid content-start gap-4 p-4">
      {isAdmin && (
        <form onSubmit={submit} className="grid gap-3">
          {type === "exception" && (
            <Field label={t("lists.kind")} htmlFor="exc-kind">
              <NativeSelect id="exc-kind" value={kind} onChange={(e) => setKind(e.target.value)}>
                <option value="">{t("lists.anyKind")}</option>
                {KINDS.map((k) => <option key={k} value={k}>{kindTitle(k, t)}</option>)}
              </NativeSelect>
            </Field>
          )}
          <Field label={t(`lists.${type}.values`)} htmlFor={`${type}-values`} help={t(`lists.${type}.help`)}>
            <Textarea id={`${type}-values`} rows={3} className="mono" value={text} onChange={(e) => setText(e.target.value)} placeholder={type === "watch" ? "203.0.113.7\n198.51.100.0/24\nexample.com" : "10.0.0.5"} />
          </Field>
          <Field label={t("anom.note")} htmlFor={`${type}-note`}>
            <Input id={`${type}-note`} maxLength={200} value={note} onChange={(e) => setNote(e.target.value)} />
          </Field>
          {add.error && <FormError>{translateServerMessage(add.error.message, lang)}</FormError>}
          <div><Button type="submit" size="sm" disabled={!ready || add.isPending}>{t(`lists.${type}.add`)}</Button></div>
        </form>
      )}
      {rows.length === 0 ? (
        <EmptyState icon={<ListFilter size={22} />} title={t(`lists.${type}.empty`)} />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t("lists.value")}</TableHead>
              <TableHead>{t("lists.added.col")}</TableHead>
              {isAdmin && <TableHead><span className="sr-only">{t("common.delete")}</span></TableHead>}
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((e) => (
              <TableRow key={e.id}>
                <TableCell>
                  <div className="mono break-all text-sm">{label(e)}</div>
                  {type === "exception" && <div className="text-xs text-muted">{[e.type === "no_suggest" ? t("lists.noSuggest") : e.kind ? kindTitle(e.kind, t) : t("lists.anyKind"), e.devid].filter(Boolean).join(" · ")}</div>}
                  {e.note && <div className="text-xs text-muted">{e.note}</div>}
                </TableCell>
                <TableCell className="whitespace-nowrap text-xs text-muted">
                  {e.created_by}
                  <div className="num">{formatDateTime(e.created_at)}</div>
                </TableCell>
                {isAdmin && (
                  <TableCell className="text-right">
                    <Button variant="ghost" size="sm" aria-label={t("lists.removeOf", { v: label(e) })} onClick={() => setRemoving(e)}>
                      <Trash2 size={14} aria-hidden="true" />
                    </Button>
                  </TableCell>
                )}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {removing && (
        <ConfirmDialog
          title={t("lists.removeTitle")}
          message={t(removing.type === "no_suggest" ? "lists.noSuggest.removeMsg" : `lists.${type}.removeMsg`, { v: label(removing) })}
          confirmLabel={t("common.delete")}
          onClose={() => setRemoving(null)}
          onConfirm={() => {
            remove.mutate(removing);
            setRemoving(null);
          }}
        />
      )}
    </Panel>
  );
}

export function SecurityLists({ isAdmin }: { isAdmin: boolean }) {
  const q = useQuery({ queryKey: LIST_KEY, queryFn: () => apiGet<Envelope<Entry[]>>("/api/security/list"), retry: false });
  const rows = q.data?.data ?? [];
  return (
    <div className="grid items-start gap-4 lg:grid-cols-2">
      {(["watch", "exception"] as const).map((type) => <ListPanel key={type} type={type} rows={rows.filter((r) => r.type === type || (type === "exception" && r.type === "no_suggest"))} q={q} isAdmin={isAdmin} />)}
    </div>
  );
}
