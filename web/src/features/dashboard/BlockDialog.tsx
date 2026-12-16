import type { Device } from "../../api/types";
import { Button } from "../../components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { useT } from "../../i18n";
import { deviceName } from "./deviceStatus";
import { useBlockDevices } from "./useBlockDevices";

export type BlockRequest = { devices: Device[]; action: "block" | "unblock" };

// Onay penceresi: cihazı ve sonucu adıyla söyler; düğme "fiil + isim" (Cihazı engelle).
export function BlockDialog({ request, onClose }: { request: BlockRequest | null; onClose: () => void }) {
  const { t } = useT();
  const run = useBlockDevices();
  if (!request) return null;
  const { devices, action } = request;
  const n = devices.length;
  const p = action === "block" ? "dash.block" : "dash.unblock";
  const one = n === 1;
  const title = one ? t(`${p}.title` as "dash.block.title") : t(`${p}.titleN` as "dash.block.titleN", { n });
  const body = one ? t(`${p}.body` as "dash.block.body", { name: deviceName(devices[0]) }) : t(`${p}.bodyN` as "dash.block.bodyN", { n });
  const confirm = one ? t(`${p}.confirm` as "dash.block.confirm") : t(`${p}.confirmN` as "dash.block.confirmN");

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent>
        <DialogTitle>{title}</DialogTitle>
        <DialogDescription>{body}</DialogDescription>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t("common.cancel")}
          </Button>
          <Button
            variant={action === "block" ? "destructive" : "default"}
            onClick={() => {
              onClose();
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
