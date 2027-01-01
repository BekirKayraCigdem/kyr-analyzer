import { useState, type FormEvent } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { apiPost } from "../../api/client";
import type { Envelope } from "../../api/types";
import { Button } from "../../components/ui/button";
import { Dialog, DialogContent, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { Field, FormError } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { Textarea } from "../../components/ui/textarea";
import { toast } from "../../components/ui/toaster";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatInt } from "../../lib/format";
import { BANS_KEY, EFFECT_KEY, HOURS } from "./bans";

type T = ReturnType<typeof useT>["t"];

export function hoursLabel(h: number, t: T): string {
  if (h === 0) return t("bans.forever");
  return h % 24 === 0 ? t("bans.days", { n: formatInt(h / 24) }) : t("bans.hours", { n: formatInt(h) });
}

// Adresleri engel listesine ekleyen pencere.
export function BanForm({ ips, onClose }: { ips: string; onClose: () => void }) {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [text, setText] = useState(ips);
  const [hours, setHours] = useState("24");
  const [note, setNote] = useState("");
  const add = useMutation({
    mutationFn: () => apiPost<Envelope<{ added: number }>>("/api/bans", { ips: text.split(/[\s,;]+/).filter(Boolean), hours: Number(hours), note: note.trim() }),
    onSuccess: (r) => {
      toast.success(t("bans.added", { n: formatInt(r.data.added) }));
      onClose();
    },
    onSettled: () => Promise.all([BANS_KEY, EFFECT_KEY].map((queryKey) => qc.invalidateQueries({ queryKey }))),
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    add.mutate();
  };
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent aria-describedby={undefined}>
        <DialogTitle>{t("bans.add")}</DialogTitle>
        <form onSubmit={submit} className="grid gap-3">
          <Field label={t("bans.addresses")} htmlFor="ban-ips" help={t("bans.addresses.help")}>
            <Textarea id="ban-ips" rows={3} className="mono" value={text} onChange={(e) => setText(e.target.value)} placeholder={"203.0.113.7\n198.51.100.0/24"} />
          </Field>
          <Field label={t("bans.duration")} htmlFor="ban-hours">
            <NativeSelect id="ban-hours" value={hours} onChange={(e) => setHours(e.target.value)}>
              {HOURS.map((h) => <option key={h} value={h}>{hoursLabel(h, t)}</option>)}
            </NativeSelect>
          </Field>
          <Field label={t("anom.note")} htmlFor="ban-note">
            <Input id="ban-note" maxLength={200} value={note} onChange={(e) => setNote(e.target.value)} />
          </Field>
          {add.error && <FormError>{translateServerMessage(add.error.message, lang)}</FormError>}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>{t("common.dismiss")}</Button>
            <Button type="submit" disabled={text.trim() === "" || add.isPending}>{t("bans.ban")}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
