import { useQuery } from "@tanstack/react-query";
import { Link, Outlet, useRouterState } from "@tanstack/react-router";
import {
  Activity,
  ArrowLeftRight,
  LayoutDashboard,
  LogOut,
  Monitor,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  Server,
  ScanSearch,
  Settings,
  Sun,
  UsersRound,
} from "lucide-react";
import { api } from "../lib/api";
import { useState } from "react";
import { m, useReducedMotion } from "motion/react";
import { useAuth } from "../lib/auth";
import { useTheme, type ThemePreference } from "../lib/theme-state";
import { useToast } from "../lib/toast-context";
import { WorkingIcon } from "./WorkingIcon";

const sidebarStorageKey = "seigo-sidebar-collapsed";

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
  const { pushToast } = useToast();
  const [signingOut, setSigningOut] = useState(false);
  const [collapsed, setCollapsed] = useState(() => {
    try {
      return window.localStorage.getItem(sidebarStorageKey) === "true";
    } catch {
      return false;
    }
  });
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

  function toggleSidebar() {
    const next = !collapsed;
    setCollapsed(next);
    try {
      window.localStorage.setItem(sidebarStorageKey, String(next));
    } catch {
      // The sidebar still works when the browser blocks local storage.
    }
  }

  async function signOut() {
    setSigningOut(true);
    try {
      await logout();
    } catch {
      pushToast("Could not sign out. Try again.", { tone: "error" });
    } finally {
      setSigningOut(false);
    }
  }

  return (
    <div className={`app-shell${collapsed ? " app-shell--collapsed" : ""}`}>
      <aside className="sidebar">
        <Link className="sidebar__brand" to="/" aria-label="seigo overview">
          <span aria-hidden="true">s<span className="sidebar__brand-rest">eigo</span></span>
          <small>watch state sync</small>
        </Link>
        <nav aria-label="Main navigation" id="sidebar-navigation">
          {navigation.map(({ label, icon: Icon, to }) => {
            const active = to === "/" ? pathname === "/" : pathname.startsWith(to);
            return (
              <Link
                activeOptions={{ exact: to === "/" }}
                activeProps={{ className: "sidebar-link sidebar-link--active" }}
                aria-label={label}
                className="sidebar-link"
                key={to}
                to={to}
                title={collapsed ? label : undefined}
              >
                {active && <m.span className="sidebar-link__indicator" layoutId="active-navigation" transition={{ duration: reduceMotion ? 0.01 : 0.24, ease: [0.16, 1, 0.3, 1] }} />}
                <span className="sidebar-link__icon"><Icon aria-hidden="true" /></span>
                <span className="sidebar-link__label">{label}</span>
              </Link>
            );
          })}
        </nav>
        <div className="sidebar__footer">
          <div className="sidebar__session">
            <span className="sidebar__username" title={username}>{username}</span>
            <button aria-busy={signingOut} aria-label="Sign out" className="icon-button sidebar__button sidebar__logout" disabled={signingOut} onClick={() => void signOut()} title={`Sign out (${username})`} type="button">
              {signingOut ? <WorkingIcon active /> : <LogOut aria-hidden="true" />}
            </button>
            <button aria-controls="sidebar-navigation" aria-expanded={!collapsed} aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"} className="icon-button sidebar__button sidebar__toggle" onClick={toggleSidebar} title={collapsed ? "Expand sidebar" : "Collapse sidebar"} type="button">
              {collapsed ? <PanelLeftOpen aria-hidden="true" /> : <PanelLeftClose aria-hidden="true" />}
            </button>
          </div>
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
