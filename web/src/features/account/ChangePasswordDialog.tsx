import { useState } from "react";
import { CheckCircle2 } from "lucide-react";
import { ApiError, apiPost } from "../../api/client";
import { Button } from "../../components/ui/button";
import { Dialog, DialogContent, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { Field, FormError } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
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
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent aria-describedby={undefined}>
        <DialogTitle>{t("topbar.changePassword")}</DialogTitle>
        {done ? (
          <p role="status" className="m-0 flex items-center gap-2 text-sm">
            <CheckCircle2 size={16} aria-hidden="true" className="text-success" />
            {t("account.done")}
          </p>
        ) : (
          <form className="grid gap-3" onSubmit={submit}>
            <Field label={t("account.old")} htmlFor="acc-old">
              <Input id="acc-old" type="password" autoComplete="current-password" value={oldPw} onChange={(e) => setOld(e.target.value)} />
            </Field>
            <Field label={t("account.new")} htmlFor="acc-new">
              <Input id="acc-new" type="password" autoComplete="new-password" value={newPw} onChange={(e) => setNew(e.target.value)} />
            </Field>
            {error && <FormError>{error}</FormError>}
            <DialogFooter>
              <Button variant="outline" onClick={onClose}>
                {t("common.dismiss")}
              </Button>
              <Button type="submit" disabled={busy}>
                {t("account.change")}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
