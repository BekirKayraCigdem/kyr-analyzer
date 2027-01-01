import { lazy, Suspense, useEffect, useRef } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { SearchX } from "lucide-react";
import { Link, Route, Routes, useLocation, useNavigate } from "react-router";
import { onUnauthorized } from "../api/client";
import { Layout } from "../components/Layout";
import { EmptyState } from "../components/ui/states";
import { LoginPage } from "../features/login/LoginPage";
import { useT } from "../i18n";
import { AuthGate } from "./AuthGate";
import { PageSkeleton } from "./PageSkeleton";

// Sayfalar yol bazlı bölünür: ağır grafik kütüphaneleri yalnız onları kullanan sayfada yüklenir.
const DashboardPage = lazy(() => import("../features/dashboard/DashboardPage").then((m) => ({ default: m.DashboardPage })));
const OverviewPage = lazy(() => import("../features/overview/OverviewPage").then((m) => ({ default: m.OverviewPage })));
const LogsPage = lazy(() => import("../features/logs/LogsPage").then((m) => ({ default: m.LogsPage })));
const ThreatsPage = lazy(() => import("../features/threats/ThreatsPage").then((m) => ({ default: m.ThreatsPage })));
const AnomaliesPage = lazy(() => import("../features/anomalies/AnomaliesPage").then((m) => ({ default: m.AnomaliesPage })));
const IncidentsPage = lazy(() => import("../features/incidents/IncidentsPage").then((m) => ({ default: m.IncidentsPage })));
const IncidentPage = lazy(() => import("../features/incidents/IncidentPage").then((m) => ({ default: m.IncidentPage })));
const VpnPage = lazy(() => import("../features/vpn/VpnPage").then((m) => ({ default: m.VpnPage })));
const WebPage = lazy(() => import("../features/web/WebPage").then((m) => ({ default: m.WebPage })));
const BansPage = lazy(() => import("../features/bans/BansPage").then((m) => ({ default: m.BansPage })));
const ReportsPage = lazy(() => import("../features/reports/ReportsPage").then((m) => ({ default: m.ReportsPage })));
const DevicesPage = lazy(() => import("../features/devices/DevicesPage").then((m) => ({ default: m.DevicesPage })));
const HealthPage = lazy(() => import("../features/health/HealthPage").then((m) => ({ default: m.HealthPage })));
const PoliciesPage = lazy(() => import("../features/policies/PoliciesPage").then((m) => ({ default: m.PoliciesPage })));
const ChangesPage = lazy(() => import("../features/changes/ChangesPage").then((m) => ({ default: m.ChangesPage })));
const ExposedPage = lazy(() => import("../features/exposed/ExposedPage").then((m) => ({ default: m.ExposedPage })));
const AttackersPage = lazy(() => import("../features/attackers/AttackersPage").then((m) => ({ default: m.AttackersPage })));
const HostRiskPage = lazy(() => import("../features/hostrisk/HostRiskPage").then((m) => ({ default: m.HostRiskPage })));
const AccountsPage = lazy(() => import("../features/accounts/AccountsPage").then((m) => ({ default: m.AccountsPage })));
const UploadsPage = lazy(() => import("../features/uploads/UploadsPage").then((m) => ({ default: m.UploadsPage })));
const PosturePage = lazy(() => import("../features/posture/PosturePage").then((m) => ({ default: m.PosturePage })));
const SettingsPage = lazy(() => import("../features/settings/SettingsPage").then((m) => ({ default: m.SettingsPage })));
const SecurityPage = lazy(() => import("../features/account/SecurityPage").then((m) => ({ default: m.SecurityPage })));
const UpdatePage = lazy(() => import("../features/update/UpdatePage").then((m) => ({ default: m.UpdatePage })));

// Her sayfa kendi Suspense sınırında: yüklenirken düzen (kenar çubuğu, üst çubuk) yerinde kalır.
const page = (el: React.ReactNode) => <Suspense fallback={<PageSkeleton />}>{el}</Suspense>;

// Herhangi bir istek 401 alırsa önbelleği temizleyip giriş ekranına döner.
export function SessionGuard() {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const loc = useLocation();
  const here = useRef(loc);
  here.current = loc;

  useEffect(() => {
    onUnauthorized(() => {
      const { pathname, search } = here.current;
      if (pathname !== "/login") {
        navigate(`/login?next=${encodeURIComponent(pathname + search)}`, { replace: true });
      }
      qc.clear();
    });
  }, [navigate, qc]);
  return null;
}

function NotFound() {
  const { t } = useT();
  return (
    <section className="page grid content-start gap-4">
      <EmptyState icon={<SearchX size={24} />} title={t("app.notFound")} body={t("app.notFound.body")} action={<Link to="/">{t("app.notFound.home")}</Link>} />
    </section>
  );
}

export function AppRoutes() {
  return (
    <>
      <SessionGuard />
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route element={<AuthGate />}>
          <Route element={<Layout />}>
            <Route index element={page(<DashboardPage />)} />
            <Route path="panel" element={page(<OverviewPage />)} />
            <Route path="logs" element={page(<LogsPage />)} />
            <Route path="threats" element={page(<ThreatsPage />)} />
            <Route path="anomalies" element={page(<AnomaliesPage />)} />
            <Route path="incidents" element={page(<IncidentsPage />)} />
            <Route path="incidents/:id" element={page(<IncidentPage />)} />
            <Route path="vpn" element={page(<VpnPage />)} />
            <Route path="web" element={page(<WebPage />)} />
            <Route path="bans" element={page(<BansPage />)} />
            <Route path="reports" element={page(<ReportsPage />)} />
            <Route path="devices" element={page(<DevicesPage />)} />
            <Route path="health" element={page(<HealthPage />)} />
            <Route path="policies" element={page(<PoliciesPage />)} />
            <Route path="changes" element={page(<ChangesPage />)} />
            <Route path="exposed" element={page(<ExposedPage />)} />
            <Route path="attackers" element={page(<AttackersPage />)} />
            <Route path="hosts" element={page(<HostRiskPage />)} />
            <Route path="accounts" element={page(<AccountsPage />)} />
            <Route path="uploads" element={page(<UploadsPage />)} />
            <Route path="posture" element={page(<PosturePage />)} />
            <Route path="settings" element={page(<SettingsPage />)} />
            <Route path="account/security" element={page(<SecurityPage />)} />
            <Route path="update" element={page(<UpdatePage />)} />
            <Route path="settings/users" element={page(<SettingsPage initialTab="users" />)} />
            <Route path="*" element={<NotFound />} />
          </Route>
        </Route>
      </Routes>
    </>
  );
}
