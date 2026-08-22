import { useQuery } from "@tanstack/react-query";
import { Link, Outlet, useRouterState } from "@tanstack/react-router";
import {
  Activity,
  ArrowLeftRight,
  LayoutDashboard,
  LogOut,
  Monitor,
  Moon,
  Server,
  ScanSearch,
  Settings,
  Sun,
  UsersRound,
} from "lucide-react";
import { api } from "../lib/api";
import { m, useReducedMotion } from "motion/react";
import { useAuth } from "../lib/auth";
import { useTheme, type ThemePreference } from "../lib/theme-state";

const navigation = [
  { label: "Overview", icon: LayoutDashboard, to: "/" },
  { label: "Servers", icon: Server, to: "/connections" },
  { label: "People", icon: UsersRound, to: "/people" },
  { label: "Matches", icon: ScanSearch, to: "/matches" },
  { label: "Sync", icon: ArrowLeftRight, to: "/sync" },
  { label: "Activity", icon: Activity, to: "/activity" },
  { label: "Settings", icon: Settings, to: "/settings" },
] as const;

export function AppShell() {
  const { username, logout } = useAuth();
  const { preference, setPreference } = useTheme();
  const reduceMotion = useReducedMotion();
  const pathname = useRouterState({ select: (state) => state.location.pathname });
  const overview = useQuery({
    queryKey: ["overview"],
    queryFn: ({ signal }) => api.overview(signal),
    refetchInterval: 30_000,
  });
  const statusLabel = overview.isError ? "Status unavailable" : overview.data?.status.label ?? "Checking servers";
  const statusDetail = overview.isError ? "Open Overview for details." : overview.data?.status.detail ?? "Loading system status...";
  const statusState = overview.isError ? "degraded" : overview.data?.status.state ?? "checking";

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <Link className="sidebar__brand" to="/" aria-label="seigo overview">
          <span>seigo</span>
          <small>watch state sync</small>
        </Link>
        <nav aria-label="Main navigation">
          {navigation.map(({ label, icon: Icon, to }) => {
            const active = to === "/" ? pathname === "/" : pathname.startsWith(to);
            return (
              <Link
                activeOptions={{ exact: to === "/" }}
                activeProps={{ className: "sidebar-link sidebar-link--active" }}
                className="sidebar-link"
                key={to}
                to={to}
              >
                {active && <m.span className="sidebar-link__indicator" layoutId="active-navigation" transition={{ duration: reduceMotion ? 0.01 : 0.24, ease: [0.16, 1, 0.3, 1] }} />}
                <Icon aria-hidden="true" />
                <span>{label}</span>
              </Link>
            );
          })}
        </nav>
        <div className="sidebar__footer">
          <span>v0.1</span>
          <span>MIT</span>
        </div>
      </aside>

      <div className="workspace">
        <header className="topbar">
          <div className="topbar__status">
            <m.span
              animate={{ opacity: 1, scale: 1 }}
              aria-hidden="true"
              className={`status-dot status-dot--${statusState}`}
              initial={reduceMotion ? { opacity: 0.7 } : { opacity: 0.35, scale: 0.65 }}
              key={statusState}
              transition={{ duration: reduceMotion ? 0.1 : 0.2, ease: [0.16, 1, 0.3, 1] }}
            />
            <strong>{statusLabel}</strong>
            <span>{statusDetail}</span>
          </div>
          <div className="topbar__actions">
            <ThemeButton preference={preference} onChange={setPreference} />
            <span className="operator-name">{username}</span>
            <button aria-label="Sign out" className="icon-button" onClick={() => void logout()} type="button">
              <LogOut aria-hidden="true" />
            </button>
          </div>
        </header>
        <Outlet />
      </div>
    </div>
  );
}

const themeOrder: ThemePreference[] = ["system", "light", "dark"];

function ThemeButton({ preference, onChange }: { preference: ThemePreference; onChange: (value: ThemePreference) => void }) {
  const next = themeOrder[(themeOrder.indexOf(preference) + 1) % themeOrder.length];
  const Icon = preference === "dark" ? Moon : preference === "light" ? Sun : Monitor;
  return (
    <button
      aria-label={`Theme: ${preference}. Select ${next} theme.`}
      className="icon-button theme-button"
      onClick={() => onChange(next)}
      title={`Theme: ${preference}`}
      type="button"
    >
      <m.span animate={{ opacity: 1, rotate: 0, scale: 1 }} initial={{ opacity: 0, rotate: -12, scale: 0.8 }} key={preference}>
        <Icon aria-hidden="true" />
      </m.span>
    </button>
  );
}
