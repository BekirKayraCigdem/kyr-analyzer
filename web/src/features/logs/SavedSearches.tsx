import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Bookmark, BookmarkPlus, Trash2 } from "lucide-react";
import { apiGet, apiPut } from "../../api/client";
import type { SavedSearch } from "../../api/types";
import { Button } from "../../components/ui/button";
import { Dialog, DialogClose, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { Field } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { Popover, PopoverContent, PopoverTrigger } from "../../components/ui/popover";
import { toast } from "../../components/ui/toaster";
import { useT } from "../../i18n";

export const SAVED_MAX = 50;
const QUERY_MAX = 2000;
const KEY = ["saved-searches"];

// Kaydedilen sorgu: geçerli URL araması eksi ip (kart durumu), ps (sayfa boyutu) ve özel from/to; göreli range kalır.
export function savedQueryFromSearch(search: URLSearchParams): string {
  const p = new URLSearchParams(search);
  for (const k of ["ip", "ps", "from", "to"]) p.delete(k);
  return p.toString();
}

const newId = () => {
  const b = new Uint8Array(6);
  crypto.getRandomValues(b);
  return Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
};

type Props = { search: URLSearchParams; defaultName: string; onApply: (query: string) => void };

export function SavedSearches({ search, defaultName, onApply }: Props) {
  const { t } = useT();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [name, setName] = useState("");

  const list = useQuery({
    queryKey: KEY,
    queryFn: () => apiGet<{ data: SavedSearch[] | null }>("/api/me/prefs/searches").then((r) => (Array.isArray(r.data) ? r.data : [])),
    retry: false,
  });
  const items = list.data ?? [];
  const loaded = list.isSuccess; // yüklenmeden kaydet/sil yok: PUT tüm listeyi değiştirir

  // İyimser güncelleme: liste hemen değişir, hata olursa eski liste geri gelir ve bildirim çıkar.
  const put = useMutation({
    mutationFn: (next: SavedSearch[]) => apiPut("/api/me/prefs/searches", next),
    onMutate: async (next) => {
      await qc.cancelQueries({ queryKey: KEY });
      const prev = qc.getQueryData<SavedSearch[]>(KEY);
      qc.setQueryData(KEY, next);
      return { prev };
    },
    onError: (_e, _n, ctx) => {
      qc.setQueryData(KEY, ctx?.prev ?? []);
      toast.error(t("saved.failed"));
    },
  });

  const query = savedQueryFromSearch(search);
  const trimmed = name.trim();
  const canSave = trimmed.length >= 1 && trimmed.length <= 80 && loaded && items.length < SAVED_MAX;

  const submit = () => {
    if (!canSave) return;
    if (query.length > QUERY_MAX) {
      toast.error(t("saved.tooLong"));
      return;
    }
    const entry: SavedSearch = { id: newId(), name: trimmed, query };
    put.mutate([...items, entry], { onSuccess: () => toast.success(t("saved.saved")) });
    setSaving(false);
  };

  return (
    <>
      <Popover open={open} onOpenChange={setOpen}>
        <PopoverTrigger asChild>
          <Button variant="outline" size="sm">
            <Bookmark size={14} aria-hidden="true" />
            {t("saved.title")}
          </Button>
        </PopoverTrigger>
        <PopoverContent className="w-[min(320px,calc(100vw-2rem))] p-2">
          <ul className="m-0 flex max-h-64 list-none flex-col gap-0.5 overflow-y-auto p-0">
            {list.isError && (
              <li role="alert" className="px-2 py-1.5 text-sm text-danger-text">
                {t("saved.loadFailed")}
              </li>
            )}
            {loaded && items.length === 0 && <li className="px-2 py-1.5 text-sm text-muted">{t("saved.empty")}</li>}
            {items.map((s) => (
              <li key={s.id} className="flex items-center gap-1">
                <button
                  type="button"
                  title={s.name}
                  onClick={() => {
                    setOpen(false);
                    onApply(s.query);
                  }}
                  className="min-w-0 flex-1 truncate rounded-control border-0 bg-transparent px-2 py-1.5 text-left text-sm text-fg hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent"
                >
                  {s.name}
                </button>
                <Button
                  variant="ghost"
                  size="sm"
                  className="size-8 shrink-0 px-0"
                  aria-label={t("saved.delete", { name: s.name })}
                  disabled={!loaded}
                  onClick={() => put.mutate(items.filter((x) => x.id !== s.id), { onSuccess: () => toast.success(t("saved.deleted")) })}
                >
                  <Trash2 size={14} aria-hidden="true" />
                </Button>
              </li>
            ))}
          </ul>
          <div className="mt-1 border-t border-border pt-1">
            <Button
              variant="ghost"
              size="sm"
              className="w-full justify-start"
              disabled={!loaded || items.length >= SAVED_MAX}
              onClick={() => {
                setName(defaultName.slice(0, 80));
                setOpen(false);
                setSaving(true);
              }}
            >
              <BookmarkPlus size={14} aria-hidden="true" />
              {t("saved.save")}…
            </Button>
          </div>
        </PopoverContent>
      </Popover>
      <Dialog open={saving} onOpenChange={setSaving}>
        <DialogContent>
          <DialogTitle>{t("saved.save")}</DialogTitle>
          <DialogDescription>{t("saved.nameHint")}</DialogDescription>
          <form
            className="grid gap-3"
            onSubmit={(e) => {
              e.preventDefault();
              submit();
            }}
          >
            <Field label={t("common.name")} htmlFor="saved-name">
              <Input id="saved-name" autoFocus maxLength={80} value={name} onChange={(e) => setName(e.target.value)} />
            </Field>
            <DialogFooter>
              <DialogClose asChild>
                <Button variant="outline">{t("common.cancel")}</Button>
              </DialogClose>
              <Button type="submit" disabled={!canSave}>
                {t("common.save")}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
