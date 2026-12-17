import { useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  createColumnHelper,
  createSortedRowModel,
  rowSortingFeature,
  sortFn_basic,
  sortFn_text,
  tableFeatures,
  useTable,
} from "@tanstack/react-table";
import { ArrowDown, ArrowUp, ChevronsUpDown, Copy, MoreHorizontal, UserPlus } from "lucide-react";
import { ApiError, apiDelete, apiGet, apiPatch, apiPost } from "../../api/client";
import type { Role, UserRow } from "../../api/types";
import { useMe } from "../../app/useMe";
import { Panel } from "../../components/Panel";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { ConfirmDialog } from "../../components/ConfirmDialog";
import { Dialog, DialogContent, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "../../components/ui/dropdown-menu";
import { Field, FormError } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { cn } from "../../lib/cn";
import { formatDateTime, formatInt } from "../../lib/format";
import { TableFooter, TH_CLASS } from "../../components/ui/data-table";

type Secret = { password?: string };

function PasswordDialog({ password, onClose }: { password: string; onClose: () => void }) {
  const { t } = useT();
  const [copied, setCopied] = useState(false);
  async function copy() {
    try {
      await navigator.clipboard.writeText(password);
      setCopied(true);
    } catch {
      /* pano erişimi yok: parola ekranda seçilip kopyalanır */
    }
  }
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent aria-describedby={undefined}>
        <DialogTitle>{t("users.newPassword")}</DialogTitle>
        <p className="m-0 rounded-control border border-border bg-surface-2 px-3 py-2">
          <code className="secret mono select-all break-all text-base">{password}</code>
        </p>
        <DialogFooter className="items-center">
          {copied && (
            <span role="status" className="mr-auto text-sm text-success-text">
              {t("users.copied")}
            </span>
          )}
          <Button variant="outline" onClick={() => void copy()}>
            <Copy size={14} aria-hidden="true" />
            {t("users.copy")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function AddDialog({ onDone, onClose }: { onDone: (password?: string) => void; onClose: () => void }) {
  const { t, lang } = useT();
  const [username, setUsername] = useState("");
  const [role, setRole] = useState<Role>("izleyici");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const add = useMutation({
    mutationFn: () => {
      const body: Record<string, string> = { username: username.trim(), role };
      if (password) body.password = password;
      return apiPost<{ data: Secret }>("/api/users", body);
    },
    onSuccess: (r) => onDone(r?.data?.password),
    onError: (e) => setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("users.addFailed")),
  });
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent aria-describedby={undefined}>
        <DialogTitle>{t("users.add")}</DialogTitle>
        <form
          className="grid gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            setError("");
            add.mutate();
          }}
        >
          <Field label={t("login.username")} htmlFor="user-add-name">
            <Input id="user-add-name" value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="off" />
          </Field>
          <Field label={t("users.role")} htmlFor="user-add-role">
            <NativeSelect id="user-add-role" value={role} onChange={(e) => setRole(e.target.value as Role)}>
              <option value="izleyici">{t("role.izleyici")}</option>
              <option value="yonetici">{t("role.yonetici")}</option>
            </NativeSelect>
          </Field>
          <Field label={t("users.password")} htmlFor="user-add-pass">
            <Input id="user-add-pass" type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" />
          </Field>
          {error && <FormError>{error}</FormError>}
          <DialogFooter>
            <Button variant="outline" onClick={onClose}>
              {t("common.dismiss")}
            </Button>
            <Button type="submit" disabled={add.isPending}>
              {t("common.add")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function DeleteDialog({
  user,
  onConfirm,
  onClose,
  returnFocus,
}: {
  user: UserRow;
  onConfirm: () => void;
  onClose: () => void;
  returnFocus: () => HTMLElement | null;
}) {
  const { t } = useT();
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent
        aria-describedby={undefined}
        // Menü öğesi kapanınca kaybolur: odak, satırın "…" düğmesine (silindiyse "Kullanıcı ekle"ye) döner.
        onCloseAutoFocus={(e) => {
          const el = returnFocus();
          if (el) {
            e.preventDefault();
            el.focus();
          }
        }}
      >
        <DialogTitle>{t("users.deleteTitle")}</DialogTitle>
        <p className="m-0 text-sm">{t("users.confirmDelete", { name: user.username })}</p>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t("common.dismiss")}
          </Button>
          <Button variant="destructive" onClick={onConfirm}>
            {t("users.deleteAction")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

const features = tableFeatures({
  rowSortingFeature,
  sortedRowModel: createSortedRowModel(),
  sortFns: { text: sortFn_text, basic: sortFn_basic },
});
const helper = createColumnHelper<typeof features, UserRow>();
const columns = helper.columns([
  helper.accessor("username", { id: "username", sortFn: "text" }),
  helper.accessor("role", { id: "role", sortFn: "text" }),
  helper.accessor((u) => (u.disabled ? 1 : 0), { id: "status", sortFn: "basic" }),
  helper.accessor((u) => (u.totp_enabled ? 1 : 0), { id: "tfa", sortFn: "basic" }),
  helper.accessor((u) => u.last_login || 0, { id: "last_login", sortFn: "basic", sortDescFirst: true }),
]);

export function UsersPage() {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const { me } = useMe();
  const [error, setError] = useState("");
  // Hata iletisinde "Tekrar dene": son denenen işlem yeniden çalıştırılır.
  const lastAction = useRef<(() => Promise<unknown>) | null>(null);
  const triggers = useRef(new Map<string, HTMLElement>());
  const addBtn = useRef<HTMLButtonElement>(null);
  const [adding, setAdding] = useState(false);
  const [secret, setSecret] = useState<string | null>(null);
  const [deleting, setDeleting] = useState<UserRow | null>(null);
  const [resettingTotp, setResettingTotp] = useState<UserRow | null>(null);
  const users = useQuery({
    queryKey: ["users"],
    queryFn: () => apiGet<{ data: UserRow[] }>("/api/users"),
    retry: false,
  });

  async function run(fn: () => Promise<unknown>) {
    lastAction.current = fn;
    setError("");
    try {
      await fn();
      await qc.invalidateQueries({ queryKey: ["users"] });
    } catch (e) {
      setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("common.opFailed"));
    }
  }
  const enc = (u: UserRow) => `/api/users/${encodeURIComponent(u.username)}`;
  const toggleRole = (u: UserRow) => run(() => apiPatch(enc(u), { role: u.role === "yonetici" ? "izleyici" : "yonetici" }));
  const toggleDisabled = (u: UserRow) => run(() => apiPatch(enc(u), { disabled: !u.disabled }));
  const reset = (u: UserRow) =>
    run(async () => {
      const r = await apiPost<{ data: Secret }>(`${enc(u)}/reset-password`);
      if (r?.data?.password) setSecret(r.data.password);
    });

  const resetTotp = (u: UserRow) => run(() => apiPost(`${enc(u)}/reset-totp`));

  const list = useMemo(() => users.data?.data ?? [], [users.data]);
  const table = useTable({ features, columns, data: list, getRowId: (u) => u.username });
  const rows = table.getRowModel().rows;

  const sortHeader = (id: string, label: string, align?: "right", sticky?: boolean) => {
    const col = table.getColumn(id)!;
    const dir = col.getIsSorted();
    const Icon = dir === "asc" ? ArrowUp : dir === "desc" ? ArrowDown : ChevronsUpDown;
    return (
      <th
        scope="col"
        aria-sort={dir === "asc" ? "ascending" : dir === "desc" ? "descending" : "none"}
        className={cn(TH_CLASS, align === "right" ? "text-right" : "text-left", sticky && "sticky left-0 z-[1]")}
      >
        <button
          type="button"
          onClick={col.getToggleSortingHandler()}
          className="inline-flex items-center gap-1 rounded border-0 bg-transparent p-0 text-[0.6875rem] font-semibold uppercase tracking-wider text-inherit shadow-none hover:bg-transparent hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
        >
          {label}
          <Icon size={12} aria-hidden="true" className={dir ? "text-fg" : "text-muted/70"} />
        </button>
      </th>
    );
  };

  return (
    <div className="users grid gap-3">
      {error && (
        <FormError>
          <span className="flex flex-wrap items-center gap-2">
            {error}
            {lastAction.current && (
              <Button variant="outline" size="sm" onClick={() => void run(lastAction.current!)}>
                {t("common.retry")}
              </Button>
            )}
          </span>
        </FormError>
      )}
      <Panel
        title={t("nav.sub.users")}
        testId="users"
        bodyClassName="p-0 pt-3"
        isLoading={users.isLoading}
        error={users.error}
        onRetry={() => void users.refetch()}
        empty={!!users.data && list.length === 0}
        aside={
          <Button ref={addBtn} size="sm" onClick={() => setAdding(true)}>
            <UserPlus size={14} aria-hidden="true" />
            {t("users.add")}
          </Button>
        }
      >
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-sm">
            <thead>
              <tr>
                {sortHeader("username", t("users.colUser"), undefined, true)}
                {sortHeader("role", t("users.role"))}
                {sortHeader("status", t("common.status"))}
                {sortHeader("tfa", t("users.colTfa"))}
                {sortHeader("last_login", t("users.colLastLogin"))}
                <th className="h-10 w-12 border-b border-border bg-surface-2">
                  <span className="sr-only">{t("users.actions")}</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => {
                const u = row.original;
                const self = u.username === me?.username;
                return (
                  <tr key={row.id} className="border-b border-border last:border-b-0 hover:bg-accent-soft">
                    <td className="sticky left-0 z-[1] bg-surface px-3 py-3 font-medium">
                      <span className="flex items-center gap-2">
                        <span aria-hidden="true" className="grid h-6 w-6 shrink-0 place-items-center rounded-full bg-surface-2 text-xs font-semibold uppercase text-muted">
                          {u.username.slice(0, 1)}
                        </span>
                        {u.username}
                      </span>
                    </td>
                    <td className="px-3 py-2">
                      <Badge variant={u.role === "yonetici" ? "accent" : "neutral"}>{t(`role.${u.role}`)}</Badge>
                    </td>
                    <td className="px-3 py-2">
                      <Badge variant={u.disabled ? "warning" : "success"}>{u.disabled ? t("users.disabled") : t("users.active")}</Badge>
                    </td>
                    <td className="px-3 py-2">
                      <Badge variant={u.totp_enabled ? "success" : "neutral"}>{u.totp_enabled ? t("users.tfaOn") : t("users.tfaOff")}</Badge>
                    </td>
                    <td className="num px-3 py-2 text-muted">{u.last_login ? formatDateTime(u.last_login) : "—"}</td>
                    <td className="row-actions px-2 py-1 text-right">
                      <DropdownMenu>
                        <DropdownMenuTrigger asChild>
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-8 w-8"
                            aria-label={t("users.rowActions", { name: u.username })}
                            ref={(el) => {
                              if (el) triggers.current.set(u.username, el);
                              else triggers.current.delete(u.username);
                            }}
                          >
                            <MoreHorizontal size={16} aria-hidden="true" />
                          </Button>
                        </DropdownMenuTrigger>
                        <DropdownMenuContent align="end">
                          <DropdownMenuItem onSelect={() => void toggleRole(u)}>{t("users.toggleRole")}</DropdownMenuItem>
                          <DropdownMenuItem onSelect={() => void toggleDisabled(u)}>{u.disabled ? t("users.enable") : t("users.disable")}</DropdownMenuItem>
                          <DropdownMenuItem onSelect={() => void reset(u)}>{t("users.reset")}</DropdownMenuItem>
                          <DropdownMenuItem disabled={!u.totp_enabled || self} onSelect={() => setResettingTotp(u)}>
                            {t("users.resetTotp")}
                          </DropdownMenuItem>
                          <DropdownMenuSeparator />
                          <DropdownMenuItem disabled={self} className="text-danger" onSelect={() => setDeleting(u)}>
                            {t("common.delete")}
                          </DropdownMenuItem>
                        </DropdownMenuContent>
                      </DropdownMenu>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        {rows.length > 0 && <TableFooter text={t("users.count", { n: formatInt(rows.length) })} />}
      </Panel>
      {adding && (
        <AddDialog
          onClose={() => setAdding(false)}
          onDone={(pw) => {
            setAdding(false);
            if (pw) setSecret(pw);
            void qc.invalidateQueries({ queryKey: ["users"] });
          }}
        />
      )}
      {secret && <PasswordDialog password={secret} onClose={() => setSecret(null)} />}
      {resettingTotp && (
        <ConfirmDialog
          title={t("users.resetTotpTitle")}
          message={t("users.resetTotpConfirm", { name: resettingTotp.username })}
          confirmLabel={t("users.resetTotp")}
          onClose={() => setResettingTotp(null)}
          onConfirm={() => {
            const u = resettingTotp;
            setResettingTotp(null);
            void resetTotp(u);
          }}
        />
      )}
      {deleting && (
        <DeleteDialog
          user={deleting}
          returnFocus={() => triggers.current.get(deleting.username) ?? addBtn.current}
          onClose={() => setDeleting(null)}
          onConfirm={() => {
            const u = deleting;
            setDeleting(null);
            void run(() => apiDelete(enc(u)));
          }}
        />
      )}
    </div>
  );
}
