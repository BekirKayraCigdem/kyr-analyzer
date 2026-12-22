import { useState } from "react";
import { Copy } from "lucide-react";
import { Button } from "../../components/ui/button";
import { toast } from "../../components/ui/toaster";
import { useT } from "../../i18n";

const V4 = /^(\d{1,3})(\.\d{1,3}){3}$/;

// Adresi "KYR-BLOCKLIST" grubuna ekleyen FortiGate CLI komutları; yalnız IPv4.
export function blockScript(ip: string): string | null {
  if (!V4.test(ip) || ip.split(".").some((n) => Number(n) > 255)) return null;
  const name = `KYR-BLOCK-${ip}`;
  return [
    "config firewall address",
    `    edit "${name}"`,
    `        set subnet ${ip} 255.255.255.255`,
    "    next",
    "end",
    "config firewall addrgrp",
    '    edit "KYR-BLOCKLIST"',
    `        append member "${name}"`,
    "    next",
    "end",
  ].join("\n");
}

// Uygulama güvenlik duvarına bağlanmaz: komutu yönetici cihazda kendisi çalıştırır.
export function BlockScript({ ip }: { ip: string }) {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  const script = blockScript(ip);
  if (!script) return null;
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(script);
      toast.success(t("block.copied"));
    } catch {
      toast.error(t("block.copyFail")); // HTTP'de pano kapalıdır; metin elle seçilir
    }
  };
  return (
    <details className="rounded-control border border-border p-3 text-sm" open={open} onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary className="cursor-pointer font-medium">{t("block.title", { ip })}</summary>
      <p className="mb-2 mt-2 text-xs text-muted">{t("block.help")}</p>
      <pre tabIndex={0} className="mono m-0 overflow-x-auto rounded-control bg-surface-2 p-3 text-xs">{script}</pre>
      <Button variant="outline" size="sm" className="mt-2" onClick={() => void copy()}>
        <Copy size={14} aria-hidden="true" />
        {t("block.copy")}
      </Button>
    </details>
  );
}
