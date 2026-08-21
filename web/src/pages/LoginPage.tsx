import { useState } from "react";
import { AuthLayout } from "../components/AuthLayout";
import { CredentialsForm } from "../components/CredentialsForm";
import { api } from "../lib/api";

type LoginPageProps = {
  onComplete: (username: string) => void;
};

export function LoginPage({ onComplete }: LoginPageProps) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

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
      title="Return to continuity"
      description="Sign in with the local Operator account for this seigo installation."
    >
      <CredentialsForm action="Sign in" busy={busy} error={error} onSubmit={login} />
    </AuthLayout>
  );
}
