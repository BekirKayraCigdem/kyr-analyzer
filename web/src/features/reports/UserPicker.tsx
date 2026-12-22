import { useEffect, useState } from "react";
import { Search, UserRound } from "lucide-react";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { useT } from "../../i18n";
import { formatDateTime } from "../../lib/format";
import { userLabel } from "../../lib/users";
import type { WebUser } from "../web/web";

const SHOWN = 30;

// Seçilen dönemde kaydı olan kullanıcı ve cihazlardan birini seçtirir; listede olmayan hesap da yazılabilir.
export function UserPicker({ value, onChange, onName }: { value: string; onChange: (key: string, name: string) => void; onName: (name: string) => void }) {
  const { t, lang } = useT();
  const [text, setText] = useState("");
  const q = useOverviewQuery<WebUser[]>("/api/web/people");
  const people = q.data?.data ?? [];
  const u = value ? people.find((x) => x.key === value) : undefined;
  const l = u ? userLabel(u) : { title: value, sub: "" };
  // Bağlantıyla gelen kişinin adı da kapakta görünsün.
  useEffect(() => {
    if (u) onName(l.title);
  }, [u, l.title, onName]);
  if (value) {
    return (
      <div data-testid="report-user" className="flex items-center gap-3 rounded-control border border-accent bg-accent-soft p-3">
        <UserRound size={18} aria-hidden="true" className="shrink-0" />
        <div className="min-w-0 flex-1">
          <div className="truncate font-medium">{l.title}</div>
          {u && <div className="truncate text-xs text-muted">{[l.sub, u.department, u.ips[0] !== u.key ? u.ips[0] : ""].filter(Boolean).join(" · ")}</div>}
        </div>
        <Button variant="outline" size="sm" onClick={() => onChange("", "")}>{t("rep.user.change")}</Button>
      </div>
    );
  }
  const typed = text.trim();
  const needle = typed.toLocaleLowerCase(lang);
  const hits = people.filter((u) => !needle || [u.key, u.name, u.department, u.host, ...u.ips].some((x) => x.toLocaleLowerCase(lang).includes(needle)));
  return (
    <div className="grid gap-2">
      <div className="relative">
        <Search size={16} aria-hidden="true" className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
        <Input aria-label={t("rep.user.search")} placeholder={t("rep.user.ph")} value={text} maxLength={128} onChange={(e) => setText(e.target.value)} className="w-full pl-9" />
      </div>
      {q.error ? (
        <p className="m-0 text-sm text-danger-text">{t("rep.user.failed")}</p>
      ) : q.isLoading ? (
        <p className="m-0 text-sm text-muted">{t("rep.user.loading")}</p>
      ) : (
        <ul aria-label={t("rep.user.list")} className="m-0 grid max-h-64 list-none gap-1 overflow-y-auto p-0">
          {hits.slice(0, SHOWN).map((u) => {
            const l = userLabel(u);
            return (
              <li key={u.key}>
                <button
                  type="button"
                  onClick={() => onChange(u.key, l.title)}
                  className="flex w-full items-center justify-between gap-3 rounded-control border-0 bg-transparent px-3 py-2 text-left text-sm text-fg shadow-none hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent"
                >
                  <span className="min-w-0">
                    <span className="block truncate font-medium">{l.title}</span>
                    {(l.sub || u.department) && <span className="block truncate text-xs text-muted">{[l.sub, u.department].filter(Boolean).join(" · ")}</span>}
                  </span>
                  <span className="num shrink-0 text-xs text-muted">{formatDateTime(u.last)}</span>
                </button>
              </li>
            );
          })}
        </ul>
      )}
      {hits.length > SHOWN && <p className="m-0 text-xs text-muted">{t("rep.user.more", { n: hits.length - SHOWN })}</p>}
      {!q.isLoading && hits.length === 0 && (
        <div className="flex flex-wrap items-center gap-2 text-sm text-muted">
          {t(typed ? "rep.user.noMatch" : "rep.user.none")}
          {typed && <Button variant="outline" size="sm" onClick={() => onChange(typed.toLowerCase(), typed)}>{t("rep.user.use", { v: typed })}</Button>}
        </div>
      )}
    </div>
  );
}
