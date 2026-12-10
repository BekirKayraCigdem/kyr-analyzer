import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiDelete, apiGet, apiPatch, apiPost } from "../../api/client";
import type { Role, UserRow } from "../../api/types";
import { ROLE_LABEL, useMe } from "../../app/useMe";
import { Modal } from "../../components/Modal";
import { formatDateTime } from "../../lib/format";

type Secret = { password?: string };

function PasswordDialog({ password, onClose }: { password: string; onClose: () => void }) {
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
    <Modal title="Yeni parola (bir kez gösterilir)" onClose={onClose}>
      <p>
        <code className="secret">{password}</code>
      </p>
      <div className="modal-actions">
        <button type="button" onClick={() => void copy()}>
          Kopyala
        </button>
        {copied && <span className="muted">Kopyalandı</span>}
        <button type="button" onClick={onClose}>
          Kapat
        </button>
      </div>
    </Modal>
  );
}

function AddDialog({ onDone, onClose }: { onDone: (password?: string) => void; onClose: () => void }) {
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
    onError: (e) => setError(e instanceof ApiError ? e.message : "eklenemedi"),
  });
  return (
    <Modal title="Kullanıcı ekle" onClose={onClose}>
      <form
        className="modal-form"
        onSubmit={(e) => {
          e.preventDefault();
          setError("");
          add.mutate();
        }}
      >
        <label>
          Kullanıcı adı
          <input value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="off" />
        </label>
        <label>
          Rol
          <select value={role} onChange={(e) => setRole(e.target.value as Role)}>
            <option value="izleyici">{ROLE_LABEL.izleyici}</option>
            <option value="yonetici">{ROLE_LABEL.yonetici}</option>
          </select>
        </label>
        <label>
          Parola (boşsa üretilir)
          <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" />
        </label>
        {error && (
          <p role="alert" className="form-error">
            {error}
          </p>
        )}
        <div className="modal-actions">
          <button type="submit" disabled={add.isPending}>
            Ekle
          </button>
          <button type="button" onClick={onClose}>
            Vazgeç
          </button>
        </div>
      </form>
    </Modal>
  );
}

export function UsersPage() {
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
      setError(e instanceof ApiError ? e.message : "işlem başarısız");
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
    if (!window.confirm(`${u.username} silinsin mi?`)) return;
    void run(() => apiDelete(enc(u)));
  };

  const list = users.data?.data ?? [];
  return (
    <div className="users">
      <div className="users-head">
        <button type="button" onClick={() => setAdding(true)}>
          Kullanıcı ekle
        </button>
      </div>
      {error && (
        <p role="alert" className="form-error">
          {error}
        </p>
      )}
      {users.isLoading && <p className="muted">Yükleniyor…</p>}
      {users.error && <p className="box-error">{users.error.message}</p>}
      {users.data && (
        <table className="simple-table">
          <thead>
            <tr>
              <th>Kullanıcı</th>
              <th>Rol</th>
              <th>Durum</th>
              <th>Son giriş</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {list.map((u) => (
              <tr key={u.username}>
                <td>{u.username}</td>
                <td>{ROLE_LABEL[u.role] ?? u.role}</td>
                <td>{u.disabled ? "Devre dışı" : "Etkin"}</td>
                <td>{u.last_login ? formatDateTime(u.last_login) : "—"}</td>
                <td className="row-actions">
                  <button type="button" onClick={() => void toggleRole(u)}>
                    Rolü değiştir
                  </button>{" "}
                  <button type="button" onClick={() => void toggleDisabled(u)}>
                    {u.disabled ? "Etkinleştir" : "Devre dışı bırak"}
                  </button>{" "}
                  <button type="button" onClick={() => void reset(u)}>
                    Parolayı sıfırla
                  </button>{" "}
                  <button type="button" disabled={u.username === me?.username} onClick={() => remove(u)}>
                    Sil
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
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
