import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { setFormatLang } from "../lib/format";
import { en } from "./en";
import { tr, type TKey } from "./tr";

export type Lang = "tr" | "en";
export type { TKey };

const KEY = "kyr.lang";
const DICTS: Record<Lang, Record<TKey, string>> = { tr, en };

export function readLang(): Lang {
  try {
    return localStorage.getItem(KEY) === "en" ? "en" : "tr";
  } catch {
    return "tr";
  }
}

function interpolate(s: string, vars?: Record<string, string | number>): string {
  if (!vars) return s;
  return s.replace(/\{(\w+)\}/g, (m, k: string) => (k in vars ? String(vars[k]) : m));
}

type Ctx = {
  t: (key: TKey, vars?: Record<string, string | number>) => string;
  lang: Lang;
  setLang: (l: Lang) => void;
};

const make = (lang: Lang, setLang: (l: Lang) => void): Ctx => ({
  lang,
  setLang,
  t: (key, vars) => interpolate(DICTS[lang][key], vars),
});

// Sağlayıcısız kullanım (ör. tek bileşen testleri): varsayılan Türkçe.
const I18nContext = createContext<Ctx>(make("tr", () => {}));

export function I18nProvider({ children }: { children: ReactNode }) {
  const [lang, setLangState] = useState<Lang>(readLang);
  setFormatLang(lang); // çocuklar çizilmeden önce biçimleyiciler doğru dili kullanır

  useEffect(() => {
    document.documentElement.lang = lang;
  }, [lang]);

  const setLang = useCallback((l: Lang) => {
    try {
      localStorage.setItem(KEY, l);
    } catch {
      // depolama kapalı: dil yalnız oturum boyunca tutulur
    }
    setLangState(l);
  }, []);

  const value = useMemo(() => make(lang, setLang), [lang, setLang]);
  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>;
}

export function useT(): Ctx {
  return useContext(I18nContext);
}
