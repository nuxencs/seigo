import type { ReactNode } from "react";
import { Check, RadioTower, ShieldCheck } from "lucide-react";

type AuthLayoutProps = {
  title: string;
  description: string;
  children: ReactNode;
};

export function AuthLayout({ title, description, children }: AuthLayoutProps) {
  return (
    <main className="auth-layout">
      <section className="auth-context" aria-labelledby="product-name">
        <div className="auth-wordmark" id="product-name">
          seigo
        </div>
        <div className="auth-thesis">
          <h1>One clear state across every media server.</h1>
          <p>
            Connect Plex, Jellyfin, and Emby. Preview each first sync. Review uncertain evidence before
            anything changes.
          </p>
        </div>
        <ol className="signal-sequence" aria-label="Synchronization safeguards">
          <li>
            <span className="sequence-icon"><RadioTower aria-hidden="true" /></span>
            <div><strong>Observe</strong><span>Read each mapped account</span></div>
          </li>
          <li>
            <span className="sequence-icon"><ShieldCheck aria-hidden="true" /></span>
            <div><strong>Verify</strong><span>Block weak or conflicting identity</span></div>
          </li>
          <li>
            <span className="sequence-icon"><Check aria-hidden="true" /></span>
            <div><strong>Align</strong><span>Apply only an approved plan</span></div>
          </li>
        </ol>
      </section>
      <section className="auth-panel">
        <div className="auth-panel__inner">
          <h2>{title}</h2>
          <p className="auth-description">{description}</p>
          {children}
        </div>
        <p className="auth-footnote">Local authentication. Your password never leaves this server.</p>
      </section>
    </main>
  );
}
