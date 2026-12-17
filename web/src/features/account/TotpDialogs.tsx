import { useEffect, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Copy, Download } from "lucide-react";
import QRCode from "qrcode";
import { ApiError, apiPost } from "../../api/client";
import { Button } from "../../components/ui/button";
import { Dialog, DialogContent, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { Field, FormError } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";

export type TotpSetup = { secret: string; otpauth_url: string };

function useErr() {
  const { t, lang } = useT();
  return (e: unknown) => (e instanceof ApiError ? translateServerMessage(e.message, lang) : t("sec.failed"));
}

// Kurtarma kodları yalnız bir kez gösterilir: dışarı tıklama/Esc kapatmaz, "Kaydettim" onayı gerekir.
export function RecoveryCodesDialog({ codes, onClose }: { codes: string[]; onClose: () => void }) {
  const { t } = useT();
  const [copied, setCopied] = useState(false);
  const text = codes.join("\n");
  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
    } catch {
      /* pano yok: kodlar ekranda seçilebilir */
    }
  }
  function download() {
    const url = URL.createObjectURL(new Blob([text + "\n"], { type: "text/plain" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = "kyr-analyzer-recovery-codes.txt";
    a.click();
    URL.revokeObjectURL(url);
  }
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent aria-describedby={undefined} hideClose onEscapeKeyDown={(e) => e.preventDefault()} onPointerDownOutside={(e) => e.preventDefault()} onInteractOutside={(e) => e.preventDefault()}>
        <DialogTitle>{t("sec.codesTitle")}</DialogTitle>
        <p className="m-0 text-sm text-muted">{t("sec.codesHelp")}</p>
        <ul aria-label={t("sec.recovery")} className="m-0 grid list-none grid-cols-2 gap-1 rounded-control border border-border bg-surface-2 p-3 pl-3">
          {codes.map((c) => (
            <li key={c} className="mono select-all text-sm">
              {c}
            </li>
          ))}
        </ul>
        <div className="flex flex-wrap items-center gap-2">
          <Button variant="outline" size="sm" onClick={() => void copy()}>
            <Copy size={14} aria-hidden="true" />
            {t("sec.copy")}
          </Button>
          <Button variant="outline" size="sm" onClick={download}>
            <Download size={14} aria-hidden="true" />
            {t("sec.download")}
          </Button>
          {copied && (
            <span role="status" className="text-sm text-success-text">
              {t("sec.copied")}
            </span>
          )}
        </div>
        <DialogFooter>
          <Button onClick={onClose}>{t("sec.saved")}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function Qr({ url }: { url: string }) {
  const { t } = useT();
  const [src, setSrc] = useState("");
  useEffect(() => {
    let live = true;
    // SVG üretimi tuval gerektirmez; tarayıcıda <img> olarak gösterilir. Açık zemin: koyu temada da okunur.
    QRCode.toString(url, { type: "svg", margin: 2, color: { dark: "#000000", light: "#ffffff" } })
      .then((svg) => live && setSrc(`data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`))
      .catch(() => live && setSrc(""));
    return () => {
      live = false;
    };
  }, [url]);
  if (!src) return null;
  return <img src={src} alt={t("sec.qrAlt")} width={176} height={176} className="mx-auto rounded-control border border-border" />;
}

export function EnableDialog({ setup, onCodes, onClose }: { setup: TotpSetup; onCodes: (codes: string[]) => void; onClose: () => void }) {
  const { t } = useT();
  const err = useErr();
  const qc = useQueryClient();
  const [code, setCode] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const enable = useMutation({
    mutationFn: () => apiPost<{ data: { recovery_codes: string[] } }>("/api/auth/totp/enable", { password, code: code.trim() }),
    onSuccess: async (r) => {
      await qc.invalidateQueries({ queryKey: ["me"] });
      onCodes(r.data.recovery_codes);
    },
    onError: (e) => setError(err(e)),
  });
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent aria-describedby={undefined}>
        <DialogTitle>{t("sec.enable")}</DialogTitle>
        <form
          className="grid gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            setError("");
            enable.mutate();
          }}
        >
          <p className="m-0 text-sm text-muted">{t("sec.scan")}</p>
          <Qr url={setup.otpauth_url} />
          <div className="grid gap-1">
            <span className="text-xs text-muted">{t("sec.manual")}</span>
            <code className="mono select-all break-all rounded-control border border-border bg-surface-2 px-3 py-2 text-sm">{setup.secret}</code>
          </div>
          <Field label={t("sec.code")} htmlFor="tfa-code">
            <Input id="tfa-code" value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, "").slice(0, 6))} autoComplete="one-time-code" inputMode="numeric" maxLength={6} required />
          </Field>
          <Field label={t("sec.password")} htmlFor="tfa-pass">
            <Input id="tfa-pass" type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" required />
          </Field>
          {error && <FormError>{error}</FormError>}
          <DialogFooter>
            <Button variant="outline" onClick={onClose}>
              {t("common.dismiss")}
            </Button>
            <Button type="submit" disabled={enable.isPending}>
              {t("sec.confirmEnable")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

// Devre dışı bırakma ve kurtarma kodu yenileme: ikisi de parola + kod ister.
export function PasswordCodeDialog({
  mode,
  onCodes,
  onDone,
  onClose,
}: {
  mode: "disable" | "recovery";
  onCodes: (codes: string[]) => void;
  onDone: () => void;
  onClose: () => void;
}) {
  const { t } = useT();
  const err = useErr();
  const qc = useQueryClient();
  const [code, setCode] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const run = useMutation({
    mutationFn: () => apiPost<{ data?: { recovery_codes: string[] } } | undefined>(`/api/auth/totp/${mode}`, { password, code: code.trim() }),
    onSuccess: async (r) => {
      await qc.invalidateQueries({ queryKey: ["me"] });
      if (mode === "recovery" && r?.data?.recovery_codes) onCodes(r.data.recovery_codes);
      else onDone();
    },
    onError: (e) => setError(err(e)),
  });
  const disable = mode === "disable";
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent aria-describedby={undefined}>
        <DialogTitle>{disable ? t("sec.disable") : t("sec.regenerate")}</DialogTitle>
        <form
          className="grid gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            setError("");
            run.mutate();
          }}
        >
          <p className="m-0 text-sm text-muted">{disable ? t("sec.disableHelp") : t("sec.regenHelp")}</p>
          <Field label={t("sec.codeOrRecovery")} htmlFor="tfa-code">
            <Input id="tfa-code" value={code} onChange={(e) => setCode(e.target.value)} autoComplete="one-time-code" maxLength={32} required />
          </Field>
          <Field label={t("sec.password")} htmlFor="tfa-pass">
            <Input id="tfa-pass" type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" required />
          </Field>
          {error && <FormError>{error}</FormError>}
          <DialogFooter>
            <Button variant="outline" onClick={onClose}>
              {t("common.dismiss")}
            </Button>
            <Button type="submit" variant={disable ? "destructive" : "default"} disabled={run.isPending}>
              {disable ? t("sec.confirmDisable") : t("sec.confirmRegen")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
