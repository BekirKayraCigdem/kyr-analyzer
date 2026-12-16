import { useCallback, useState, type RefObject } from "react";
import { Globe, Languages, Moon, Router } from "lucide-react";
import { useNavigate } from "react-router";
import { isValidIp, useIpCard } from "../features/ip/useIpCard";
import { useDevices } from "../features/devices/useDevices";
import { useT } from "../i18n";
import { getTheme, setTheme } from "../lib/theme";
import { filterToSearch } from "../lib/filter";
import { useGlobalFilter } from "../lib/useGlobalFilter";
import { GROUPS } from "./navModel";
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "./ui/command";
import { Dialog, DialogContent, DialogTitle } from "./ui/dialog";

// Palet gövdesi (cmdk + Radix Dialog): ilk açılışta yüklenir, ana pakette yer tutmaz.
export function CommandPaletteDialog({
  open,
  onOpenChange,
  triggerRef,
}: {
  open: boolean;
  onOpenChange: (o: boolean) => void;
  triggerRef: RefObject<HTMLButtonElement | null>;
}) {
  const { t, lang, setLang } = useT();
  const navigate = useNavigate();
  const ipCard = useIpCard();
  const { filter } = useGlobalFilter();
  const devices = useDevices(open); // yalnız palet açıkken ister; her sayfada 60 sn yoklamaz
  const [query, setQuery] = useState("");
  const trigger = triggerRef;

  const change = useCallback(
    (o: boolean) => {
      onOpenChange(o);
      if (!o) setQuery("");
    },
    [onOpenChange],
  );

  const run = (fn: () => void) => {
    change(false);
    fn();
  };

  const q = query.trim();
  const search = `?${filterToSearch(filter).toString()}`;
  const pages = GROUPS.flatMap((g) => g.items.filter((it) => it.to !== undefined));
  const list = devices.data?.data ?? [];

  return (
    <Dialog open={open} onOpenChange={change}>
      <DialogContent
        className="top-[20%] w-[min(560px,calc(100vw-32px))] -translate-y-0 gap-0 p-0"
        onCloseAutoFocus={(e) => {
          e.preventDefault();
          trigger.current?.focus();
        }}
      >
        <DialogTitle className="sr-only">{t("cmdk.title")}</DialogTitle>
        <Command label={t("cmdk.title")}>
          <CommandInput value={query} onValueChange={setQuery} placeholder={t("cmdk.placeholder")} />
          <CommandList>
            <CommandEmpty>{t("cmdk.empty")}</CommandEmpty>
            {isValidIp(q) && (
              <CommandGroup>
                <CommandItem forceMount value={`ip ${q}`} onSelect={() => run(() => ipCard.open(q))}>
                  <Globe size={16} aria-hidden="true" />
                  {t("cmdk.ip", { ip: q })}
                </CommandItem>
              </CommandGroup>
            )}
            <CommandGroup heading={t("cmdk.pages")}>
              {pages.map((it) => {
                const Icon = it.icon;
                return (
                  <CommandItem key={it.key} value={t(it.label)} onSelect={() => run(() => navigate({ pathname: it.to, search }))}>
                    <Icon size={16} aria-hidden="true" />
                    {t(it.label)}
                  </CommandItem>
                );
              })}
            </CommandGroup>
            {list.length > 0 && (
              <CommandGroup heading={t("cmdk.devices")}>
                {list.map((d) => (
                  <CommandItem
                    key={d.devid}
                    value={`${d.devname || d.devid} ${d.devid}`}
                    onSelect={() => run(() => navigate(`/logs?devid=${encodeURIComponent(d.devid)}`))}
                  >
                    <Router size={16} aria-hidden="true" />
                    {d.devname || d.devid}
                    {d.devname && <span className="mono ml-auto text-xs text-muted">{d.devid}</span>}
                  </CommandItem>
                ))}
              </CommandGroup>
            )}
            <CommandGroup heading={t("cmdk.actions")}>
              <CommandItem value={t("cmdk.toggleTheme")} onSelect={() => run(() => setTheme(getTheme() === "dark" ? "light" : "dark"))}>
                <Moon size={16} aria-hidden="true" />
                {t("cmdk.toggleTheme")}
              </CommandItem>
              <CommandItem value={t("cmdk.switchLang")} onSelect={() => run(() => setLang(lang === "tr" ? "en" : "tr"))}>
                <Languages size={16} aria-hidden="true" />
                {t("cmdk.switchLang")}
              </CommandItem>
            </CommandGroup>
          </CommandList>
        </Command>
      </DialogContent>
    </Dialog>
  );
}
