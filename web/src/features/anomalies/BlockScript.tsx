import { useState } from "react";
import { Copy } from "lucide-react";
import { Button } from "../../components/ui/button";
import { toast } from "../../components/ui/toaster";
import { Segmented } from "../../components/ui/segmented";
import { useT } from "../../i18n";
import { useVendors, VENDOR_NAME, type Vendor } from "../../lib/vendor";

const V4 = /^(\d{1,3})(\.\d{1,3}){3}$/;

// Adresi "KYR-BLOCKLIST" grubuna ekleyen güvenlik duvarı komutları; yalnız IPv4.
export function blockScript(ip: string, vendor: Vendor = "fortinet"): string | null {
  if (!V4.test(ip) || ip.split(".").some((n) => Number(n) > 255)) return null;
  const name = `KYR-BLOCK-${ip}`;
  if (vendor === "paloalto") return ["configure", `set address "${name}" ip-netmask ${ip}/32`, `set address-group "KYR-BLOCKLIST" static "${name}"`, "commit"].join("\n");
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
  const vendors = useVendors();
  const [picked, setPicked] = useState<Vendor | null>(null);
  const vendor = picked ?? vendors[0];
  const script = blockScript(ip, vendor);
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
      <summary className="cursor-pointer font-medium">{t("block.title", { ip, fw: vendors.map((v) => VENDOR_NAME[v]).join(" / ") })}</summary>
      {vendors.length > 1 && (
        <Segmented className="mt-2" value={vendor} onChange={setPicked} label={t("devices.vendor")} options={vendors.map((v) => ({ value: v, label: VENDOR_NAME[v] }))} />
      )}
      <p className="mb-2 mt-2 text-xs text-muted">{t(vendor === "paloalto" ? "block.helpPan" : "block.help")}</p>
      <pre tabIndex={0} className="mono m-0 overflow-x-auto rounded-control bg-surface-2 p-3 text-xs">{script}</pre>
      <Button variant="outline" size="sm" className="mt-2" onClick={() => void copy()}>
        <Copy size={14} aria-hidden="true" />
        {t("block.copy")}
      </Button>
    </details>
  );
}
