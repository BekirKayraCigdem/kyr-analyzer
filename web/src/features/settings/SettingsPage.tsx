import { Activity, Database, HardDrive, Settings, SlidersHorizontal } from "lucide-react";
import type { LucideIcon } from "lucide-react";
import { useSearchParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";
import type { Envelope, SettingsSchema, SettingsState, SystemInfo } from "../../api/types";
import { AdminOnly } from "../../app/AdminOnly";
import { useMe } from "../../app/useMe";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { Panel } from "../../components/Panel";
import { PageHeader } from "../../components/ui/page-header";
import { CollectorHealth } from "./CollectorHealth";
import { DiskStatus } from "./DiskStatus";
import { AlertsTab } from "./AlertsTab";
import { DirectoryTab } from "./DirectoryTab";
import { StorageTab } from "./StorageTab";
import { BackupsTab } from "./BackupsTab";
import { AdminSessions } from "./AdminSessions";
import { AuditTab } from "../audit/AuditTab";
import { UsersPage } from "../users/UsersPage";
import { GeoipSection } from "./GeoipSection";
import { SettingsForm } from "./SettingsForm";

type Tab = "general" | "storage" | "users" | "backups" | "directory" | "alerts" | "sessions" | "audit";

// Genel sekmesinin bölümleri: sol alt gezinti her birine odak taşır (ve görünür alana kaydırır).
const SECTIONS: { id: string; label: TKey; icon: LucideIcon; adminOnly?: boolean }[] = [
  { id: "settings-disk", label: "settings.diskTitle", icon: HardDrive },
  { id: "settings-form", label: "settings.formTitle", icon: SlidersHorizontal },
  { id: "settings-geoip", label: "geoip.title", icon: Database, adminOnly: true },
  { id: "settings-collector", label: "settings.collectorTitle", icon: Activity },
];

const TAB_CLS =
  "h-8 shrink-0 whitespace-nowrap rounded-control border-0 bg-transparent px-3 py-0 text-sm font-medium text-muted shadow-none transition-colors hover:bg-transparent hover:text-fg focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent aria-selected:bg-surface aria-selected:text-fg aria-selected:shadow-[var(--shadow-card)]";

function SubNav({ visible }: { visible: typeof SECTIONS }) {
  const { t } = useT();
  const go = (id: string) => {
    const el = document.getElementById(id);
    if (!el) return;
    el.focus({ preventScroll: true });
    // Hareket azaltma tercihi: animasyonsuz atlanır.
    const calm = typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    el.scrollIntoView?.({ behavior: calm ? "auto" : "smooth", block: "start" });
  };
  return (
    <nav aria-label={t("settings.sections")} className="settings-subnav md:sticky md:top-20 md:self-start">
      <ul className="m-0 flex list-none gap-1 overflow-x-auto p-0 md:flex-col">
        {visible.map((x) => (
          <li key={x.id} className="shrink-0">
            <button
              type="button"
              onClick={() => go(x.id)}
              className="flex h-auto min-h-9 w-full items-center gap-2 rounded-control border-0 bg-transparent px-2.5 py-1.5 text-left text-sm leading-snug text-muted shadow-none transition-colors hover:bg-surface-2 hover:text-fg focus-visible:outline-2 focus-visible:outline-accent"
            >
              <x.icon size={14} aria-hidden="true" className="shrink-0" />
              {t(x.label)}
            </button>
          </li>
        ))}
      </ul>
    </nav>
  );
}

export function SettingsPage({ initialTab = "general" }: { initialTab?: Tab }) {
  const { t, lang } = useT();
  const { isAdmin, isViewer } = useMe();
  const [search, setSearch] = useSearchParams();
  const q = search.get("tab");
  const tab: Tab = q === "general" || q === "storage" || q === "users" || q === "backups" || q === "directory" || q === "alerts" || q === "sessions" || q === "audit" ? q : initialTab; // sekme URL'de tutulur (?tab=)
  const setTab = (t: Tab) =>
    setSearch((prev) => {
      const p = new URLSearchParams(prev);
      if (t === "general" && initialTab === "general") p.delete("tab");
      else p.set("tab", t); // /settings/users üzerinde de açık ?tab=general yazılır
      return p;
    });
  // Yönetici olmayan kullanıcı yönetici sekmesine düşmez.
  const active: Tab = tab !== "general" && tab !== "storage" && !isAdmin ? "general" : tab;
  const schema = useQuery({
    queryKey: ["settings-schema"],
    queryFn: () => apiGet<{ data: SettingsSchema }>("/api/settings/schema"),
    staleTime: Infinity,
    retry: false,
  });
  // Yalnız sayfa açıkken (bileşen bağlıyken) 5 sn'de bir sorgulanır.
  const state = useQuery({
    queryKey: ["settings"],
    queryFn: () => apiGet<{ data: SettingsState }>("/api/settings"),
    refetchInterval: 5000,
    retry: false,
  });
  const sys = useQuery({
    queryKey: ["system-settings"],
    queryFn: () => apiGet<Envelope<SystemInfo>>("/api/system"),
    refetchInterval: 10_000,
    retry: false,
  });
  const s = sys.data?.data;
  const sch = schema.data?.data;
  const st = state.data?.data;
  const tabBtn = (id: Tab, label: TKey) => (
    <button type="button" role="tab" aria-selected={active === id} className={TAB_CLS} onClick={() => setTab(id)}>
      {t(label)}
    </button>
  );
  const visible = SECTIONS.filter((x) => !x.adminOnly || isAdmin);
  return (
    <section className="page settings grid gap-4">
      <PageHeader icon={Settings} title={t("nav.settings")} summary={t("settings.summary")} />
      <div role="tablist" className="flex max-w-full gap-1 justify-self-start overflow-x-auto rounded-control bg-surface-2 p-1">
        {tabBtn("general", "nav.sub.general")}
        {tabBtn("storage", "nav.sub.storage")}
        <AdminOnly>
          {tabBtn("users", "nav.sub.users")}
          {tabBtn("backups", "nav.sub.backups")}
          {tabBtn("directory", "nav.sub.directory")}
          {tabBtn("alerts", "nav.sub.alerts")}
          {tabBtn("sessions", "nav.sub.sessions")}
          {tabBtn("audit", "nav.sub.audit")}
        </AdminOnly>
      </div>
      {active === "storage" && <StorageTab onOpenRetention={() => setTab("general")} />}
      {active === "users" && <UsersPage />}
      {active === "backups" && <BackupsTab />}
      {active === "directory" && <DirectoryTab />}
      {active === "alerts" && <AlertsTab />}
      {active === "sessions" && <AdminSessions />}
      {active === "audit" && <AuditTab />}
      {active === "general" && (
        <div className="grid gap-4 md:grid-cols-[200px_minmax(0,1fr)]">
          <SubNav visible={visible} />
          <div className="grid min-w-0 gap-4">
            <Panel title={t("settings.diskTitle")} id="settings-disk" tabIndex={-1} testId="disk-status" isLoading={sys.isLoading} error={sys.error} onRetry={() => void sys.refetch()} empty={!s}>
              {s && <DiskStatus sys={s} />}
            </Panel>
            <Panel
              title={t("settings.formTitle")}
              id="settings-form"
              tabIndex={-1}
              testId="settings-form"
              bodyClassName="p-0"
              isLoading={schema.isLoading || state.isLoading}
              error={sch && st ? null : (schema.error ?? state.error)}
              onRetry={() => {
                void schema.refetch();
                void state.refetch();
              }}
              empty={!sch || !st}
            >
              {sch && st && (
                <>
                  {state.error && (
                    <p role="status" className="m-0 px-4 pt-3 text-sm text-muted">
                      {t("settings.refreshFailed", { msg: translateServerMessage(state.error.message, lang) })}
                    </p>
                  )}
                  <SettingsForm schema={sch} state={st} readOnly={isViewer} used={s?.tables.reduce((a, t) => a + t.on_disk, 0)} />
                </>
              )}
            </Panel>
            <AdminOnly>
              <GeoipSection />
            </AdminOnly>
            <Panel title={t("settings.collectorTitle")} id="settings-collector" tabIndex={-1} testId="collector-panel" bodyClassName="p-0 pt-3" isLoading={sys.isLoading} error={sys.error} onRetry={() => void sys.refetch()} empty={!s}>
              {s && <CollectorHealth sys={s} />}
            </Panel>
          </div>
        </div>
      )}
    </section>
  );
}
