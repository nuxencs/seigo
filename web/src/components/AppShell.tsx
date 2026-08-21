import type { ReactNode } from "react";
import { NavLink } from "react-router-dom";
import {
  Activity,
  ArrowLeftRight,
  Database,
  LogOut,
  RadioTower,
  Settings,
  ShieldCheck,
  UsersRound,
} from "lucide-react";

type AppShellProps = {
  username: string;
  statusLabel: string;
  statusDetail: string;
  primaryAction?: ReactNode;
  children: ReactNode;
  onLogout: () => Promise<void>;
};

const navigation = [
  { label: "Continuity", compactLabel: "Home", icon: RadioTower, to: "/" },
  { label: "Connections", compactLabel: "Servers", icon: Database, to: "/connections" },
  { label: "People", compactLabel: "People", icon: UsersRound, to: "/people" },
  { label: "Matches", compactLabel: "Matches", icon: ShieldCheck, to: "/matches" },
  { label: "Sync", compactLabel: "Sync", icon: ArrowLeftRight, to: "/sync" },
  { label: "Activity", compactLabel: "Activity", icon: Activity, to: "/activity" },
  { label: "Settings", compactLabel: "Settings", icon: Settings, to: "/settings" },
];

export function AppShell({ username, statusLabel, statusDetail, primaryAction, children, onLogout }: AppShellProps) {
  return (
    <div className="app-shell">
      <aside className="rail">
        <div className="rail__wordmark">seigo</div>
        <nav aria-label="Primary">
          {navigation.map(({ label, compactLabel, icon: Icon, to }) => (
            <NavLink
              aria-label={label}
              className={({ isActive }) => `rail-link${isActive ? " rail-link--active" : ""}`}
              end={to === "/"}
              key={label}
              to={to}
            >
              <Icon aria-hidden="true" />
              <span className="rail-link__label">{label}</span>
              <span className="rail-link__label rail-link__label--compact">{compactLabel}</span>
            </NavLink>
          ))}
        </nav>
        <div className="rail__footer">
          <span className="build-label">v0.1 · MIT</span>
        </div>
      </aside>

      <div className="workspace">
        <header className="status-bar">
          <div className="status-bar__state">
            <span className="status-pulse" aria-hidden="true" />
            <strong>{statusLabel}</strong>
            <span className="status-divider" />
            <span>{statusDetail}</span>
          </div>
          <div className="status-bar__actions">
            {primaryAction}
            <div className="operator-menu">
              <span><small>Operator</small>{username}</span>
              <button aria-label="Sign out" className="icon-button icon-button--dark" onClick={onLogout} type="button">
                <LogOut aria-hidden="true" />
              </button>
            </div>
          </div>
        </header>
        {children}
      </div>
    </div>
  );
}
