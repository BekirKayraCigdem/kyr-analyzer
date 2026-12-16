import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router";
import { ApiError, apiPost } from "../../api/client";
import type { SearchRule } from "../../api/types";
import { Button } from "../../components/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { Field, FormError } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { toast } from "../../components/ui/toaster";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";

export const WINDOWS = [5, 15, 60, 1440];
const THRESHOLD_MAX = 1_000_000;

// Saklanan sorgu zaman aralığı taşımaz (sunucu da ayıklar); sayfanın /api/logs parametrelerinden sayfalama/sütun çıkarılır.
export function alertQuery(params: URLSearchParams): string {
  const p = new URLSearchParams(params);
  for (const k of ["limit", "cursor", "columns", "from", "to", "range", "ps"]) p.delete(k);
  return p.toString();
}

type Props = { open: boolean; onOpenChange: (o: boolean) => void; params: URLSearchParams; defaultName: string };

export function SearchAlertDialog({ open, onOpenChange, params, defaultName }: Props) {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const nav = useNavigate();
  const [name, setName] = useState("");
  const [windowMin, setWindowMin] = useState(15);
  const [threshold, setThreshold] = useState("10");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const n = Number(threshold);
  const valid = name.trim().length >= 1 && name.trim().length <= 80 && Number.isInteger(n) && n >= 1 && n <= THRESHOLD_MAX;

  // Açılışta ad ve hata sıfırlanır (açma parent'tan geldiği için onOpenChange tetiklenmez).
  useEffect(() => {
    if (open) {
      setName((defaultName || t("sa.defaultName")).slice(0, 80));
      setError("");
    }
  }, [open]); // eslint-disable-line react-hooks/exhaustive-deps

  const submit = async () => {
    if (!valid || busy) return;
    setBusy(true);
    setError("");
    try {
      await apiPost<{ data: SearchRule }>("/api/alerts/search-rules", {
        name: name.trim(),
        query: alertQuery(params),
        window_min: windowMin,
        threshold: n,
      });
      void qc.invalidateQueries({ queryKey: ["alerts"] });
      onOpenChange(false);
      toast.success(t("sa.created"), { action: { label: t("sa.viewInSettings"), onClick: () => nav("/settings?tab=alerts") } });
    } catch (e) {
      setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("sa.failed"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogTitle>{t("sa.dialogTitle")}</DialogTitle>
        <DialogDescription>{t("sa.dialogHint")}</DialogDescription>
        <form
          className="grid gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            void submit();
          }}
        >
          <Field label={t("common.name")} htmlFor="sa-name">
            <Input id="sa-name" maxLength={80} value={name} onChange={(e) => setName(e.target.value)} />
          </Field>
          <Field label={t("sa.window")} htmlFor="sa-window">
            <NativeSelect id="sa-window" value={windowMin} onChange={(e) => setWindowMin(Number(e.target.value))}>
              {WINDOWS.map((w) => (
                <option key={w} value={w}>
                  {windowLabel(w, t)}
                </option>
              ))}
            </NativeSelect>
          </Field>
          <Field label={t("sa.threshold")} htmlFor="sa-threshold">
            <Input id="sa-threshold" type="number" min={1} max={THRESHOLD_MAX} value={threshold} onChange={(e) => setThreshold(e.target.value)} />
          </Field>
          {error && <FormError>{error}</FormError>}
          <DialogFooter>
            <DialogClose asChild>
              <Button variant="outline">{t("common.cancel")}</Button>
            </DialogClose>
            <Button type="submit" disabled={!valid || busy}>
              {t("sa.create")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

export function windowLabel(min: number, t: (k: TKey, v?: Record<string, string | number>) => string): string {
  return min >= 60 && min % 60 === 0 ? t("sa.w.hour", { n: String(min / 60) }) : t("sa.w.min", { n: String(min) });
}
