import { useState } from "react";
import { AuthLayout } from "../components/AuthLayout";
import { CredentialsForm } from "../components/CredentialsForm";
import { Button } from "../components/Button";
import { InlineMessage } from "../components/InlineMessage";
import { OpenIDIcon } from "../components/OpenIDIcon";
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
    <AuthLayout title="Sign in">
      {oidcError && <InlineMessage tone="error">{oidcError}</InlineMessage>}
      {methods.password_enabled && <CredentialsForm action="Sign in" busy={busy} error={error} onSubmit={login} />}
      {methods.oidc_enabled && methods.password_enabled && <div className="auth-divider">Or continue with</div>}
      {methods.oidc_enabled && <Button className="oidc-login-button" wide onClick={() => window.location.assign("/api/v1/oidc/start")}><OpenIDIcon /><span>Sign in with {methods.provider_name}</span></Button>}
    </AuthLayout>
  );
}
