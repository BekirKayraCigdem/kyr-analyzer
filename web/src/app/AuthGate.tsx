import { Navigate, Outlet, useLocation } from "react-router";
import { ApiError } from "../api/client";
import { useMe } from "./useMe";

export function AuthGate() {
  const loc = useLocation();
  const me = useMe();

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
