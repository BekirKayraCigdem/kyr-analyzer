export type WebRow = { key: string; count: number; blocked: number; users: number; sites: number; bytes: number; last: number; cat: string };
export type WebUser = WebRow & { name: string; department: string; host: string; ips: string[] };
export type WebKind = "web" | "dns" | "app";
export type WebOverview = {
  kind: WebKind;
  kinds: Partial<Record<WebKind | "traffic", number>>;
  totals: WebRow;
  sites: WebRow[];
  users: WebUser[];
  cats: WebRow[];
  apps: WebRow[];
  series: [number, number, number][];
  sized: boolean;
  identity?: { name: string; department: string; host: string; title: string; mail: string };
};
export type WebUrl = { url: string; count: number; blocked: number; users: number };

// FortiGate'te web ziyareti kaydını açan komutlar; profil ve politika adı yöneticinin kendi ayarıdır.
export const LOG_CLI = `config webfilter profile
    edit "default"
        set log-all-url enable
        set extended-log enable
    next
end
config firewall policy
    edit <POLICY_ID>
        set utm-status enable
        set ssl-ssh-profile "certificate-inspection"
        set webfilter-profile "default"
        set logtraffic all
    next
end
config log syslogd filter
    set severity information
    set forward-traffic enable
end`;
