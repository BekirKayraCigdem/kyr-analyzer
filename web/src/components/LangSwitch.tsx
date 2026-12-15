import { useT, type Lang } from "../i18n";

const LANGS: Lang[] = ["tr", "en"];

// TR | EN bölümlü denetim.
export function LangSwitch() {
  const { t, lang, setLang } = useT();
  return (
    <div className="lang-switch" role="group" aria-label={t("lang.label")}>
      {LANGS.map((l) => (
        <button key={l} type="button" className={l === lang ? "active" : ""} aria-pressed={l === lang} onClick={() => setLang(l)}>
          {l.toUpperCase()}
        </button>
      ))}
    </div>
  );
}
