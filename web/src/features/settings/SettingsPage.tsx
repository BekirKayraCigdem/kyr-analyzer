import { Settings } from "lucide-react";
import { useSearchParams } from "react-router";
import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";
import type { Envelope, SettingsSchema, SettingsState, SystemInfo } from "../../api/types";
import { AdminOnly } from "../../app/AdminOnly";
import { useMe } from "../../app/useMe";
import { Box } from "../../components/Box";
import { PageTitle } from "../../components/PageTitle";
import { CollectorHealth } from "./CollectorHealth";
import { DiskStatus } from "./DiskStatus";
import { BackupsTab } from "./BackupsTab";
import { UsersPage } from "../users/UsersPage";
import { GeoipSection } from "./GeoipSection";
import { SettingsForm } from "./SettingsForm";

type Tab = "general" | "users" | "backups";

export function SettingsPage({ initialTab = "general" }: { initialTab?: Tab }) {
  const { isAdmin, isViewer } = useMe();
  const [search, setSearch] = useSearchParams();
  const q = search.get("tab");
  const tab: Tab = q === "general" || q === "users" || q === "backups" ? q : initialTab; // sekme URL'de tutulur (?tab=)
  const setTab = (t: Tab) =>
    setSearch((prev) => {
      const p = new URLSearchParams(prev);
      if (t === "general") p.delete("tab");
      else p.set("tab", t);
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
      <PageTitle icon={Settings}>Ayarlar</PageTitle>
      <div role="tablist" className="tabs">
        <button type="button" role="tab" aria-selected={active === "general"} onClick={() => setTab("general")}>
          Genel
        </button>
        <AdminOnly>
          <button type="button" role="tab" aria-selected={active === "users"} onClick={() => setTab("users")}>
            Kullanıcılar
          </button>
          <button type="button" role="tab" aria-selected={active === "backups"} onClick={() => setTab("backups")}>
            Yedekler
          </button>
        </AdminOnly>
      </div>
      {active === "users" && <UsersPage />}
      {active === "backups" && <BackupsTab />}
      {active === "general" && (
        <>
      <Box title="Disk durumu" testId="disk-status" isLoading={sys.isLoading} error={sys.error} empty={!s}>
        {s && <DiskStatus sys={s} />}
      </Box>
      <Box
        title="Saklama ve toplama ayarları"
        testId="settings-form"
        isLoading={schema.isLoading || state.isLoading}
        error={sch && st ? null : (schema.error ?? state.error)}
        empty={!sch || !st}
      >
        {sch && st && (
          <>
            {state.error && <p className="muted">Ayarlar yenilenemedi: {state.error.message}</p>}
            <SettingsForm schema={sch} state={st} readOnly={isViewer} used={s?.tables.reduce((a, t) => a + t.on_disk, 0)} />
          </>
        )}
      </Box>
      <AdminOnly>
        <GeoipSection />
      </AdminOnly>
      <Box title="Toplayıcı sağlığı" isLoading={sys.isLoading} error={sys.error} empty={!s}>
        {s && <CollectorHealth sys={s} />}
      </Box>
        </>
      )}
    </section>
  );
}
