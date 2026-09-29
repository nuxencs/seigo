import { useState } from "react";
import { AuthLayout } from "../components/AuthLayout";
import { CredentialsForm } from "../components/CredentialsForm";
import { Button } from "../components/Button";
import { InlineMessage } from "../components/InlineMessage";
import { api, type LoginMethods } from "../lib/api";
import { oidcErrorMessage } from "../lib/oidc";

type LoginPageProps = {
  onComplete: (username: string) => void;
  methods?: LoginMethods;
};

export function LoginPage({ onComplete, methods = { password_enabled: true, oidc_enabled: false, provider_name: "" } }: LoginPageProps) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [oidcError] = useState(() => typeof window === "undefined" ? "" : oidcErrorMessage(new URLSearchParams(window.location.search).get("oidc_error")));

  async function login(username: string, password: string) {
    setBusy(true);
    setError("");
    try {
      const session = await api.login(username, password);
      onComplete(session.username);
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "Sign-in failed.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <AuthLayout
      title="Sign in"
      description="Use the administrator account for this seigo installation."
    >
      {oidcError && <InlineMessage tone="error">{oidcError}</InlineMessage>}
      {methods.oidc_enabled && <Button className="oidc-login-button" variant="primary" wide onClick={() => window.location.assign("/api/v1/oidc/start")}>Sign in with {methods.provider_name}</Button>}
      {methods.oidc_enabled && methods.password_enabled && <p className="auth-alternative">Or use your administrator password</p>}
      {methods.password_enabled && <CredentialsForm action="Sign in" busy={busy} error={error} onSubmit={login} />}
    </AuthLayout>
  );
}
