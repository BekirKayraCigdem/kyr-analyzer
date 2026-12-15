import { useState } from "react";
import { ApiError, apiPost } from "../../api/client";
import { Modal } from "../../components/Modal";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";

export function ChangePasswordDialog({ onClose }: { onClose: () => void }) {
  const { t, lang } = useT();
  const [oldPw, setOld] = useState("");
  const [newPw, setNew] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError("");
    setBusy(true);
    try {
      await apiPost("/api/auth/password", { old: oldPw, new: newPw });
      setDone(true);
    } catch (err) {
      setError(err instanceof ApiError ? translateServerMessage(err.message, lang) : t("account.failed"));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal title={t("topbar.changePassword")} onClose={onClose}>
      {done ? (
        <>
          <p>{t("account.done")}</p>
          <button type="button" onClick={onClose}>
            {t("common.close")}
          </button>
        </>
      ) : (
        <form className="modal-form" onSubmit={submit}>
          <label>
            {t("account.old")}
            <input type="password" autoComplete="current-password" value={oldPw} onChange={(e) => setOld(e.target.value)} />
          </label>
          <label>
            {t("account.new")}
            <input type="password" autoComplete="new-password" value={newPw} onChange={(e) => setNew(e.target.value)} />
          </label>
          {error && (
            <p role="alert" className="form-error">
              {error}
            </p>
          )}
          <div className="modal-actions">
            <button type="submit" disabled={busy}>
              {t("account.change")}
            </button>
            <button type="button" onClick={onClose}>
              {t("common.dismiss")}
            </button>
          </div>
        </form>
      )}
    </Modal>
  );
}
