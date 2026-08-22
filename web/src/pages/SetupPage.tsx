import { useState } from "react";
import { AuthLayout } from "../components/AuthLayout";
import { CredentialsForm } from "../components/CredentialsForm";
import { api } from "../lib/api";

type SetupPageProps = {
  onComplete: (username: string) => void;
};

export function SetupPage({ onComplete }: SetupPageProps) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function setup(username: string, password: string) {
    setBusy(true);
    setError("");
    try {
      const session = await api.setup(username, password);
      onComplete(session.username);
    } catch (requestError) {
      setError(requestError instanceof Error ? requestError.message : "The account could not be created.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <AuthLayout
      title="Create administrator"
      description="This account manages seigo. You can link several media-server users after setup."
    >
      <CredentialsForm action="Create account" busy={busy} confirmPassword error={error} onSubmit={setup} />
    </AuthLayout>
  );
}
