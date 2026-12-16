import { useRef } from "react";
import type { Device } from "../../api/types";
import { Button } from "../../components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { useT } from "../../i18n";
import { deviceName } from "./deviceStatus";
import { useBlockDevices } from "./useBlockDevices";

// origin: odağın pencere kapanınca nereye döneceğini belirler (tetikleyici menü öğesi/çubuk kaldırılmış olabilir).
export type BlockOrigin = { kind: "row"; id: string } | { kind: "drawer" } | { kind: "bulk" };
export type BlockRequest = { devices: Device[]; action: "block" | "unblock"; origin: BlockOrigin };

// Onay penceresi: cihazı ve sonucu adıyla söyler; düğme "fiil + isim" (Cihazı engelle).
// onCancel (İptal/Esc/X) seçimi korur; onConfirm seçimi temizler. returnFocus kapanışta odağı geri verir.
export function BlockDialog({
  request,
  onCancel,
  onConfirm,
  returnFocus,
}: {
  request: BlockRequest | null;
  onCancel: () => void;
  onConfirm: () => void;
  returnFocus: (r: BlockRequest) => void;
}) {
  const { t } = useT();
  const run = useBlockDevices();
  // Kapanış yaşam döngüsü (odağı geri verme) çalışsın diye pencere bağlı kalır; metin son istekten gelir.
  const last = useRef<BlockRequest | null>(null);
  if (request) last.current = request;
  const r = last.current;
  if (!r) return null;
  const { devices, action } = r;
  const n = devices.length;
  const p = action === "block" ? "dash.block" : "dash.unblock";
  const one = n === 1;
  const title = one ? t(`${p}.title` as "dash.block.title", { name: deviceName(devices[0]) }) : t(`${p}.titleN` as "dash.block.titleN", { n });
  const body = one ? t(`${p}.body` as "dash.block.body", { name: deviceName(devices[0]) }) : t(`${p}.bodyN` as "dash.block.bodyN", { n });
  const confirm = one ? t(`${p}.confirm` as "dash.block.confirm") : t(`${p}.confirmN` as "dash.block.confirmN");

  return (
    <Dialog open={!!request} onOpenChange={(o) => !o && onCancel()}>
      <DialogContent
        onCloseAutoFocus={(e) => {
          e.preventDefault();
          returnFocus(r);
        }}
      >
        <DialogTitle>{title}</DialogTitle>
        <DialogDescription>{body}</DialogDescription>
        <DialogFooter>
          <Button variant="outline" onClick={onCancel}>
            {t("common.cancel")}
          </Button>
          <Button
            variant={action === "block" ? "destructive" : "default"}
            onClick={() => {
              onConfirm();
              void run(devices, action === "block" ? "blocked" : "active");
            }}
          >
            {confirm}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
