import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiDelete, apiGet, apiPatch, apiPost } from "../../api/client";
import type { Role, UserRow } from "../../api/types";
import { useMe } from "../../app/useMe";
import { Modal } from "../../components/Modal";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatDateTime } from "../../lib/format";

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
    <Modal title={t("users.newPassword")} onClose={onClose}>
      <p>
        <code className="secret">{password}</code>
      </p>
      <div className="modal-actions">
        <button type="button" onClick={() => void copy()}>
          {t("users.copy")}
        </button>
        {copied && <span className="muted">{t("users.copied")}</span>}
        <button type="button" onClick={onClose}>
          {t("common.close")}
        </button>
      </div>
    </Modal>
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
    <Modal title={t("users.add")} onClose={onClose}>
      <form
        className="modal-form"
        onSubmit={(e) => {
          e.preventDefault();
          setError("");
          add.mutate();
        }}
      >
        <label>
          {t("login.username")}
          <input value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="off" />
        </label>
        <label>
          {t("users.role")}
          <select value={role} onChange={(e) => setRole(e.target.value as Role)}>
            <option value="izleyici">{t("role.izleyici")}</option>
            <option value="yonetici">{t("role.yonetici")}</option>
          </select>
        </label>
        <label>
          {t("users.password")}
          <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" />
        </label>
        {error && (
          <p role="alert" className="form-error">
            {error}
          </p>
        )}
        <div className="modal-actions">
          <button type="submit" disabled={add.isPending}>
            {t("common.add")}
          </button>
          <button type="button" onClick={onClose}>
            {t("common.dismiss")}
          </button>
        </div>
      </form>
    </Modal>
  );
}

export function UsersPage() {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const { me } = useMe();
  const [error, setError] = useState("");
  const [adding, setAdding] = useState(false);
  const [secret, setSecret] = useState<string | null>(null);
  const users = useQuery({
    queryKey: ["users"],
    queryFn: () => apiGet<{ data: UserRow[] }>("/api/users"),
    retry: false,
  });

  async function run(fn: () => Promise<unknown>) {
    setError("");
    try {
      await fn();
      await qc.invalidateQueries({ queryKey: ["users"] });
    } catch (e) {
      setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("common.opFailed"));
    }
  }
  const enc = (u: UserRow) => `/api/users/${encodeURIComponent(u.username)}`;
  const toggleRole = (u: UserRow) =>
    run(() => apiPatch(enc(u), { role: u.role === "yonetici" ? "izleyici" : "yonetici" }));
  const toggleDisabled = (u: UserRow) => run(() => apiPatch(enc(u), { disabled: !u.disabled }));
  const reset = (u: UserRow) =>
    run(async () => {
      const r = await apiPost<{ data: Secret }>(`${enc(u)}/reset-password`);
      if (r?.data?.password) setSecret(r.data.password);
    });
  const remove = (u: UserRow) => {
    if (!window.confirm(t("users.confirmDelete", { name: u.username }))) return;
    void run(() => apiDelete(enc(u)));
  };

  const list = users.data?.data ?? [];
  return (
    <div className="users">
      <div className="users-head">
        <button type="button" onClick={() => setAdding(true)}>
          {t("users.add")}
        </button>
      </div>
      {error && (
        <p role="alert" className="form-error">
          {error}
        </p>
      )}
      {users.isLoading && <p className="muted">{t("common.loading")}</p>}
      {users.error && <p className="box-error">{translateServerMessage(users.error.message, lang)}</p>}
      {users.data && (
        <div className="table-scroll">
<table className="simple-table">
          <thead>
            <tr>
              <th>{t("users.colUser")}</th>
              <th>{t("users.role")}</th>
              <th>{t("common.status")}</th>
              <th>{t("users.colLastLogin")}</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {list.map((u) => (
              <tr key={u.username}>
                <td>{u.username}</td>
                <td>{t(`role.${u.role}`)}</td>
                <td>{u.disabled ? t("users.disabled") : t("users.active")}</td>
                <td>{u.last_login ? formatDateTime(u.last_login) : "—"}</td>
                <td className="row-actions">
                  <button type="button" onClick={() => void toggleRole(u)}>
                    {t("users.toggleRole")}
                  </button>{" "}
                  <button type="button" onClick={() => void toggleDisabled(u)}>
                    {u.disabled ? t("users.enable") : t("users.disable")}
                  </button>{" "}
                  <button type="button" onClick={() => void reset(u)}>
                    {t("users.reset")}
                  </button>{" "}
                  <button type="button" disabled={u.username === me?.username} onClick={() => remove(u)}>
                    {t("common.delete")}
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
</div>
      )}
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
    </div>
  );
}
