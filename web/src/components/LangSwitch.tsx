import { useT, type Lang } from "../i18n";
import { Segmented } from "./ui/segmented";

const OPTIONS: { value: Lang; label: string }[] = [
  { value: "tr", label: "TR" },
  { value: "en", label: "EN" },
];

// TR | EN bölümlü denetim (aria-pressed ile durum bildirir).
export function LangSwitch() {
  const { t, lang, setLang } = useT();
  return <Segmented label={t("lang.label")} value={lang} onChange={setLang} options={OPTIONS} />;
}
