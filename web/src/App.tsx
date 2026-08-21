import { useEffect, useState } from "react";
import { Navigate, Route, Routes } from "react-router-dom";
import { api, type Bootstrap } from "./lib/api";
import { LoginPage } from "./pages/LoginPage";
import { ConnectionsPage } from "./pages/ConnectionsPage";
import { OverviewPage } from "./pages/OverviewPage";
import { PeoplePage } from "./pages/PeoplePage";
import { MatchesPage } from "./pages/MatchesPage";
import { SyncPage } from "./pages/SyncPage";
import { SetupPage } from "./pages/SetupPage";
import { SettingsPage } from "./pages/SettingsPage";
import { ActivityPage } from "./pages/ActivityPage";

type AppState =
  | { kind: "loading" }
  | { kind: "error"; message: string }
  | { kind: "ready"; bootstrap: Bootstrap };

export function App() {
  const [state, setState] = useState<AppState>({ kind: "loading" });

  const loadBootstrap = () => {
    const controller = new AbortController();
    setState({ kind: "loading" });
    api
      .bootstrap(controller.signal)
      .then((bootstrap) => setState({ kind: "ready", bootstrap }))
      .catch((error: unknown) => {
        if (error instanceof DOMException && error.name === "AbortError") return;
        setState({
          kind: "error",
          message: error instanceof Error ? error.message : "seigo could not reach its backend.",
        });
      });
    return controller;
  };

  useEffect(() => {
    const controller = new AbortController();
    api
      .bootstrap(controller.signal)
      .then((bootstrap) => setState({ kind: "ready", bootstrap }))
      .catch((error: unknown) => {
        if (error instanceof DOMException && error.name === "AbortError") return;
        setState({
          kind: "error",
          message: error instanceof Error ? error.message : "seigo could not reach its backend.",
        });
      });
    return () => controller.abort();
  }, []);

  if (state.kind === "loading") {
    return (
      <main className="boot-state" aria-live="polite">
        <div className="brand-mark">s</div>
        <p>Checking continuity</p>
        <span className="loading-line" />
      </main>
    );
  }

  if (state.kind === "error") {
    return (
      <main className="boot-state boot-state--error">
        <h1>seigo is not ready</h1>
        <p>{state.message}</p>
        <button className="button button--primary" onClick={loadBootstrap} type="button">
          Try again
        </button>
      </main>
    );
  }

  const { bootstrap } = state;
  const onAuthenticated = (username: string) =>
    setState({
      kind: "ready",
      bootstrap: { setup_required: false, authenticated: true, username },
    });
  const onLogout = () =>
    setState({
      kind: "ready",
      bootstrap: { setup_required: false, authenticated: false, username: "" },
    });

  if (bootstrap.setup_required) {
    return (
      <Routes>
        <Route path="*" element={<SetupPage onComplete={onAuthenticated} />} />
      </Routes>
    );
  }

  if (!bootstrap.authenticated) {
    return (
      <Routes>
        <Route path="*" element={<LoginPage onComplete={onAuthenticated} />} />
      </Routes>
    );
  }

  return (
    <Routes>
      <Route path="/" element={<OverviewPage username={bootstrap.username} onLogout={onLogout} />} />
      <Route path="/connections" element={<ConnectionsPage username={bootstrap.username} onLogout={onLogout} />} />
      <Route path="/people" element={<PeoplePage username={bootstrap.username} onLogout={onLogout} />} />
      <Route path="/matches" element={<MatchesPage username={bootstrap.username} onLogout={onLogout} />} />
      <Route path="/sync" element={<SyncPage username={bootstrap.username} onLogout={onLogout} />} />
      <Route path="/settings" element={<SettingsPage username={bootstrap.username} onLogout={onLogout} />} />
      <Route path="/activity" element={<ActivityPage username={bootstrap.username} onLogout={onLogout} />} />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}
