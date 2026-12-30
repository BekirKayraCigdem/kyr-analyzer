import { useDevices } from "../features/devices/useDevices";

export type Vendor = "fortinet" | "paloalto";
export const VENDOR_NAME: Record<Vendor, string> = { fortinet: "FortiGate", paloalto: "Palo Alto" };

export const vendorName = (v: string | undefined): string => VENDOR_NAME[v as Vendor] ?? "";

// Kayıtlı cihazların markaları. Hiç cihaz yoksa (ya da liste okunamadıysa) FortiGate varsayılır.
export function useVendors(): Vendor[] {
  const rows = useDevices().data?.data;
  const pan = Array.isArray(rows) && rows.some((d) => d.vendor === "paloalto");
  const fgt = !pan || rows.some((d) => d.vendor === "fortinet");
  return [...(fgt ? (["fortinet"] as const) : []), ...(pan ? (["paloalto"] as const) : [])];
}
