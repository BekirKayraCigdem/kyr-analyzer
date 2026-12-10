import { useState } from "react";
import { ApiError, apiPost } from "../../api/client";
import { Modal } from "../../components/Modal";

export function ChangePasswordDialog({ onClose }: { onClose: () => void }) {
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
      setError(err instanceof ApiError ? err.message : "parola değiştirilemedi");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal title="Parolamı değiştir" onClose={onClose}>
      {done ? (
        <>
          <p>Parola değiştirildi.</p>
          <button type="button" onClick={onClose}>
            Kapat
          </button>
        </>
      ) : (
        <form className="modal-form" onSubmit={submit}>
          <label>
            Eski parola
            <input type="password" autoComplete="current-password" value={oldPw} onChange={(e) => setOld(e.target.value)} />
          </label>
          <label>
            Yeni parola
            <input type="password" autoComplete="new-password" value={newPw} onChange={(e) => setNew(e.target.value)} />
          </label>
          {error && (
            <p role="alert" className="form-error">
              {error}
            </p>
          )}
          <div className="modal-actions">
            <button type="submit" disabled={busy}>
              Değiştir
            </button>
            <button type="button" onClick={onClose}>
              Vazgeç
            </button>
          </div>
        </form>
      )}
    </Modal>
  );
}
