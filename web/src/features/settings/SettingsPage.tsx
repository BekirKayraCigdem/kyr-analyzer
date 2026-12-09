import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";
import type { Envelope, SettingsSchema, SettingsState, SystemInfo } from "../../api/types";
import { Box } from "../../components/Box";
import { CollectorHealth } from "./CollectorHealth";
import { DiskStatus } from "./DiskStatus";
import { SettingsForm } from "./SettingsForm";

export function SettingsPage() {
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
      <h2>Ayarlar</h2>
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
            <SettingsForm schema={sch} state={st} used={s?.tables.reduce((a, t) => a + t.on_disk, 0)} />
          </>
        )}
      </Box>
      <Box title="Toplayıcı sağlığı" isLoading={sys.isLoading} error={sys.error} empty={!s}>
        {s && <CollectorHealth sys={s} />}
      </Box>
    </section>
  );
}
