import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Ban as BanIcon } from "lucide-react";
import { apiGet } from "../../api/client";
import type { Envelope } from "../../api/types";
import { useMe } from "../../app/useMe";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { useT } from "../../i18n";
import { isValidIp } from "../ip/useIpCard";
import { BANS_KEY, EFFECT_KEY, type BanEffects, type BanState } from "./bans";
import { BanForm } from "./BanForm";

export const useBans = () => useQuery({ queryKey: BANS_KEY, queryFn: () => apiGet<Envelope<BanState>>("/api/bans"), refetchInterval: 30_000, retry: false });
export const useBanEffects = () => useQuery({ queryKey: EFFECT_KEY, queryFn: () => apiGet<Envelope<BanEffects>>("/api/ban-effects"), refetchInterval: 60_000, retry: false });

// Bir bulgunun adreslerini engelleyen düğme; hepsi zaten engelliyse bunu yazar. İzleyici yalnız durumu görür.
export function BanButton({ ips, label, primary = false }: { ips: string[]; label?: string; primary?: boolean }) {
  const { t } = useT();
  const { isAdmin } = useMe();
  const [open, setOpen] = useState(false);
  const bans = useBans().data?.data.active;
  const list = [...new Set(ips)].filter(isValidIp);
  if (list.length === 0) return null;
  const on = new Set((Array.isArray(bans) ? bans : []).map((b) => b.ip));
  const left = list.filter((ip) => !on.has(ip));
  if (left.length === 0) return <Badge variant="success">{t("bans.isBanned")}</Badge>;
  if (!isAdmin) return null;
  return (
    <>
      <Button size="sm" variant={primary ? "default" : "outline"} aria-label={left.length === 1 ? t("bans.banOf", { ip: left[0] }) : undefined} onClick={() => setOpen(true)}>
        <BanIcon size={14} aria-hidden="true" />
        {label ?? (left.length > 1 ? t("bans.banN", { n: left.length }) : t("bans.ban"))}
      </Button>
      {open && <BanForm ips={left.join("\n")} onClose={() => setOpen(false)} />}
    </>
  );
}
