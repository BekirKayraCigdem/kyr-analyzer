import { useQuery } from "@tanstack/react-query";
import { Navigate, Outlet, useLocation } from "react-router";
import { ApiError, apiGet } from "../api/client";

export function AuthGate() {
  const loc = useLocation();
  const me = useQuery({
    queryKey: ["me"],
    queryFn: () => apiGet<{ data: { username: string } }>("/api/auth/me"),
    retry: false,
  });

  if (me.error instanceof ApiError && me.error.status === 401) {
    return <Navigate to={`/login?next=${encodeURIComponent(loc.pathname + loc.search)}`} replace />;
  }
  if (me.isError) {
    return (
      <div className="center-note">
        <p>Sunucuya ulaşılamadı.</p>
        <button onClick={() => me.refetch()}>Yeniden dene</button>
      </div>
    );
  }
  if (!me.data) return <div className="center-note">Yükleniyor…</div>;
  return <Outlet />;
}
