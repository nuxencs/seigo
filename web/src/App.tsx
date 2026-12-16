import { BrandMark } from "./components/BrandLogo";
import { Button } from "./components/Button";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Outlet } from "@tanstack/react-router";
import { lazy, Suspense } from "react";
import { api, type Bootstrap } from "./lib/api";
import { AuthContext } from "./lib/auth";
import { clearSession } from "./lib/session-cache";

const LoginPage = lazy(() => import("./pages/LoginPage").then((module) => ({ default: module.LoginPage })));
const SetupPage = lazy(() => import("./pages/SetupPage").then((module) => ({ default: module.SetupPage })));

export function App() {
  return <AuthenticatedApp />;
}

function AuthenticatedApp() {
  const queryClient = useQueryClient();
  const bootstrap = useQuery({
    queryKey: ["bootstrap"],
    queryFn: ({ signal }) => api.bootstrap(signal),
    staleTime: 30_000,
    retry: 1,
  });

  function setAuthenticated(username: string) {
    queryClient.setQueryData<Bootstrap>(["bootstrap"], (current) => ({
      ...current,
      setup_required: false,
      authenticated: true,
      username,
    }));
  }

  async function logout() {
    await api.logout();
    await clearSession(queryClient);
  }

  if (bootstrap.isPending) {
    return (
      <main className="boot-state" aria-live="polite">
        <div className="brand-mark"><BrandMark /></div>
        <p>Starting seigo...</p>
        <span className="loading-line" />
      </main>
    );
  }

  if (bootstrap.isError) {
    return (
      <main className="boot-state boot-state--error">
        <h1>Cannot reach seigo</h1>
        <p>{bootstrap.error.message}</p>
        <Button variant="primary" onClick={() => void bootstrap.refetch()} type="button">
          Try again
        </Button>
      </main>
    );
  }

  if (bootstrap.data.setup_required) {
    return <Suspense fallback={<BootState />}><SetupPage onComplete={setAuthenticated} /></Suspense>;
  }

  if (!bootstrap.data.authenticated) {
    return <Suspense fallback={<BootState />}><LoginPage onComplete={setAuthenticated} methods={bootstrap.data.login_methods} /></Suspense>;
  }

  return (
    <AuthContext.Provider value={{ username: bootstrap.data.username, logout }}>
      <Outlet />
    </AuthContext.Provider>
  );
}

function BootState() {
  return (
    <main className="boot-state" aria-live="polite">
      <div className="brand-mark"><BrandMark /></div>
      <p>Starting seigo...</p>
      <span className="loading-line" />
    </main>
  );
}
