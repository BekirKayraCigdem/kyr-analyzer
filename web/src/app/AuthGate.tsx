import { Navigate, Outlet, useLocation } from "react-router";
import { ApiError } from "../api/client";
import { useT } from "../i18n";
import { useMe } from "./useMe";

export function AuthGate() {
  const loc = useLocation();
  const me = useMe();
  const { t } = useT();

  if (me.error instanceof ApiError && me.error.status === 401) {
    return <Navigate to={`/login?next=${encodeURIComponent(loc.pathname + loc.search)}`} replace />;
  }
  if (me.isError) {
    return (
      <div className="center-note">
        <p>{t("auth.unreachable")}</p>
        <button onClick={() => me.refetch()}>{t("common.retryShort")}</button>
      </div>
    );
  }
  if (!me.data) return <div className="center-note">{t("common.loading")}</div>;
  return <Outlet />;
}
