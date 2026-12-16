import { Settings } from "lucide-react";
import { useSearchParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";
import type { Envelope, SettingsSchema, SettingsState, SystemInfo } from "../../api/types";
import { AdminOnly } from "../../app/AdminOnly";
import { useMe } from "../../app/useMe";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { Box } from "../../components/Box";
import { PageTitle } from "../../components/PageTitle";
import { CollectorHealth } from "./CollectorHealth";
import { DiskStatus } from "./DiskStatus";
import { AlertsTab } from "./AlertsTab";
import { BackupsTab } from "./BackupsTab";
import { UsersPage } from "../users/UsersPage";
import { GeoipSection } from "./GeoipSection";
import { SettingsForm } from "./SettingsForm";

type Tab = "general" | "users" | "backups" | "alerts";

export function SettingsPage({ initialTab = "general" }: { initialTab?: Tab }) {
  const { t, lang } = useT();
  const { isAdmin, isViewer } = useMe();
  const [search, setSearch] = useSearchParams();
  const q = search.get("tab");
  const tab: Tab = q === "general" || q === "users" || q === "backups" || q === "alerts" ? q : initialTab; // sekme URL'de tutulur (?tab=)
  const setTab = (t: Tab) =>
    setSearch((prev) => {
      const p = new URLSearchParams(prev);
      if (t === "general" && initialTab === "general") p.delete("tab");
      else p.set("tab", t); // /settings/users üzerinde de açık ?tab=general yazılır
      return p;
    });
  // Yönetici olmayan kullanıcı yönetici sekmesine düşmez.
  const active: Tab = tab !== "general" && !isAdmin ? "general" : tab;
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
  return (
    <section className="page settings">
      <PageTitle icon={Settings}>{t("nav.settings")}</PageTitle>
      <div role="tablist" className="tabs">
        <button type="button" role="tab" aria-selected={active === "general"} onClick={() => setTab("general")}>
          {t("nav.sub.general")}
        </button>
        <AdminOnly>
          <button type="button" role="tab" aria-selected={active === "users"} onClick={() => setTab("users")}>
            {t("nav.sub.users")}
          </button>
          <button type="button" role="tab" aria-selected={active === "backups"} onClick={() => setTab("backups")}>
            {t("nav.sub.backups")}
          </button>
          <button type="button" role="tab" aria-selected={active === "alerts"} onClick={() => setTab("alerts")}>
            {t("nav.sub.alerts")}
          </button>
        </AdminOnly>
      </div>
      {active === "users" && <UsersPage />}
      {active === "backups" && <BackupsTab />}
      {active === "alerts" && <AlertsTab />}
      {active === "general" && (
        <>
      <Box title={t("settings.diskTitle")} testId="disk-status" isLoading={sys.isLoading} error={sys.error} empty={!s}>
        {s && <DiskStatus sys={s} />}
      </Box>
      <Box
        title={t("settings.formTitle")}
        testId="settings-form"
        isLoading={schema.isLoading || state.isLoading}
        error={sch && st ? null : (schema.error ?? state.error)}
        empty={!sch || !st}
      >
        {sch && st && (
          <>
            {state.error && <p className="muted">{t("settings.refreshFailed", { msg: translateServerMessage(state.error.message, lang) })}</p>}
            <SettingsForm schema={sch} state={st} readOnly={isViewer} used={s?.tables.reduce((a, t) => a + t.on_disk, 0)} />
          </>
        )}
      </Box>
      <AdminOnly>
        <GeoipSection />
      </AdminOnly>
      <Box title={t("settings.collectorTitle")} isLoading={sys.isLoading} error={sys.error} empty={!s}>
        {s && <CollectorHealth sys={s} />}
      </Box>
        </>
      )}
    </section>
  );
}
