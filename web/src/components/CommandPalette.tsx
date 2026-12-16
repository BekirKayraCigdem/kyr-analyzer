import { useCallback, useEffect, useRef, useState } from "react";
import { Globe, Languages, Moon, Router, Search } from "lucide-react";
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

const SHORTCUT = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘K" : "Ctrl K";

// Cmd+K / Ctrl+K ile açılan komut paleti; tetikleyici düğme üst çubukta durur.
export function CommandPalette() {
  const { t, lang, setLang } = useT();
  const navigate = useNavigate();
  const ipCard = useIpCard();
  const { filter } = useGlobalFilter();
  const [open, setOpen] = useState(false);
  const devices = useDevices(open); // yalnız palet açıkken ister; her sayfada 60 sn yoklamaz
  const [query, setQuery] = useState("");
  const trigger = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setOpen((o) => !o);
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);

  const change = useCallback((o: boolean) => {
    setOpen(o);
    if (!o) setQuery("");
  }, []);

  const run = (fn: () => void) => {
    change(false);
    fn();
  };

  const q = query.trim();
  const search = `?${filterToSearch(filter).toString()}`;
  const pages = GROUPS.flatMap((g) => g.items.filter((it) => it.to !== undefined));
  const list = devices.data?.data ?? [];

  return (
    <>
      <button
        ref={trigger}
        type="button"
        className="cmdk-trigger inline-flex h-9 items-center gap-2 rounded-control border border-border bg-transparent px-3 text-sm text-muted hover:bg-surface-2"
        onClick={() => setOpen(true)}
      >
        <Search size={14} aria-hidden="true" />
        <span>{t("cmdk.trigger")}</span>
        <kbd className="mono rounded border border-border px-1 text-xs">{SHORTCUT}</kbd>
      </button>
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
    </>
  );
}
