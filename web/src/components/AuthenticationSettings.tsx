import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { KeyRound } from "lucide-react";
import { useEffect, useState, type FormEvent } from "react";
import { api, type AuthenticationSettings as Settings, type Bootstrap } from "../lib/api";
import { oidcErrorMessage } from "../lib/oidc";
import { useToast } from "../lib/toast-context";
import { Button } from "./Button";
import { InlineMessage } from "./InlineMessage";
import { PanelHeader } from "./PanelHeader";
import { StatefulButton } from "./StatefulButton";
import { Toggle } from "./Toggle";
import { WorkingIcon } from "./WorkingIcon";
import "./authentication-settings.css";

export function AuthenticationSettings() {
  const settings = useQuery({ queryKey: ["authentication"], queryFn: ({ signal }) => api.authentication(signal) });
  return <section className="panel authentication-panel" aria-labelledby="authentication-title">
    <PanelHeader id="authentication-title" title={<><KeyRound aria-hidden="true" /> Administrator login</>} />
    {settings.isPending && <div className="authentication-content" role="status">Loading login settings...</div>}
    {settings.isError && <div className="authentication-content"><InlineMessage tone="error" actions={<Button onClick={() => void settings.refetch()}>Try again</Button>}>{settings.error.message}</InlineMessage></div>}
    {settings.data && <AuthenticationForm settings={settings.data} />}
  </section>;
}

function AuthenticationForm({ settings }: { settings: Settings }) {
  const queryClient = useQueryClient();
  const { pushToast } = useToast();
  const [name, setName] = useState(settings.oidc?.name ?? "OpenID Connect");
  const [issuer, setIssuer] = useState(settings.oidc?.issuer_url ?? "");
  const [clientID, setClientID] = useState(settings.oidc?.client_id ?? "");
  const [secret, setSecret] = useState("");
  const [publicURL, setPublicURL] = useState(settings.oidc?.public_url ?? window.location.origin);
  const managed = settings.source === "environment";
  const callbackURL = `${publicURL.trim().replace(/\/$/, "")}/api/v1/oidc/callback`;
  useEffect(() => {
    const url = new URL(window.location.href);
    const callbackError = oidcErrorMessage(url.searchParams.get("oidc_error"));
    if (callbackError) pushToast(`${callbackError} Your previous login settings remain active.`, { tone: "error" });
    else if (url.searchParams.get("oidc") === "linked") pushToast("OIDC login is connected. Previous sessions have ended.");
    if (url.searchParams.has("oidc") || url.searchParams.has("oidc_error")) {
      url.searchParams.delete("oidc");
      url.searchParams.delete("oidc_error");
      window.history.replaceState(window.history.state, "", url);
    }
  }, [pushToast]);
  const link = useMutation({
    mutationFn: api.linkOIDC,
    onSuccess: ({ authorization_url }) => window.location.assign(authorization_url),
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const password = useMutation({
    mutationFn: api.setPasswordLogin,
    onSuccess: (next) => {
      queryClient.setQueryData(["authentication"], next);
      queryClient.setQueryData<Bootstrap>(["bootstrap"], (current) => current ? {
        ...current, login_methods: { password_enabled: next.password_enabled, oidc_enabled: next.oidc !== null, provider_name: next.oidc?.name ?? "" },
      } : current);
      pushToast(next.password_enabled ? "Password login enabled." : "Password login disabled. Password sessions have ended.");
    },
    onError: (error) => pushToast(error.message, { tone: "error" }),
  });
  const canDisablePassword = settings.session_method === "oidc" && settings.oidc !== null;

  function connect(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    link.mutate({ name: name.trim(), issuer_url: issuer.trim(), client_id: clientID.trim(), client_secret: secret, public_url: publicURL.trim() });
  }

  async function copyCallback() {
    try { await navigator.clipboard.writeText(callbackURL); pushToast("Callback URL copied."); }
    catch { pushToast("Could not copy the URL. Select and copy it manually.", { tone: "error" }); }
  }

  return <div className="authentication-content">
    {managed ? <InlineMessage tone="info">Environment variables control these settings. Remove all seven authentication variables, including <code>SEIGO_PASSWORD_LOGIN_ENABLED</code>, to restore the saved settings. Use server recovery if no login method remains.</InlineMessage> : <p className="authentication-description">Connect one identity provider to this administrator account. Only the linked identity can sign in.</p>}
    <form onSubmit={connect}>
      <fieldset disabled={managed || link.isPending || password.isPending} className="authentication-fields">
        <legend className="sr-only">OIDC provider</legend>
        <label><span>Provider name</span><input value={name} onChange={(event) => setName(event.target.value)} maxLength={80} required autoComplete="off" /></label>
        <label><span>Issuer URL</span><input value={issuer} onChange={(event) => setIssuer(event.target.value)} placeholder="https://identity.example.com" type="url" required autoComplete="off" /><small>Use the issuer from your provider's OIDC discovery configuration.</small></label>
        <label><span>Client ID</span><input value={clientID} onChange={(event) => setClientID(event.target.value)} required autoComplete="off" /></label>
        <label><span>Client secret</span><input value={secret} onChange={(event) => setSecret(event.target.value)} type="password" autoComplete="new-password" required={!settings.oidc?.secret_configured || issuer !== settings.oidc.issuer_url || clientID !== settings.oidc.client_id} placeholder={settings.oidc?.secret_configured ? "Saved. Leave blank to keep it." : "Client secret from your provider"} /><small>Saved secrets are encrypted and are never shown here.</small></label>
        <label className="authentication-wide"><span>Seigo URL</span><input value={publicURL} onChange={(event) => setPublicURL(event.target.value)} type="url" required autoComplete="url" /><small>The browser address of this installation. Use HTTPS, or HTTP on loopback for local tests.</small></label>
      </fieldset>
      <label className="authentication-callback"><span>Callback URL</span><div><input aria-label="Callback URL" readOnly value={callbackURL} /><Button onClick={() => void copyCallback()}>Copy</Button></div><small>Register this exact URL with your provider before you connect.</small></label>
      {!managed && <div className="authentication-actions"><StatefulButton type="submit" variant="primary" active={link.isPending} disabled={link.isPending || password.isPending} activeContent={<><WorkingIcon active /> Connecting...</>} idleContent={settings.oidc ? "Verify and replace connection" : "Connect identity provider"} /><p>Your current login stays active until the new provider login succeeds.</p></div>}
    </form>
    {settings.oidc && <dl className="authentication-identity"><div><dt>Linked administrator subject</dt><dd><code>{settings.oidc.subject}</code></dd></div></dl>}
    <div className="authentication-password">
      <Toggle label="Allow password login" checked={settings.password_enabled} busy={password.isPending} disabled={managed || link.isPending || (settings.password_enabled ? !canDisablePassword : !settings.password_configured)} onChange={(event) => password.mutate(event.target.checked)} />
      {!managed && settings.password_enabled && !canDisablePassword && <p>{settings.oidc ? <>Sign in with {settings.oidc.name} before disabling password login. <Button size="compact" onClick={() => window.location.assign("/api/v1/oidc/start")}>Sign in with {settings.oidc.name}</Button></> : "Connect an identity provider before disabling password login."}</p>}
      {!managed && !settings.password_configured && <p>No local password exists. Use <code>seigo auth recover</code> on the server to create one.</p>}
      <p>Sign-out ends the Seigo session only. Provider access changes take effect at the next sign-in.</p>
    </div>
  </div>;
}
